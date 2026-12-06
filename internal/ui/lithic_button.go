package ui

import (
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

type marketButton struct {
	theme   *material.Theme
	click   *widget.Clickable
	text    string
	primary bool
	Inset   layout.Inset
}
type buttonMotion struct{ press, hover anim.Tween }

var buttonMotions = map[*widget.Clickable]*buttonMotion{}

func (b marketButton) Layout(gtx layout.Context) layout.Dimensions {
	m := buttonMotions[b.click]
	if m == nil {
		m = new(buttonMotion)
		buttonMotions[b.click] = m
	}
	m.press.Duration = sharedTheme.Motion.Press
	m.hover.Duration = sharedTheme.Motion.HoverOut
	press, hover := float32(0), float32(0)
	if b.click.Pressed() {
		press = 1
	}
	if b.click.Hovered() {
		hover = 1
		m.hover.Duration = sharedTheme.Motion.HoverIn
	}
	m.press.Set(gtx, press)
	m.hover.Set(gtx, hover)
	p, h := m.press.Value(gtx), m.hover.Value(gtx)
	bg, fg := colors.surface2, colors.bright
	if b.primary {
		bg, fg = colors.accent, colors.accentInk
	}
	bg = blendColor(bg, fg, float64(h)*0.09)
	border := colors.line
	if gtx.Focused(b.click) {
		border = colors.accent
	}
	if !gtx.Source.Enabled() {
		bg = colors.surface
		fg = colors.dim
	}
	return b.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(b.text).Add(gtx.Ops)
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			cut := min(gtx.Dp(unit.Dp(8+4*p)), min(size.X, size.Y)/2)
			kit.Fill(gtx, sharedTheme, image.Rectangle{Max: size}, cut, bg)
			kit.Stroke(gtx, sharedTheme, image.Rectangle{Max: size}, cut, gtx.Dp(1), border)
			return layout.Dimensions{Size: size}
		}, func(gtx layout.Context) layout.Dimensions {
			defer op.Offset(image.Pt(0, int(p*float32(gtx.Dp(1))+.5))).Push(gtx.Ops).Pop()
			return b.Inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, mediumLabel(b.theme, 13, b.text, fg).Layout)
			})
		})
	})
}
