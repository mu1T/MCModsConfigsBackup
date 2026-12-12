package viewer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListAndReadConfigFiles(t *testing.T) {
	tmp := t.TempDir()
	subDir := filepath.Join(tmp, "mymod")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}

	jsonPath := filepath.Join(tmp, "mymod.json")
	yamlPath := filepath.Join(subDir, "settings.yaml")
	binPath := filepath.Join(subDir, "cache.dat")

	if err := os.WriteFile(jsonPath, []byte("{\"enabled\":true}\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(yamlPath, []byte("key: value\nlist:\n  - one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binPath, []byte{0x00, 0x01, 0x02, 0x03}, 0o644); err != nil {
		t.Fatal(err)
	}

	list, err := ListConfigFiles(tmp, []string{"mymod.json", "mymod"})
	if err != nil {
		t.Fatalf("ListConfigFiles: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("expected 3 files, got %d", len(list))
	}
	// Text files should be sorted before non-text (.dat)
	if !list[0].IsText || !list[1].IsText || list[2].IsText {
		t.Fatalf("expected text files first, got %+v", list)
	}

	txt, err := ReadConfigTextFile(jsonPath)
	if err != nil {
		t.Fatalf("ReadConfigTextFile json: %v", err)
	}
	if txt.IsBinary || txt.LineCount != 2 {
		t.Fatalf("unexpected json content metadata: %+v", txt)
	}

	bin, err := ReadConfigTextFile(binPath)
	if err != nil {
		t.Fatalf("ReadConfigTextFile bin: %v", err)
	}
	if !bin.IsBinary {
		t.Fatalf("expected binary detection for cache.dat")
	}
}
