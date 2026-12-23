package ui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// ease is the style's own curve; Lithic moves on its big spring, held at the end
// so a colour or an opacity on it never overshoots.
func ease(t float32) float32 {
	motion := &sharedTheme.Spec().Motion
	if engraved() {
		return min(1, anim.Bezier(motion.CurveMove, t))
	}
	return anim.Bezier(motion.Curve, t)
}

// lit reports whether the pointer or the keyboard is on click.
func lit(gtx layout.Context, click *kit.Click) bool {
	return click.Hovered() || gtx.Focused(&click.Clickable)
}

// cardLift is how a Lithic card answers the pointer: it comes up off the page
// and its edge lights near the pointer.
type cardLift struct {
	kit.Lift
	kit.EdgeLight
}

// hoverLift answers the pointer on a card that is one button. Lithic raises the
// card; the other styles wash it and ring it, and it stays where it is.
func (a *App) hoverLift(gtx layout.Context, id string, click *kit.Click, content layout.Widget) layout.Dimensions {
	if click != nil && !engraved() {
		if a.cardPlanes == nil {
			a.cardPlanes = map[string]*kit.PressPlane{}
		}
		plane := a.cardPlanes[id]
		if plane == nil {
			plane = new(kit.PressPlane)
			a.cardPlanes[id] = plane
		}
		dims := content(gtx)
		bounds, corner := image.Rectangle{Max: dims.Size}, sharedTheme.Spec().Corner.Card
		// over the content, so a card that is all picture answers too
		plane.Wash(gtx, sharedTheme, click, bounds, corner, false)
		// the button clips what it holds, so the ring lies on the card's edge
		size := sharedTheme.Spec().Size
		plane.Ring(gtx, sharedTheme, click, bounds.Inset(gtx.Dp(unit.Dp(size.FocusRingGap+size.FocusRingWidth))), corner)
		return dims
	}
	if click == nil || a.motionReduced() {
		return content(gtx)
	}
	if a.cardLifts == nil {
		a.cardLifts = map[string]*cardLift{}
	}
	card := a.cardLifts[id]
	if card == nil {
		card = new(cardLift)
		a.cardLifts[id] = card
	}
	return layout.Inset{Top: unit.Dp(sharedTheme.Spec().Size.Lift)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return card.Lift.Layout(gtx, sharedTheme, lit(gtx, click), click.Pressed(), color.NRGBA{}, func(gtx layout.Context, _ float32) layout.Dimensions {
			dims := content(gtx)
			card.EdgeLight.Layout(gtx, sharedTheme, image.Rectangle{Max: dims.Size}, sharedTheme.Spec().Corner.Card)
			return dims
		})
	})
}

func (a *App) setGalleryIndex(next, count int, now time.Time) {
	if count <= 0 {
		return
	}
	wrapped := (next%count + count) % count
	if wrapped == a.galleryIndex {
		return
	}
	dir := 1
	if next < a.galleryIndex {
		dir = -1
	}
	a.galleryFrom = a.galleryIndex
	a.galleryDir = dir
	a.galleryIndex = wrapped
	a.galleryMotionStart = now
	if a.motionReduced() {
		a.galleryMotionStart = time.Time{}
	}
}

func (a *App) gallerySlide(gtx layout.Context, from, to layout.Widget) layout.Dimensions {
	if a.motionReduced() || a.galleryMotionStart.IsZero() {
		return to(gtx)
	}
	progress := float32(gtx.Now.Sub(a.galleryMotionStart)) / float32(sharedTheme.Spec().Motion.Spatial)
	if progress >= 1 {
		a.galleryMotionStart = time.Time{}
		return to(gtx)
	}
	progress = max(0, progress)
	v := ease(progress)
	dir := a.galleryDir
	if dir == 0 {
		dir = 1
	}
	shift := gtx.Dp(28)
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()

	// Outgoing slide
	if from != nil {
		outX := -dir * int(float32(shift)*v)
		func() {
			defer paint.PushOpacity(gtx.Ops, 1-v).Pop()
			defer op.Offset(image.Pt(outX, 0)).Push(gtx.Ops).Pop()
			from(gtx)
		}()
	}

	// Incoming slide
	inX := dir * int(float32(shift)*(1-v))
	var dims layout.Dimensions
	func() {
		defer paint.PushOpacity(gtx.Ops, v).Pop()
		defer op.Offset(image.Pt(inX, 0)).Push(gtx.Ops).Pop()
		dims = to(gtx)
	}()
	gtx.Execute(op.InvalidateCmd{})
	return dims
}

func (a *App) staggerReveal(gtx layout.Context, start time.Time, order int, fromX, fromY unit.Dp, duration, stagger time.Duration, content layout.Widget) layout.Dimensions {
	if a.motionReduced() || start.IsZero() || order < 0 || order > 8 || duration <= 0 {
		return content(gtx)
	}
	if !engraved() {
		// the page moves as one; only Lithic lays its cards down in turn
		order, duration = 0, sharedTheme.Spec().Motion.Spatial
	}
	begin := start.Add(time.Duration(order) * stagger)
	if gtx.Now.Before(begin) {
		defer paint.PushOpacity(gtx.Ops, 0).Pop()
		gtx.Execute(op.InvalidateCmd{At: begin})
		return content(gtx)
	}
	progress := float32(gtx.Now.Sub(begin)) / float32(duration)
	if progress >= 1 {
		return content(gtx)
	}
	v := ease(progress)
	opVal := anim.EaseOutCubic(progress)
	dx := int(float32(gtx.Dp(fromX)) * (1 - v))
	dy := int(float32(gtx.Dp(fromY)) * (1 - v))
	defer paint.PushOpacity(gtx.Ops, opVal).Pop()
	defer op.Offset(image.Pt(dx, dy)).Push(gtx.Ops).Pop()
	gtx.Execute(op.InvalidateCmd{})
	return content(gtx)
}

// tabReveal brings in what a filter leaves from the side its tab lies on. It
// moves as one and starts half shown, so the page never goes blank between two
// tabs.
func (a *App) tabReveal(gtx layout.Context, content layout.Widget) layout.Dimensions {
	progress := float32(gtx.Now.Sub(a.tabStart)) / float32(sharedTheme.Spec().Motion.Spatial)
	if a.motionReduced() || a.tabStart.IsZero() || progress >= 1 {
		return content(gtx)
	}
	v := ease(max(0, progress))
	defer paint.PushOpacity(gtx.Ops, 0.5+0.5*min(1, v)).Pop()
	defer op.Offset(image.Pt(int(float32(a.tabDir*gtx.Dp(22))*(1-v)), 0)).Push(gtx.Ops).Pop()
	gtx.Execute(op.InvalidateCmd{})
	return content(gtx)
}
