package backup

import (
	"archive/zip"
	"compress/flate"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"mcmodsbackup/internal/scanner"
	"mcmodsbackup/internal/system"
)

const ManifestFileName = "backup_manifest.json"

var ErrCancelled = errors.New("USER_CANCELLED")

// ManifestItem records mod metadata for each archived config path.
type ManifestItem struct {
	ModID   string `json:"mod_id"`
	ModName string `json:"mod_name"`
	Version string `json:"version"`
	SrcRel  string `json:"src_rel"`
}

// ProgressPayload is emitted during backup archiving.
type ProgressPayload struct {
	Current  int    `json:"current"`
	Total    int    `json:"total"`
	Filename string `json:"filename"`
}

// BackupResult summarizes a completed backup archive.
type BackupResult struct {
	ZipName    string `json:"zip_name"`
	ZipPath    string `json:"zip_path"`
	FilesCount int    `json:"files_count"`
	TotalBytes int64  `json:"total_bytes"`
	Message    string `json:"message"`
}

// MismatchedMod describes a mod whose backup version differs from the currently installed version.
type MismatchedMod struct {
	ModID     string `json:"mod_id"`
	ModName   string `json:"mod_name"`
	BackupVer string `json:"backup_ver"`
	TargetVer string `json:"target_ver"`
	SrcRel    string `json:"src_rel"`
}

// SkippedMod describes a mod present in the backup but not installed in the target version.
type SkippedMod struct {
	ModID   string `json:"mod_id"`
	ModName string `json:"mod_name"`
}

// PrepareRestoreResult holds the compatibility analysis of a backup archive.
type PrepareRestoreResult struct {
	ZipPath        string          `json:"zip_path"`
	ReadyFiles     []string        `json:"ready_files"`
	MismatchedMods []MismatchedMod `json:"mismatched_mods"`
	SkippedMods    []SkippedMod    `json:"skipped_mods"`
	Legacy         bool            `json:"legacy"`
}

// RestoreResult summarizes a completed restore operation.
type RestoreResult struct {
	RestoredCount int    `json:"restored_count"`
	Message       string `json:"message"`
}

func cleanArchiveName(relPath string) string {
	norm := filepath.ToSlash(relPath)
	if strings.HasPrefix(norm, "../../") {
		return strings.TrimPrefix(norm, "../../")
	}
	if strings.HasPrefix(norm, "../") {
		return strings.TrimPrefix(norm, "../")
	}
	return path.Join("config", norm)
}

func filterConfigs(configs []string, backupCache bool) []string {
	if backupCache {
		return configs
	}
	out := make([]string, 0, len(configs))
	for _, p := range configs {
		norm := filepath.ToSlash(p)
		if strings.HasPrefix(norm, "../") || strings.HasPrefix(norm, "../../") {
			continue
		}
		out = append(out, p)
	}
	return out
}

