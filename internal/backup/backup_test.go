package backup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mcmodsbackup/internal/scanner"
)

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}

func TestBackupAndRestoreFlowWithPacksAndMapCaches(t *testing.T) {
	tmp := t.TempDir()
	mcDir := filepath.Join(tmp, ".minecraft")
	ver := "1.21.1"
	verDir := filepath.Join(mcDir, "versions", ver)
	modsDir := filepath.Join(verDir, "mods")
	cfgDir := filepath.Join(verDir, "config")
	rpDir := filepath.Join(verDir, "resourcepacks")
	spDir := filepath.Join(verDir, "shaderpacks")
	dhDir := filepath.Join(verDir, "Distant_Horizons_server_data")
	voxyDir := filepath.Join(verDir, "voxy")
	xaeroDir := filepath.Join(verDir, "XaeroWaypoints")
	schemDir := filepath.Join(verDir, "schematics")
	backupDir := filepath.Join(tmp, "backups")

	for _, d := range []string{modsDir, cfgDir, rpDir, spDir, dhDir, voxyDir, xaeroDir, schemDir, backupDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	cfgPath := filepath.Join(cfgDir, "sodium-options.json")
	_ = os.WriteFile(cfgPath, []byte(`{"quality":"fancy"}`), 0o644)
	_ = os.WriteFile(filepath.Join(rpDir, "Faithful.zip"), []byte("rp-bytes"), 0o644)
	_ = os.WriteFile(filepath.Join(spDir, "Complementary.zip"), []byte("sp-bytes"), 0o644)
	_ = os.WriteFile(filepath.Join(spDir, "Complementary.zip.txt"), []byte("SHADOW_QUALITY=3\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dhDir, "server.sqlite"), []byte("sqlite-bytes"), 0o644)
	_ = os.WriteFile(filepath.Join(voxyDir, "lod.bin"), []byte("voxy-bytes"), 0o644)
	_ = os.WriteFile(filepath.Join(xaeroDir, "mw.txt"), []byte("wp-bytes"), 0o644)
	_ = os.WriteFile(filepath.Join(schemDir, "castle.litematic"), []byte("schem-bytes"), 0o644)
	_ = os.WriteFile(filepath.Join(verDir, "options.txt"), []byte("version:3955\nresourcePacks:[\"vanilla\",\"file/Faithful.zip\"]\n"), 0o644)

	selected := []scanner.ModInfo{
		{
			ID:        "sodium",
			Name:      "Sodium",
			Version:   "0.6.0",
			Configs:   []string{"sodium-options.json"},
			ConfigDir: cfgDir,
		},
	}

	res, err := ExecuteBackup(context.Background(), mcDir, ver, selected, backupDir, BackupOptions{
		BackupCache:         true,
		BackupResourcePacks: true,
		BackupShaderPacks:   true,
		BackupSchematics:    true,
		CPUUltra:            true,
	}, nil)
	if err != nil {
		t.Fatalf("ExecuteBackup failed: %v", err)
	}
	// 1 config + 1 rp + 2 sp (.zip + .txt) + 3 map caches + 1 schematic = 8 files
	if res.FilesCount != 8 {
		t.Fatalf("expected 8 backed up files, got %d", res.FilesCount)
	}

	prep, err := PrepareRestore(mcDir, ver, res.ZipPath)
	if err != nil {
		t.Fatalf("PrepareRestore failed: %v", err)
	}
	if len(prep.MapCaches) != 3 {
		t.Fatalf("expected 3 map caches (xaero, voxy, dh), got %+v", prep.MapCaches)
	}
	if len(prep.ResourcePacks) != 1 || len(prep.ShaderPacks) != 2 || len(prep.Schematics) != 1 || !prep.HasResourcePackOrder {
		t.Fatalf("unexpected restore extras: rp=%d sp=%d schem=%d hasOrder=%v",
			len(prep.ResourcePacks), len(prep.ShaderPacks), len(prep.Schematics), prep.HasResourcePackOrder)
	}

	// Remove files & reset options.txt order, then verify restore recreates them
	_ = os.RemoveAll(rpDir)
	_ = os.RemoveAll(spDir)
	_ = os.RemoveAll(dhDir)
	_ = os.RemoveAll(schemDir)
	_ = os.WriteFile(filepath.Join(verDir, "options.txt"), []byte("version:4189\nfov:0.2\nresourcePacks:[\"vanilla\"]\n"), 0o644)

	restoreRes, err := CommitRestore(mcDir, ver, res.ZipPath, []string{
		"config/sodium-options.json",
		"resourcepacks/Faithful.zip",
		ApproveResourcePackOrder,
		"shaderpacks/Complementary.zip",
		"shaderpacks/Complementary.zip.txt",
		"schematics/castle.litematic",
		"Distant_Horizons_server_data",
	})
	if err != nil {
		t.Fatalf("CommitRestore failed: %v", err)
	}
	if restoreRes.RestoredCount != 6 {
		t.Fatalf("expected 6 restored files, got %d", restoreRes.RestoredCount)
	}
	for _, mustExist := range []string{
		filepath.Join(rpDir, "Faithful.zip"),
		filepath.Join(spDir, "Complementary.zip"),
		filepath.Join(spDir, "Complementary.zip.txt"),
		filepath.Join(schemDir, "castle.litematic"),
		filepath.Join(dhDir, "server.sqlite"),
	} {
		if _, err := os.Stat(mustExist); err != nil {
			t.Fatalf("expected restored file %s: %v", mustExist, err)
		}
	}
	optBytes, _ := os.ReadFile(filepath.Join(verDir, "options.txt"))
	optStr := string(optBytes)
	if !containsAll(optStr, "version:4189", "fov:0.2", `resourcePacks:["vanilla","file/Faithful.zip"]`) {
		t.Fatalf("unexpected restored options.txt:\n%s", optStr)
	}
}
