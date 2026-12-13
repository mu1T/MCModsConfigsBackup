package mcdata

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeTinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 255, G: 170, B: 0, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExtractPackMetadataResourceAndShader(t *testing.T) {
	tmp := t.TempDir()
	rpZip := filepath.Join(tmp, "§6§lFaithful_32x.zip")
	f, err := os.Create(rpZip)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w1, _ := zw.Create("pack.mcmeta")
	_, _ = w1.Write([]byte(`{"pack":{"pack_format":34,"description":{"text":"Classic ","color":"gold","bold":true,"extra":[{"text":"32x","color":"aqua"}]}}}`))
	w2, _ := zw.Create("pack.png")
	_, _ = w2.Write(makeTinyPNG(t))
	_ = zw.Close()
	_ = f.Close()

	meta := ExtractPackMetadata(rpZip, filepath.Base(rpZip), "resourcepacks", false)
	if meta.MCVersion != "1.21–1.21.1" {
		t.Fatalf("expected 1.21–1.21.1, got %q", meta.MCVersion)
	}
	if meta.IconBase64 == "" {
		t.Fatalf("expected pack.png icon to be extracted")
	}
	if !strings.Contains(meta.Description, "§6") || !strings.Contains(meta.Description, "§b") {
		t.Fatalf("expected flattened § color codes in description, got %q", meta.Description)
	}

	// Shader folder with shaders.properties
	spDir := filepath.Join(tmp, "ComplementaryUnbound_r5.3")
	_ = os.MkdirAll(filepath.Join(spDir, "shaders"), 0o755)
	_ = os.WriteFile(filepath.Join(spDir, "shaders", "shaders.properties"), []byte("profile.LOW=1\nprofile.HIGH=2\n# Iris LabPBR DH\n"), 0o644)

	spMeta := ExtractPackMetadata(spDir, filepath.Base(spDir), "shaderpacks", true)
	if spMeta.DisplayName != "ComplementaryUnbound r5.3" {
		t.Fatalf("unexpected shader display name: %q", spMeta.DisplayName)
	}
	if len(spMeta.Features) < 3 {
		t.Fatalf("expected shader features (profiles, Iris, PBR, DH), got %v", spMeta.Features)
	}
}
