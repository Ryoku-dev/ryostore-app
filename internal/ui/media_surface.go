package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

func mediaSurface(gtx layout.Context, bg, border color.NRGBA, content layout.Widget) layout.Dimensions {
	return outlinedSurface(gtx, bg, border, 8, content)
}

func outlinedSurface(gtx layout.Context, bg, border color.NRGBA, radius unit.Dp, content layout.Widget) layout.Dimensions {
	record := op.Record(gtx.Ops)
	dims := content(gtx)
	call := record.Stop()
	bounds := image.Rectangle{Max: dims.Size}
	cut := min(gtx.Dp(radius), min(dims.Size.X, dims.Size.Y)/2)
	kit.Fill(gtx, sharedTheme, bounds, cut, bg)
	mask := clip.Outline{Path: kit.Shape(gtx, sharedTheme, bounds, cut, cut, cut, cut)}.Op().Push(gtx.Ops)
	call.Add(gtx.Ops)
	mask.Pop()
	if border.A != 0 {
		kit.Stroke(gtx, sharedTheme, bounds, cut, max(1, gtx.Dp(1)), border)
	}
	return dims
}

// cardSurface is outlinedSurface with a cut per corner (px), for the creator
// cards whose one deep foot corner is their signature.
func cardSurface(gtx layout.Context, bg, border color.NRGBA, northwest, northeast, southeast, southwest unit.Dp, content layout.Widget) layout.Dimensions {
	record := op.Record(gtx.Ops)
	dims := content(gtx)
	call := record.Stop()
	bounds := image.Rectangle{Max: dims.Size}
	limit := min(dims.Size.X, dims.Size.Y) / 2
	nw, ne := min(gtx.Dp(northwest), limit), min(gtx.Dp(northeast), limit)
	se, sw := min(gtx.Dp(southeast), limit), min(gtx.Dp(southwest), limit)
	kit.FillCorners(gtx, sharedTheme, bounds, nw, ne, se, sw, bg)
	mask := clip.Outline{Path: kit.Shape(gtx, sharedTheme, bounds, nw, ne, se, sw)}.Op().Push(gtx.Ops)
	call.Add(gtx.Ops)
	mask.Pop()
	if border.A != 0 {
		kit.StrokeCorners(gtx, sharedTheme, bounds, nw, ne, se, sw, max(1, gtx.Dp(1)), border)
	}
	return dims
}

func mediaBorder() color.NRGBA {
	return blendColor(colors.surface2, colors.bright, 0.28)
}

type featherKey struct {
	ink        color.NRGBA
	start, end float64
	vertical   bool
}

var featherTextures = map[featherKey]paint.ImageOp{}

func featherOpacity(t, start, end float64) float64 {
	x := max(0, min(1, (t-start)/(end-start)))
	return 1 - x*x*(3-2*x)
}

func featherImage(key featherKey) paint.ImageOp {
	if texture, ok := featherTextures[key]; ok {
		return texture
	}
	const samples = 1024
	width, height := samples, 2
	if key.vertical {
		width, height = 2, samples
	}
	texture := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < samples; i++ {
		c := key.ink
		t := float64(i) / float64(samples-1)
		if key.vertical {
			t = 1 - t
		}
		c.A = uint8(math.Round(float64(c.A) * featherOpacity(t, key.start, key.end)))
		for j := 0; j < 2; j++ {
			if key.vertical {
				texture.SetNRGBA(j, i, c)
			} else {
				texture.SetNRGBA(i, j, c)
			}
		}
	}
	if len(featherTextures) >= 16 {
		clear(featherTextures)
	}
	result := paint.NewImageOp(texture)
	featherTextures[key] = result
	return result
}

func featherScrim(gtx layout.Context, size image.Point, ink color.NRGBA, start, end float64, vertical bool) {
	if size.X <= 0 || size.Y <= 0 || start >= end {
		return
	}
	gtx.Constraints = layout.Exact(size)
	widget.Image{Src: featherImage(featherKey{ink, start, end, vertical}), Fit: widget.Fill}.Layout(gtx)
}
