package ui

import (
	"image"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
)

var iconEnlarge, iconClose = kit.Icon(symbols.Fullscreen), kit.Icon(symbols.Close)

// A small picture is made larger, but only so far: more is a blur.
const (
	enlargedOnPage = 2
	enlargedAlone  = 3
)

// lightbox is a page's pictures over the whole window, as large as they go.
type lightbox struct {
	open           bool
	of             product // whose pictures, noted while its page is drawn
	fade           anim.Tween
	plate, enlarge kit.Click // on the page
	scrim, off     kit.Click
	previous, next kit.Click
}

// containPicture shows all of a picture, at most times larger than it is.
func containPicture(gtx layout.Context, size image.Point, art paint.ImageOp, times float32) image.Rectangle {
	px := art.Size()
	if px.X <= 0 || px.Y <= 0 {
		return image.Rectangle{}
	}
	scale := min(float32(size.X)/float32(px.X), float32(size.Y)/float32(px.Y), times)
	at := image.Rectangle{Max: image.Pt(int(float32(px.X)*scale+0.5), int(float32(px.Y)*scale+0.5))}
	at = at.Add(size.Sub(at.Max).Div(2))
	defer clip.Rect(at).Push(gtx.Ops).Pop()
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(layout.FPt(at.Min))).Push(gtx.Ops).Pop()
	art.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	return at
}

// shownPicture is picture i of a page: a frame of it while it is a recording
// that plays.
func (a *App) shownPicture(gtx layout.Context, p product, i int) (paint.ImageOp, bool) {
	still, ok := p.picture(i, false)
	if ok && p.film != nil && i == a.galleryIndex {
		if frame, ok := a.playing(gtx, p.film(i)); ok {
			return frame, true
		}
	}
	return still, ok
}

// pictureLayer draws the open picture over the window. Escape and a press
// anywhere put it away, the arrows turn to the next one.
func (a *App) pictureLayer(gtx layout.Context) {
	l := &a.lightbox
	if a.selectedID == "" && a.desktopSelected == "" {
		l.open = false
		l.fade = anim.Tween{}
		a.stopFilm()
		return
	}
	for _, click := range []*kit.Click{&l.scrim, &l.off} {
		if click.Clicked(gtx) {
			l.open = false
		}
	}
	l.fade.Duration, l.fade.Ease = sharedTheme.Spec().Motion.Effects, ease
	l.fade.Set(gtx, choose[float32](l.open, 1, 0))
	shown := choose[float32](l.open, 1, 0)
	if !a.motionReduced() {
		shown = max(0, min(1, l.fade.Value(gtx)))
	}
	if shown == 0 || l.of.pictures == 0 {
		return
	}
	if !l.open {
		gtx = gtx.Disabled()
	}
	defer paint.PushOpacity(gtx.Ops, shown).Pop()
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	i := max(0, min(a.galleryIndex, l.of.pictures-1))
	l.scrim.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(i18n.T("Close the picture")).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		fill(gtx, colors.rail)
		return layout.Dimensions{Size: size}
	})
	margin := image.Pt(gtx.Dp(72), gtx.Dp(56))
	if art, ok := a.shownPicture(gtx, l.of, i); ok {
		moved := op.Offset(margin).Push(gtx.Ops)
		containPicture(gtx, size.Sub(margin.Mul(2)), art, enlargedAlone)
		moved.Pop()
	} else {
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return kit.Working{Active: true, Size: 30}.Layout(gtx, sharedTheme)
		})
	}
	if l.of.pictures > 1 {
		if l.previous.Clicked(gtx) {
			a.setGalleryIndex(a.galleryIndex-1, l.of.pictures, gtx.Now)
			gtx.Execute(op.InvalidateCmd{})
		}
		if l.next.Clicked(gtx) {
			a.setGalleryIndex(a.galleryIndex+1, l.of.pictures, gtx.Now)
			gtx.Execute(op.InvalidateCmd{})
		}
		a.galleryArrow(gtx, size, &l.previous, "collapse", i18n.T("Previous picture"), false)
		a.galleryArrow(gtx, size, &l.next, "expand", i18n.T("Next picture"), true)
	}
	a.plateButton(gtx, image.Pt(size.X-gtx.Dp(52), gtx.Dp(12)), &l.off, kit.IconIn(sharedTheme, iconClose), i18n.T("Close"))
	layout.S.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		words := l.of.name
		if l.of.pictures > 1 {
			words += "  ·  " + i18n.Tf("%d of %d", i+1, l.of.pictures)
		}
		return layout.Inset{Bottom: 18}.Layout(gtx, label(a.theme, 13, words, colors.subtle).Layout)
	})
}

// plateButton is an icon button that lies on a picture.
func (a *App) plateButton(gtx layout.Context, at image.Point, click *kit.Click, icon *widget.Icon, name string) {
	side := gtx.Dp(40)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(side, side))
	click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(name).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		ink := colors.bright
		if lit(gtx, click) {
			ink = colors.accent
		}
		corner := sharedTheme.Spec().Corner.IconButton
		bounds := image.Rectangle{Max: gtx.Constraints.Min}
		kit.FillPart(gtx, sharedTheme, bounds, corner, colors.bg) // whole, or the picture's text runs through it
		kit.StrokePart(gtx, sharedTheme, bounds, corner, colors.line)
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
			return icon.Layout(gtx, ink)
		})
	})
}
