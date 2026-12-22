package ui

import (
	"image"
	"math"
	"os"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/tokens"
)

// Lithic RowList maps discrete wheel notches to SizeRowListWheelNotch (120dp)
// so a wheel click moves as far as in Settings. See docs/lithic kit/rowlist.go
// mapRowListScroll. A trackpad gets scrollTrackpadGain on top of 1:1, which
// feels slow on a laptop.
const (
	scrollNotchWayland   = 150
	scrollNotchX11       = 10
	scrollNotchTolerance = .5
	scrollTrackpadGain   = 1.5
)

var scrollOnX11 = os.Getenv("WAYLAND_DISPLAY") == ""

// mapScrollDelta converts a Gio scroll delta into list offset pixels using the
// Lithic notch policy. Discrete notches land at SizeRowListWheelNotch dp;
// continuous motion (trackpad) moves scrollTrackpadGain dp per unit. notch says
// which it was.
func mapScrollDelta(delta, pixelsPerDP float32, x11 bool) (moved float32, notch bool) {
	notchSize := float32(scrollNotchWayland)
	if x11 {
		notchSize = scrollNotchX11
	}
	notches := float32(math.Round(float64(delta / notchSize)))
	if notches != 0 && float32(math.Abs(float64(delta-notches*notchSize))) <= scrollNotchTolerance {
		return notches * float32(tokens.SizeRowListWheelNotch) * pixelsPerDP, true
	}
	return delta * pixelsPerDP * scrollTrackpadGain, false
}

// glideTime is how fast a wheel notch is taken: two thirds of what is left go in
// this time.
const glideTime = 45 * time.Millisecond

// glide is what is left of the wheel's travel in a list. A notch is a long way
// to go in one frame, and the eye loses the row it was reading.
type glide struct {
	left float32
	last time.Time
	at   layout.Position // where it left the list
}

// step is how far to go now.
func (g *glide) step(now time.Time) int {
	dt := min(now.Sub(g.last), 34*time.Millisecond)
	g.last = now
	move := g.left * (1 - float32(math.Exp(-float64(dt)/float64(glideTime))))
	if math.Abs(float64(g.left-move)) < 1 {
		move = g.left
	}
	whole := float32(math.Round(float64(move)))
	if whole == 0 && move != 0 {
		whole = float32(math.Copysign(1, float64(move)))
	}
	g.left -= whole
	return int(whole)
}

func (a *App) glideOf(l *layout.List) *glide {
	if a.glides == nil {
		a.glides = map[*layout.List]*glide{}
	}
	g := a.glides[l]
	if g == nil {
		g = new(glide)
		a.glides[l] = g
	}
	return g
}

// samePlace is true while nothing else moved the list.
func samePlace(x, y layout.Position) bool { return x.First == y.First && x.Offset == y.Offset }

// scrollList lays out a vertical list with Lithic-aligned wheel travel. A
// pass-through handler over the list takes the wheel events (its range is
// unbounded, so the list's own gesture gets none) and moves the offset
// itself; presses and clicks pass through to the widgets beneath.
func (a *App) scrollList(gtx layout.Context, l *layout.List, n int, w layout.ListElement) layout.Dimensions {
	if l.Axis == layout.Vertical {
		moved, g := 0, a.glideOf(l)
		if g.left != 0 && !samePlace(g.at, l.Position) {
			g.left = 0 // another page, or a finger on the list
		}
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: l, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}})
			if !ok {
				break
			}
			if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Scroll {
				by, notch := mapScrollDelta(e.Scroll.Y, gtx.Metric.PxPerDp, scrollOnX11)
				if !notch || a.motionReduced() {
					moved += int(math.Round(float64(by)))
					continue
				}
				if g.left == 0 || g.left < 0 != (by < 0) {
					g.left, g.last = 0, gtx.Now.Add(-8*time.Millisecond) // the first frame moves too
				}
				g.left += by
			}
		}
		if moved != 0 {
			g.left = 0
		} else if g.left != 0 {
			moved = g.step(gtx.Now)
		}
		if moved != 0 {
			l.Position.Offset += moved
			l.Position.BeforeEnd = true
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	before := l.Position
	dims := l.Layout(gtx, n, w)
	if l.Axis == layout.Vertical {
		if g := a.glideOf(l); g.left != 0 {
			if ended := g.left > 0 && !l.Position.BeforeEnd || g.left < 0 && l.Position.First == 0 && l.Position.Offset == 0; ended || before.Count == 0 {
				g.left = 0
			}
			g.at = l.Position
		}
		// pass-through: the list's own gesture keeps the wheel and every press
		// and click reaches the widgets underneath
		defer pointer.PassOp{}.Push(gtx.Ops).Pop()
		defer clip.Rect(image.Rectangle{Max: dims.Size}).Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, l)
	}
	return dims
}
