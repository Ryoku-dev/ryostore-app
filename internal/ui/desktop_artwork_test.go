package ui

import (
	"testing"

	"github.com/Ryoku-dev/ryostore-attempt-3/internal/desktopcatalog"
)

func TestDesktopArtworkCacheSeparatesDifferentGalleries(t *testing.T) {
	entries, err := desktopcatalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	var desktop, bar, widgets desktopcatalog.Entry
	for _, e := range entries {
		if e.Release.ID != "glasspane" {
			continue
		}
		switch e.Category {
		case "subshells":
			desktop = e
		case "bar":
			bar = e
		case "desktopWidgets":
			widgets = e
		}
	}
	if desktop.Release.ID == "" || bar.Release.ID == "" || widgets.Release.ID == "" {
		t.Fatal("missing Glasspane entries")
	}
	if desktopArtworkID(desktop) == desktopArtworkID(bar) {
		t.Fatal("bar and desktop must not share different screenshots")
	}
	if desktopArtworkID(desktop) == desktopArtworkID(widgets) {
		t.Fatal("widget and desktop galleries must have separate cache keys")
	}
	duplicate := desktop
	duplicate.Part = ""
	if desktopArtworkID(desktop) != desktopArtworkID(duplicate) {
		t.Fatal("identical galleries should share their decoded artwork")
	}
}
