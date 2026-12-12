package scanner

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"

	"mcmodsbackup/internal/imageutil"
)

// ModInfo describes a scanned Minecraft mod and its matched configuration paths.
type ModInfo struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Version   string   `json:"version"`
	JarName   string   `json:"jar_name"`
	JarPath   string   `json:"jar_path"`
	Configs   []string `json:"configs"`
	ConfigDir string   `json:"config_dir"`
	Icon      string   `json:"icon"`
}

// ScanResult is returned by ScanAllMods.
type ScanResult struct {
	Mods      []ModInfo `json:"mods"`
	ConfigDir string    `json:"config_dir"`
	ModsDir   string    `json:"mods_dir"`
}

var (
	reCleanMCVer   = regexp.MustCompile(`(?i)\b(mc)?1\.\d+(\.\d+)?(-fabric|-forge|-neoforge)?\b`)
	reCleanLoader  = regexp.MustCompile(`(?i)\b(fabric|forge|neoforge)\b`)
	reVerEnd       = regexp.MustCompile(`[-_](v)?(\d+\.\d+(?:\.\d+)*(?:-[a-zA-Z0-9.]+)?)$`)
	reVerAny       = regexp.MustCompile(`(\d+\.\d+\.\d+(?:[-a-zA-Z0-9.]+)?|\d+\.\d+(?:[-a-zA-Z0-9.]+)?)`)
	reCleanJarName = regexp.MustCompile(`[-_]\d+\.\d+.*$`)

	reTomlModID   = regexp.MustCompile(`(?i)\bmodId\s*=\s*["']([^"']+)["']`)
	reTomlName    = regexp.MustCompile(`(?i)\bdisplayName\s*=\s*["']([^"']+)["']`)
	reTomlVersion = regexp.MustCompile(`(?i)\bversion\s*=\s*["']([^"']+)["']`)
	reTomlLogo    = regexp.MustCompile(`(?i)\blogoFile\s*=\s*["']([^"']+)["']`)

	reManifestImpl = regexp.MustCompile(`(?i)Implementation-Version:\s*([^\r\n]+)`)
	reManifestSpec = regexp.MustCompile(`(?i)Specification-Version:\s*([^\r\n]+)`)
)

// ScanVersions lists all version subdirectories under <mcPath>/versions sorted alphabetically.
func ScanVersions(mcPath string) ([]string, error) {
	if strings.TrimSpace(mcPath) == "" {
		return []string{}, nil
	}
	versionsDir := filepath.Join(mcPath, "versions")
	entries, err := os.ReadDir(versionsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, entry.Name())
		}
	}
	sort.Strings(dirs)
	return dirs, nil
}

// IsPlaceholderVersion detects unresolved Gradle/Maven version placeholders.
func IsPlaceholderVersion(ver string) bool {
	verClean := strings.TrimSpace(ver)
	if verClean == "" {
		return true
	}
	if strings.HasPrefix(verClean, "${") && strings.HasSuffix(verClean, "}") {
		return true
	}
	if strings.HasPrefix(verClean, "@") && strings.HasSuffix(verClean, "@") {
		return true
	}
	lower := strings.ToLower(verClean)
	if strings.Contains(lower, "version") && (strings.Contains(verClean, "$") || strings.Contains(verClean, "{")) {
		return true
	}
	return false
}

// ExtractVersionFromFilename attempts to extract a semantic version from a JAR filename.
func ExtractVersionFromFilename(filename string) string {
	ext := filepath.Ext(filename)
	name := strings.TrimSuffix(filename, ext)
	clean := reCleanMCVer.ReplaceAllString(name, "")
	clean = reCleanLoader.ReplaceAllString(clean, "")
	if m := reVerEnd.FindStringSubmatch(clean); len(m) >= 3 {
		return m[2]
	}
	if m := reVerAny.FindStringSubmatch(clean); len(m) >= 2 {
		return m[1]
	}
	return ""
}

type parsedJarMeta struct {
	id        string
	name      string
	version   string
	iconBytes []byte
	jarName   string
	jarPath   string
}

func readZipFile(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	if limit > 0 {
		return io.ReadAll(io.LimitReader(rc, limit))
	}
	return io.ReadAll(rc)
}

