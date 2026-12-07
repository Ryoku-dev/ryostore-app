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
	"gioui.org/widget"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
)

type hoverState struct{}

func (a *App) hoverProgress(gtx layout.Context, id string, active bool) float32 {
	if a.motionReduced() {
		if active {
			return 1
		}
		return 0
	}
	if a.cardHoverMotion == nil {
		a.cardHoverMotion = map[string]*anim.Tween{}
	}
	tw := a.cardHoverMotion[id]
	if tw == nil {
		tw = &anim.Tween{Duration: 180 * time.Millisecond, Ease: anim.EaseChisel}
		a.cardHoverMotion[id] = tw
	}
	target := float32(0)
	if active {
		target = 1
	}
	tw.Set(gtx, target)
	return tw.Value(gtx)
}

func (a *App) hoverLift(gtx layout.Context, id string, click *widget.Clickable, content layout.Widget) layout.Dimensions {
	if click == nil || a.motionReduced() {
		return content(gtx)
	}
	liftDP := unit.Dp(3)
	if a.view == viewDiscover {
		liftDP = 10
	}
	p := a.hoverProgress(gtx, id, click.Hovered() || gtx.Focused(click))
	lift := int(float32(gtx.Dp(liftDP))*p + 0.5)
	return layout.Inset{Top: liftDP}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		defer op.Offset(image.Pt(0, -lift)).Push(gtx.Ops).Pop()
		return content(gtx)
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
	progress := float32(gtx.Now.Sub(a.galleryMotionStart)) / float32(280*time.Millisecond)
	if progress >= 1 {
		a.galleryMotionStart = time.Time{}
		return to(gtx)
	}
	progress = max(0, progress)
	v := anim.EaseChisel(progress)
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

func drawActivityShimmer(gtx layout.Context, width int, ink color.NRGBA) layout.Dimensions {
	if width <= 0 {
		return layout.Dimensions{}
	}
	h := max(2, gtx.Dp(2))
	if anim.Reduced() {
		paint.FillShape(gtx.Ops, withAlpha(ink, 140), clip.Rect(image.Rect(0, 0, width, h)).Op())
		return layout.Dimensions{Size: image.Pt(width, h)}
	}
	phase := anim.Phase(gtx, 1400*time.Millisecond)
	barW := max(gtx.Dp(32), width*28/100)
	x0 := int(float32(width+barW)*phase) - barW
	x1 := min(width, x0+barW)
	x0 = max(0, x0)
	paint.FillShape(gtx.Ops, withAlpha(ink, 28), clip.Rect(image.Rect(0, 0, width, h)).Op())
	if x1 > x0 {
		paint.FillShape(gtx.Ops, ink, clip.Rect(image.Rect(x0, 0, x1, h)).Op())
	}
	return layout.Dimensions{Size: image.Pt(width, h)}
}

func (a *App) staggerReveal(gtx layout.Context, start time.Time, order int, fromX, fromY unit.Dp, duration, stagger time.Duration, content layout.Widget) layout.Dimensions {
	if a.motionReduced() || start.IsZero() || order < 0 || order > 8 || duration <= 0 {
		return content(gtx)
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
	v := anim.EaseChisel(progress)
	opVal := anim.EaseOutCubic(progress)
	dx := int(float32(gtx.Dp(fromX)) * (1 - v))
	dy := int(float32(gtx.Dp(fromY)) * (1 - v))
	defer paint.PushOpacity(gtx.Ops, opVal).Pop()
	defer op.Offset(image.Pt(dx, dy)).Push(gtx.Ops).Pop()
	gtx.Execute(op.InvalidateCmd{})
	return content(gtx)
}

func (a *App) apertureReveal(gtx layout.Context, start time.Time, content layout.Widget) (layout.Dimensions, float32) {
	if a.motionReduced() || start.IsZero() {
		return content(gtx), 1
	}
	progress := float32(gtx.Now.Sub(start)) / float32(360*time.Millisecond)
	if progress >= 1 {
		return content(gtx), 1
	}
	progress = max(0, progress)
	v := anim.EaseChisel(progress)
	opVal := anim.EaseOutCubic(progress)
	dy := int(float32(gtx.Dp(10)) * (1 - v))

	rec := op.Record(gtx.Ops)
	dims := content(gtx)
	call := rec.Stop()

	insetY := int(float32(dims.Size.Y) * 0.08 * (1 - v))
	bounds := image.Rect(0, insetY, dims.Size.X, max(insetY, dims.Size.Y-insetY))
	defer clip.Rect(bounds).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, opVal).Pop()
	defer op.Offset(image.Pt(0, dy)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	gtx.Execute(op.InvalidateCmd{})
	return dims, v
}

func drawAnimatedCornerTicks(gtx layout.Context, size image.Point, ink color.NRGBA, progress float32) {
	if size.X <= 0 || size.Y <= 0 || progress <= 0.01 {
		return
	}
	if progress >= 0.999 {
		drawCornerTicks(gtx, size, ink)
		return
	}
	ink.A = uint8(float32(ink.A) * progress)
	inset := int(float32(gtx.Dp(12)) * (1 - progress))
	inner := image.Pt(max(0, size.X-inset*2), max(0, size.Y-inset*2))
	off := op.Offset(image.Pt(inset, inset)).Push(gtx.Ops)
	drawCornerTicks(gtx, inner, ink)
	off.Pop()
}

func (a *App) headerRuleProgress(gtx layout.Context, start time.Time) float32 {
	if a.motionReduced() || start.IsZero() {
		return 1
	}
	progress := float32(gtx.Now.Sub(start)) / float32(320*time.Millisecond)
	if progress >= 1 {
		return 1
	}
	progress = max(0, progress)
	gtx.Execute(op.InvalidateCmd{})
	return anim.EaseChisel(progress)
}
