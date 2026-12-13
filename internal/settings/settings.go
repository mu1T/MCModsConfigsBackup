package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// AppSettings persists user paths and backup preferences.
type AppSettings struct {
	MCDir               string `json:"mc_dir"`
	BackupDir           string `json:"backup_dir"`
	BackupCache         bool   `json:"backup_cache"`
	BackupResourcePacks bool   `json:"backup_resourcepacks"`
	BackupShaderPacks   bool   `json:"backup_shaderpacks"`
	BackupSchematics    bool   `json:"backup_schematics"`
	CPUUltra            bool   `json:"cpu_ultra"`
}

// Store manages reading and writing settings.json safely.
type Store struct {
	mu       sync.RWMutex
	filePath string
	current  AppSettings
}

// DefaultMCDir returns the standard .minecraft directory if it exists, or empty string.
func DefaultMCDir() string {
	var candidate string
	switch runtime.GOOS {
	case "windows":
		if appData := os.Getenv("APPDATA"); appData != "" {
			candidate = filepath.Join(appData, ".minecraft")
		}
	case "darwin":
		if home, err := os.UserHomeDir(); err == nil {
			candidate = filepath.Join(home, "Library", "Application Support", "minecraft")
		}
	default:
		if home, err := os.UserHomeDir(); err == nil {
			candidate = filepath.Join(home, ".minecraft")
		}
	}
	if candidate != "" {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	return ""
}

// DefaultBackupDir returns the current working directory.
func DefaultBackupDir() string {
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return cwd
}

func DefaultSettings() AppSettings {
	return AppSettings{
		MCDir:               DefaultMCDir(),
		BackupDir:           DefaultBackupDir(),
		BackupCache:         true,
		BackupResourcePacks: false,
		BackupShaderPacks:   false,
		BackupSchematics:    false,
		CPUUltra:            true,
	}
}

func NewStore(configDir string) *Store {
	s := &Store{
		filePath: filepath.Join(configDir, "settings.json"),
		current:  DefaultSettings(),
	}
	_ = s.load()
	return s
}

func (s *Store) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return err
	}
	cfg := DefaultSettings()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	if cfg.MCDir == "" {
		cfg.MCDir = DefaultMCDir()
	}
	if cfg.BackupDir == "" {
		cfg.BackupDir = DefaultBackupDir()
	}
	s.current = cfg
	return nil
}

func (s *Store) Get() AppSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current
}

func (s *Store) Save(cfg AppSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(s.filePath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.filePath, data, 0o644); err != nil {
		return err
	}
	s.current = cfg
	return nil
}
