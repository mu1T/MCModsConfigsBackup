package migrate

import (
	"archive/zip"
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"mcmodsbackup/internal/mcdata"
	"mcmodsbackup/internal/scanner"
)

// MigrateConfigItem represents a deduplicated config file or folder belonging to one or more common mods.
type MigrateConfigItem struct {
	ArchiveRel     string   `json:"archive_rel"`
	SourceFullPath string   `json:"source_full_path"`
	IsDir          bool     `json:"is_dir"`
	IsCache        bool     `json:"is_cache"`
	RiskLevel      string   `json:"risk_level"` // "safe" | "warn" | "cache"
	RiskNote       string   `json:"risk_note,omitempty"`
	ModIDs         []string `json:"mod_ids"`
	ModNames       []string `json:"mod_names"`
	SourceVer      string   `json:"source_ver"`
	TargetVer      string   `json:"target_ver"`
	SameVersion    bool     `json:"same_version"`
	DefaultChecked bool     `json:"default_checked"`
}

// KeybindsSummary describes options.txt key_* compatibility between source and target.
type KeybindsSummary struct {
	Available       bool   `json:"available"`
	Compatible      bool   `json:"compatible"`
	SourceCount     int    `json:"source_count"`
	DiffCount       int    `json:"diff_count"`
	SourceDataVer   int    `json:"source_data_ver"`
	TargetDataVer   int    `json:"target_data_ver"`
	Note            string `json:"note"`
}

// PrepareResult is returned to the UI before executing cross-version migration.
type PrepareResult struct {
	SourceVersion        string                `json:"source_version"`
	TargetVersion        string                `json:"target_version"`
	TargetIsolated       bool                  `json:"target_isolated"`
	CommonModCount       int                   `json:"common_mod_count"`
	SourceOnlyCount      int                   `json:"source_only_count"`
	TargetOnlyCount      int                   `json:"target_only_count"`
	ConfigItems          []MigrateConfigItem   `json:"config_items"`
	Keybinds             KeybindsSummary       `json:"keybinds"`
	MapCaches            []mcdata.MapCacheItem `json:"map_caches"`
	ResourcePacks        mcdata.PackGroup      `json:"resource_packs"`
	HasResourcePackOrder bool                  `json:"has_resourcepack_order"`
	ShaderPacks          mcdata.PackGroup      `json:"shader_packs"`
	Schematics           mcdata.PackGroup      `json:"schematics"`
}

// ExecuteRequest specifies what the user chose to migrate.
type ExecuteRequest struct {
	SourceVersion         string   `json:"source_version"`
	TargetVersion         string   `json:"target_version"`
	ArchiveRels           []string `json:"archive_rels"`
	MapCaches             []string `json:"map_caches"`
	SyncKeybinds          bool     `json:"sync_keybinds"`
	SyncResourcePackOrder bool     `json:"sync_resourcepack_order"`
	ResourcePacks         []string `json:"resource_packs"`
	ShaderPacks           []string `json:"shader_packs"`
	Schematics            []string `json:"schematics"`
	BackupDir             string   `json:"backup_dir"`
	CreateRollback        bool     `json:"create_rollback"`
}

// ExecuteResult summarizes a completed cross-version migration.
type ExecuteResult struct {
	ConfigsCopied           int    `json:"configs_copied"`
	MapCachesCopied         int    `json:"map_caches_copied"`
	KeybindsMerged          int    `json:"keybinds_merged"`
	ResourcePacksCopied     int    `json:"resource_packs_copied"`
	ResourcePackOrderSynced bool   `json:"resourcepack_order_synced"`
	ShaderPacksCopied       int    `json:"shader_packs_copied"`
	SchematicsCopied        int    `json:"schematics_copied"`
	RollbackZip             string `json:"rollback_zip,omitempty"`
	Message                 string `json:"message"`
}

func pathExists(p string) bool {
	return mcdata.PathExists(p)
}

func cleanArchiveRel(relPath string) string {
	norm := filepath.ToSlash(relPath)
	if strings.HasPrefix(norm, "../../") {
		return strings.TrimPrefix(norm, "../../")
	}
	if strings.HasPrefix(norm, "../") {
		return strings.TrimPrefix(norm, "../")
	}
	return path.Join("config", norm)
}

