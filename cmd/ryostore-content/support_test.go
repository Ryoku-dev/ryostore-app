package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// support.json is asked of the official catalogue only, and a missing or broken
// one never costs the Store its catalogue.
func TestSupportPagesComeFromTheOfficialCatalogue(t *testing.T) {
	const page = `{"schema":1,"subshells":{"example":{"service":"kofi","page":"somebody"}}}`
	f := newShellFixture(t)
	f.addCatalogueItem("subshells", "example", testShellManifest(), defaultShellFiles(), nil)
	raw := serveCatalogue(t, f, nil)
	support := func() string {
		t.Helper()
		var out bytes.Buffer
		if err := runStoreContent(context.Background(), &out, []string{"store-registry"}); err != nil {
			t.Fatal(err)
		}
		var reply struct {
			Registry struct{ Subshells []ProductEntry }
			Support  json.RawMessage
		}
		if err := json.Unmarshal(out.Bytes(), &reply); err != nil || len(reply.Registry.Subshells) != 1 {
			t.Fatalf("%v: %s", err, out.Bytes())
		}
		return string(reply.Support)
	}
	if got := support(); got != "" {
		t.Errorf("without the file: %s", got)
	}
	file := filepath.Join(f.catalogue, "support.json")
	writeShellTestFile(t, file, "<html>", 0o644)
	if got := support(); got != "" {
		t.Errorf("from a broken file: %s", got)
	}
	writeShellTestFile(t, file, page, 0o644)
	if got := support(); got != page {
		t.Errorf("got %s", got)
	}
	raw.asked = nil
	t.Setenv("RYOSTORE_REVAMPED_BASE", f.catalogue)
	if got := support(); got != "" {
		t.Errorf("another store's own support page: %s", got)
	}
	for _, url := range raw.asked {
		if strings.Contains(url, "support.json") {
			t.Errorf("asked %s", url)
		}
	}
}

// A server that never answers for support.json does not hold the catalogue back.
func TestASilentSupportFileDoesNotHoldTheCatalogue(t *testing.T) {
	defer func(wait time.Duration) { supportWait = wait }(supportWait)
	supportWait = 50 * time.Millisecond
	f := newShellFixture(t)
	f.addCatalogueItem("subshells", "example", testShellManifest(), defaultShellFiles(), nil)
	files := http.FileServer(http.Dir(f.catalogue))
	serveRawGitHub(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/support.json") {
			<-r.Context().Done()
			return
		}
		r.URL.Path = strings.TrimPrefix(r.URL.Path, "/Ryoku-dev/ryostore/main")
		files.ServeHTTP(w, r)
	}))
	start := time.Now()
	reply, _ := storeRegistry(t)
	if len(reply.Registry.Subshells) != 1 || time.Since(start) > 5*time.Second {
		t.Errorf("%d subshells after %v", len(reply.Registry.Subshells), time.Since(start))
	}
}
