package ui

import (
	"image/color"
	"math"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type palette struct {
	bg        color.NRGBA
	rail      color.NRGBA
	surface   color.NRGBA
	surface2  color.NRGBA
	raised    color.NRGBA
	line      color.NRGBA
	strong    color.NRGBA
	bright    color.NRGBA
	cream     color.NRGBA
	subtle    color.NRGBA
	dim       color.NRGBA
	faint     color.NRGBA
	bone      color.NRGBA
	inkOnBone color.NRGBA
	accent    color.NRGBA
	accentInk color.NRGBA
	gold      color.NRGBA
	ok        color.NRGBA
	bad       color.NRGBA
}

func newTheme() *material.Theme {
	th := material.NewTheme()
	th.Shaper = appShaper
	th.Palette.Bg = colors.bg
	th.Palette.Fg = colors.bright
	th.Palette.ContrastBg = colors.bone
	th.Palette.ContrastFg = selectedInk()
	th.Face = font.Typeface("Geologica")
	th.TextSize = unit.Sp(14)
	return th
}

func hex(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
}

func withAlpha(c color.NRGBA, alpha uint8) color.NRGBA {
	c.A = alpha
	return c
}

func selectedInk() color.NRGBA {
	return contrastInk(colors.bone)
}

func contrastInk(bg color.NRGBA) color.NRGBA {
	dark := hex(0x0d0d0f)
	light := hex(0xf4f2ed)
	if contrastRatio(dark, bg) >= contrastRatio(light, bg) {
		return dark
	}
	return light
}

func contrastRatio(a, b color.NRGBA) float64 {
	la := relativeLuminance(a)
	lb := relativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func relativeLuminance(c color.NRGBA) float64 {
	channel := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

func fill(gtx layout.Context, c color.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.Rect{Max: gtx.Constraints.Max}.Op())
}

func roundedBackground(gtx layout.Context, bg color.NRGBA, radius unit.Dp, content layout.Widget) layout.Dimensions {
	cut := unit.Dp(8)
	if radius == 0 {
		cut = 0
	}
	return cutPanel(gtx, bg, color.NRGBA{}, cut, content)
}

func boxed(gtx layout.Context, bg, border color.NRGBA, inset unit.Dp, content layout.Widget) layout.Dimensions {
	return cutPanel(gtx, bg, border, 8, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(inset).Layout(gtx, content)
	})
}

func label(th *material.Theme, size unit.Sp, text string, c color.NRGBA) material.LabelStyle {
	style := material.Label(th, size, text)
	style.Color = c
	return style
}

func mediumLabel(th *material.Theme, size unit.Sp, text string, c color.NRGBA) material.LabelStyle {
	style := label(th, size, text, c)
	style.Font.Weight = font.Medium
	return style
}

func displayLabel(th *material.Theme, size unit.Sp, text string, c color.NRGBA) material.LabelStyle {
	style := label(th, size, text, c)
	style.Font.Typeface = font.Typeface("Geologica")
	style.Font.Weight = font.Medium
	return style
}

func jpLabel(th *material.Theme, size unit.Sp, text string, c color.NRGBA) material.LabelStyle {
	style := label(th, size, text, c)
	style.Font.Typeface = font.Typeface("Noto Sans CJK JP")
	return style
}

func monoLabel(th *material.Theme, size unit.Sp, text string, c color.NRGBA) material.LabelStyle {
	style := label(th, size, text, c)
	style.Font = sharedTheme.T.Mono.Face
	style.Font.Weight = font.Normal
	return style
}

func monoMediumLabel(th *material.Theme, size unit.Sp, text string, c color.NRGBA) material.LabelStyle {
	style := monoLabel(th, size, text, c)
	style.Font.Weight = font.SemiBold
	return style
}

func button(th *material.Theme, click *widget.Clickable, text string, primary bool) marketButton {
	return marketButton{theme: th, click: click, text: text, primary: primary, Inset: layout.Inset{Top: 10, Bottom: 10, Left: 18, Right: 18}}
}

func blendColor(a, b color.NRGBA, t float64) color.NRGBA {
	mix := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t) }
	return color.NRGBA{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B), A: 255}
}
