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

var wallpaperPreview palette
var desktopLook = lithicpalette.ReadDesktop()
var sharedTheme = lithictheme.New(desktopLook.Roles)

func loadLithicPalette() palette {
	desktopLook = lithicpalette.ReadDesktop()
	wall, _, _ := themePaths()
	raw := readObject(wall)
	roles := map[string]color.NRGBA{}
	for _, key := range []string{"surface", "onSurface", "onSurfaceVariant", "primary", "onPrimary", "primaryContainer", "onPrimaryContainer", "secondary", "secondaryContainer", "onSecondaryContainer", "tertiary", "error", "outline", "outlineVariant", "surfaceContainer", "surfaceContainerLow", "surfaceContainerHigh", "surfaceContainerLowest", "surfaceContainerHighest"} {
		if value, ok := roleString(raw, key); ok {
			if c, ok := parseHex(value); ok {
				roles[key] = c
			}
		}
	}
	if surface, ok := roles["surface"]; ok {
		desktopLook.Mode = lithicpalette.Follow
		desktopLook.Colours = lithicpalette.Wallpaper
		desktopLook.Palette = lithicpalette.Palette{Roles: roles, Dark: relativeLuminance(surface) < 0.45, Source: "wallpaper"}
		desktopLook.Roles = desktopLook.RolesFor(desktopLook.Design)
	}
	r := desktopLook.Roles
	planes := r.Planes(desktopLook.Design)
	sharedTheme = lithictheme.New(r, lithictheme.WithShaper(appShaper))
	sharedTheme.Design = desktopLook.Design
	p := palette{
		bg: planes.Pane, rail: planes.Side, surface: planes.Card, surface2: r.Stone3,
		raised: r.Stone4, line: r.Vein, strong: r.Edge,
		bright: r.Fg, cream: r.Fg, subtle: r.Fg2, dim: r.Fg3, faint: r.Fg3,
		bone: r.Sel, inkOnBone: r.OnSel, accent: r.Sel, accentInk: r.OnSel,
		gold: r.Gold, ok: r.Jade, bad: r.Jasper,
	}
	if surface, ok := roles["surface"]; ok {
		p.bg = surface
		if c, ok := roles["surfaceContainerLowest"]; ok {
			p.rail = blendColor(surface, c, 0.65)
		}
		if c, ok := roles["surfaceContainerLow"]; ok {
			p.surface = c
		}
		if c, ok := roles["surfaceContainer"]; ok {
			p.surface2 = c
		}
		if c, ok := roles["surfaceContainerHigh"]; ok {
			p.raised = c
		}
		if c, ok := roles["onSurface"]; ok {
			p.bright = c
			p.cream = c
		}
		if c, ok := roles["onSurfaceVariant"]; ok {
			p.subtle = c
			p.dim = c
		}
		if c, ok := roles["primary"]; ok {
			p.accent = c
			p.accentInk = contrastInk(c)
		}
		p.line = withAlpha(p.bright, 38)
		p.strong = withAlpha(p.bright, 86)
	}
	wallpaperPreview = p
	return p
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

func previewPalette(mode string) palette {
	if mode == "" {
		return wallpaperPreview
	}
	return applyAppearance(loadPalette(), state.Appearance{Mode: mode})
}
