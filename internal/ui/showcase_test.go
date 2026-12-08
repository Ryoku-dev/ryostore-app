package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
)

func TestListingHeroResponsiveFit(t *testing.T) {
	a := storefrontFixture(t)
	for _, width := range []int{320, 640, 1100, 1600, 2400} {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(width, 900)}}
		d := a.listingHero(gtx, "test", "Glasspane", "aethctl", "v1.0", 4, func(ctx layout.Context, i int, fit widget.Fit) layout.Dimensions {
			if fit != widget.Fill {
				t.Fatalf("expected edge-to-edge fill at %d: %v", width, fit)
			}
			return layout.Dimensions{Size: ctx.Constraints.Min}
		})
		if d.Size != image.Pt(width, (width*9+8)/16) {
			t.Fatalf("incorrect 16:9 hero: %v", d.Size)
		}
		for _, count := range []int{2, 4, 8, 12} {
			d := a.heroCarousel(gtx, "test", width, count, colors.bright)
			if d.Size != image.Pt(heroCarouselWidth(gtx, width, count), 48) {
				t.Fatalf("incorrect carousel size: %v", d.Size)
			}
		}
	}
}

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
