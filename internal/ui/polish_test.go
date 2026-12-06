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

func TestNavigationTreeCollapsesNestedGroups(t *testing.T) {
	a := storefrontFixture(t)
	find := func(id string) (marketNav, bool) {
		for _, r := range a.marketNavigation() {
			if r.id == id {
				return r, true
			}
		}
		return marketNav{}, false
	}
	if r, ok := find(desktopPrefix + "bar"); !ok || r.depth != 1 {
		t.Fatal("bar must be nested under customisation")
	}
	a.toggleNavGroup("more-components")
	if r, ok := find(desktopPrefix + "settings"); !ok || r.depth != 2 {
		t.Fatal("extra category must be nested")
	}
	a.toggleNavGroup("group:custom")
	if _, ok := find(desktopPrefix + "bar"); ok {
		t.Fatal("collapsed group leaked children")
	}
	if _, ok := find(viewBrowse); !ok {
		t.Fatal("collapsing customisation hid software")
	}
	a.toggleNavGroup("group:custom")
	if _, ok := find(desktopPrefix + "settings"); !ok {
		t.Fatal("nested expansion lost")
	}
}

func TestPromotionAutoCycleAndManualReset(t *testing.T) {
	a := storefrontFixture(t)
	old := desktopLook.ReduceMotion
	desktopLook.ReduceMotion = false
	defer func() { desktopLook.ReduceMotion = old }()
	now := time.Unix(100, 0)
	if got := a.advancePromotion(now, 3, true); !got.Equal(now.Add(5 * time.Second)) {
		t.Fatal("incorrect initial deadline")
	}
	a.advancePromotion(now.Add(4*time.Second), 3, true)
	if a.promoIndex != 0 {
		t.Fatal("advanced too early")
	}
	a.advancePromotion(now.Add(5*time.Second), 3, true)
	if a.promoIndex != 1 {
		t.Fatal("did not advance")
	}
	a.selectPromo(2, 3, now.Add(7*time.Second))
	a.advancePromotion(now.Add(10*time.Second), 3, true)
	if a.promoIndex != 2 {
		t.Fatal("manual selection did not reset deadline")
	}
	a.advancePromotion(now.Add(12*time.Second), 3, true)
	if a.promoIndex != 0 {
		t.Fatal("did not wrap")
	}
	a.promoPaused = true
	if !a.advancePromotion(now.Add(time.Minute), 3, true).IsZero() || a.promoIndex != 0 {
		t.Fatal("paused promotion advanced")
	}
	a.promoPaused = false
	a.reducedMotion.Value = true
	if !a.advancePromotion(now.Add(time.Minute), 3, true).IsZero() {
		t.Fatal("reduced motion scheduled autoplay")
	}
}
