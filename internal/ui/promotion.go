package ui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/Ryoku-dev/ryomarket/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryomarket/internal/model"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

type promotion struct {
	title, description, kicker, action, id string
	desktop                                *desktopcatalog.Entry
	app                                    *model.Application
}

func (a *App) promotions() []promotion {
	var out []promotion
	if a.sourceChoices().Customisations {
		for _, id := range []string{"arcane", "tansu", "iris", "chroma"} {
			for _, e := range a.desktopEntries {
				if e.Part != "" || e.Release.ID != id || len(e.Artwork()) == 0 {
					continue
				}
				out = append(out, promotion{title: e.Name, description: e.Release.Summary, kicker: "FEATURED COLLECTION", action: "Explore collection", id: "desktop:" + id, desktop: &e})
				break
			}
		}
	}
	if a.sourceChoices().Apps {
		for _, item := range a.curatedApps([]string{"ryoku:ryotunes", "ryoku:ryomanager"}) {
			out = append(out, promotion{title: item.Name, description: item.Summary, kicker: "FROM RYOKU", action: "View application", id: item.ID, app: &item})
		}
	}
	if len(out) == 0 && a.softwareEnabled() {
		out = append(out, promotion{title: "Find your next favourite.", description: "Explore the software available from your enabled sources.", kicker: "SOFTWARE", action: "Browse applications"})
	}
	return out
}

func (a *App) selectPromo(index, n int, now time.Time) {
	if n == 0 {
		return
	}
	index = (index + n) % n
	if index == a.promoIndex {
		return
	}
	a.promoFrom = a.promoIndex
	a.promoIndex = index
	a.promoStart = now
	if a.motionReduced() {
		a.promoStart = time.Time{}
	}
}