func classifyRisk(archiveRel string, sameVersion bool) (isCache bool, level string, note string) {
	if !strings.HasPrefix(archiveRel, "config/") {
		return true, "cache", "大体积缓存/世界数据目录，跨版本可能不兼容，默认不勾选"
	}
	lower := strings.ToLower(archiveRel)
	if strings.Contains(lower, "sodium-options.json") && !sameVersion {
		return false, "warn", "Sodium 跨版本配置结构可能变化，导入后若重置属正常现象"
	}
	if strings.HasSuffix(lower, ".toml") && !sameVersion {
		return false, "warn", "TOML 配置跨版本若字段变更可能触发自动重置 (.bak)"
	}
	return false, "safe", ""
}

// PrepareCrossVersionMigrate analyzes common mods, keybinds, resourcepacks, and shaderpacks between two versions.
func PrepareCrossVersionMigrate(mcPath, sourceVersion, targetVersion string) (*PrepareResult, error) {
	if strings.TrimSpace(mcPath) == "" {
		return nil, errors.New("Minecraft 目录不能为空")
	}
	if strings.TrimSpace(sourceVersion) == "" || strings.TrimSpace(targetVersion) == "" {
		return nil, errors.New("请选择源版本与目标版本")
	}
	if sourceVersion == targetVersion {
		return nil, errors.New("源版本与目标版本不能相同")
	}

	var srcScan, dstScan *scanner.ScanResult
	var srcErr, dstErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		srcScan, srcErr = scanner.ScanAllMods(mcPath, sourceVersion)
	}()
	go func() {
		defer wg.Done()
		dstScan, dstErr = scanner.ScanAllMods(mcPath, targetVersion)
	}()
	wg.Wait()

	if srcErr != nil {
		return nil, fmt.Errorf("扫描源版本 [%s] 失败: %w", sourceVersion, srcErr)
	}
	if dstErr != nil {
		return nil, fmt.Errorf("扫描目标版本 [%s] 失败: %w", targetVersion, dstErr)
	}

	targetByID := make(map[string]scanner.ModInfo, len(dstScan.Mods))
	for _, m := range dstScan.Mods {
		targetByID[strings.ToLower(m.ID)] = m
	}

	commonIDs := make(map[string]struct{})
	sourceOnly := 0
	itemByRel := make(map[string]*MigrateConfigItem)

	for _, sm := range srcScan.Mods {
		idKey := strings.ToLower(sm.ID)
		tm, existsInTarget := targetByID[idKey]
		if !existsInTarget {
			sourceOnly++
			continue
		}
		commonIDs[idKey] = struct{}{}

		sameVer := sm.Version != "" && sm.Version == tm.Version
		for _, relP := range sm.Configs {
			srcFull := filepath.Clean(filepath.Join(sm.ConfigDir, relP))
			fi, err := os.Stat(srcFull)
			if err != nil {
				continue
			}
			archRel := cleanArchiveRel(relP)
			// Voxy, Xaero, Distant Horizons map caches and schematics have their own dedicated tabs
			if _, _, isMapCache := mcdata.IsKnownMapCacheRel(archRel); isMapCache {
				continue
			}
			if strings.EqualFold(archRel, "schematics") {
				continue
			}
			if existing, ok := itemByRel[archRel]; ok {
				if !containsStr(existing.ModIDs, sm.ID) {
					existing.ModIDs = append(existing.ModIDs, sm.ID)
					existing.ModNames = append(existing.ModNames, sm.Name)
				}
				if !sameVer {
					existing.SameVersion = false
				}
				continue
			}
			isCache, riskLevel, riskNote := classifyRisk(archRel, sameVer)
			itemByRel[archRel] = &MigrateConfigItem{
				ArchiveRel:     archRel,
				SourceFullPath: srcFull,
				IsDir:          fi.IsDir(),
				IsCache:        isCache,
				RiskLevel:      riskLevel,
				RiskNote:       riskNote,
				ModIDs:         []string{sm.ID},
				ModNames:       []string{sm.Name},
				SourceVer:      sm.Version,
				TargetVer:      tm.Version,
				SameVersion:    sameVer,
				DefaultChecked: !isCache,
			}
		}
	}

	targetOnly := 0
	for idKey := range targetByID {
		if _, ok := commonIDs[idKey]; !ok {
			targetOnly++
		}
	}

	configItems := make([]MigrateConfigItem, 0, len(itemByRel))
	for _, item := range itemByRel {
		configItems = append(configItems, *item)
	}
	sort.Slice(configItems, func(i, j int) bool {
		if configItems[i].IsCache != configItems[j].IsCache {
			return !configItems[i].IsCache
		}
		return strings.ToLower(configItems[i].ArchiveRel) < strings.ToLower(configItems[j].ArchiveRel)
	})

	targetIsolated := mcdata.IsVersionIsolated(mcPath, targetVersion)
	keybinds := inspectKeybinds(mcPath, sourceVersion, targetVersion, targetIsolated)
	mapCaches := mcdata.DiscoverMapCaches(mcPath, sourceVersion, targetVersion)
	if mapCaches == nil {
		mapCaches = []mcdata.MapCacheItem{}
	}
	resPacks := mcdata.DiscoverPacks(mcPath, sourceVersion, targetVersion, "resourcepacks")
	shaderPacks := mcdata.DiscoverPacks(mcPath, sourceVersion, targetVersion, "shaderpacks")
	schematics := mcdata.DiscoverSchematics(mcPath, sourceVersion, targetVersion)
	rpOrder := mcdata.ReadResourcePackOrder(mcPath, sourceVersion)

	return &PrepareResult{
		SourceVersion:        sourceVersion,
		TargetVersion:        targetVersion,
		TargetIsolated:       targetIsolated,
		CommonModCount:       len(commonIDs),
		SourceOnlyCount:      sourceOnly,
		TargetOnlyCount:      targetOnly,
		ConfigItems:          configItems,
		Keybinds:             keybinds,
		MapCaches:            mapCaches,
		ResourcePacks:        resPacks,
		HasResourcePackOrder: rpOrder.HasOrder(),
		ShaderPacks:          shaderPacks,
		Schematics:           schematics,
	}, nil
}

