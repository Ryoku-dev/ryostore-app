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
// faster. The handler sits over the list, so it takes the wheel events the
// list's own gesture would have taken, and moves the list's offset itself.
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
		defer clip.Rect(image.Rectangle{Max: dims.Size}).Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, l)
	}
	return dims
}
