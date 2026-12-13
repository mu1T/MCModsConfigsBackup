package mcdata

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// MapCacheItem describes a discovered Voxy, Xaero, or Distant Horizons map cache directory.
type MapCacheItem struct {
	Family         string `json:"family"`      // "xaero" | "voxy" | "distant_horizons"
	FamilyLabel    string `json:"family_label"` // Human-readable family name
	FolderName     string `json:"folder_name"`
	ArchiveRel     string `json:"archive_rel"` // Relative path in ZIP / version root
	FullPath       string `json:"full_path"`
	FileCount      int    `json:"file_count"`
	Size           int64  `json:"size"`
	Isolated       bool   `json:"isolated"`
	ExistsInTarget bool   `json:"exists_in_target"`
	SharedDir      bool   `json:"shared_dir"`
}

// PackItem describes a single resource pack, shader pack, or schematic entry.
type PackItem struct {
	Name                string   `json:"name"`
	DisplayName         string   `json:"display_name,omitempty"`
	Description         string   `json:"description,omitempty"`
	PackFormat          int      `json:"pack_format,omitempty"`
	MCVersion           string   `json:"mc_version,omitempty"`
	Icon                string   `json:"icon,omitempty"`
	Features            []string `json:"features,omitempty"`
	ArchiveRel          string   `json:"archive_rel"`
	FullPath            string   `json:"full_path"`
	IsDir               bool     `json:"is_dir"`
	IsConfig            bool     `json:"is_config"`
	CompanionConfigName string   `json:"companion_config_name,omitempty"`
	CompanionConfigPath string   `json:"companion_config_path,omitempty"`
	Size                int64    `json:"size"`
	ExistsInTarget      bool     `json:"exists_in_target"`
}

// ResourcePackOrder holds the resourcePacks and incompatibleResourcePacks lines from options.txt.
type ResourcePackOrder struct {
	ResourcePacks             string `json:"resource_packs,omitempty"`
	IncompatibleResourcePacks string `json:"incompatible_resource_packs,omitempty"`
}

// HasOrder returns true if at least one resourcepack order line was captured.
func (r ResourcePackOrder) HasOrder() bool {
	return strings.TrimSpace(r.ResourcePacks) != "" || strings.TrimSpace(r.IncompatibleResourcePacks) != ""
}

// PackGroup summarizes available packs in resourcepacks/ or shaderpacks/.
type PackGroup struct {
	SourceDir string     `json:"source_dir"`
	TargetDir string     `json:"target_dir"`
	SharedDir bool       `json:"shared_dir"`
	Items     []PackItem `json:"items"`
}

type cacheSpec struct {
	family      string
	familyLabel string
	folders     []string
}

var knownMapCacheSpecs = []cacheSpec{
	{
		family:      "xaero",
		familyLabel: "Xaero 地图/路径点",
		folders:     []string{"XaeroWaypoints", "XaeroWorldMap", "xaero"},
	},
	{
		family:      "voxy",
		familyLabel: "Voxy LOD 缓存",
		folders:     []string{"voxy", ".voxy"},
	},
	{
		family:      "distant_horizons",
		familyLabel: "Distant Horizons 缓存",
		folders:     []string{"Distant_Horizons_server_data", "Distant_Horizons", "DistantHorizons"},
	},
}

// IsKnownMapCacheRel returns true if an archive relative path belongs to Voxy, Xaero, or Distant Horizons map caches.
func IsKnownMapCacheRel(archiveRel string) (string, string, bool) {
	norm := strings.TrimPrefix(filepath.ToSlash(archiveRel), "/")
	root := strings.Split(norm, "/")[0]
	rootLower := strings.ToLower(root)
	for _, spec := range knownMapCacheSpecs {
		for _, f := range spec.folders {
			if strings.ToLower(f) == rootLower {
				return spec.family, spec.familyLabel, true
			}
		}
	}
	return "", "", false
}