func gradient(gtx layout.Context, from, to f32.Point, c1, c2 color.NRGBA) {
	paint.LinearGradientOp{Stop1: from, Stop2: to, Color1: c1, Color2: c2}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func (a *App) promotionArt(gtx layout.Context, p promotion) layout.Dimensions {
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	if p.desktop != nil {
		urls := p.desktop.Artwork()
		if len(urls) > 0 && a.win != nil {
			a.loadImageAsset(p.id, "screenshot", 0, []string{urls[0]})
		}
	} else if p.app != nil {
		a.loadLocalPreview(p.id)
	}
	if art, ok := a.screenshot(p.id, 0); ok {
		return widget.Image{Src: art, Fit: widget.Cover, Position: layout.Center}.Layout(gtx)
	}
	fill(gtx, colors.surface2)
	return layout.Dimensions{Size: size}
}

func (a *App) promotionalBanner(gtx layout.Context) layout.Dimensions {
	items := a.promotions()
	if len(items) == 0 {
		return layout.Dimensions{}
	}
	a.promoIndex %= len(items)
	if a.promoPrev.Clicked(gtx) {
		a.selectPromo(a.promoIndex-1, len(items), gtx.Now)
	}
	if a.promoNext.Clicked(gtx) {
		a.selectPromo(a.promoIndex+1, len(items), gtx.Now)
	}
	if a.promoDots == nil {
		a.promoDots = map[int]*widget.Clickable{}
	}
	for i := range items {
		if a.promoDots[i] == nil {
			a.promoDots[i] = new(widget.Clickable)
		}
		if a.promoDots[i].Clicked(gtx) {
			a.selectPromo(i, len(items), gtx.Now)
		}
	}
	p := items[a.promoIndex]
	if a.promoOpen.Clicked(gtx) {
		if p.desktop != nil {
			a.navigate(desktopPrefix + "subshells")
			a.desktopSelected = p.desktop.ID()
			a.galleryIndex = 0
		} else if p.app != nil {
			a.openDetail(*p.app)
		} else {
			a.navigate(viewBrowse)
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			width := gtx.Constraints.Max.X
			height := min(gtx.Dp(340), max(gtx.Dp(280), width*35/100))
			size := image.Pt(width, min(height, gtx.Constraints.Max.Y))
			gtx.Constraints = layout.Exact(size)
			cut := min(gtx.Dp(8), min(size.X, size.Y)/2)
			defer artClip(gtx, size).Push(gtx.Ops).Pop()
			fill(gtx, colors.surface2)
			// One continuous artwork plane with a palette-derived glow and text scrim.
			paintArt := func(gtx layout.Context, item promotion) {
				gtx.Constraints = layout.Exact(size)
				a.promotionArt(gtx, item)
			}
			fade := float32(1)
			if !a.promoStart.IsZero() && !a.motionReduced() {
				t := float32(gtx.Now.Sub(a.promoStart)) / float32(320*time.Millisecond)
				if t >= 1 {
					a.promoStart = time.Time{}
				} else {
					fade = anim.EaseChisel(max(0, t))
					paintArt(gtx, items[a.promoFrom%len(items)])
					gtx.Execute(op.InvalidateCmd{})
				}
			}
			func() { defer paint.PushOpacity(gtx.Ops, fade).Pop(); paintArt(gtx, p) }()
			// A tinted left plane fades into the artwork instead of letterboxing it.
			base := blendColor(colors.surface2, colors.accent, 0.14)
			gradient(gtx, f32.Pt(float32(size.X)*0.25, 0), f32.Pt(float32(size.X)*0.78, 0), base, withAlpha(base, 0))
			gradient(gtx, f32.Pt(0, float32(size.Y)), f32.Pt(0, float32(size.Y)*0.35), withAlpha(colors.bg, 150), withAlpha(colors.bg, 0))
			kit.Stroke(gtx, sharedTheme, image.Rectangle{Max: size}, cut, gtx.Dp(1), colors.line)
			textWidth := min(size.X-gtx.Dp(32), max(gtx.Dp(240), size.X*48/100))
			textGTX := gtx
			textGTX.Constraints = layout.Constraints{Max: image.Pt(textWidth, size.Y), Min: image.Pt(textWidth, 0)}
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				textGTX.Ops = gtx.Ops
				return layout.Inset{Left: 28, Right: 12, Top: 12, Bottom: 12}.Layout(textGTX, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(label(a.theme, 11, p.kicker, colors.accent).Layout),
						layout.Rigid(layout.Spacer{Height: 12}.Layout),
						layout.Rigid(heading(a.theme, 36, p.title, colors.bright).Layout),
						layout.Rigid(layout.Spacer{Height: 12}.Layout),
						layout.Rigid(label(a.theme, 14, p.description, colors.bright).Layout),
						layout.Rigid(layout.Spacer{Height: 22}.Layout),
						layout.Rigid(button(a.theme, &a.promoOpen, p.action, true).Layout),
					)
				})
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if len(items) < 2 {
					return layout.Dimensions{}
				}
				gtx.Constraints.Min = image.Point{}
				controls := []layout.FlexChild{layout.Rigid(button(a.theme, &a.promoPrev, "‹", false).Layout), layout.Rigid(layout.Spacer{Width: 12}.Layout)}
				for i := range items {
					controls = append(controls, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.promoDots[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							size := image.Pt(gtx.Dp(24), gtx.Dp(34))
							ink := colors.line
							w := gtx.Dp(7)
							if i == a.promoIndex {
								ink = colors.accent
								w = gtx.Dp(18)
							}
							kit.FillCut(gtx.Ops, image.Rect((size.X-w)/2, size.Y/2-2, (size.X+w)/2, size.Y/2+2), 1, ink)
							return layout.Dimensions{Size: size}
						})
					}))
				}
				controls = append(controls, layout.Rigid(layout.Spacer{Width: 12}.Layout), layout.Rigid(button(a.theme, &a.promoNext, "›", false).Layout))
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, controls...)
			})
		}),
	)
}
