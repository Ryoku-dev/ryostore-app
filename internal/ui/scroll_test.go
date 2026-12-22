package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

func TestMapScrollDeltaLithicNotch(t *testing.T) {
	// Discrete Wayland notch (~150) → 120dp.
	got, _ := mapScrollDelta(150, 1, false)
	want := float32(tokens.SizeRowListWheelNotch)
	if got != want {
		t.Fatalf("wayland notch = %v, want %v", got, want)
	}
	// Continuous trackpad deltas move scrollTrackpadGain dp per unit.
	if got, _ := mapScrollDelta(10, 1, false); got != 10*scrollTrackpadGain {
		t.Fatalf("trackpad = %v, want %v", got, 10*scrollTrackpadGain)
	}
	if got, _ := mapScrollDelta(10, 1.25, false); got != 12.5*scrollTrackpadGain {
		t.Fatalf("trackpad scaled = %v, want %v", got, 12.5*scrollTrackpadGain)
	}
	// X11 discrete notch is 10 units.
	if got, _ := mapScrollDelta(10, 1, true); got != want {
		t.Fatalf("x11 notch = %v, want %v", got, want)
	}
}

func TestListsClickableAndScrollFast(t *testing.T) {
	a := storefrontFixture(t)
	entries, _ := desktopcatalog.Load()
	a.desktopEntries = entries
	a.view = viewCreators
	a.reducedMotion.Value = true // a notch goes the whole way at once
	var r input.Router
	frame := func() {
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1000, 700)), Source: r.Source()}
		a.creatorPage(gtx)
		r.Frame(&ops)
	}
	frame()
	frame()
	pt := f32.Pt(100, 250)
	r.Queue(pointer.Event{Kind: pointer.Move, Position: pt, Source: pointer.Mouse})
	r.Queue(pointer.Event{Kind: pointer.Press, Position: pt, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary})
	frame()
	r.Queue(pointer.Event{Kind: pointer.Release, Position: pt, Source: pointer.Mouse})
	frame()
	frame()
	if a.creatorSelected == "" {
		t.Fatal("a click on a creator's box did not open their page")
	}
	a.navigate(viewCreators)
	frame()
	frame()
	// Without WAYLAND_DISPLAY (CI) a 10 px step would count as an X11 wheel
	// notch: pin Wayland so the trackpad path is the one measured.
	onX11 := scrollOnX11
	scrollOnX11 = false
	t.Cleanup(func() { scrollOnX11 = onX11 })
	scroll := func(dy float32) int {
		before := a.creatorList.Position
		r.Queue(pointer.Event{Kind: pointer.Scroll, Position: f32.Pt(500, 300), Source: pointer.Mouse, Scroll: f32.Pt(0, dy)})
		frame()
		frame()
		// the distance left to the end counts across rows of any height
		return a.creatorList.Position.OffsetLast - before.OffsetLast
	}
	r.Queue(pointer.Event{Kind: pointer.Move, Position: f32.Pt(500, 300), Source: pointer.Mouse})
	if moved := scroll(10); moved != 10*scrollTrackpadGain {
		t.Fatalf("scrolled %d px for a 10 px trackpad step, want %v", moved, 10*scrollTrackpadGain)
	}
	if moved := scroll(scrollNotchWayland); moved != tokens.SizeRowListWheelNotch {
		t.Fatalf("scrolled %d px for one wheel notch, want %d", moved, tokens.SizeRowListWheelNotch)
	}
}

// A notch goes the whole way, over some frames, and not on into another page.
func TestAWheelNotchGlides(t *testing.T) {
	a := &App{}
	onX11 := scrollOnX11
	scrollOnX11 = false
	t.Cleanup(func() { scrollOnX11 = onX11 })
	l := &layout.List{Axis: layout.Vertical}
	var r input.Router
	now := time.Now()
	frame := func() int {
		var ops op.Ops
		now = now.Add(6 * time.Millisecond)
		gtx := layout.Context{Ops: &ops, Now: now, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(400, 400)), Source: r.Source()}
		a.scrollList(gtx, l, 100, func(gtx layout.Context, i int) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(400, 50)}
		})
		r.Frame(&ops)
		return l.Position.First*50 + l.Position.Offset
	}
	notch := func(dy float32) {
		r.Queue(pointer.Event{Kind: pointer.Scroll, Position: f32.Pt(200, 200), Source: pointer.Mouse, Scroll: f32.Pt(0, dy)})
	}
	frame()
	notch(scrollNotchWayland)
	first := frame()
	if first <= 0 || first > 60 {
		t.Errorf("the first frame went %d of 120", first)
	}
	at := first
	for range 60 {
		next := frame()
		if next < at {
			t.Fatalf("it went back from %d to %d", at, next)
		}
		at = next
	}
	if at != 120 {
		t.Errorf("a notch went %d, not 120", at)
	}
	notch(scrollNotchWayland)
	frame()
	l.Position = layout.Position{}
	for range 5 {
		at = frame()
	}
	if at != 0 {
		t.Errorf("the new page is %d down", at)
	}
	notch(-scrollNotchWayland)
	for range 30 {
		frame()
	}
	if g := a.glideOf(l); g.left != 0 {
		t.Errorf("%v left at the top, so it draws for ever", g.left)
	}
	a.reducedMotion.Value = true
	notch(scrollNotchWayland)
	if at = frame(); at != 120 {
		t.Errorf("without motion it went %d at once, not 120", at)
	}
}
