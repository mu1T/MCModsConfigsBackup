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

	"mcmodsbackup/internal/mcdata"
	"mcmodsbackup/internal/scanner"
	"mcmodsbackup/internal/system"
)

const (
	ManifestFileName          = "backup_manifest.json"
	ResourcePackOrderFileName = "resourcepacks_order.json"
	ApproveResourcePackOrder  = "__resourcepacks_order__"
)

var ErrCancelled = errors.New("USER_CANCELLED")

// ManifestItem records metadata for each archived config, map cache, or pack entry.
type ManifestItem struct {
	Kind    string `json:"kind,omitempty"` // "" / "mod" | "map_cache" | "resourcepack" | "shaderpack"
	ModID   string `json:"mod_id"`
	ModName string `json:"mod_name"`
	Version string `json:"version"`
	SrcRel  string `json:"src_rel"`
}

// BackupOptions configures optional non-config items and custom selections included in a backup archive.
type BackupOptions struct {
	BackupCache           bool     `json:"backup_cache"`
	BackupResourcePacks   bool     `json:"backup_resourcepacks"`
	BackupShaderPacks     bool     `json:"backup_shaderpacks"`
	BackupSchematics      bool     `json:"backup_schematics"`
	SelectedResourcePacks []string `json:"selected_resourcepacks,omitempty"`
	SelectedShaderPacks   []string `json:"selected_shaderpacks,omitempty"`
	SelectedSchematics    []string `json:"selected_schematics,omitempty"`
	CPUUltra              bool     `json:"cpu_ultra"`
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

// RestoreExtraItem describes a map cache, resource pack, or shader pack inside a backup archive.
type RestoreExtraItem struct {
	Label  string `json:"label"`
	SrcRel string `json:"src_rel"`
	Family string `json:"family,omitempty"`
}

// PrepareRestoreResult holds the compatibility analysis of a backup archive.
type PrepareRestoreResult struct {
	ZipPath              string             `json:"zip_path"`
	ReadyFiles           []string           `json:"ready_files"`
	MismatchedMods       []MismatchedMod    `json:"mismatched_mods"`
	SkippedMods          []SkippedMod       `json:"skipped_mods"`
	MapCaches            []RestoreExtraItem `json:"map_caches"`
	ResourcePacks        []RestoreExtraItem `json:"resource_packs"`
	HasResourcePackOrder bool               `json:"has_resourcepack_order"`
	ShaderPacks          []RestoreExtraItem `json:"shader_packs"`
	Schematics           []RestoreExtraItem `json:"schematics"`
	Legacy               bool               `json:"legacy"`
}

// RestoreResult summarizes a completed restore operation.
type RestoreResult struct {
	RestoredCount int    `json:"restored_count"`
	Message       string `json:"message"`
}

type backupSourceItem struct {
	fullPath    string
	archiveName string
	manifest    ManifestItem
}

func toLowerSet(items []string) map[string]struct{} {
	m := make(map[string]struct{}, len(items))
	for _, it := range items {
		m[strings.ToLower(it)] = struct{}{}
	}
	return m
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

// ExecuteBackup creates a timestamped ZIP archive of selected mods' configs, optional map caches,
// resourcepacks, and shaderpacks.
func ExecuteBackup(
	ctx context.Context,
	mcPath string,
	selectedVersion string,
	selectedMods []scanner.ModInfo,
	backupDir string,
	opts BackupOptions,
	onProgress func(ProgressPayload),
) (*BackupResult, error) {
	hasCustomSelection := len(opts.SelectedResourcePacks) > 0 || len(opts.SelectedShaderPacks) > 0 || len(opts.SelectedSchematics) > 0
	if len(selectedMods) == 0 && !opts.BackupCache && !opts.BackupResourcePacks && !opts.BackupShaderPacks && !opts.BackupSchematics && !hasCustomSelection {
		return nil, errors.New("未选中任何模组或资源项")
	}
	if strings.TrimSpace(backupDir) == "" {
		return nil, errors.New("备份输出目录不能为空")
	}
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建备份目录失败: %w", err)
	}

	restorePriority := system.BoostProcessPriority()
	defer restorePriority()

	// Collect all source items to archive (deduplicated by archiveName for non-mod extras)
	var sources []backupSourceItem
	seenMapCacheRel := make(map[string]struct{})

	for _, meta := range selectedMods {
		configs := filterConfigs(meta.Configs, opts.BackupCache)
		for _, relP := range configs {
			fullPath := filepath.Clean(filepath.Join(meta.ConfigDir, relP))
			if !mcdata.PathExists(fullPath) {
				continue
			}
			archiveName := cleanArchiveName(relP)
			kind := "mod"
			if fam, famLabel, isMap := mcdata.IsKnownMapCacheRel(archiveName); isMap {
				kind = "map_cache"
				seenMapCacheRel[strings.ToLower(archiveName)] = struct{}{}
				sources = append(sources, backupSourceItem{
					fullPath:    fullPath,
					archiveName: archiveName,
					manifest: ManifestItem{
						Kind:    kind,
						ModID:   fam,
						ModName: famLabel + " (" + archiveName + ")",
						Version: meta.Version,
						SrcRel:  archiveName,
					},
				})
				continue
			}
			sources = append(sources, backupSourceItem{
				fullPath:    fullPath,
				archiveName: archiveName,
				manifest: ManifestItem{
					Kind:    kind,
					ModID:   meta.ID,
					ModName: meta.Name,
					Version: meta.Version,
					SrcRel:  archiveName,
				},
			})
		}
	}

	// Always include discovered Voxy / Xaero / Distant Horizons map caches when BackupCache is enabled
	if opts.BackupCache && strings.TrimSpace(mcPath) != "" {
		for _, cache := range mcdata.DiscoverMapCaches(mcPath, selectedVersion, "") {
			key := strings.ToLower(cache.ArchiveRel)
			if _, exists := seenMapCacheRel[key]; exists {
				continue
			}
			seenMapCacheRel[key] = struct{}{}
			sources = append(sources, backupSourceItem{
				fullPath:    cache.FullPath,
				archiveName: cache.ArchiveRel,
				manifest: ManifestItem{
					Kind:    "map_cache",
					ModID:   cache.Family,
					ModName: cache.FamilyLabel + " (" + cache.FolderName + ")",
					SrcRel:  cache.ArchiveRel,
				},
			})
		}
	}

	// Include resourcepacks (custom selected list OR all if BackupResourcePacks is enabled)
	backedUpAnyRP := false
	if (opts.BackupResourcePacks || len(opts.SelectedResourcePacks) > 0) && strings.TrimSpace(mcPath) != "" {
		rpGroup := mcdata.DiscoverPacks(mcPath, selectedVersion, "", "resourcepacks")
		selRP := toLowerSet(opts.SelectedResourcePacks)
		for _, p := range rpGroup.Items {
			if len(selRP) > 0 {
				if _, ok := selRP[strings.ToLower(p.Name)]; !ok {
					continue
				}
			}
			backedUpAnyRP = true
			sources = append(sources, backupSourceItem{
				fullPath:    p.FullPath,
				archiveName: p.ArchiveRel,
				manifest: ManifestItem{
					Kind:    "resourcepack",
					ModID:   "__resourcepack__",
					ModName: p.Name,
					SrcRel:  p.ArchiveRel,
				},
			})
		}
	}

	// Include shaderpacks & .txt/.properties shader configs
	if (opts.BackupShaderPacks || len(opts.SelectedShaderPacks) > 0) && strings.TrimSpace(mcPath) != "" {
		spGroup := mcdata.DiscoverPacks(mcPath, selectedVersion, "", "shaderpacks")
		selSP := toLowerSet(opts.SelectedShaderPacks)
		for _, p := range spGroup.Items {
			if len(selSP) > 0 {
				if _, ok := selSP[strings.ToLower(p.Name)]; !ok {
					continue
				}
			}
			sources = append(sources, backupSourceItem{
				fullPath:    p.FullPath,
				archiveName: p.ArchiveRel,
				manifest: ManifestItem{
					Kind:    "shaderpack",
					ModID:   "__shaderpack__",
					ModName: p.Name,
					SrcRel:  p.ArchiveRel,
				},
			})
		}
	}

	// Include schematics (Litematica / WorldEdit)
	if (opts.BackupSchematics || len(opts.SelectedSchematics) > 0) && strings.TrimSpace(mcPath) != "" {
		schemGroup := mcdata.DiscoverSchematics(mcPath, selectedVersion, "")
		selSchem := toLowerSet(opts.SelectedSchematics)
		for _, p := range schemGroup.Items {
			if len(selSchem) > 0 {
				if _, ok := selSchem[strings.ToLower(p.Name)]; !ok {
					continue
				}
			}
			sources = append(sources, backupSourceItem{
				fullPath:    p.FullPath,
				archiveName: p.ArchiveRel,
				manifest: ManifestItem{
					Kind:    "schematic",
					ModID:   "__schematic__",
					ModName: p.Name,
					SrcRel:  p.ArchiveRel,
				},
			})
		}
	}

	// Phase 1: Count total files and size
	totalFiles := 0
	var totalSizeBytes int64
	scannedPaths := make(map[string]struct{})

	for _, s := range sources {
		info, err := os.Stat(s.fullPath)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			if _, exists := scannedPaths[s.archiveName]; !exists {
				scannedPaths[s.archiveName] = struct{}{}
				totalFiles++
				totalSizeBytes += info.Size()
			}
		} else {
			_ = filepath.WalkDir(s.fullPath, func(p string, d os.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				rPath, err := filepath.Rel(s.fullPath, p)
				if err != nil {
					return nil
				}
				entryPath := path.Join(s.archiveName, filepath.ToSlash(rPath))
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

	if totalFiles == 0 {
		return nil, errors.New("未找到可备份的配置、缓存或资源包文件")
	}

	if onProgress != nil {
		onProgress(ProgressPayload{Current: 0, Total: totalFiles, Filename: "准备打包..."})
	}

	isUltra := opts.CPUUltra && totalSizeBytes > 500*1024*1024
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
		// Store already-compressed .zip packs without re-compressing for huge speedups
		if strings.HasSuffix(strings.ToLower(srcPath), ".zip") {
			hdr.Method = zip.Store
		} else {
			hdr.Method = zip.Deflate
		}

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

	for _, s := range sources {
		if ctx.Err() != nil {
			_ = zipWriter.Close()
			cleanupOnFail()
			return nil, ErrCancelled
		}
		info, err := os.Stat(s.fullPath)
		if err != nil {
			continue
		}
		metaLog = append(metaLog, s.manifest)

		if !info.IsDir() {
			if err := writeFileToZip(s.fullPath, s.archiveName); err != nil {
				_ = zipWriter.Close()
				cleanupOnFail()
				return nil, err
			}
		} else {
			walkErr := filepath.WalkDir(s.fullPath, func(p string, d os.DirEntry, werr error) error {
				if werr != nil || d.IsDir() {
					return nil
				}
				rPath, err := filepath.Rel(s.fullPath, p)
				if err != nil {
					return err
				}
				entryPath := path.Join(s.archiveName, filepath.ToSlash(rPath))
				return writeFileToZip(p, entryPath)
			})
			if walkErr != nil {
				_ = zipWriter.Close()
				cleanupOnFail()
				return nil, walkErr
			}
		}
	}

	// Capture Minecraft resourcePacks order from options.txt when backing up resourcepacks
	if backedUpAnyRP && strings.TrimSpace(mcPath) != "" {
		rpOrder := mcdata.ReadResourcePackOrder(mcPath, selectedVersion)
		if rpOrder.HasOrder() {
			if orderBytes, err := json.MarshalIndent(rpOrder, "", "  "); err == nil {
				if ow, err := zipWriter.Create(ResourcePackOrderFileName); err == nil {
					_, _ = ow.Write(orderBytes)
				}
			}
		}
	}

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
	hasRPOrder := false
	var allNames []string
	for _, f := range r.File {
		if f.Name == ManifestFileName {
			manifestFile = f
		} else if f.Name == ResourcePackOrderFileName {
			hasRPOrder = true
		} else {
			allNames = append(allNames, f.Name)
		}
	}

	if manifestFile == nil {
		return &PrepareRestoreResult{
			ZipPath:              zipPath,
			ReadyFiles:           allNames,
			MismatchedMods:       []MismatchedMod{},
			SkippedMods:          []SkippedMod{},
			MapCaches:            []RestoreExtraItem{},
			ResourcePacks:        []RestoreExtraItem{},
			HasResourcePackOrder: hasRPOrder,
			ShaderPacks:          []RestoreExtraItem{},
			Schematics:           []RestoreExtraItem{},
			Legacy:               true,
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

	targetMods := make(map[string]string)
	if targetScan, err := scanner.ScanAllMods(mcPath, selectedVersion); err == nil {
		for _, m := range targetScan.Mods {
			targetMods[strings.ToLower(m.ID)] = m.Version
		}
	}

	readyFiles := []string{}
	mismatchedMods := []MismatchedMod{}
	skippedSet := make(map[string]struct{})
	skippedMods := []SkippedMod{}
	mapCaches := []RestoreExtraItem{}
	resourcePacks := []RestoreExtraItem{}
	shaderPacks := []RestoreExtraItem{}
	schematics := []RestoreExtraItem{}

	seenExtra := make(map[string]struct{})

	for _, item := range manifest {
		kind := item.Kind
		if kind == "" {
			if strings.HasPrefix(item.SrcRel, "resourcepacks/") {
				kind = "resourcepack"
			} else if strings.HasPrefix(item.SrcRel, "shaderpacks/") {
				kind = "shaderpack"
			} else if strings.HasPrefix(item.SrcRel, "schematics/") {
				kind = "schematic"
			} else if _, _, isMap := mcdata.IsKnownMapCacheRel(item.SrcRel); isMap {
				kind = "map_cache"
			} else {
				kind = "mod"
			}
		}

		switch kind {
		case "map_cache":
			if _, dup := seenExtra[item.SrcRel]; !dup {
				seenExtra[item.SrcRel] = struct{}{}
				fam, famLabel, _ := mcdata.IsKnownMapCacheRel(item.SrcRel)
				label := item.ModName
				if label == "" {
					label = famLabel + " (" + item.SrcRel + ")"
				}
				mapCaches = append(mapCaches, RestoreExtraItem{
					Label:  label,
					SrcRel: item.SrcRel,
					Family: fam,
				})
			}
			continue
		case "resourcepack":
			if _, dup := seenExtra[item.SrcRel]; !dup {
				seenExtra[item.SrcRel] = struct{}{}
				resourcePacks = append(resourcePacks, RestoreExtraItem{
					Label:  item.ModName,
					SrcRel: item.SrcRel,
				})
			}
			continue
		case "shaderpack":
			if _, dup := seenExtra[item.SrcRel]; !dup {
				seenExtra[item.SrcRel] = struct{}{}
				shaderPacks = append(shaderPacks, RestoreExtraItem{
					Label:  item.ModName,
					SrcRel: item.SrcRel,
				})
			}
			continue
		case "schematic":
			if _, dup := seenExtra[item.SrcRel]; !dup {
				seenExtra[item.SrcRel] = struct{}{}
				schematics = append(schematics, RestoreExtraItem{
					Label:  item.ModName,
					SrcRel: item.SrcRel,
				})
			}
			continue
		}

		modKey := strings.ToLower(item.ModID)
		targetVer, installed := targetMods[modKey]
		if !installed {
			if _, seen := skippedSet[modKey]; !seen {
				skippedSet[modKey] = struct{}{}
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
		ZipPath:              zipPath,
		ReadyFiles:           readyFiles,
		MismatchedMods:       mismatchedMods,
		SkippedMods:          skippedMods,
		MapCaches:            mapCaches,
		ResourcePacks:        resourcePacks,
		HasResourcePackOrder: hasRPOrder,
		ShaderPacks:          shaderPacks,
		Schematics:           schematics,
		Legacy:               false,
	}, nil
}

// CommitRestore extracts approved archive entries into the target Minecraft directory.
func CommitRestore(mcPath, selectedVersion, zipPath string, approvedFiles []string) (*RestoreResult, error) {
	if len(approvedFiles) == 0 {
		return nil, errors.New("没有可还原的文件")
	}

	restorePriority := system.BoostProcessPriority()
	defer restorePriority()

	absMCPath, err := filepath.Abs(mcPath)
	if err != nil {
		return nil, err
	}
	targetRoot, hasIsolatedVersion := mcdata.ResolveVersionRoot(absMCPath, selectedVersion)

	restoreRPOrder := false
	approvedExact := make(map[string]struct{}, len(approvedFiles))
	approvedPrefixes := make([]string, 0, len(approvedFiles))
	for _, a := range approvedFiles {
		if a == ApproveResourcePackOrder {
			restoreRPOrder = true
			continue
		}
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
		if member == ResourcePackOrderFileName {
			if restoreRPOrder {
				if rc, err := f.Open(); err == nil {
					if raw, rerr := io.ReadAll(rc); rerr == nil {
						var order mcdata.ResourcePackOrder
						if json.Unmarshal(raw, &order) == nil && order.HasOrder() {
							_ = mcdata.WriteResourcePackOrder(absMCPath, selectedVersion, order)
						}
					}
					_ = rc.Close()
				}
			}
			continue
		}
		cleanMember := path.Clean(member)
		if strings.HasPrefix(cleanMember, "..") || strings.HasPrefix(cleanMember, "/") {
			continue
		}
		if !isApproved(cleanMember) {
			continue
		}

		destBase := absMCPath
		if hasIsolatedVersion {
			destBase = targetRoot
		}
		fullDest := filepath.Clean(filepath.Join(destBase, filepath.FromSlash(cleanMember)))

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
		Message:       fmt.Sprintf("还原完成，共覆盖 %d 个文件", restoredCount),
	}, nil
}
