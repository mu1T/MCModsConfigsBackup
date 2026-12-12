package viewer

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	MaxPreviewBytes = 2 * 1024 * 1024 // 2 MB cap for smooth UI rendering
	MaxWalkFiles    = 400
)

var textExtensions = map[string]bool{
	".json":       true,
	".json5":      true,
	".jsonc":      true,
	".yaml":       true,
	".yml":        true,
	".toml":       true,
	".cfg":        true,
	".conf":       true,
	".config":     true,
	".properties": true,
	".ini":        true,
	".txt":        true,
	".snbt":       true,
	".mcmeta":     true,
	".xml":        true,
	".log":        true,
	".md":         true,
	".csv":        true,
	".js":         true,
	".ts":         true,
	".zs":         true, // CraftTweaker ZenScript
	".kubejs":     true,
}

// ConfigFileEntry represents a file discoverable inside a mod's matched config path(s).
type ConfigFileEntry struct {
	Name     string `json:"name"`
	RelPath  string `json:"rel_path"`
	FullPath string `json:"full_path"`
	Size     int64  `json:"size"`
	Ext      string `json:"ext"`
	IsText   bool   `json:"is_text"`
}

// ConfigTextContent holds the loaded text payload for the built-in viewer.
type ConfigTextContent struct {
	FullPath  string `json:"full_path"`
	Name      string `json:"name"`
	Ext       string `json:"ext"`
	Size      int64  `json:"size"`
	Content   string `json:"content"`
	LineCount int    `json:"line_count"`
	Truncated bool   `json:"truncated"`
	IsBinary  bool   `json:"is_binary"`
}

// IsLikelyTextExt returns true if the filename extension is a known text/config format.
func IsLikelyTextExt(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" {
		return true
	}
	return textExtensions[ext]
}

// ListConfigFiles resolves one or more matched config relative paths (files or directories)
// into a flat sorted list of files for the built-in viewer.
func ListConfigFiles(configDir string, configRelPaths []string) ([]ConfigFileEntry, error) {
	if strings.TrimSpace(configDir) == "" {
		return nil, errors.New("配置目录为空")
	}

	var entries []ConfigFileEntry
	seen := make(map[string]struct{})

	for _, relP := range configRelPaths {
		if len(entries) >= MaxWalkFiles {
			break
		}
		fullPath := filepath.Clean(filepath.Join(configDir, relP))
		info, err := os.Stat(fullPath)
		if err != nil {
			continue
		}

		cleanPrefix := strings.TrimLeft(filepath.ToSlash(relP), "./")
		if cleanPrefix == "" {
			cleanPrefix = filepath.Base(fullPath)
		}

		if !info.IsDir() {
			key := strings.ToLower(fullPath)
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			ext := strings.ToLower(filepath.Ext(info.Name()))
			entries = append(entries, ConfigFileEntry{
				Name:     info.Name(),
				RelPath:  cleanPrefix,
				FullPath: fullPath,
				Size:     info.Size(),
				Ext:      ext,
				IsText:   IsLikelyTextExt(info.Name()),
			})
			continue
		}

		_ = filepath.WalkDir(fullPath, func(p string, d os.DirEntry, werr error) error {
			if werr != nil || d.IsDir() {
				return nil
			}
			if len(entries) >= MaxWalkFiles {
				return filepath.SkipAll
			}
			key := strings.ToLower(p)
			if _, dup := seen[key]; dup {
				return nil
			}
			seen[key] = struct{}{}

			subRel, err := filepath.Rel(fullPath, p)
			if err != nil {
				subRel = d.Name()
			}
			var sz int64
			if fi, err := d.Info(); err == nil {
				sz = fi.Size()
			}
			ext := strings.ToLower(filepath.Ext(d.Name()))
			entries = append(entries, ConfigFileEntry{
				Name:     d.Name(),
				RelPath:  filepath.ToSlash(filepath.Join(cleanPrefix, subRel)),
				FullPath: p,
				Size:     sz,
				Ext:      ext,
				IsText:   IsLikelyTextExt(d.Name()),
			})
			return nil
		})
	}

	// Sort text files first, then alphabetically by RelPath
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsText != entries[j].IsText {
			return entries[i].IsText
		}
		return strings.ToLower(entries[i].RelPath) < strings.ToLower(entries[j].RelPath)
	})

	return entries, nil
}

// ReadConfigTextFile safely reads a config file for in-app viewing.
func ReadConfigTextFile(fullPath string) (*ConfigTextContent, error) {
	if strings.TrimSpace(fullPath) == "" {
		return nil, errors.New("文件路径不能为空")
	}
	absPath, err := filepath.Abs(fullPath)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return nil, fmt.Errorf("无法访问文件: %w", err)
	}
	if info.IsDir() {
		return nil, errors.New("目标路径是文件夹，请选择具体文件")
	}

	f, err := os.Open(absPath)
	if err != nil {
		return nil, fmt.Errorf("打开文件失败: %w", err)
	}
	defer f.Close()

	truncated := info.Size() > MaxPreviewBytes
	raw, err := io.ReadAll(io.LimitReader(f, MaxPreviewBytes))
	if err != nil {
		return nil, fmt.Errorf("读取文件失败: %w", err)
	}

	ext := strings.ToLower(filepath.Ext(info.Name()))
	if looksBinary(raw) {
		return &ConfigTextContent{
			FullPath:  absPath,
			Name:      info.Name(),
			Ext:       ext,
			Size:      info.Size(),
			Content:   "",
			LineCount: 0,
			Truncated: truncated,
			IsBinary:  true,
		}, nil
	}

	// Normalize CRLF -> LF for consistent line rendering
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	// Strip UTF-8 BOM if present
	text = strings.TrimPrefix(text, "\uFEFF")

	lineCount := 0
	if text != "" {
		lineCount = strings.Count(text, "\n") + 1
	}

	return &ConfigTextContent{
		FullPath:  absPath,
		Name:      info.Name(),
		Ext:       ext,
		Size:      info.Size(),
		Content:   text,
		LineCount: lineCount,
		Truncated: truncated,
		IsBinary:  false,
	}, nil
}

func looksBinary(data []byte) bool {
	sample := data
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	return bytes.IndexByte(sample, 0) >= 0
}
