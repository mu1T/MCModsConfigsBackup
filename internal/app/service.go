package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"sync"

	"mcmodsbackup/internal/backup"
	"mcmodsbackup/internal/logger"
	"mcmodsbackup/internal/scanner"
	"mcmodsbackup/internal/settings"
	"mcmodsbackup/internal/system"
	"mcmodsbackup/internal/version"
	"mcmodsbackup/internal/viewer"
)

const (
	EventLogNew         = "log:new"
	EventBackupProgress = "backup:progress"
)

// AppInfo provides metadata displayed in the TopBar.
type AppInfo struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	OS          string `json:"os"`
	Arch        string `json:"arch"`
}

// EventEmitter abstracts Wails runtime.EventsEmit for testability.
type EventEmitter func(ctx context.Context, name string, data ...any)

// Service orchestrates scanning, backup, restore, settings, and logging.
type Service struct {
	ctxMu   sync.RWMutex
	ctx     context.Context
	emitter EventEmitter

	logs     *logger.LogBuffer
	settings *settings.Store

	cacheMu          sync.RWMutex
	currentModsCache []scanner.ModInfo

	backupMu     sync.Mutex
	backupCancel context.CancelFunc
}

func NewService(configDir string) *Service {
	return &Service{
		logs:     logger.NewLogBuffer(logger.DefaultMaxCapacity),
		settings: settings.NewStore(configDir),
	}
}

func (s *Service) SetContext(ctx context.Context) {
	s.ctxMu.Lock()
	s.ctx = ctx
	s.ctxMu.Unlock()
}

func (s *Service) SetEventEmitter(fn EventEmitter) {
	s.ctxMu.Lock()
	s.emitter = fn
	s.ctxMu.Unlock()
}

func (s *Service) emit(name string, data ...any) {
	s.ctxMu.RLock()
	ctx := s.ctx
	fn := s.emitter
	s.ctxMu.RUnlock()
	if fn != nil && ctx != nil {
		fn(ctx, name, data...)
	}
}

func (s *Service) log(level, category, target, msg string) {
	entry := s.logs.Add(level, category, target, msg)
	s.emit(EventLogNew, entry)
}

func (s *Service) GetAppInfo() AppInfo {
	return AppInfo{
		Name:        "Minecraft 个人配置备份工具",
		Version:     version.Version,
		Description: "Minecraft 模组与配置文件备份还原工具",
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
	}
}

func (s *Service) GetSettings() settings.AppSettings {
	return s.settings.Get()
}

func (s *Service) SaveSettings(cfg settings.AppSettings) error {
	if err := s.settings.Save(cfg); err != nil {
		s.log(logger.LevelError, "settings", "", fmt.Sprintf("保存设置失败: %v", err))
		return err
	}
	s.log(logger.LevelInfo, "settings", "", "应用设置已保存")
	return nil
}

func (s *Service) GetLogs() []logger.LogEntry {
	return s.logs.GetAll()
}

func (s *Service) ClearLogs() {
	s.logs.Clear()
}

func (s *Service) ScanVersions(mcPath string) ([]string, error) {
	dirs, err := scanner.ScanVersions(mcPath)
	if err != nil {
		s.log(logger.LevelError, "scan", mcPath, fmt.Sprintf("扫描版本目录失败: %v", err))
		return nil, err
	}
	return dirs, nil
}

func (s *Service) ScanModsAndConfigs(mcPath, selectedVersion string) (*scanner.ScanResult, error) {
	s.log(logger.LevelInfo, "scan", selectedVersion, fmt.Sprintf("开始扫描版本 [%s] 的模组与配置...", selectedVersion))
	res, err := scanner.ScanAllMods(mcPath, selectedVersion)
	if err != nil {
		s.log(logger.LevelError, "scan", selectedVersion, fmt.Sprintf("扫描失败: %v", err))
		return nil, err
	}

	// Cache mods without icon base64 to keep memory low
	cached := make([]scanner.ModInfo, len(res.Mods))
	withConfigCount := 0
	for i, m := range res.Mods {
		mCopy := m
		mCopy.Icon = ""
		cached[i] = mCopy
		if len(m.Configs) > 0 {
			withConfigCount++
		}
	}

	s.cacheMu.Lock()
	s.currentModsCache = cached
	s.cacheMu.Unlock()

	s.log(logger.LevelSuccess, "scan", selectedVersion,
		fmt.Sprintf("扫描完成：共发现 %d 个模组，其中 %d 个已匹配到配置文件", len(res.Mods), withConfigCount))
	return res, nil
}

func (s *Service) LocateModFile(jarPath string) error {
	if err := system.RevealInExplorer(jarPath); err != nil {
		s.log(logger.LevelWarning, "explorer", jarPath, fmt.Sprintf("定位文件失败: %v", err))
		return err
	}
	return nil
}

