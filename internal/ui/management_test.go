package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

func TestApplicationLaunchIsolatesLibrariesButKeepsDisplay(t *testing.T) {
	t.Setenv("LD_LIBRARY_PATH", "/store/private/lib")
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	cmd := applicationCommand([]string{"sh", "-c", `test -z "${LD_LIBRARY_PATH+x}" && test "$WAYLAND_DISPLAY" = wayland-test`})
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}

func TestDesktopLaunchUsesAnExistingApplicationFile(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	data := filepath.Join(dir, "data")
	os.MkdirAll(bin, 0700)
	os.MkdirAll(filepath.Join(data, "applications"), 0700)
	os.WriteFile(filepath.Join(bin, "gio"), []byte("#!/bin/sh\nexit 0\n"), 0700)
	t.Setenv("PATH", bin)
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_DATA_DIRS", data)
	desktop := filepath.Join(data, "applications", "example.desktop")
	os.WriteFile(desktop, []byte("[Desktop Entry]\nType=Application\nExec=/bin/true\n"), 0600)
	args, ok := launchCommand(model.Application{ID: "example"}, model.Variant{Kind: model.ProviderNixProfile, Package: "example"})
	if !ok || len(args) != 3 || args[1] != "launch" || args[2] != desktop {
		t.Fatalf("incorrect launch command: %v", args)
	}
	if safeDesktopID("../../payload") {
		t.Fatal("unsafe desktop identity accepted")
	}
	ryoni := filepath.Join(data, "applications", "ryoku-ryoni.desktop")
	if err := os.WriteFile(ryoni, []byte("[Desktop Entry]\nType=Application\nExec=ryoku-ryoni %u\n"), 0600); err != nil {
		t.Fatal(err)
	}
	args, ok = launchCommand(model.Application{ID: "ryoku:ryoni"}, model.Variant{Kind: model.ProviderNixProfile, Package: "ryoni"})
	if !ok || len(args) != 3 || args[2] != ryoni {
		t.Fatalf("Ryoni desktop entry not found: %v", args)
	}
	os.WriteFile(desktop, []byte("[Desktop Entry]\nType=Link\nURL=https://example.org\n"), 0600)
	if desktopApplication(desktop) {
		t.Fatal("a link was treated as an application")
	}
}

func TestLaunchUsesTheStandardFoldersWhenTheSessionNamesNone(t *testing.T) {
	dir, share := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(share, "applications"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gio"), []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	// the app is only here, so nothing depends on what this computer has installed
	desktop := filepath.Join(share, "applications", "lab-only-app.desktop")
	if err := os.WriteFile(desktop, []byte("[Desktop Entry]\nType=Application\nExec=/bin/true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "nowhere"))
	t.Setenv("XDG_DATA_DIRS", "")
	xdgDataDirs = share
	t.Cleanup(func() { xdgDataDirs = "/usr/local/share:/usr/share" })
	args, ok := launchCommand(model.Application{ID: "lab-only-app"}, model.Variant{Kind: model.ProviderPacman, Package: "lab-only-app"})
	if !ok || len(args) != 3 || args[2] != desktop {
		t.Fatalf("the standard folders were not searched: %v", args)
	}
}
