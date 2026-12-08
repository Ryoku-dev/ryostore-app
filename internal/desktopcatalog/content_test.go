package desktopcatalog

import (
	_ "golang.org/x/image/webp"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAllEntriesHaveInstallRequests(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		parts, err := InstallParts(e)
		if err != nil {
			t.Fatalf("%s: %v", e.ID(), err)
		}
		for _, part := range parts {
			if _, ok := e.Release.Parts[part]; !ok || part == "core" {
				t.Fatalf("%s: invalid part %s", e.ID(), part)
			}
		}
		if e.Part != "" && (len(parts) != 1 || parts[0] != e.Part) {
			t.Fatalf("%s: not independently installable", e.ID())
		}
		for _, art := range e.Artwork() {
			if strings.Contains(art, "://") || !validPath(art) {
				t.Fatalf("%s: external artwork", e.ID())
			}
		}
	}
}

func TestBundledCatalogueAndMedia(t *testing.T) {
	contentRoot := os.Getenv("RYOSTORE_TEST_CONTENT_ROOT")
	if contentRoot == "" {
		contentRoot = "../../content"
	}
	root, err := filepath.Abs(contentRoot)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RYOSTORE_CONTENT_ROOT", root)
	if _, err := ContentRoot(); err != nil {
		t.Fatal(err)
	}
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, e := range entries {
		for _, art := range e.Artwork() {
			if seen[art] {
				continue
			}
			seen[art] = true
			file, err := ArtworkPath(art)
			if err != nil {
				t.Fatalf("%s: %v", art, err)
			}
			f, err := os.Open(file)
			if err != nil {
				t.Fatal(err)
			}
			cfg, _, err := image.DecodeConfig(f)
			f.Close()
			if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 32000000 {
				t.Fatalf("invalid artwork %s: %v", art, err)
			}
			if info, err := os.Stat(file); err != nil || info.Size() >= 16<<20 {
				t.Fatalf("oversized artwork %s", art)
			}
			f, err = os.Open(file)
			if err != nil {
				t.Fatal(err)
			}
			img, _, err := image.Decode(f)
			f.Close()
			if err != nil || img.Bounds().Dx() != cfg.Width || img.Bounds().Dy() != cfg.Height {
				t.Fatalf("cannot fully decode artwork %s: %v", art, err)
			}
		}
	}
	t.Logf("Decoded %d distinct catalogue artwork files", len(seen))
	if _, err := ArtworkPath("../go.mod"); err == nil {
		t.Fatal("accepted traversal")
	}
	t.Setenv("RYOSTORE_CONTENT_ROOT", t.TempDir())
	if _, err := ContentRoot(); err == nil {
		t.Fatal("accepted absent catalogue")
	}
}

func TestInstalledContentIndependentOfWorkingDirectory(t *testing.T) {
	prefix := t.TempDir()
	root := filepath.Join(prefix, "share", "ryostore")
	if err := os.MkdirAll(filepath.Join(root, "subshells"), 0755); err != nil {
		t.Fatal(err)
	}
	for name, raw := range map[string][]byte{"subshells": registry, "fastfetch": fastfetchRegistry, "lockscreens": lockscreenRegistry} {
		if err := os.MkdirAll(filepath.Join(root, name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, "registry.json"), raw, 0644); err != nil {
			t.Fatal(err)
		}
	}
	exe := filepath.Join(prefix, "bin", "ryostore-app")
	found, err := contentRootForExecutable(exe)
	if err != nil || found != root {
		t.Fatalf("found %s: %v", found, err)
	}
	if err := os.WriteFile(filepath.Join(root, "subshells", "registry.json"), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := contentRootForExecutable(exe); err == nil {
		t.Fatal("accepted mismatched registry")
	}
}