func resolveOptionsPath(mcPath, version string) string {
	verOpt := filepath.Join(mcPath, "versions", version, "options.txt")
	if pathExists(verOpt) {
		return verOpt
	}
	globalOpt := filepath.Join(mcPath, "options.txt")
	if pathExists(globalOpt) {
		return globalOpt
	}
	return ""
}

func parseOptionsFile(filePath string) (dataVer int, keybinds map[string]string, err error) {
	keybinds = make(map[string]string)
	f, err := os.Open(filePath)
	if err != nil {
		return 0, keybinds, err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		idx := strings.IndexByte(line, ':')
		if idx <= 0 {
			continue
		}
		k := line[:idx]
		v := line[idx+1:]
		if k == "version" {
			if parsed, perr := strconv.Atoi(strings.TrimSpace(v)); perr == nil {
				dataVer = parsed
			}
		} else if strings.HasPrefix(k, "key_") {
			keybinds[k] = v
		}
	}
	return dataVer, keybinds, sc.Err()
}

func inspectKeybinds(mcPath, sourceVersion, targetVersion string, targetIsolated bool) KeybindsSummary {
	srcPath := resolveOptionsPath(mcPath, sourceVersion)
	if srcPath == "" {
		return KeybindsSummary{Available: false, Note: "源版本未找到 options.txt"}
	}
	srcVer, srcKeys, err := parseOptionsFile(srcPath)
	if err != nil || len(srcKeys) == 0 {
		return KeybindsSummary{Available: false, Note: "源版本 options.txt 中未检测到按键配置"}
	}

	var dstPath string
	if targetIsolated {
		dstPath = filepath.Join(mcPath, "versions", targetVersion, "options.txt")
	} else {
		dstPath = filepath.Join(mcPath, "options.txt")
	}

	if samePhysicalPath(srcPath, dstPath) {
		return KeybindsSummary{
			Available:   false,
			SourceCount: len(srcKeys),
			Note:        "源版本与目标版本共用同一个 options.txt，无需合并",
		}
	}

	dstVer := 0
	dstKeys := map[string]string{}
	if pathExists(dstPath) {
		dstVer, dstKeys, _ = parseOptionsFile(dstPath)
	}

	// MC 1.13 (DataVersion 1519) switched from LWJGL integer keycodes to GLFW string keycodes.
	const mc113DataVersion = 1519
	compatible := true
	note := "仅合并 key_* 按键绑定，保留目标版本的视频/语言/原版设置"
	if srcVer > 0 && srcVer < mc113DataVersion {
		compatible = false
		note = "源版本为 MC 1.12.2 或更早版本（整数键码），与 1.13+ 不兼容"
	} else if dstVer > 0 && dstVer < mc113DataVersion {
		compatible = false
		note = "目标版本为 MC 1.12.2 或更早版本（整数键码），与 1.13+ 不兼容"
	}

	diffCount := 0
	for k, v := range srcKeys {
		if dv, ok := dstKeys[k]; !ok || dv != v {
			diffCount++
		}
	}

	return KeybindsSummary{
		Available:     true,
		Compatible:    compatible,
		SourceCount:   len(srcKeys),
		DiffCount:     diffCount,
		SourceDataVer: srcVer,
		TargetDataVer: dstVer,
		Note:          note,
	}
}

