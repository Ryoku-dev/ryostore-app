package ui

import (
	"image"
	"slices"
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

func TestProductIconAssets(t *testing.T) {
	a := storefrontFixture(t)
	for _, item := range a.officialShowcaseApps() {
		a.loadIcon(item)
		icon, ok := a.artwork(item.ID)
		if !ok || icon.Size() != image.Pt(256, 256) {
			t.Fatalf("missing product icon for %s: %v", item.ID, icon.Size())
		}
	}
}

func TestRyoManagerIsDiscoverable(t *testing.T) {
	a := treeFixture(t)
	a.navigate(viewBrowse)
	a.source = "nix-flake"
	a.ensureDiscoverCache()
	const id = "ryoku:ryomanager"
	if bundledApp(id) {
		t.Error("RyoManager is independently installable, not bundled")
	}
	isManager := func(item model.Application) bool { return item.ID == id }
	if !slices.ContainsFunc(a.discoverApps, isManager) {
		t.Error("RyoManager missing from Ryoku applications")
	}
	if !slices.ContainsFunc(a.search("RyoManager").apps, isManager) {
		t.Error("RyoManager missing from search")
	}
}

func TestRyoManagerListingScreenshots(t *testing.T) {
	a := storefrontFixture(t)
	id := "ryoku:ryomanager"
	a.loadLocalPreview(id)
	if got := a.screenshotIndices(id); len(got) != 3 {
		t.Fatalf("expected three RyoManager screenshots, got %v", got)
	}
	for i, size := range []image.Point{{1475, 1000}, {1473, 999}, {1476, 1002}} {
		shot, ok := a.screenshot(id, i)
		if !ok || shot.Size() != size {
			t.Fatalf("RyoManager source %d: got %v, want %v", i, shot.Size(), size)
		}
	}
}
