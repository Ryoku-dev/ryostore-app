package gpk

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// standIns puts scripts in a folder that becomes the whole PATH, so a test
// asks those and never this machine's package managers.
func standIns(t *testing.T, scripts map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
}

func TestDatabasesReadsEachManagersOwnList(t *testing.T) {
	standIns(t, map[string]string{
		"pacman": `#!/bin/sh
case "$1" in
-Qqn) printf 'firefox\nlibadwaita\n' ;;
-Qqm) printf 'firefox-tool-bin\n' ;;
esac
`,
		"rpm":        "#!/bin/sh\nprintf 'kernel-core\nfirefox\\n'\n",
		"xbps-query": "#!/bin/sh\nprintf 'ii base-container-full-0.11_3  Void base system\nii curl-8.9.1_1  transfers data\nuu grub-2.06_7  half-installed\nun xorg-driver-ati-8.1.0_2  not installed\n'\n",
	})
	got := New().Databases(context.Background())
	for _, tc := range []struct {
		source string
		want   []string
	}{
		{"pacman", []string{"firefox", "libadwaita"}},
		{"aur", []string{"firefox-tool-bin"}},
		{"dnf", []string{"kernel-core", "firefox"}},
		// a name with dashes stands before the last dash of its version, and
		// a package in state uu is not installed
		{xbps, []string{"base-container-full", "curl"}},
	} {
		if names, ok := got[tc.source]; !ok || !slices.Equal(names, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.source, names, tc.want)
		}
	}
	if len(got) != 4 {
		t.Errorf("the map holds %+v", got)
	}
}

func TestDatabasesAurWithoutForeignPackages(t *testing.T) {
	// pacman ends 1 and prints nothing when nothing came in from outside
	standIns(t, map[string]string{
		"pacman": `#!/bin/sh
case "$1" in
-Qqn) echo firefox ;;
*) exit 1 ;;
esac
`,
	})
	got := New().Databases(context.Background())
	if names, ok := got["pacman"]; !ok || !slices.Equal(names, []string{"firefox"}) {
		t.Fatalf("pacman: %v %v", names, ok)
	}
	if names, ok := got["aur"]; !ok || len(names) != 0 {
		t.Errorf("aur is here and has none, but the map says %v %v", names, ok)
	}
}

func TestDatabasesLeavesOutWhatIsMissingOrFails(t *testing.T) {
	standIns(t, map[string]string{
		"pacman":     "#!/bin/sh\nexit 1\n", // no native list: pacman and the AUR are out
		"xbps-query": "#!/bin/sh\necho broken\nexit 3\n",
		// rpm is not on PATH at all
	})
	got := New().Databases(context.Background())
	for _, source := range []string{"pacman", "aur", "dnf", xbps} {
		if _, ok := got[source]; ok {
			t.Errorf("%s failed or is missing and still stands in the map", source)
		}
	}
	if len(got) != 0 {
		t.Errorf("the map holds %+v", got)
	}
}
