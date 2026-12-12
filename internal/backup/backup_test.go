package backup

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"mcmodsbackup/internal/scanner"
)

func TestBackupAndRestoreFlow(t *testing.T) {
	tmp := t.TempDir()
	mcDir := filepath.Join(tmp, ".minecraft")
	ver := "1.21.1"
	verDir := filepath.Join(mcDir, "versions", ver)
	modsDir := filepath.Join(verDir, "mods")
	cfgDir := filepath.Join(verDir, "config")
	backupDir := filepath.Join(tmp, "backups")

	for _, d := range []string{modsDir, cfgDir, backupDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	cfgPath := filepath.Join(cfgDir, "sodium-options.json")
	if err := os.WriteFile(cfgPath, []byte(`{"quality":"fancy"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	selected := []scanner.ModInfo{
		{
			ID:        "sodium",
			Name:      "Sodium",
			Version:   "0.6.0",
			Configs:   []string{"sodium-options.json"},
			ConfigDir: cfgDir,
		},
	}

	var progressCalls int
	res, err := ExecuteBackup(context.Background(), ver, selected, backupDir, true, true, func(p ProgressPayload) {
		progressCalls++
	})
	if err != nil {
		t.Fatalf("ExecuteBackup failed: %v", err)
	}
	if res.FilesCount != 1 {
		t.Fatalf("expected 1 backed up file, got %d", res.FilesCount)
	}
	if progressCalls == 0 {
		t.Fatalf("expected progress callback to be invoked")
	}

	// Mutate config then restore
	if err := os.WriteFile(cfgPath, []byte(`{"quality":"fast"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	restoreRes, err := CommitRestore(mcDir, ver, res.ZipPath, []string{"config/sodium-options.json"})
	if err != nil {
		t.Fatalf("CommitRestore failed: %v", err)
	}
	if restoreRes.RestoredCount != 1 {
		t.Fatalf("expected 1 restored file, got %d", restoreRes.RestoredCount)
	}

	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"quality":"fancy"}` {
		t.Fatalf("expected restored content, got %q", string(data))
	}
}