func (s *Service) OpenModConfig(configDir, configRelPath string) error {
	fullPath := filepath.Clean(filepath.Join(configDir, configRelPath))
	if err := system.OpenFolder(fullPath); err != nil {
		s.log(logger.LevelWarning, "explorer", fullPath, fmt.Sprintf("打开配置失败: %v", err))
		return err
	}
	return nil
}

func (s *Service) ListConfigFiles(configDir string, configRelPaths []string) ([]viewer.ConfigFileEntry, error) {
	return viewer.ListConfigFiles(configDir, configRelPaths)
}

func (s *Service) ReadConfigTextFile(fullPath string) (*viewer.ConfigTextContent, error) {
	return viewer.ReadConfigTextFile(fullPath)
}

func (s *Service) OpenPathInExplorer(targetPath string) error {
	if err := system.OpenFolder(targetPath); err != nil {
		s.log(logger.LevelWarning, "explorer", targetPath, fmt.Sprintf("打开目录失败: %v", err))
		return err
	}
	return nil
}

func (s *Service) CancelBackup() {
	s.backupMu.Lock()
	cancel := s.backupCancel
	s.backupMu.Unlock()
	if cancel != nil {
		cancel()
		s.log(logger.LevelWarning, "backup", "", "用户请求取消备份任务")
	}
}

func (s *Service) ExecuteBackup(
	mcPath, selectedVersion string,
	selectedIDs []string,
	backupDir string,
	backupCache, cpuUltra bool,
) (*backup.BackupResult, error) {
	s.cacheMu.RLock()
	cache := s.currentModsCache
	s.cacheMu.RUnlock()

	if len(cache) == 0 {
		return nil, errors.New("暂无扫描缓存，请先扫描模组及配置")
	}

	idSet := make(map[string]struct{}, len(selectedIDs))
	for _, id := range selectedIDs {
		idSet[id] = struct{}{}
	}
	var selectedMods []scanner.ModInfo
	for _, m := range cache {
		if _, ok := idSet[m.ID]; ok {
			selectedMods = append(selectedMods, m)
		}
	}
	if len(selectedMods) == 0 {
		return nil, errors.New("未选中任何模组")
	}

	bCtx, cancel := context.WithCancel(context.Background())
	s.backupMu.Lock()
	s.backupCancel = cancel
	s.backupMu.Unlock()
	defer func() {
		cancel()
		s.backupMu.Lock()
		s.backupCancel = nil
		s.backupMu.Unlock()
	}()

	s.log(logger.LevelInfo, "backup", selectedVersion,
		fmt.Sprintf("开始备份版本 [%s]（已选 %d 个模组，大体积缓存=%v，大文件优化=%v）", selectedVersion, len(selectedMods), backupCache, cpuUltra))

	res, err := backup.ExecuteBackup(bCtx, selectedVersion, selectedMods, backupDir, backupCache, cpuUltra, func(p backup.ProgressPayload) {
		s.emit(EventBackupProgress, p)
	})
	if err != nil {
		if errors.Is(err, backup.ErrCancelled) {
			s.log(logger.LevelWarning, "backup", selectedVersion, "备份已取消，未完成的压缩包已清理")
			return nil, backup.ErrCancelled
		}
		s.log(logger.LevelError, "backup", selectedVersion, fmt.Sprintf("备份失败: %v", err))
		return nil, err
	}

	s.log(logger.LevelSuccess, "backup", res.ZipName, res.Message)
	return res, nil
}

func (s *Service) PrepareRestore(mcPath, selectedVersion, zipPath string) (*backup.PrepareRestoreResult, error) {
	s.log(logger.LevelInfo, "restore", filepath.Base(zipPath), fmt.Sprintf("正在分析备份文件: %s", filepath.Base(zipPath)))
	res, err := backup.PrepareRestore(mcPath, selectedVersion, zipPath)
	if err != nil {
		s.log(logger.LevelError, "restore", filepath.Base(zipPath), fmt.Sprintf("分析备份失败: %v", err))
		return nil, err
	}
	s.log(logger.LevelInfo, "restore", filepath.Base(zipPath),
		fmt.Sprintf("分析完成：可直接还原 %d 项，版本不一致 %d 项，未安装已跳过 %d 项",
			len(res.ReadyFiles), len(res.MismatchedMods), len(res.SkippedMods)))
	return res, nil
}

func (s *Service) CommitRestore(mcPath, selectedVersion, zipPath string, approvedFiles []string) (*backup.RestoreResult, error) {
	s.log(logger.LevelInfo, "restore", selectedVersion, fmt.Sprintf("开始向版本 [%s] 还原 %d 项配置...", selectedVersion, len(approvedFiles)))
	res, err := backup.CommitRestore(mcPath, selectedVersion, zipPath, approvedFiles)
	if err != nil {
		s.log(logger.LevelError, "restore", selectedVersion, fmt.Sprintf("还原失败: %v", err))
		return nil, err
	}
	s.log(logger.LevelSuccess, "restore", selectedVersion, res.Message)
	return res, nil
}