// ExecuteBackup creates a timestamped ZIP archive of all selected mods' configs and manifest.
func ExecuteBackup(
	ctx context.Context,
	selectedVersion string,
	selectedMods []scanner.ModInfo,
	backupDir string,
	backupCache bool,
	cpuUltra bool,
	onProgress func(ProgressPayload),
) (*BackupResult, error) {
	if len(selectedMods) == 0 {
		return nil, errors.New("未选中任何模组")
	}
	if strings.TrimSpace(backupDir) == "" {
		return nil, errors.New("备份输出目录不能为空")
	}
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建备份目录失败: %w", err)
	}

	restorePriority := system.BoostProcessPriority()
	defer restorePriority()

	// Phase 1: Count total files and size
	totalFiles := 0
	var totalSizeBytes int64
	scannedPaths := make(map[string]struct{})

	for _, meta := range selectedMods {
		configs := filterConfigs(meta.Configs, backupCache)
		for _, relP := range configs {
			fullPath := filepath.Clean(filepath.Join(meta.ConfigDir, relP))
			info, err := os.Stat(fullPath)
			if err != nil {
				continue
			}
			archiveName := cleanArchiveName(relP)
			if !info.IsDir() {
				if _, exists := scannedPaths[archiveName]; !exists {
					scannedPaths[archiveName] = struct{}{}
					totalFiles++
					totalSizeBytes += info.Size()
				}
			} else {
				_ = filepath.WalkDir(fullPath, func(p string, d os.DirEntry, err error) error {
					if err != nil || d.IsDir() {
						return nil
					}
					rPath, err := filepath.Rel(fullPath, p)
					if err != nil {
						return nil
					}
					entryPath := path.Join(archiveName, filepath.ToSlash(rPath))
					if _, exists := scannedPaths[entryPath]; !exists {
						scannedPaths[entryPath] = struct{}{}
						totalFiles++
						if fi, err := d.Info(); err == nil {
							totalSizeBytes += fi.Size()
						}
					}
					return nil
				})
			}
		}
	}

	if totalFiles == 0 {
		return nil, errors.New("未找到可备份的配置文件")
	}

	if onProgress != nil {
		onProgress(ProgressPayload{Current: 0, Total: totalFiles, Filename: "准备打包..."})
	}

	isUltra := cpuUltra && totalSizeBytes > 500*1024*1024
	compressLevel := 6
	bufSize := 64 * 1024
	if isUltra {
		compressLevel = 3
		bufSize = 1024 * 1024
	}

	timestamp := time.Now().Format("20060102_150405")
	zipName := fmt.Sprintf("MC_Config_Backup_%s_%s.zip", selectedVersion, timestamp)
	zipPath := filepath.Join(backupDir, zipName)

	outFile, err := os.Create(zipPath)
	if err != nil {
		return nil, fmt.Errorf("创建备份文件失败: %w", err)
	}

	cleanupOnFail := func() {
		_ = outFile.Close()
		_ = os.Remove(zipPath)
	}

	zipWriter := zip.NewWriter(outFile)
	zipWriter.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(out, compressLevel)
	})

	buf := make([]byte, bufSize)
	filesCount := 0
	addedPaths := make(map[string]struct{})
	var metaLog []ManifestItem

	writeFileToZip := func(srcPath, entryPath string) error {
		if _, exists := addedPaths[entryPath]; exists {
			return nil
		}
		if ctx.Err() != nil {
			return ErrCancelled
		}

		fi, err := os.Stat(srcPath)
		if err != nil {
			return err
		}
		hdr, err := zip.FileInfoHeader(fi)
		if err != nil {
			return err
		}
		hdr.Name = entryPath
		hdr.Method = zip.Deflate

		dest, err := zipWriter.CreateHeader(hdr)
		if err != nil {
			return err
		}

		src, err := os.Open(srcPath)
		if err != nil {
			return err
		}
		defer src.Close()

		for {
			if ctx.Err() != nil {
				return ErrCancelled
			}
			n, rerr := src.Read(buf)
			if n > 0 {
				if _, werr := dest.Write(buf[:n]); werr != nil {
					return werr
				}
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				return rerr
			}
		}

		addedPaths[entryPath] = struct{}{}
		filesCount++
		if onProgress != nil {
			onProgress(ProgressPayload{
				Current:  filesCount,
				Total:    totalFiles,
				Filename: filepath.Base(srcPath),
			})
		}
		return nil
	}

	for _, meta := range selectedMods {
		if ctx.Err() != nil {
			_ = zipWriter.Close()
			cleanupOnFail()
			return nil, ErrCancelled
		}
		configs := filterConfigs(meta.Configs, backupCache)
		for _, relP := range configs {
			if ctx.Err() != nil {
				_ = zipWriter.Close()
				cleanupOnFail()
				return nil, ErrCancelled
			}
			fullPath := filepath.Clean(filepath.Join(meta.ConfigDir, relP))
			info, err := os.Stat(fullPath)
			if err != nil {
				continue
			}
			archiveName := cleanArchiveName(relP)
			metaLog = append(metaLog, ManifestItem{
				ModID:   meta.ID,
				ModName: meta.Name,
				Version: meta.Version,
				SrcRel:  archiveName,
			})

			if !info.IsDir() {
				if err := writeFileToZip(fullPath, archiveName); err != nil {
					_ = zipWriter.Close()
					cleanupOnFail()
					return nil, err
				}
			} else {
				walkErr := filepath.WalkDir(fullPath, func(p string, d os.DirEntry, werr error) error {
					if werr != nil || d.IsDir() {
						return nil
					}
					rPath, err := filepath.Rel(fullPath, p)
					if err != nil {
						return err
					}
					entryPath := path.Join(archiveName, filepath.ToSlash(rPath))
					return writeFileToZip(p, entryPath)
				})
				if walkErr != nil {
					_ = zipWriter.Close()
					cleanupOnFail()
					return nil, walkErr
				}
			}
		}
	}

	// Write backup_manifest.json
	manifestBytes, err := json.MarshalIndent(metaLog, "", "  ")
	if err != nil {
		_ = zipWriter.Close()
		cleanupOnFail()
		return nil, err
	}
	mw, err := zipWriter.Create(ManifestFileName)
	if err != nil {
		_ = zipWriter.Close()
		cleanupOnFail()
		return nil, err
	}
	if _, err := mw.Write(manifestBytes); err != nil {
		_ = zipWriter.Close()
		cleanupOnFail()
		return nil, err
	}

	if err := zipWriter.Close(); err != nil {
		cleanupOnFail()
		return nil, err
	}
	if err := outFile.Close(); err != nil {
		_ = os.Remove(zipPath)
		return nil, err
	}

	return &BackupResult{
		ZipName:    zipName,
		ZipPath:    zipPath,
		FilesCount: filesCount,
		TotalBytes: totalSizeBytes,
		Message:    fmt.Sprintf("备份完成：%s（共打包 %d 个文件）", zipName, filesCount),
	}, nil
}

