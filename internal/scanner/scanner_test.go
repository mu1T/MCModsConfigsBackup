package scanner

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func createTestJar(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create jar %s: %v", path, err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
}

func TestScanVersionsAndMods(t *testing.T) {
	tmp := t.TempDir()
	verDir := filepath.Join(tmp, "versions", "1.21.1-Fabric")
	modsDir := filepath.Join(verDir, "mods")
	cfgDir := filepath.Join(verDir, "config")
	schemDir := filepath.Join(verDir, "schematics")

	for _, d := range []string{modsDir, cfgDir, schemDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Fabric mod with config + special schematics dir
	createTestJar(t, filepath.Join(modsDir, "litematica-fabric-1.21.1-0.19.50.jar"), map[string]string{
		"fabric.mod.json": `{"id":"litematica","name":"Litematica","version":"0.19.50"}`,
	})
	// Forge/NeoForge mod with placeholder version falling back to MANIFEST.MF
	createTestJar(t, filepath.Join(modsDir, "sodium-neoforge-0.6.0.jar"), map[string]string{
		"META-INF/neoforge.mods.toml": "modId=\"sodium\"\ndisplayName=\"Sodium\"\nversion=\"${file.jarVersion}\"\n",
		"META-INF/MANIFEST.MF":        "Manifest-Version: 1.0\nImplementation-Version: 0.6.0\n",
	})

	if err := os.WriteFile(filepath.Join(cfgDir, "litematica.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "sodium-options.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}

	vers, err := ScanVersions(tmp)
	if err != nil {
		t.Fatalf("ScanVersions: %v", err)
	}
	if len(vers) != 1 || vers[0] != "1.21.1-Fabric" {
		t.Fatalf("unexpected versions: %v", vers)
	}

	res, err := ScanAllMods(tmp, "1.21.1-Fabric")
	if err != nil {
		t.Fatalf("ScanAllMods: %v", err)
	}
	if len(res.Mods) != 2 {
		t.Fatalf("expected 2 mods, got %d", len(res.Mods))
	}

	byID := map[string]ModInfo{}
	for _, m := range res.Mods {
		byID[m.ID] = m
	}

	lite := byID["litematica"]
	if lite.Version != "0.19.50" {
		t.Errorf("expected litematica version 0.19.50, got %q", lite.Version)
	}
	if len(lite.Configs) != 2 {
		t.Errorf("expected litematica to match 2 configs (json + ../schematics), got %v", lite.Configs)
	}

	sod := byID["sodium"]
	if sod.Version != "0.6.0" {
		t.Errorf("expected sodium version 0.6.0 from MANIFEST.MF, got %q", sod.Version)
	}
	if len(sod.Configs) != 1 || sod.Configs[0] != "sodium-options.json" {
		t.Errorf("unexpected sodium configs: %v", sod.Configs)
	}
}