func parseModJar(jarPath string) parsedJarMeta {
	jarName := filepath.Base(jarPath)
	meta := parsedJarMeta{
		jarName: jarName,
		jarPath: jarPath,
	}

	r, err := zip.OpenReader(jarPath)
	if err != nil {
		applyFallbackID(&meta)
		return meta
	}
	defer r.Close()

	fileMap := make(map[string]*zip.File, len(r.File))
	for _, f := range r.File {
		fileMap[f.Name] = f
	}

	if f, ok := fileMap["fabric.mod.json"]; ok {
		if raw, err := readZipFile(f, 2*1024*1024); err == nil {
			var data map[string]any
			if json.Unmarshal(raw, &data) == nil {
				if v, ok := data["id"].(string); ok {
					meta.id = v
				}
				if v, ok := data["name"].(string); ok && v != "" {
					meta.name = v
				} else {
					meta.name = meta.id
				}
				if v, ok := data["version"].(string); ok {
					meta.version = v
				}
				if iconVal, ok := data["icon"]; ok && iconVal != nil {
					var iconPath string
					switch iv := iconVal.(type) {
					case string:
						iconPath = iv
					case map[string]any:
						for _, val := range iv {
							if s, ok := val.(string); ok && s != "" {
								iconPath = s
								break
							}
						}
					}
					if iconPath != "" {
						iconPath = strings.TrimPrefix(iconPath, "/")
						if iconFile, exists := fileMap[iconPath]; exists {
							if b, err := readZipFile(iconFile, 4*1024*1024); err == nil {
								meta.iconBytes = b
							}
						}
					}
				}
			}
		}
	} else if f, ok := firstExisting(fileMap, "META-INF/mods.toml", "META-INF/neoforge.mods.toml"); ok {
		if raw, err := readZipFile(f, 2*1024*1024); err == nil {
			content := string(raw)
			if m := reTomlModID.FindStringSubmatch(content); len(m) >= 2 {
				meta.id = m[1]
			}
			if m := reTomlName.FindStringSubmatch(content); len(m) >= 2 {
				meta.name = m[1]
			} else {
				meta.name = meta.id
			}
			if m := reTomlVersion.FindStringSubmatch(content); len(m) >= 2 {
				meta.version = m[1]
			}
			if m := reTomlLogo.FindStringSubmatch(content); len(m) >= 2 && m[1] != "" {
				logo := strings.TrimPrefix(m[1], "/")
				if lf, exists := fileMap[logo]; exists {
					if b, err := readZipFile(lf, 4*1024*1024); err == nil {
						meta.iconBytes = b
					}
				} else {
					for _, zf := range r.File {
						if strings.HasSuffix(zf.Name, logo) {
							if b, err := readZipFile(zf, 4*1024*1024); err == nil {
								meta.iconBytes = b
							}
							break
						}
					}
				}
			}
		}
	} else if f, ok := fileMap["mcmod.info"]; ok {
		if raw, err := readZipFile(f, 2*1024*1024); err == nil {
			var parsed any
			if json.Unmarshal(raw, &parsed) == nil {
				var entry map[string]any
				switch v := parsed.(type) {
				case []any:
					if len(v) > 0 {
						entry, _ = v[0].(map[string]any)
					}
				case map[string]any:
					if ml, ok := v["modList"].([]any); ok && len(ml) > 0 {
						entry, _ = ml[0].(map[string]any)
					} else {
						entry = v
					}
				}
				if entry != nil {
					if s, ok := entry["modid"].(string); ok {
						meta.id = s
					}
					if s, ok := entry["name"].(string); ok && s != "" {
						meta.name = s
					} else {
						meta.name = meta.id
					}
					if s, ok := entry["version"].(string); ok {
						meta.version = s
					}
					if logo, ok := entry["logoFile"].(string); ok && logo != "" {
						logo = strings.TrimPrefix(logo, "/")
						if lf, exists := fileMap[logo]; exists {
							if b, err := readZipFile(lf, 4*1024*1024); err == nil {
								meta.iconBytes = b
							}
						}
					}
				}
			}
		}
	}

	if IsPlaceholderVersion(meta.version) {
		if mf, ok := fileMap["META-INF/MANIFEST.MF"]; ok {
			if raw, err := readZipFile(mf, 512*1024); err == nil {
				content := string(raw)
				if m := reManifestImpl.FindStringSubmatch(content); len(m) >= 2 {
					meta.version = strings.TrimSpace(m[1])
				} else if m := reManifestSpec.FindStringSubmatch(content); len(m) >= 2 {
					meta.version = strings.TrimSpace(m[1])
				}
			}
		}
		if IsPlaceholderVersion(meta.version) {
			meta.version = ExtractVersionFromFilename(meta.jarName)
		}
	}

	applyFallbackID(&meta)

	if len(meta.iconBytes) == 0 {
		for _, zf := range r.File {
			lower := strings.ToLower(zf.Name)
			if strings.Contains(lower, "icon.png") || strings.Contains(lower, "logo.png") {
				if b, err := readZipFile(zf, 4*1024*1024); err == nil && len(b) > 0 {
					meta.iconBytes = b
					break
				}
			}
		}
	}

	return meta
}

