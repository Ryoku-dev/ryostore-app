package ui

import (
	"context"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	lithicpalette "github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
)

// desktopFiles points the look at a scratch desktop: shell.json and
// matugen.json under the config directory and the wallpaper's colors.json under
// the cache directory. It puts the real look back when the test ends.
type desktopFiles struct{ config, cache string }

func newDesktopFiles(t *testing.T) desktopFiles {
	t.Helper()
	dir := t.TempDir()
	files := desktopFiles{config: filepath.Join(dir, "config"), cache: filepath.Join(dir, "cache")}
	t.Setenv("XDG_CONFIG_HOME", files.config)
	t.Setenv("XDG_CACHE_HOME", files.cache)
	t.Setenv("LITHIC_MODE", "")
	t.Setenv("LITHIC_DESIGN", "")
	t.Setenv("LITHIC_PALETTE_JSON", "")
	for _, d := range []string{filepath.Join(files.config, "ryoku"), filepath.Join(files.cache, "ryoku")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	look, theme, palette := desktopLook, sharedTheme, colors
	t.Cleanup(func() { desktopLook, sharedTheme, colors = look, theme, palette })
	return files
}

func (f desktopFiles) write(t *testing.T, name, body string) {
	t.Helper()
	path := filepath.Join(f.config, "ryoku", name)
	if name == "colors.json" {
		path = filepath.Join(f.cache, "ryoku", name)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// wear reads the scratch desktop and makes it the look in use, as a change the
// watcher found would.
func (f desktopFiles) wear() lithicpalette.Desktop {
	d := lithicpalette.ReadDesktop()
	applyDesktop(d)
	return d
}

const blueWallpaper = `{"surface":"#16202a","primary":"#90caff","onSurface":"#e0e6ee","surfaceContainer":"#26323a","onPrimary":"#00325a"}`

func TestRyokuColoursShowNothingOfTheWallpaper(t *testing.T) {
	f := newDesktopFiles(t)
	f.write(t, "colors.json", blueWallpaper)
	f.write(t, "shell.json", `{"theme":{"colours":"ryoku","design":"lithic"}}`)
	d := f.wear()
	if d.Colours != lithicpalette.Ryoku || d.Palette.Source != "signature" {
		t.Fatalf("Ryoku's colours read as %v from %q", d.Colours, d.Palette.Source)
	}
	if colors.bg == hex(0x16202a) || colors.accent == hex(0x90caff) || colors.surface2 == hex(0x26323a) {
		t.Fatal("the wallpaper's palette showed through on Ryoku's colours")
	}
}

func TestChangingTheColoursChangesWhatTheWindowWears(t *testing.T) {
	f := newDesktopFiles(t)
	f.write(t, "colors.json", blueWallpaper)
	f.write(t, "shell.json", `{"theme":{"colours":"ryoku","design":"lithic"}}`)
	f.wear()
	ryoku := colors
	f.write(t, "shell.json", `{"theme":{"colours":"wallpaper","design":"lithic"}}`)
	d := f.wear()
	if d.Colours != lithicpalette.Wallpaper || d.Palette.Source == "signature" {
		t.Fatalf("wallpaper colours read as %v from %q", d.Colours, d.Palette.Source)
	}
	if colors.bg == ryoku.bg || colors.accent == ryoku.accent {
		t.Fatal("switching to the wallpaper's colours changed nothing")
	}
	f.write(t, "shell.json", `{"theme":{"colours":"ryoku","design":"lithic"}}`)
	f.wear()
	if colors != ryoku {
		t.Fatal("switching back to Ryoku's colours did not bring back the same look")
	}
}

func TestLightOrDarkFollowsTheDesktop(t *testing.T) {
	f := newDesktopFiles(t)
	f.write(t, "shell.json", `{"theme":{"colours":"ryoku"}}`)
	for mode, light := range map[string]bool{"light": true, "dark": false} {
		f.write(t, "matugen.json", `{"mode":"`+mode+`"}`)
		f.wear()
		if got := relativeLuminance(colors.bg) > 0.45; got != light {
			t.Fatalf("mode %q: the window is light=%v", mode, got)
		}
	}
}

func TestTheDesignChangesTheShapesAndNotTheColours(t *testing.T) {
	f := newDesktopFiles(t)
	f.write(t, "colors.json", blueWallpaper)
	var accents []color.NRGBA
	for _, name := range []string{"lithic", "material", "adwaita", "fluent"} {
		f.write(t, "shell.json", `{"theme":{"colours":"ryoku","design":"`+name+`"}}`)
		d := f.wear()
		if d.Design.String() != name || sharedTheme.Design != d.Design {
			t.Fatalf("design %q was not applied to the shared theme", name)
		}
		accents = append(accents, colors.accent)
	}
	for _, accent := range accents[1:] {
		if accent != accents[0] {
			t.Fatalf("the accent moved with the design: %v", accents)
		}
	}
}

func TestEveryLookIsReadable(t *testing.T) {
	f := newDesktopFiles(t)
	f.write(t, "colors.json", blueWallpaper)
	for _, name := range []string{"lithic", "material", "adwaita", "fluent"} {
		for _, source := range []string{"ryoku", "wallpaper"} {
			for _, mode := range []string{"dark", "light"} {
				f.write(t, "shell.json", `{"theme":{"colours":"`+source+`","design":"`+name+`","contrast":"high"}}`)
				f.write(t, "matugen.json", `{"mode":"`+mode+`"}`)
				f.write(t, "colors.json", blueWallpaper)
				f.wear()
				if contrastRatio(colors.bright, colors.bg) < 7 || contrastRatio(colors.subtle, colors.bg) < 4.5 {
					t.Fatalf("%s %s %s: ink is hard to read", name, source, mode)
				}
			}
		}
	}
}

func TestALookTheWatcherFoundReachesTheTheme(t *testing.T) {
	f := newDesktopFiles(t)
	f.write(t, "shell.json", `{"theme":{"colours":"ryoku"}}`)
	f.write(t, "matugen.json", `{"mode":"dark"}`)
	applyDesktop(lithicpalette.ReadDesktop())
	a := &App{theme: newTheme()}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go a.watchTheme(ctx)
	time.Sleep(300 * time.Millisecond)
	f.write(t, "matugen.json", `{"mode":"light"}`)
	deadline := time.Now().Add(5 * time.Second)
	for a.pendingLook.Load() == nil {
		if time.Now().After(deadline) {
			t.Fatal("a change to matugen.json never reached the window")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if relativeLuminance(colors.bg) > 0.45 {
		t.Fatal("the look changed before the window's goroutine applied it")
	}
	a.refreshTheme()
	if relativeLuminance(colors.bg) <= 0.45 || a.pendingLook.Load() != nil {
		t.Fatal("the window did not take the look it was handed")
	}
}
