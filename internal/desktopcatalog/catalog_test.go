package desktopcatalog

import (
	"strings"
	"testing"
)

func TestImportedCatalogue(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := len(Filter(entries, "subshells", "")); got != 22 {
		t.Fatalf("collections: %d", got)
	}
	for category, count := range map[string]int{"bar": 21, "colorscheme": 394, "launcher": 15, "desktopWidgets": 8, "dock": 9, "fastfetch": 41} {
		if got := len(Filter(entries, category, "")); got != count {
			t.Fatalf("%s: %d", category, got)
		}
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if seen[e.ID()] {
			t.Fatalf("duplicate %s", e.ID())
		}
		seen[e.ID()] = true
		if e.Release.ID == "glasspane" {
			for _, art := range e.Artwork() {
				if !strings.HasPrefix(art, "media/glasspane/") {
					t.Fatal("incorrect Glasspane artwork exposed")
				}
			}
		}
	}
	gp := Filter(entries, "subshells", "glasspane")
	if len(gp) != 1 || !gp[0].Release.Metadata.ComponentsOnly || gp[0].Release.DownloadPaused {
		t.Fatal("Glasspane collection lost")
	}
	if len(Filter(entries, "launcher", "glasspane")) != 1 {
		t.Fatal("launcher not indexed")
	}
}

func TestInvalidRegistryRejected(t *testing.T) {
	for _, raw := range []string{`{}`, `{"subshells":[{"id":"../escape"}]}`, `{"subshells":[{"id":"x","name":"x","version":"1","path":"subshells/x","manifest":"manifest.json","manifestSha256":"bad"}]}`} {
		if _, err := Parse([]byte(raw)); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}

func TestFastfetchIdentityAndReceiptIsolation(t *testing.T) {
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	var shell, fetch Entry
	for _, e := range entries {
		if e.Release.ID == "chroma" && e.Part == "" {
			if e.Category == "fastfetch" {
				fetch = e
			} else {
				shell = e
			}
		}
	}
	if fetch.ID() == shell.ID() || fetch.Name == "" || shell.Name == "" {
		t.Fatal("category collision")
	}
	r := Receipt{ID: "chroma", Category: "fastfetch"}
	if !r.Holds(fetch) || r.Holds(shell) {
		t.Fatal("fastfetch receipt matched a subshell")
	}
	for _, e := range Filter(entries, "fastfetch", "") {
		if e.Release.ID == "vector" || e.Release.ID == "terminal-84" {
			t.Fatal("delisted style returned")
		}
	}
}