func firstExisting(m map[string]*zip.File, keys ...string) (*zip.File, bool) {
	for _, k := range keys {
		if f, ok := m[k]; ok {
			return f, true
		}
	}
	return nil, false
}

func applyFallbackID(meta *parsedJarMeta) {
	if meta.id == "" {
		base := strings.TrimSuffix(meta.jarName, filepath.Ext(meta.jarName))
		cleanName := reCleanJarName.ReplaceAllString(base, "")
		if cleanName == "" {
			cleanName = base
		}
		meta.id = strings.ToLower(cleanName)
		meta.name = cleanName
	}
	if meta.name == "" {
		meta.name = meta.id
	}
}

func findConfigsForMod(configEntries []os.DirEntry, modID, modName string) []string {
	if len(configEntries) == 0 {
		return nil
	}
	termsMap := make(map[string]struct{})
	addTerm := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		if len(s) >= 3 {
			termsMap[s] = struct{}{}
		}
	}

	idLower := strings.ToLower(modID)
	addTerm(idLower)
	addTerm(strings.NewReplacer("-", "", "_", "").Replace(idLower))

	if modName != "" {
		nameLower := strings.ToLower(modName)
		addTerm(nameLower)
		addTerm(strings.ReplaceAll(nameLower, " ", ""))
		addTerm(strings.ReplaceAll(nameLower, "-", ""))
		addTerm(strings.ReplaceAll(nameLower, "_", ""))
	}

	var matched []string
	for _, entry := range configEntries {
		item := entry.Name()
		itemLower := strings.ToLower(item)
		isMatch := false
		for term := range termsMap {
			if itemLower == term ||
				strings.HasPrefix(itemLower, term+".") ||
				strings.HasPrefix(itemLower, term+"-") ||
				itemLower == term+"client.toml" ||
				itemLower == term+"-client.toml" ||
				(entry.IsDir() && itemLower == term) {
				isMatch = true
				break
			}
		}
		if isMatch {
			matched = append(matched, item)
		}
	}
	return matched
}

func hasJarFiles(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".jar") {
			return true
		}
	}
	return false
}

func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func containsAny(haystacks []string, predicate func(string) bool) bool {
	for _, s := range haystacks {
		if predicate(s) {
			return true
		}
	}
	return false
}