// PrepareRestore inspects a backup ZIP and compares its manifest against target version mods.
func PrepareRestore(mcPath, selectedVersion, zipPath string) (*PrepareRestoreResult, error) {
	if strings.TrimSpace(zipPath) == "" {
		return nil, errors.New("未选择备份文件")
	}
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("无法打开备份压缩包: %w", err)
	}
	defer r.Close()

	var manifestFile *zip.File
	var allNames []string
	for _, f := range r.File {
		if f.Name == ManifestFileName {
			manifestFile = f
		} else {
			allNames = append(allNames, f.Name)
		}
	}

	if manifestFile == nil {
		return &PrepareRestoreResult{
			ZipPath:        zipPath,
			ReadyFiles:     allNames,
			MismatchedMods: []MismatchedMod{},
			SkippedMods:    []SkippedMod{},
			Legacy:         true,
		}, nil
	}

	rc, err := manifestFile.Open()
	if err != nil {
		return nil, fmt.Errorf("无法读取备份清单: %w", err)
	}
	rawManifest, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		return nil, fmt.Errorf("读取备份清单失败: %w", err)
	}

	var manifest []ManifestItem
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		return nil, fmt.Errorf("解析备份清单失败: %w", err)
	}

	targetScan, err := scanner.ScanAllMods(mcPath, selectedVersion)
	if err != nil {
		return nil, err
	}
	targetMods := make(map[string]string, len(targetScan.Mods))
	for _, m := range targetScan.Mods {
		targetMods[m.ID] = m.Version
	}

	readyFiles := []string{}
	mismatchedMods := []MismatchedMod{}
	skippedSet := make(map[string]struct{})
	skippedMods := []SkippedMod{}

	for _, item := range manifest {
		targetVer, installed := targetMods[item.ModID]
		if !installed {
			if _, seen := skippedSet[item.ModID]; !seen {
				skippedSet[item.ModID] = struct{}{}
				skippedMods = append(skippedMods, SkippedMod{
					ModID:   item.ModID,
					ModName: item.ModName,
				})
			}
			continue
		}
		if targetVer == item.Version {
			readyFiles = append(readyFiles, item.SrcRel)
		} else {
			mismatchedMods = append(mismatchedMods, MismatchedMod{
				ModID:     item.ModID,
				ModName:   item.ModName,
				BackupVer: item.Version,
				TargetVer: targetVer,
				SrcRel:    item.SrcRel,
			})
		}
	}

	return &PrepareRestoreResult{
		ZipPath:        zipPath,
		ReadyFiles:     readyFiles,
		MismatchedMods: mismatchedMods,
		SkippedMods:    skippedMods,
		Legacy:         false,
	}, nil
}

