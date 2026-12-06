package ui

import (
	"github.com/Ryoku-dev/ryomarket/internal/state"
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	lithicpalette "github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	lithictheme "github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

var desktopLook = lithicpalette.ReadDesktop()
var sharedTheme = lithictheme.New(desktopLook.Roles)

func loadLithicPalette() palette {
	desktopLook = lithicpalette.ReadDesktop()
	r := desktopLook.Roles
	planes := r.Planes(desktopLook.Design)
	sharedTheme = lithictheme.New(r, lithictheme.WithShaper(appShaper))
	sharedTheme.Design = desktopLook.Design
	return palette{
		bg: planes.Pane, rail: planes.Side, surface: planes.Card, surface2: r.Stone3,
		raised: r.Stone4, line: r.Vein, strong: r.Edge,
		bright: r.Fg, cream: r.Fg, subtle: r.Fg2, dim: r.Fg3, faint: r.Fg3,
		bone: r.Sel, inkOnBone: r.OnSel, accent: r.Sel, accentInk: r.OnSel,
		gold: r.Gold, ok: r.Jade, bad: r.Jasper,
	}
}

func (a *App) motionReduced() bool {
	return a.reducedMotion.Value || desktopLook.ReduceMotion
}

func (a *App) syncMotion() { anim.SetReduce(a.motionReduced()) }

func cutPanel(gtx layout.Context, bg, border color.NRGBA, cut unit.Dp, content layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		bounds := image.Rectangle{Max: size}
		c := min(gtx.Dp(cut), min(size.X, size.Y)/2)
		kit.Fill(gtx, sharedTheme, bounds, c, bg)
		kit.Stroke(gtx, sharedTheme, bounds, c, gtx.Dp(1), border)
		return layout.Dimensions{Size: size}
	}, content)
}

func artClip(gtx layout.Context, size image.Point) clip.Op {
	cut := min(gtx.Dp(8), min(size.X, size.Y)/2)
	return clip.Outline{Path: kit.Shape(gtx, sharedTheme, image.Rectangle{Max: size}, cut, cut, cut, cut)}.Op()
}

func marketPalette(pref state.Appearance) palette {
	p := loadLithicPalette()
	if pref.Mode != "" || pref.Accent != "" || pref.Surface != "" {
		return applyAppearance(p, pref)
	}
	return p
}
