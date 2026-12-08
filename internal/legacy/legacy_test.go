package legacy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSettingsAndPortableAppsFollowTheRename(t *testing.T) {
	root := t.TempDir()
	state, data, cache := filepath.Join(root, "state"), filepath.Join(root, "data"), filepath.Join(root, "cache")
	write(t, filepath.Join(state, "ryomarket", "state.json"), `{"welcome_done":true}`)
	write(t, filepath.Join(state, "ryomarket", "portable", "obs.json"), `{"id":"obs"}`)
	write(t, filepath.Join(data, "ryomarket", "appimages", "obs.AppImage"), "binary")
	write(t, filepath.Join(cache, "ryomarket", "catalog", "flathub.json"), "[]")
	launcher := filepath.Join(data, "applications", "ryomarket-obs.desktop")
	write(t, launcher, "[Desktop Entry]\nName=OBS\nExec=\""+data+"/ryomarket/appimages/obs.AppImage\"\n")

	MigrateIn(state, data, cache)

	if read(t, filepath.Join(state, "ryostore-app", "state.json")) != `{"welcome_done":true}` {
		t.Fatal("the saved settings did not move")
	}
	if read(t, filepath.Join(data, "ryostore-app", "appimages", "obs.AppImage")) != "binary" {
		t.Fatal("the portable application did not move")
	}
	if read(t, filepath.Join(state, "ryostore-app", "portable", "obs.json")) != `{"id":"obs"}` {
		t.Fatal("the portable record did not move")
	}
	entry := read(t, filepath.Join(data, "applications", "ryostore-app-obs.desktop"))
	if !strings.Contains(entry, data+"/ryostore-app/appimages/obs.AppImage") || strings.Contains(entry, "ryomarket") {
		t.Fatalf("the launcher still points at the old place:\n%s", entry)
	}
	for _, gone := range []string{filepath.Join(state, "ryomarket"), filepath.Join(data, "ryomarket"), filepath.Join(cache, "ryomarket"), launcher} {
		if _, err := os.Lstat(gone); !os.IsNotExist(err) {
			t.Fatalf("%s is still there", gone)
		}
	}
}

func TestNothingNewIsOverwritten(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "ryomarket", "state.json"), "old")
	write(t, filepath.Join(root, "ryomarket", "portable", "a.json"), "old a")
	write(t, filepath.Join(root, "ryostore-app", "state.json"), "new")
	write(t, filepath.Join(root, "ryostore-app", "portable", "b.json"), "new b")

	MigrateIn(root, "", "")

	if read(t, filepath.Join(root, "ryostore-app", "state.json")) != "new" {
		t.Fatal("the newer settings were replaced")
	}
	if read(t, filepath.Join(root, "ryostore-app", "portable", "a.json")) != "old a" || read(t, filepath.Join(root, "ryostore-app", "portable", "b.json")) != "new b" {
		t.Fatal("the two portable folders were not joined")
	}
}

func TestMigrationOfNothingIsQuiet(t *testing.T) {
	root := t.TempDir()
	MigrateIn(root, root, root)
	MigrateIn(root, root, root)
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Fatalf("migrating nothing created %d entries", len(entries))
	}
}
