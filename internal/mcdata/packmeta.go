package mcdata

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"mcmodsbackup/internal/imageutil"
)

// PackMetadata holds rich Minecraft metadata extracted from a resource pack or shader pack.
type PackMetadata struct {
	DisplayName string
	Description string // May contain Minecraft § formatting codes
	PackFormat  int
	MCVersion   string
	IconBase64  string
	Features    []string
}

var mcColorToCode = map[string]string{
		"black":        "0",
		"dark_blue":    "1",
		"dark_green":   "2",
		"dark_aqua":    "3",
		"dark_red":     "4",
		"dark_purple":  "5",
		"gold":         "6",
		"gray":         "7",
		"dark_gray":    "8",
		"blue":         "9",
		"green":        "a",
		"aqua":         "b",
		"red":          "c",
		"light_purple": "d",
		"yellow":       "e",
		"white":        "f",
	}

// PackFormatToMCVersion maps Minecraft resource pack_format numbers to readable MC version ranges.
func PackFormatToMCVersion(pf int) string {
	switch {
	case pf <= 0:
		return ""
	case pf == 1:
		return "1.6–1.8"
	case pf == 2:
		return "1.9–1.10"
	case pf == 3:
		return "1.11–1.12"
	case pf == 4:
		return "1.13–1.14"
	case pf == 5:
		return "1.15–1.16.1"
	case pf == 6:
		return "1.16.2–1.16.5"
	case pf == 7:
		return "1.17"
	case pf == 8:
		return "1.18"
	case pf == 9:
		return "1.19–1.19.2"
	case pf == 12:
		return "1.19.3"
	case pf == 13:
		return "1.19.4"
	case pf == 15:
		return "1.20–1.20.1"
	case pf == 18:
		return "1.20.2"
	case pf == 22:
		return "1.20.3–1.20.4"
	case pf == 32:
		return "1.20.5–1.20.6"
	case pf == 34:
		return "1.21–1.21.1"
	case pf == 42:
		return "1.21.2–1.21.3"
	case pf == 46:
		return "1.21.4"
	case pf == 55:
		return "1.21.5"
	case pf >= 63:
		return fmt.Sprintf("1.21.6+ (f%d)", pf)
	default:
		return fmt.Sprintf("format %d", pf)
	}
}

// ExtractPackMetadata inspects a resourcepack or shaderpack (.zip or directory) for pack.png,
// pack.mcmeta, and shader features/descriptions.
func ExtractPackMetadata(fullPath, name, folderName string, isDir bool) PackMetadata {
	meta := PackMetadata{
		DisplayName: prettifyPackName(name, folderName, isDir),
	}

	if isDir {
		extractFromDir(fullPath, folderName, &meta)
	} else if strings.HasSuffix(strings.ToLower(name), ".zip") {
		extractFromZip(fullPath, folderName, &meta)
	}

	if meta.PackFormat > 0 {
		meta.MCVersion = PackFormatToMCVersion(meta.PackFormat)
	}
	return meta
}

func prettifyPackName(name, folderName string, isDir bool) string {
	base := name
	if !isDir && strings.HasSuffix(strings.ToLower(name), ".zip") {
		base = name[:len(name)-4]
	}
	if folderName == "shaderpacks" {
		// Preserve § codes if present, otherwise clean underscores
		if !strings.Contains(base, "§") {
			base = strings.ReplaceAll(base, "_", " ")
		}
	}
	return strings.TrimSpace(base)
}

func extractFromDir(dirPath, folderName string, meta *PackMetadata) {
	// 1. Read pack.mcmeta
	if raw, err := os.ReadFile(filepath.Join(dirPath, "pack.mcmeta")); err == nil {
		parsePackMcmeta(raw, meta)
	}

	// 2. Read icon (pack.png / icon.png / logo.png)
	for _, iconRel := range []string{"pack.png", "icon.png", "logo.png", filepath.Join("shaders", "icon.png")} {
		if raw, err := os.ReadFile(filepath.Join(dirPath, iconRel)); err == nil && len(raw) > 0 {
			meta.IconBase64 = imageutil.ShrinkToBase64PNG(raw, 48)
			if meta.IconBase64 != "" {
				break
			}
		}
	}

	// 3. For shaderpacks, inspect shaders.properties for profiles/features
	if folderName == "shaderpacks" {
		if raw, err := os.ReadFile(filepath.Join(dirPath, "shaders", "shaders.properties")); err == nil {
			parseShaderProperties(string(raw), meta)
		}
		if meta.Description == "" {
			for _, langRel := range []string{
				filepath.Join("shaders", "lang", "zh_CN.lang"),
				filepath.Join("shaders", "lang", "en_US.lang"),
			} {
				if raw, err := os.ReadFile(filepath.Join(dirPath, langRel)); err == nil {
					if desc := extractShaderLangSummary(string(raw)); desc != "" {
						meta.Description = desc
						break
					}
				}
			}
		}
	}
}