// PathExists checks if a path exists on disk.
func PathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// SamePhysicalPath returns true if two paths refer to the same canonical path (case-insensitive on Windows).
func SamePhysicalPath(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return false
	}
	return strings.EqualFold(filepath.Clean(absA), filepath.Clean(absB))
}

// IsVersionIsolated returns true if the target version has its own isolated mods, config, or options.txt.
func IsVersionIsolated(mcPath, version string) bool {
	verDir := filepath.Join(mcPath, "versions", version)
	return PathExists(filepath.Join(verDir, "mods")) ||
		PathExists(filepath.Join(verDir, "config")) ||
		PathExists(filepath.Join(verDir, "options.txt"))
}

// ResolveVersionRoot returns the effective root directory for a version and whether it is isolated.
func ResolveVersionRoot(mcPath, version string) (string, bool) {
	isolated := IsVersionIsolated(mcPath, version)
	if isolated {
		return filepath.Join(mcPath, "versions", version), true
	}
	return mcPath, false
}

// DirStats returns recursive file count and total bytes for a directory.
func DirStats(root string) (int, int64) {
	count := 0
	var total int64
	_ = filepath.WalkDir(root, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		count++
		if fi, err := d.Info(); err == nil {
			total += fi.Size()
		}
		return nil
	})
	return count, total
}

// DiscoverMapCaches finds all Voxy, Xaero, and Distant Horizons map cache folders for a version.
// If targetVersion is non-empty, also populates ExistsInTarget and SharedDir for cross-version migration.
func DiscoverMapCaches(mcPath, sourceVersion, targetVersion string) []MapCacheItem {
	srcVerDir := filepath.Join(mcPath, "versions", sourceVersion)
	var dstRoot string
	if targetVersion != "" {
		dstRoot, _ = ResolveVersionRoot(mcPath, targetVersion)
	}

	var items []MapCacheItem
	seen := make(map[string]struct{})

	for _, spec := range knownMapCacheSpecs {
		for _, folder := range spec.folders {
			key := strings.ToLower(folder)
			if _, dup := seen[key]; dup {
				continue
			}

			var fullPath string
			isolated := false
			vPath := filepath.Join(srcVerDir, folder)
			gPath := filepath.Join(mcPath, folder)
			if PathExists(vPath) {
				fullPath = vPath
				isolated = true
			} else if PathExists(gPath) {
				fullPath = gPath
				isolated = false
			} else {
				continue
			}

			info, err := os.Stat(fullPath)
			if err != nil || !info.IsDir() {
				continue
			}

			seen[key] = struct{}{}
			fileCount, totalSize := DirStats(fullPath)

			existsInTarget := false
			sharedDir := false
			if dstRoot != "" {
				dstPath := filepath.Join(dstRoot, folder)
				sharedDir = SamePhysicalPath(fullPath, dstPath)
				if !sharedDir {
					existsInTarget = PathExists(dstPath)
				}
			}

			items = append(items, MapCacheItem{
				Family:         spec.family,
				FamilyLabel:    spec.familyLabel,
				FolderName:     folder,
				ArchiveRel:     folder,
				FullPath:       fullPath,
				FileCount:      fileCount,
				Size:           totalSize,
				Isolated:       isolated,
				ExistsInTarget: existsInTarget,
				SharedDir:      sharedDir,
			})
		}
	}

	return items
}

