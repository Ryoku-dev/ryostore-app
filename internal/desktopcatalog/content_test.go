package desktopcatalog

import (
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
	root, err := filepath.Abs("../../content")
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
	for _, e := range Filter(entries, "subshells", "") {
		for _, art := range e.Artwork() {
			file, err := ArtworkPath(art)
			if err != nil {
				t.Fatalf("%s: %v", art, err)
			}
			if _, err := os.Stat(file); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := ArtworkPath("../go.mod"); err == nil {
		t.Fatal("accepted traversal")
	}
	t.Setenv("RYOSTORE_CONTENT_ROOT", t.TempDir())
	if _, err := ContentRoot(); err == nil {
		t.Fatal("accepted absent catalogue")
	}
}