// ScanAllMods scans all mod JARs and matches configuration files and special mod data directories.
func ScanAllMods(mcPath, selectedVersion string) (*ScanResult, error) {
	if strings.TrimSpace(mcPath) == "" || strings.TrimSpace(selectedVersion) == "" {
		return nil, errors.New("请先设置 Minecraft 目录与版本")
	}

	versionDir := filepath.Join(mcPath, "versions", selectedVersion)
	modsDir := filepath.Join(versionDir, "mods")
	if !pathExists(modsDir) || !hasJarFiles(modsDir) {
		modsDir = filepath.Join(mcPath, "mods")
	}
	configDir := filepath.Join(versionDir, "config")
	if !pathExists(configDir) {
		configDir = filepath.Join(mcPath, "config")
	}
	if !pathExists(modsDir) {
		return nil, errors.New("未找到 mods 文件夹")
	}

	entries, err := os.ReadDir(modsDir)
	if err != nil {
		return nil, err
	}

	var jarFiles []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".jar") {
			jarFiles = append(jarFiles, filepath.Join(modsDir, e.Name()))
		}
	}
	sort.Strings(jarFiles)

	configEntries, _ := os.ReadDir(configDir)

	parsedMetas := make([]parsedJarMeta, len(jarFiles))
	workers := runtime.NumCPU()
	if workers < 2 {
		workers = 2
	}
	if workers > len(jarFiles) && len(jarFiles) > 0 {
		workers = len(jarFiles)
	}

	if len(jarFiles) > 0 {
		jobs := make(chan int, len(jarFiles))
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for idx := range jobs {
					parsedMetas[idx] = parseModJar(jarFiles[idx])
				}
			}()
		}
		for i := range jarFiles {
			jobs <- i
		}
		close(jobs)
		wg.Wait()
	}

	modsData := make([]ModInfo, 0, len(parsedMetas))
	for _, meta := range parsedMetas {
		matchedConfigs := findConfigsForMod(configEntries, meta.id, meta.name)
		if matchedConfigs == nil {
			matchedConfigs = []string{}
		}

		// Deduplicate special folders case-insensitively (important on Windows)
		seenSpecial := make(map[string]struct{})
		appendSpecial := func(folderNames []string) {
			for _, folder := range folderNames {
				key := strings.ToLower(folder)
				if _, dup := seenSpecial[key]; dup {
					continue
				}
				vPath := filepath.Join(versionDir, folder)
				gPath := filepath.Join(mcPath, folder)
				if pathExists(vPath) {
					matchedConfigs = append(matchedConfigs, "../"+folder)
					seenSpecial[key] = struct{}{}
				} else if pathExists(gPath) {
					matchedConfigs = append(matchedConfigs, "../../"+folder)
					seenSpecial[key] = struct{}{}
				}
			}
		}

		modIDL := strings.ToLower(meta.id)
		modNameL := strings.ToLower(meta.name)
		jarNameL := strings.ToLower(meta.jarName)
		haystacks := []string{modIDL, modNameL, jarNameL}

		isMinimap := containsAny(haystacks, func(s string) bool {
			return strings.Contains(s, "xaero") && (strings.Contains(s, "minimap") || strings.Contains(s, "waypoint"))
		})
		isWorldmap := containsAny(haystacks, func(s string) bool {
			return strings.Contains(s, "xaero") && (strings.Contains(s, "worldmap") || strings.Contains(s, "world_map") || strings.Contains(s, "world-map") || strings.Contains(s, "map"))
		})
		isVoxy := containsAny(haystacks, func(s string) bool {
			return strings.Contains(s, "voxy")
		})
		isDH := containsAny(haystacks, func(s string) bool {
			return strings.Contains(s, "distant") && strings.Contains(s, "horizon")
		})

		if modIDL == "litematica" {
			appendSpecial([]string{"schematics"})
		}
		if isMinimap || isWorldmap {
			appendSpecial([]string{"XaeroWaypoints", "XaeroWorldMap", "xaero"})
		}
		if isVoxy {
			appendSpecial([]string{"voxy", ".voxy"})
		}
		if isDH {
			appendSpecial([]string{"Distant_Horizons_server_data", "Distant_Horizons", "DistantHorizons"})
		}

		iconB64 := ""
		if len(meta.iconBytes) > 0 {
			iconB64 = imageutil.ShrinkToBase64PNG(meta.iconBytes, 32)
		}

		modsData = append(modsData, ModInfo{
			ID:        meta.id,
			Name:      meta.name,
			Version:   meta.version,
			JarName:   meta.jarName,
			JarPath:   meta.jarPath,
			Configs:   matchedConfigs,
			ConfigDir: configDir,
			Icon:      iconB64,
		})
	}

	return &ScanResult{
		Mods:      modsData,
		ConfigDir: configDir,
		ModsDir:   modsDir,
	}, nil
}
