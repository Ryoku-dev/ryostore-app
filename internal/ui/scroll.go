package ui

import (
	"image"
	"math"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

// scrollGain multiplies wheel and trackpad travel: Gio passes a touchpad's
// small deltas through unscaled, which feels slow on a laptop.
const scrollGain = 3

// scrollList lays out a vertical list whose scrolling is scrollGain times
// faster. A pass-through handler over the list takes the wheel events (its
// range is unbounded, so the list's own gesture gets none) and moves the
// offset itself; presses and clicks pass through to the widgets beneath.
func (a *App) scrollList(gtx layout.Context, l *layout.List, n int, w layout.ListElement) layout.Dimensions {
	if l.Axis == layout.Vertical {
		moved := 0
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: l, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}})
			if !ok {
				break
			}
			if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Scroll {
				moved += int(math.Round(float64(e.Scroll.Y) * scrollGain))
			}
		}
		if moved != 0 {
			l.Position.Offset += moved
			l.Position.BeforeEnd = true
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	dims := l.Layout(gtx, n, w)
	if l.Axis == layout.Vertical {
		// pass-through: the list's own gesture keeps the wheel and every press
		// and click reaches the widgets underneath
		defer pointer.PassOp{}.Push(gtx.Ops).Pop()
		defer clip.Rect(image.Rectangle{Max: dims.Size}).Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, l)
	}
	return dims
}