func samePhysicalPath(a, b string) bool {
	return mcdata.SamePhysicalPath(a, b)
}

func containsStr(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}

// ExecuteCrossVersionMigrate copies selected common-mod configs, merges keybinds, and syncs packs.
func ExecuteCrossVersionMigrate(mcPath string, req ExecuteRequest) (*ExecuteResult, error) {
	prep, err := PrepareCrossVersionMigrate(mcPath, req.SourceVersion, req.TargetVersion)
	if err != nil {
		return nil, err
	}

	absMC, err := filepath.Abs(mcPath)
	if err != nil {
		return nil, err
	}
	targetRoot := absMC
	if prep.TargetIsolated {
		targetRoot = filepath.Join(absMC, "versions", req.TargetVersion)
	}

	approvedSet := make(map[string]struct{}, len(req.ArchiveRels))
	for _, r := range req.ArchiveRels {
		approvedSet[r] = struct{}{}
	}

	var selectedConfigs []MigrateConfigItem
	for _, item := range prep.ConfigItems {
		if _, ok := approvedSet[item.ArchiveRel]; ok {
			selectedConfigs = append(selectedConfigs, item)
		}
	}

	// Optional pre-migration rollback snapshot of existing target config files + options.txt
	rollbackZip := ""
	if req.CreateRollback && strings.TrimSpace(req.BackupDir) != "" {
		var toSnapshot []string
		for _, item := range selectedConfigs {
			dst := filepath.Join(targetRoot, filepath.FromSlash(item.ArchiveRel))
			if pathExists(dst) {
				toSnapshot = append(toSnapshot, dst)
			}
		}
		if (req.SyncKeybinds && prep.Keybinds.Available && prep.Keybinds.Compatible) || (req.SyncResourcePackOrder && prep.HasResourcePackOrder) {
			dstOpt := filepath.Join(targetRoot, "options.txt")
			if pathExists(dstOpt) {
				toSnapshot = append(toSnapshot, dstOpt)
			}
		}
		if len(toSnapshot) > 0 {
			if zp, err := createRollbackZip(req.BackupDir, req.TargetVersion, targetRoot, toSnapshot); err == nil {
				rollbackZip = zp
			}
		}
	}

	// 1. Copy selected common-mod configs
	configsCopied := 0
	for _, item := range selectedConfigs {
		dstPath := filepath.Join(targetRoot, filepath.FromSlash(item.ArchiveRel))
		n, err := copyPath(item.SourceFullPath, dstPath)
		if err != nil {
			return nil, fmt.Errorf("复制配置 %s 失败: %w", item.ArchiveRel, err)
		}
		configsCopied += n
	}

	// 2. Copy selected Voxy / Xaero / Distant Horizons map caches
	mapCachesCopied := 0
	if len(req.MapCaches) > 0 {
		cacheSet := make(map[string]struct{}, len(req.MapCaches))
		for _, c := range req.MapCaches {
			cacheSet[strings.ToLower(c)] = struct{}{}
		}
		for _, mcItem := range prep.MapCaches {
			if mcItem.SharedDir {
				continue
			}
			if _, ok := cacheSet[strings.ToLower(mcItem.FolderName)]; !ok {
				continue
			}
			dstPath := filepath.Join(targetRoot, mcItem.FolderName)
			if _, err := copyPath(mcItem.FullPath, dstPath); err != nil {
				return nil, fmt.Errorf("迁移地图缓存 %s 失败: %w", mcItem.FolderName, err)
			}
			mapCachesCopied++
		}
	}

	// 3. Merge options.txt key_* lines
	keybindsMerged := 0
	if req.SyncKeybinds && prep.Keybinds.Available && prep.Keybinds.Compatible {
		srcOpt := resolveOptionsPath(mcPath, req.SourceVersion)
		dstOpt := filepath.Join(targetRoot, "options.txt")
		merged, err := mergeOptionsKeybinds(srcOpt, dstOpt)
		if err != nil {
			return nil, fmt.Errorf("合并按键绑定失败: %w", err)
		}
		keybindsMerged = merged
	}

	// 3. Copy selected resourcepacks
	resCopied := 0
	if !prep.ResourcePacks.SharedDir && len(req.ResourcePacks) > 0 {
		if err := os.MkdirAll(prep.ResourcePacks.TargetDir, 0o755); err != nil {
			return nil, fmt.Errorf("创建资源包目录失败: %w", err)
		}
		for _, name := range req.ResourcePacks {
			cleanName := filepath.Base(name)
			src := filepath.Join(prep.ResourcePacks.SourceDir, cleanName)
			dst := filepath.Join(prep.ResourcePacks.TargetDir, cleanName)
			if !pathExists(src) {
				continue
			}
			if _, err := copyPath(src, dst); err != nil {
				return nil, fmt.Errorf("同步资源包 %s 失败: %w", cleanName, err)
			}
			resCopied++
		}
	}

	// 4. Copy selected shaderpacks
	shaderCopied := 0
	if !prep.ShaderPacks.SharedDir && len(req.ShaderPacks) > 0 {
		if err := os.MkdirAll(prep.ShaderPacks.TargetDir, 0o755); err != nil {
			return nil, fmt.Errorf("创建光影包目录失败: %w", err)
		}
		for _, name := range req.ShaderPacks {
			cleanName := filepath.Base(name)
			src := filepath.Join(prep.ShaderPacks.SourceDir, cleanName)
			dst := filepath.Join(prep.ShaderPacks.TargetDir, cleanName)
			if !pathExists(src) {
				continue
			}
			if _, err := copyPath(src, dst); err != nil {
				return nil, fmt.Errorf("同步光影包 %s 失败: %w", cleanName, err)
			}
			shaderCopied++
		}
	}

	// 5. Copy selected schematics
	schematicsCopied := 0
	if !prep.Schematics.SharedDir && len(req.Schematics) > 0 {
		if err := os.MkdirAll(prep.Schematics.TargetDir, 0o755); err != nil {
			return nil, fmt.Errorf("创建投影目录失败: %w", err)
		}
		for _, name := range req.Schematics {
			cleanName := filepath.Base(name)
			src := filepath.Join(prep.Schematics.SourceDir, cleanName)
			dst := filepath.Join(prep.Schematics.TargetDir, cleanName)
			if !pathExists(src) {
				continue
			}
			if _, err := copyPath(src, dst); err != nil {
				return nil, fmt.Errorf("同步投影文件 %s 失败: %w", cleanName, err)
			}
			schematicsCopied++
		}
	}

	// 6. Sync Minecraft resourcePacks load order in options.txt
	rpOrderSynced := false
	if req.SyncResourcePackOrder && prep.HasResourcePackOrder {
		order := mcdata.ReadResourcePackOrder(mcPath, req.SourceVersion)
		if order.HasOrder() {
			if err := mcdata.WriteResourcePackOrder(mcPath, req.TargetVersion, order); err != nil {
				return nil, fmt.Errorf("同步材质包顺序失败: %w", err)
			}
			rpOrderSynced = true
		}
	}

	parts := []string{}
	if configsCopied > 0 {
		parts = append(parts, fmt.Sprintf("%d 个配置文件", configsCopied))
	}
	if mapCachesCopied > 0 {
		parts = append(parts, fmt.Sprintf("%d 个地图缓存目录", mapCachesCopied))
	}
	if keybindsMerged > 0 {
		parts = append(parts, fmt.Sprintf("%d 项按键绑定", keybindsMerged))
	}
	if resCopied > 0 {
		parts = append(parts, fmt.Sprintf("%d 个材质包", resCopied))
	}
	if rpOrderSynced {
		parts = append(parts, "材质包加载顺序")
	}
	if shaderCopied > 0 {
		parts = append(parts, fmt.Sprintf("%d 个光影包", shaderCopied))
	}
	if schematicsCopied > 0 {
		parts = append(parts, fmt.Sprintf("%d 个投影文件", schematicsCopied))
	}
	summary := "未发生文件变更"
	if len(parts) > 0 {
		summary = fmt.Sprintf("跨版本迁移完成（%s → %s）：已同步 %s", req.SourceVersion, req.TargetVersion, strings.Join(parts, "、"))
	}

	return &ExecuteResult{
		ConfigsCopied:           configsCopied,
		MapCachesCopied:         mapCachesCopied,
		KeybindsMerged:          keybindsMerged,
		ResourcePacksCopied:     resCopied,
		ResourcePackOrderSynced: rpOrderSynced,
		ShaderPacksCopied:       shaderCopied,
		SchematicsCopied:        schematicsCopied,
		RollbackZip:             rollbackZip,
		Message:                 summary,
	}, nil
}

