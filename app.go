package main

import (
	"context"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"mcmodsbackup/internal/app"
	"mcmodsbackup/internal/backup"
	"mcmodsbackup/internal/logger"
	"mcmodsbackup/internal/migrate"
	"mcmodsbackup/internal/scanner"
	"mcmodsbackup/internal/settings"
	"mcmodsbackup/internal/viewer"
)

// App struct manages Wails lifecycle and frontend bindings.
type App struct {
	ctx     context.Context
	service *app.Service
}

func safeEventEmitter(ctx context.Context, name string, data ...any) {
	if ctx == nil || ctx.Value("events") == nil {
		return
	}
	runtime.EventsEmit(ctx, name, data...)
}

func NewApp() *App {
	svc := app.NewService("config")
	svc.SetEventEmitter(safeEventEmitter)
	return &App{
		service: svc,
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.service.SetContext(ctx)
}

func (a *App) onSecondInstanceLaunch(_ options.SecondInstanceData) {
	if a.ctx == nil {
		return
	}
	if runtime.WindowIsMinimised(a.ctx) {
		runtime.WindowUnminimise(a.ctx)
	}
	runtime.WindowShow(a.ctx)
	runtime.EventsEmit(a.ctx, "app:second-instance")
}

func (a *App) GetAppInfo() app.AppInfo {
	return a.service.GetAppInfo()
}

func (a *App) GetSettings() settings.AppSettings {
	return a.service.GetSettings()
}

func (a *App) SaveSettings(cfg settings.AppSettings) error {
	return a.service.SaveSettings(cfg)
}

func (a *App) GetLogs() []logger.LogEntry {
	return a.service.GetLogs()
}

func (a *App) ClearLogs() {
	a.service.ClearLogs()
}

func (a *App) SelectFolder(title string) (string, error) {
	if title == "" {
		title = "选择目录"
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: title,
	})
}

func (a *App) OpenPathInExplorer(targetPath string) error {
	return a.service.OpenPathInExplorer(targetPath)
}

func (a *App) ScanVersions(mcPath string) ([]string, error) {
	return a.service.ScanVersions(mcPath)
}

func (a *App) ScanModsAndConfigs(mcPath, selectedVersion string) (*scanner.ScanResult, error) {
	return a.service.ScanModsAndConfigs(mcPath, selectedVersion)
}

func (a *App) ScanVersionAssets(mcPath, selectedVersion string) *app.VersionAssets {
	return a.service.ScanVersionAssets(mcPath, selectedVersion)
}

func (a *App) LocateModFile(jarPath string) error {
	return a.service.LocateModFile(jarPath)
}

func (a *App) OpenModConfig(configDir, configRelPath string) error {
	return a.service.OpenModConfig(configDir, configRelPath)
}

func (a *App) ListConfigFiles(configDir string, configRelPaths []string) ([]viewer.ConfigFileEntry, error) {
	return a.service.ListConfigFiles(configDir, configRelPaths)
}

func (a *App) ReadConfigTextFile(fullPath string) (*viewer.ConfigTextContent, error) {
	return a.service.ReadConfigTextFile(fullPath)
}

func (a *App) ExecuteBackup(
	mcPath, selectedVersion string,
	selectedIDs []string,
	backupDir string,
	opts backup.BackupOptions,
) (*backup.BackupResult, error) {
	return a.service.ExecuteBackup(mcPath, selectedVersion, selectedIDs, backupDir, opts)
}

func (a *App) CancelBackup() {
	a.service.CancelBackup()
}

// PrepareRestore opens a ZIP picker dialog and analyzes compatibility against the selected version.
// Returns nil, nil when the user cancels the file dialog.
func (a *App) PrepareRestore(mcPath, selectedVersion string) (*backup.PrepareRestoreResult, error) {
	zipPath, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择要还原的备份压缩包",
		Filters: []runtime.FileFilter{
			{
				DisplayName: "ZIP 备份文件 (*.zip)",
				Pattern:     "*.zip",
			},
		},
	})
	if err != nil {
		return nil, err
	}
	if zipPath == "" {
		return nil, nil
	}
	return a.service.PrepareRestore(mcPath, selectedVersion, zipPath)
}

func (a *App) CommitRestore(mcPath, selectedVersion, zipPath string, approvedFiles []string) (*backup.RestoreResult, error) {
	return a.service.CommitRestore(mcPath, selectedVersion, zipPath, approvedFiles)
}

func (a *App) PrepareCrossVersionMigrate(mcPath, sourceVersion, targetVersion string) (*migrate.PrepareResult, error) {
	return a.service.PrepareCrossVersionMigrate(mcPath, sourceVersion, targetVersion)
}

func (a *App) ExecuteCrossVersionMigrate(mcPath string, req migrate.ExecuteRequest) (*migrate.ExecuteResult, error) {
	return a.service.ExecuteCrossVersionMigrate(mcPath, req)
}
