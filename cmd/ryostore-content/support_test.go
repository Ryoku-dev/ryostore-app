package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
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