func mergeOptionsKeybinds(srcOptPath, dstOptPath string) (int, error) {
	_, srcKeys, err := parseOptionsFile(srcOptPath)
	if err != nil {
		return 0, err
	}
	if len(srcKeys) == 0 {
		return 0, nil
	}

	var existingLines []string
	if pathExists(dstOptPath) {
		raw, err := os.ReadFile(dstOptPath)
		if err != nil {
			return 0, err
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		existingLines = strings.Split(text, "\n")
		// Trim trailing empty element from final newline
		if len(existingLines) > 0 && existingLines[len(existingLines)-1] == "" {
			existingLines = existingLines[:len(existingLines)-1]
		}
	}

	updatedKeys := make(map[string]bool, len(srcKeys))
	mergedCount := 0
	for i, line := range existingLines {
		idx := strings.IndexByte(line, ':')
		if idx <= 0 {
			continue
		}
		k := line[:idx]
		if newVal, ok := srcKeys[k]; ok {
			oldVal := line[idx+1:]
			if oldVal != newVal {
				existingLines[i] = k + ":" + newVal
				mergedCount++
			}
			updatedKeys[k] = true
		}
	}

	// Append missing key_* entries sorted alphabetically
	var missingKeys []string
	for k := range srcKeys {
		if !updatedKeys[k] {
			missingKeys = append(missingKeys, k)
		}
	}
	sort.Strings(missingKeys)
	for _, k := range missingKeys {
		existingLines = append(existingLines, k+":"+srcKeys[k])
		mergedCount++
	}

	if err := os.MkdirAll(filepath.Dir(dstOptPath), 0o755); err != nil {
		return 0, err
	}
	outContent := strings.Join(existingLines, "\n") + "\n"
	if err := os.WriteFile(dstOptPath, []byte(outContent), 0o644); err != nil {
		return 0, err
	}
	return mergedCount, nil
}

func copyPath(src, dst string) (int, error) {
	fi, err := os.Stat(src)
	if err != nil {
		return 0, err
	}
	if !fi.IsDir() {
		if err := copySingleFile(src, dst); err != nil {
			return 0, err
		}
		return 1, nil
	}

	count := 0
	err = filepath.WalkDir(src, func(p string, d os.DirEntry, werr error) error {
		if werr != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if err := copySingleFile(p, filepath.Join(dst, rel)); err != nil {
			return err
		}
		count++
		return nil
	})
	return count, err
}

func copySingleFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func createRollbackZip(backupDir, targetVersion, targetRoot string, paths []string) (string, error) {
	rollbackDir := filepath.Join(backupDir, "_rollback")
	if err := os.MkdirAll(rollbackDir, 0o755); err != nil {
		return "", err
	}
	ts := time.Now().Format("20060102_150405")
	zipPath := filepath.Join(rollbackDir, fmt.Sprintf("Before_Migrate_%s_%s.zip", targetVersion, ts))
	out, err := os.Create(zipPath)
	if err != nil {
		return "", err
	}
	zw := zip.NewWriter(out)
	added := make(map[string]struct{})

	addFile := func(fullPath string) {
		rel, err := filepath.Rel(targetRoot, fullPath)
		if err != nil {
			return
		}
		entry := filepath.ToSlash(rel)
		if _, dup := added[entry]; dup {
			return
		}
		src, err := os.Open(fullPath)
		if err != nil {
			return
		}
		defer src.Close()
		w, err := zw.Create(entry)
		if err != nil {
			return
		}
		_, _ = io.Copy(w, src)
		added[entry] = struct{}{}
	}

	for _, p := range paths {
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		if !fi.IsDir() {
			addFile(p)
		} else {
			_ = filepath.WalkDir(p, func(fp string, d os.DirEntry, werr error) error {
				if werr == nil && !d.IsDir() {
					addFile(fp)
				}
				return nil
			})
		}
	}

	if err := zw.Close(); err != nil {
		_ = out.Close()
		_ = os.Remove(zipPath)
		return "", err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(zipPath)
		return "", err
	}
	return zipPath, nil
}