// CommitRestore extracts approved archive entries into the target Minecraft directory.
func CommitRestore(mcPath, selectedVersion, zipPath string, approvedFiles []string) (*RestoreResult, error) {
	if len(approvedFiles) == 0 {
		return nil, errors.New("没有可还原的配置文件")
	}

	restorePriority := system.BoostProcessPriority()
	defer restorePriority()

	absMCPath, err := filepath.Abs(mcPath)
	if err != nil {
		return nil, err
	}
	versionDir := filepath.Join(absMCPath, "versions", selectedVersion)
	_, errIsoCfg := os.Stat(filepath.Join(versionDir, "config"))
	hasIsolatedConfig := errIsoCfg == nil

	approvedExact := make(map[string]struct{}, len(approvedFiles))
	approvedPrefixes := make([]string, 0, len(approvedFiles))
	for _, a := range approvedFiles {
		norm := path.Clean(filepath.ToSlash(a))
		approvedExact[norm] = struct{}{}
		approvedPrefixes = append(approvedPrefixes, norm+"/")
	}

	isApproved := func(member string) bool {
		if _, ok := approvedExact[member]; ok {
			return true
		}
		for _, pfx := range approvedPrefixes {
			if strings.HasPrefix(member, pfx) {
				return true
			}
		}
		return false
	}

	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("无法打开备份压缩包: %w", err)
	}
	defer r.Close()

	restoredCount := 0
	for _, f := range r.File {
		member := filepath.ToSlash(f.Name)
		if member == ManifestFileName || strings.HasSuffix(member, "/") {
			continue
		}
		cleanMember := path.Clean(member)
		if strings.HasPrefix(cleanMember, "..") || strings.HasPrefix(cleanMember, "/") {
			continue
		}
		if !isApproved(cleanMember) {
			continue
		}

		targetSubpath := filepath.FromSlash(cleanMember)
		if strings.HasPrefix(cleanMember, "config/") {
			if hasIsolatedConfig {
				targetSubpath = filepath.Join("versions", selectedVersion, targetSubpath)
			}
		} else {
			parts := strings.Split(cleanMember, "/")
			if len(parts) > 1 {
				rootFolder := parts[0]
				if _, err := os.Stat(filepath.Join(versionDir, rootFolder)); err == nil {
					targetSubpath = filepath.Join("versions", selectedVersion, targetSubpath)
				}
			}
		}

		fullDest := filepath.Clean(filepath.Join(absMCPath, targetSubpath))
		// Zip Slip guard
		relCheck, err := filepath.Rel(absMCPath, fullDest)
		if err != nil || strings.HasPrefix(relCheck, "..") {
			continue
		}

		if err := os.MkdirAll(filepath.Dir(fullDest), 0o755); err != nil {
			return nil, fmt.Errorf("创建目标目录失败: %w", err)
		}

		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		out, err := os.Create(fullDest)
		if err != nil {
			_ = rc.Close()
			return nil, err
		}
		_, copyErr := io.Copy(out, rc)
		closeOutErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return nil, copyErr
		}
		if closeOutErr != nil {
			return nil, closeOutErr
		}
		restoredCount++
	}

	return &RestoreResult{
		RestoredCount: restoredCount,
		Message:       fmt.Sprintf("还原完成，共覆盖 %d 个配置文件", restoredCount),
	}, nil
}
