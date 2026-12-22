package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// drawn is what a widget looks like, and how many of its pixels are not bg.
func drawn(t *testing.T, size image.Point, w layout.Widget) (*image.RGBA, int) {
	t.Helper()
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skip(err)
	}
	defer win.Release()
	var ops op.Ops
	w(layout.Context{Ops: &ops, Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(size)})
	if err := win.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	inked, bg := 0, img.RGBAAt(2, 2)
	for y := range size.Y {
		for x := range size.X {
			if img.RGBAAt(x, y) != bg {
				inked++
			}
		}
	}
	return img, inked
}

// shot keeps a picture for people to look at when SHOTS names a folder.
func shot(t *testing.T, name string, img image.Image) {
	t.Helper()
	dir := os.Getenv("SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// The splash fills in, and is whole from the start for those who want no motion.
func TestTheSplashFillsIn(t *testing.T) {
	th := newTheme()
	last := -1
	for _, at := range []time.Duration{0, splashIn / 3, splashIn * 2 / 3, splashIn} {
		img, inked := drawn(t, image.Pt(420, 300), func(gtx layout.Context) layout.Dimensions {
			drawSplash(gtx, th, at)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		shot(t, "splash-"+at.String(), img)
		if inked <= last {
			t.Errorf("at %v it shows no more than before: %d after %d", at, inked, last)
		}
		last = inked
	}
	if _, still := drawn(t, image.Pt(420, 300), func(gtx layout.Context) layout.Dimensions {
		drawSplash(gtx, th, -1)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}); still < last*8/10 {
		t.Errorf("without motion only %d of %d shows", still, last)
	}
}
