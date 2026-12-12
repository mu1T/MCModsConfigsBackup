package system

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// RevealInExplorer opens the system file manager with the target file or folder selected.
func RevealInExplorer(targetPath string) error {
	absPath, err := filepath.Abs(targetPath)
	if err != nil {
		return err
	}
	if _, err := os.Stat(absPath); err != nil {
		return err
	}

	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer", "/select,", absPath).Start()
	case "darwin":
		return exec.Command("open", "-R", absPath).Start()
	default:
		return exec.Command("xdg-open", filepath.Dir(absPath)).Start()
	}
}

// OpenFolder opens a directory (or reveals a file if given a file path) in the OS file manager.
func OpenFolder(targetPath string) error {
	absPath, err := filepath.Abs(targetPath)
	if err != nil {
		return err
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return RevealInExplorer(absPath)
	}

	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer", absPath).Start()
	case "darwin":
		return exec.Command("open", absPath).Start()
	default:
		return exec.Command("xdg-open", absPath).Start()
	}
}