func extractFromZip(zipPath, folderName string, meta *PackMetadata) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return
	}
	defer r.Close()

	var mcmetaFile *zip.File
	var iconFile *zip.File
	var shaderPropsFile *zip.File
	var zhLangFile *zip.File
	var enLangFile *zip.File

	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		norm := strings.TrimPrefix(filepath.ToSlash(f.Name), "/")
		lower := strings.ToLower(norm)
		depth := strings.Count(norm, "/")

		// Support both root pack.mcmeta and single-nested <wrapper>/pack.mcmeta
		if (lower == "pack.mcmeta" || (depth == 1 && strings.HasSuffix(lower, "/pack.mcmeta"))) && mcmetaFile == nil {
			mcmetaFile = f
		}
		if (lower == "pack.png" || lower == "icon.png" || lower == "logo.png" ||
			(depth == 1 && (strings.HasSuffix(lower, "/pack.png") || strings.HasSuffix(lower, "/icon.png") || strings.HasSuffix(lower, "/logo.png"))) ||
			strings.HasSuffix(lower, "/shaders/icon.png") || lower == "shaders/icon.png") && iconFile == nil {
			iconFile = f
		}
		if folderName == "shaderpacks" {
			if (lower == "shaders/shaders.properties" || strings.HasSuffix(lower, "/shaders/shaders.properties")) && shaderPropsFile == nil {
				shaderPropsFile = f
			}
			if strings.HasSuffix(lower, "/shaders/lang/zh_cn.lang") || lower == "shaders/lang/zh_cn.lang" {
				zhLangFile = f
			}
			if strings.HasSuffix(lower, "/shaders/lang/en_us.lang") || lower == "shaders/lang/en_us.lang" {
				enLangFile = f
			}
		}
	}

	if mcmetaFile != nil {
		if raw, err := readZipLimited(mcmetaFile, 512*1024); err == nil {
			parsePackMcmeta(raw, meta)
		}
	}
	if iconFile != nil {
		if raw, err := readZipLimited(iconFile, 4*1024*1024); err == nil && len(raw) > 0 {
			meta.IconBase64 = imageutil.ShrinkToBase64PNG(raw, 48)
		}
	}
	if folderName == "shaderpacks" {
		if shaderPropsFile != nil {
			if raw, err := readZipLimited(shaderPropsFile, 512*1024); err == nil {
				parseShaderProperties(string(raw), meta)
			}
		}
		if meta.Description == "" {
			for _, lf := range []*zip.File{zhLangFile, enLangFile} {
				if lf == nil {
					continue
				}
				if raw, err := readZipLimited(lf, 256*1024); err == nil {
					if desc := extractShaderLangSummary(string(raw)); desc != "" {
						meta.Description = desc
						break
					}
				}
			}
		}
	}
}

func readZipLimited(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, limit))
}

func parsePackMcmeta(raw []byte, meta *PackMetadata) {
	// Strip UTF-8 BOM if present
	clean := strings.TrimPrefix(string(raw), "\uFEFF")
	var doc struct {
		Pack struct {
			PackFormat  int `json:"pack_format"`
			Description any `json:"description"`
		} `json:"pack"`
	}
	if err := json.Unmarshal([]byte(clean), &doc); err != nil {
		return
	}
	meta.PackFormat = doc.Pack.PackFormat
	desc := flattenMcTextComponent(doc.Pack.Description)
	if strings.TrimSpace(desc) != "" {
		meta.Description = strings.TrimSpace(desc)
	}
}

// flattenMcTextComponent converts a Minecraft JSON Text Component (string, object, or array)
// into a string with standard § formatting codes preserved.
func flattenMcTextComponent(v any) string {
	switch val := v.(type) {
	case string:
		return val
	case []any:
		var sb strings.Builder
		for _, elem := range val {
			sb.WriteString(flattenMcTextComponent(elem))
		}
		return sb.String()
	case map[string]any:
		var prefix strings.Builder
		if colorName, ok := val["color"].(string); ok {
			if code, exists := mcColorToCode[strings.ToLower(colorName)]; exists {
				prefix.WriteString("§" + code)
			}
		}
		if b, ok := val["bold"].(bool); ok && b {
			prefix.WriteString("§l")
		}
		if b, ok := val["italic"].(bool); ok && b {
			prefix.WriteString("§o")
		}
		if b, ok := val["underlined"].(bool); ok && b {
			prefix.WriteString("§n")
		}
		if b, ok := val["strikethrough"].(bool); ok && b {
			prefix.WriteString("§m")
		}

		var sb strings.Builder
		if prefix.Len() > 0 {
			sb.WriteString(prefix.String())
		}
		if t, ok := val["text"].(string); ok {
			sb.WriteString(t)
		}
		if extra, ok := val["extra"]; ok {
			sb.WriteString(flattenMcTextComponent(extra))
		}
		if prefix.Len() > 0 {
			sb.WriteString("§r")
		}
		return sb.String()
	default:
		return ""
	}
}

func parseShaderProperties(content string, meta *PackMetadata) {
	lower := strings.ToLower(content)
	profileCount := 0
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "profile.") {
			profileCount++
		}
	}
	if profileCount > 0 {
		meta.Features = append(meta.Features, fmt.Sprintf("%d 档预设", profileCount))
	}
	if strings.Contains(lower, "iris") {
		meta.Features = append(meta.Features, "Iris")
	}
	if strings.Contains(lower, "labpbr") || strings.Contains(lower, "pbr") {
		meta.Features = append(meta.Features, "PBR")
	}
	if strings.Contains(lower, "dh") || strings.Contains(lower, "distanthorizons") {
		meta.Features = append(meta.Features, "DH 兼容")
	}
}

func extractShaderLangSummary(content string) string {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "profile.comment=") {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, "profile.comment="))
		}
	}
	return ""
}