// DiscoverPacks finds resourcepacks or shaderpacks for a source version.
// If targetVersion is non-empty, also populates TargetDir, SharedDir, and ExistsInTarget.
func DiscoverPacks(mcPath, sourceVersion, targetVersion, folderName string) PackGroup {
	srcDir := filepath.Join(mcPath, "versions", sourceVersion, folderName)
	if !PathExists(srcDir) {
		srcDir = filepath.Join(mcPath, folderName)
	}

	dstDir := ""
	sharedDir := false
	if targetVersion != "" {
		dstRoot, _ := ResolveVersionRoot(mcPath, targetVersion)
		dstDir = filepath.Join(dstRoot, folderName)
		sharedDir = SamePhysicalPath(srcDir, dstDir)
	}

	group := PackGroup{
		SourceDir: srcDir,
		TargetDir: dstDir,
		SharedDir: sharedDir,
		Items:     []PackItem{},
	}
	if sharedDir || !PathExists(srcDir) {
		return group
	}

	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return group
	}

	for _, e := range entries {
		name := e.Name()
		lower := strings.ToLower(name)
		isShaderCfg := folderName == "shaderpacks" && (strings.HasSuffix(lower, ".txt") || strings.HasSuffix(lower, ".properties"))
		// Include .zip, directories, and shaderpack .txt/.properties configuration sidecars
		if !e.IsDir() && !strings.HasSuffix(lower, ".zip") && !isShaderCfg {
			continue
		}
		fullSrc := filepath.Join(srcDir, name)
		var size int64
		if e.IsDir() {
			_, size = DirStats(fullSrc)
		} else if fi, err := e.Info(); err == nil {
			size = fi.Size()
		}
		existsInTarget := false
		if dstDir != "" {
			existsInTarget = PathExists(filepath.Join(dstDir, name))
		}
		compName := ""
		compPath := ""
		if folderName == "shaderpacks" && !isShaderCfg {
			candidateTxt := filepath.Join(srcDir, name+".txt")
			if PathExists(candidateTxt) {
				compName = name + ".txt"
				compPath = candidateTxt
			}
		}

		var meta PackMetadata
		if !isShaderCfg {
			meta = ExtractPackMetadata(fullSrc, name, folderName, e.IsDir())
		} else {
			meta = PackMetadata{
				DisplayName: name,
				Description: "光影参数配置文件",
			}
		}

		group.Items = append(group.Items, PackItem{
			Name:                name,
			DisplayName:         meta.DisplayName,
			Description:         meta.Description,
			PackFormat:          meta.PackFormat,
			MCVersion:           meta.MCVersion,
			Icon:                meta.IconBase64,
			Features:            meta.Features,
			ArchiveRel:          folderName + "/" + name,
			FullPath:            fullSrc,
			IsDir:               e.IsDir(),
			IsConfig:            isShaderCfg,
			CompanionConfigName: compName,
			CompanionConfigPath: compPath,
			Size:                size,
			ExistsInTarget:      existsInTarget,
		})
	}

	sort.Slice(group.Items, func(i, j int) bool {
		return strings.ToLower(group.Items[i].Name) < strings.ToLower(group.Items[j].Name)
	})
	return group
}

// DiscoverSchematics finds Litematica/WorldEdit schematic files and folders under schematics/.
func DiscoverSchematics(mcPath, sourceVersion, targetVersion string) PackGroup {
	const folderName = "schematics"
	srcDir := filepath.Join(mcPath, "versions", sourceVersion, folderName)
	if !PathExists(srcDir) {
		srcDir = filepath.Join(mcPath, folderName)
	}

	dstDir := ""
	sharedDir := false
	if targetVersion != "" {
		dstRoot, _ := ResolveVersionRoot(mcPath, targetVersion)
		dstDir = filepath.Join(dstRoot, folderName)
		sharedDir = SamePhysicalPath(srcDir, dstDir)
	}

	group := PackGroup{
		SourceDir: srcDir,
		TargetDir: dstDir,
		SharedDir: sharedDir,
		Items:     []PackItem{},
	}
	if sharedDir || !PathExists(srcDir) {
		return group
	}

	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return group
	}

	for _, e := range entries {
		name := e.Name()
		lower := strings.ToLower(name)
		isSchemFile := strings.HasSuffix(lower, ".litematic") ||
			strings.HasSuffix(lower, ".schem") ||
			strings.HasSuffix(lower, ".schematic") ||
			strings.HasSuffix(lower, ".nbt")
		if !e.IsDir() && !isSchemFile {
			continue
		}
		fullSrc := filepath.Join(srcDir, name)
		var size int64
		if e.IsDir() {
			_, size = DirStats(fullSrc)
		} else if fi, err := e.Info(); err == nil {
			size = fi.Size()
		}
		existsInTarget := false
		if dstDir != "" {
			existsInTarget = PathExists(filepath.Join(dstDir, name))
		}
		group.Items = append(group.Items, PackItem{
			Name:           name,
			ArchiveRel:     folderName + "/" + name,
			FullPath:       fullSrc,
			IsDir:          e.IsDir(),
			Size:           size,
			ExistsInTarget: existsInTarget,
		})
	}

	sort.Slice(group.Items, func(i, j int) bool {
		return strings.ToLower(group.Items[i].Name) < strings.ToLower(group.Items[j].Name)
	})
	return group
}

