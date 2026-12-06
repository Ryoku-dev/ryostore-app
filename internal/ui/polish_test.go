package ui

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/Ryoku-dev/ryomarket/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryomarket/internal/model"
	"github.com/Ryoku-dev/ryomarket/internal/state"
)

func TestSetupBranches(t *testing.T) {
	for _, tc := range []struct {
		d                 model.Distro
		custom, apps, nix bool
	}{
		{model.DistroNixOS, true, true, true},
		{model.DistroNixOS, false, true, true},
		{model.DistroNixOS, true, false, false},
		{model.DistroNixOS, false, false, false},
		{model.DistroArch, true, true, false},
	} {
		t.Run(string(tc.d)+choose(tc.custom, "-custom", "")+choose(tc.apps, "-apps", ""), func(t *testing.T) {
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			t.Setenv("PATH", t.TempDir())
			st, err := state.Open()
			if err != nil {
				t.Fatal(err)
			}
			a := &App{state: st, welcome: true, view: viewWelcome}
			a.host.Distro = tc.d
			a.selected = tc.d
			a.loadSetupChoices()
			a.setupChoice(tc.custom)
			if a.welcomeStep != 1 {
				t.Fatal("wrong second step")
			}
			a.setupChoice(tc.apps)
			if tc.d != model.DistroNixOS && tc.apps {
				if a.welcomeStep != 2 || !a.welcome {
					t.Fatal("missing optional Nix step")
				}
				a.setupChoice(false)
			}
			saved, err := state.Open()
			if err != nil {
				t.Fatal(err)
			}
			c := saved.Data.Sources
			if c == nil || c.Customisations != tc.custom || c.Flatpak != tc.apps || c.Nix != tc.nix || c.Apps != (tc.nix && tc.d == model.DistroNixOS) {
				t.Fatalf("incorrect choices: %+v", c)
			}
			custom, software := false, false
			for _, row := range a.marketNavigation() {
				if row.id == desktopPrefix+"all" {
					custom = true
				}
				if row.id == viewBrowse {
					software = true
				}
			}
			if custom != tc.custom || software != tc.apps {
				t.Fatal("disabled section still visible")
			}
			if !tc.nix && a.providerEnabled(model.ProviderNixProfile) {
				t.Fatal("Nix provider remained enabled")
			}
			if a.providerEnabled(model.ProviderAppImage) {
				t.Fatal("unrequested provider exposed")
			}
		})
	}
}

func TestMatugenDefaultOverridesSignature(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	wall, shell, _ := themePaths()
	for _, p := range []string{wall, shell} {
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(wall, []byte(`{"surface":"#16202a","primary":"#90caff","onSurface":"#ffffff","surfaceContainer":"#26323a"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shell, []byte(`{"theme":{"colours":"ryoku"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	original, look, theme, preview := colors, desktopLook, sharedTheme, wallpaperPreview
	defer func() { colors, desktopLook, sharedTheme, wallpaperPreview = original, look, theme, preview }()
	p := marketPalette(state.Appearance{})
	if p.bg != hex(0x16202a) || p.accent != hex(0x90caff) || p.surface2 != hex(0x26323a) {
		t.Fatal("Matugen was ignored")
	}
}

func TestPromotionalBannerFits(t *testing.T) {
	a := storefrontFixture(t)
	a.desktopEntries, _ = desktopcatalog.Load()
	for _, width := range []int{460, 680, 1080} {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, 650)}}
		d := a.promotionalBanner(gtx)
		if d.Size.X != width || d.Size.Y > 440 {
			t.Fatalf("banner at %d: %v", width, d.Size)
		}
	}
	for _, c := range desktopcatalog.Categories {
		if navigationIcons[desktopPrefix+c.ID] == nil {
			t.Fatalf("missing category icon %s", c.ID)
		}
	}
}
