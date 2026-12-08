package desktopcatalog

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBundledInstallIntegration(t *testing.T) {
	helper := os.Getenv("RYOSTORE_TEST_HELPER")
	if helper == "" {
		t.Skip("set RYOSTORE_TEST_HELPER to the built content installer")
	}
	helper, err := filepath.Abs(helper)
	if err != nil {
		t.Fatal(err)
	}
	content, err := filepath.Abs("../../content")
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := filepath.Abs("../../cmd/ryostore-content/testdata")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	for _, variable := range os.Environ() {
		key, _, _ := strings.Cut(variable, "=")
		if strings.HasPrefix(key, "RYOKU_") || strings.HasPrefix(key, "RYOSTORE_") ||
			strings.HasPrefix(key, "RYOSTORE_APP_") || strings.HasPrefix(key, "DBUS_") ||
			strings.HasPrefix(key, "WAYLAND_") || key == "DISPLAY" ||
			key == "XDG_CURRENT_DESKTOP" || key == "XDG_SESSION_DESKTOP" {
			t.Setenv(key, "")
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", filepath.Join(home, "bin"))
	for _, kind := range []string{"DATA", "STATE", "CONFIG", "CACHE"} {
		t.Setenv("XDG_"+kind+"_HOME", filepath.Join(home, strings.ToLower(kind)))
	}
	runtime := filepath.Join(home, "runtime")
	if err := os.Mkdir(runtime, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	t.Setenv("RYOSTORE_CONTENT_ROOT", content)
	t.Setenv("RYOSTORE_CONTENT_HELPER", helper)
	t.Setenv("RYOSTORE_SHIPPED_ROOT", fixture)
	config := filepath.Join(home, "config", "quickshell", "shell", "components.json")
	if err := os.MkdirAll(filepath.Dir(config), 0700); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(fixture, "components.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, data, 0600); err != nil {
		t.Fatal(err)
	}
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	find := func(id, part string) Entry {
		t.Helper()
		for _, e := range entries {
			if e.Release.ID == id && e.Part == part {
				return e
			}
		}
		t.Fatalf("missing catalogue entry %s:%s", id, part)
		return Entry{}
	}
	install := func(e Entry) Receipt {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := Install(ctx, e); err != nil {
			t.Fatalf("install %s: %v", e.ID(), err)
		}
		receipts, problems := ReadReceipts(StoreStateRoot())
		if len(problems) != 0 {
			t.Fatal(problems)
		}
		for _, r := range receipts {
			if r.Source == "" && r.ID == e.Release.ID && r.Holds(e) && r.Version == e.Release.Version {
				return r
			}
		}
		t.Fatalf("no matching receipt for %s", e.ID())
		return Receipt{}
	}
	bar := find("glasspane", "bar")
	launcher := find("glasspane", "launcher/glasspane-start")
	if r := install(bar); r.Holds(launcher) {
		t.Fatal("bar install claimed uninstalled launcher")
	}
	if r := install(launcher); !r.Holds(bar) {
		t.Fatal("adding launcher lost installed bar")
	}
	whole := find("orbit", "")
	if r := install(whole); r.Parts != nil || !r.Holds(find("orbit", "bar")) {
		t.Fatal("whole desktop install did not retain all parts")
	}
}