// ResolveOptionsPath returns versions/<ver>/options.txt if present, else global .minecraft/options.txt.
func ResolveOptionsPath(mcPath, version string) string {
	verOpt := filepath.Join(mcPath, "versions", version, "options.txt")
	if PathExists(verOpt) {
		return verOpt
	}
	globalOpt := filepath.Join(mcPath, "options.txt")
	if PathExists(globalOpt) {
		return globalOpt
	}
	return ""
}

// ReadResourcePackOrder extracts resourcePacks and incompatibleResourcePacks from a version's options.txt.
func ReadResourcePackOrder(mcPath, version string) ResourcePackOrder {
	optPath := ResolveOptionsPath(mcPath, version)
	if optPath == "" {
		return ResourcePackOrder{}
	}
	f, err := os.Open(optPath)
	if err != nil {
		return ResourcePackOrder{}
	}
	defer f.Close()

	var order ResourcePackOrder
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "resourcePacks:") {
			order.ResourcePacks = strings.TrimPrefix(line, "resourcePacks:")
		} else if strings.HasPrefix(line, "incompatibleResourcePacks:") {
			order.IncompatibleResourcePacks = strings.TrimPrefix(line, "incompatibleResourcePacks:")
		}
	}
	return order
}

// WriteResourcePackOrder merges ONLY resourcePacks and incompatibleResourcePacks into target version's options.txt,
// leaving all other vanilla settings (version, video, language, keybinds) untouched.
func WriteResourcePackOrder(mcPath, targetVersion string, order ResourcePackOrder) error {
	if !order.HasOrder() {
		return nil
	}
	targetRoot, _ := ResolveVersionRoot(mcPath, targetVersion)
	dstOpt := filepath.Join(targetRoot, "options.txt")

	var lines []string
	if PathExists(dstOpt) {
		raw, err := os.ReadFile(dstOpt)
		if err != nil {
			return err
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		lines = strings.Split(text, "\n")
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
	}

	wroteRP := false
	wroteIncompat := false
	for i, line := range lines {
		if order.ResourcePacks != "" && strings.HasPrefix(line, "resourcePacks:") {
			lines[i] = "resourcePacks:" + order.ResourcePacks
			wroteRP = true
		} else if order.IncompatibleResourcePacks != "" && strings.HasPrefix(line, "incompatibleResourcePacks:") {
			lines[i] = "incompatibleResourcePacks:" + order.IncompatibleResourcePacks
			wroteIncompat = true
		}
	}

	if order.ResourcePacks != "" && !wroteRP {
		lines = append(lines, "resourcePacks:"+order.ResourcePacks)
	}
	if order.IncompatibleResourcePacks != "" && !wroteIncompat {
		lines = append(lines, "incompatibleResourcePacks:"+order.IncompatibleResourcePacks)
	}

	if err := os.MkdirAll(filepath.Dir(dstOpt), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dstOpt, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}
