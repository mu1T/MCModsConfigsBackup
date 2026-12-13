package migrate

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func createJar(t *testing.T, p, modID, name, ver string) {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	w, err := zw.Create("fabric.mod.json")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`{"id":"` + modID + `","name":"` + name + `","version":"` + ver + `"}`))
	_ = zw.Close()
}

func TestCrossVersionMigrateOnlyCommonModsAndPacks(t *testing.T) {
	tmp := t.TempDir()
	mcDir := filepath.Join(tmp, ".minecraft")
	backupDir := filepath.Join(tmp, "backups")

	srcVer := "1.21.1-Fabric"
	dstVer := "1.21.4-Fabric"

	srcRoot := filepath.Join(mcDir, "versions", srcVer)
	dstRoot := filepath.Join(mcDir, "versions", dstVer)

	// Setup source version (has common mod + source-only mod + options.txt + resourcepack + shaderpack + map caches)
	for _, d := range []string{
		filepath.Join(srcRoot, "mods"),
		filepath.Join(srcRoot, "config"),
		filepath.Join(srcRoot, "resourcepacks"),
		filepath.Join(srcRoot, "shaderpacks"),
		filepath.Join(srcRoot, "XaeroWaypoints"),
		filepath.Join(srcRoot, "voxy"),
		filepath.Join(srcRoot, "Distant_Horizons_server_data"),
		// Target version is brand new: only mods/ exists (NO config/ yet!)
		filepath.Join(dstRoot, "mods"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	createJar(t, filepath.Join(srcRoot, "mods", "litematica-0.19.jar"), "litematica", "Litematica", "0.19.0")
	createJar(t, filepath.Join(srcRoot, "mods", "oldonly-1.0.jar"), "oldonly", "OldOnly", "1.0.0")
	createJar(t, filepath.Join(dstRoot, "mods", "litematica-0.21.jar"), "litematica", "Litematica", "0.21.0")
	createJar(t, filepath.Join(dstRoot, "mods", "newonly-1.0.jar"), "newonly", "NewOnly", "1.0.0")

	_ = os.WriteFile(filepath.Join(srcRoot, "config", "litematica.json"), []byte(`{"render":true}`), 0o644)
	_ = os.WriteFile(filepath.Join(srcRoot, "config", "oldonly.json"), []byte(`{"old":true}`), 0o644)
	_ = os.WriteFile(filepath.Join(srcRoot, "options.txt"), []byte("version:3955\nfov:0.5\nkey_key.litematica.open:key.keyboard.m\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dstRoot, "options.txt"), []byte("version:4189\nfov:0.0\nkey_key.jump:key.keyboard.space\n"), 0o644)
	_ = os.WriteFile(filepath.Join(srcRoot, "resourcepacks", "Faithful.zip"), []byte("zipdata"), 0o644)
	_ = os.WriteFile(filepath.Join(srcRoot, "shaderpacks", "Complementary.zip"), []byte("shaderdata"), 0o644)
	_ = os.WriteFile(filepath.Join(srcRoot, "shaderpacks", "Complementary.zip.txt"), []byte("SHADOW_QUALITY=3\n"), 0o644)
	_ = os.WriteFile(filepath.Join(srcRoot, "XaeroWaypoints", "wp.txt"), []byte("wp"), 0o644)
	_ = os.WriteFile(filepath.Join(srcRoot, "voxy", "chunk.bin"), []byte("voxy"), 0o644)
	_ = os.WriteFile(filepath.Join(srcRoot, "Distant_Horizons_server_data", "db.sqlite"), []byte("dh"), 0o644)

	prep, err := PrepareCrossVersionMigrate(mcDir, srcVer, dstVer)
	if err != nil {
		t.Fatalf("PrepareCrossVersionMigrate: %v", err)
	}
	if !prep.TargetIsolated {
		t.Fatalf("expected target version to be detected as isolated even without config/")
	}
	if prep.CommonModCount != 1 || prep.SourceOnlyCount != 1 || prep.TargetOnlyCount != 1 {
		t.Fatalf("unexpected counts: common=%d srcOnly=%d dstOnly=%d", prep.CommonModCount, prep.SourceOnlyCount, prep.TargetOnlyCount)
	}
	if len(prep.ConfigItems) != 1 || prep.ConfigItems[0].ArchiveRel != "config/litematica.json" {
		t.Fatalf("expected only litematica.json, got %+v", prep.ConfigItems)
	}
	if !prep.Keybinds.Available || !prep.Keybinds.Compatible || prep.Keybinds.DiffCount != 1 {
		t.Fatalf("unexpected keybinds summary: %+v", prep.Keybinds)
	}
	if len(prep.MapCaches) != 3 {
		t.Fatalf("expected 3 map caches (xaero, voxy, dh), got %+v", prep.MapCaches)
	}
	if len(prep.ResourcePacks.Items) != 1 || len(prep.ShaderPacks.Items) != 2 {
		t.Fatalf("expected 1 resourcepack and 2 shaderpack entries (.zip + .txt)")
	}

	res, err := ExecuteCrossVersionMigrate(mcDir, ExecuteRequest{
		SourceVersion:  srcVer,
		TargetVersion:  dstVer,
		ArchiveRels:    []string{"config/litematica.json"},
		MapCaches:      []string{"XaeroWaypoints", "voxy", "Distant_Horizons_server_data"},
		SyncKeybinds:   true,
		ResourcePacks:  []string{"Faithful.zip"},
		ShaderPacks:    []string{"Complementary.zip", "Complementary.zip.txt"},
		BackupDir:      backupDir,
		CreateRollback: true,
	})
	if err != nil {
		t.Fatalf("ExecuteCrossVersionMigrate: %v", err)
	}
	if res.ConfigsCopied != 1 || res.MapCachesCopied != 3 || res.KeybindsMerged != 1 || res.ResourcePacksCopied != 1 || res.ShaderPacksCopied != 2 {
		t.Fatalf("unexpected execute result: %+v", res)
	}
	if res.RollbackZip == "" {
		t.Fatalf("expected rollback zip for existing target options.txt")
	}

	// Verify litematica.json went to isolated versions/<dst>/config/ and oldonly.json was NOT copied
	if _, err := os.Stat(filepath.Join(dstRoot, "config", "litematica.json")); err != nil {
		t.Fatalf("expected litematica.json in target isolated config dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstRoot, "config", "oldonly.json")); err == nil {
		t.Fatalf("oldonly.json should NOT be migrated")
	}

	// Verify options.txt preserved target version:4189 & fov:0.0 while merging key_key.litematica.open
	optBytes, err := os.ReadFile(filepath.Join(dstRoot, "options.txt"))
	if err != nil {
		t.Fatal(err)
	}
	optStr := string(optBytes)
	if !strings.Contains(optStr, "version:4189") || !strings.Contains(optStr, "fov:0.0") || !strings.Contains(optStr, "key_key.litematica.open:key.keyboard.m") {
		t.Fatalf("unexpected merged options.txt:\n%s", optStr)
	}

	// Verify resourcepack, shaderpack & map caches synced
	for _, p := range []string{
		filepath.Join(dstRoot, "resourcepacks", "Faithful.zip"),
		filepath.Join(dstRoot, "shaderpacks", "Complementary.zip"),
		filepath.Join(dstRoot, "shaderpacks", "Complementary.zip.txt"),
		filepath.Join(dstRoot, "XaeroWaypoints", "wp.txt"),
		filepath.Join(dstRoot, "voxy", "chunk.bin"),
		filepath.Join(dstRoot, "Distant_Horizons_server_data", "db.sqlite"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected synced file %s: %v", p, err)
		}
	}
}
