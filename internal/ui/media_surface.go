package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

func mediaSurface(gtx layout.Context, bg, border color.NRGBA, content layout.Widget) layout.Dimensions {
	return outlinedSurface(gtx, bg, border, 8, content)
}

// outlinedSurface is a card. Lithic cuts it and takes the tones it is given; the
// other styles have one card, with their own tone, corner and edge.
func outlinedSurface(gtx layout.Context, bg, border color.NRGBA, cut unit.Dp, content layout.Widget) layout.Dimensions {
	corner := float32(cut)
	if !engraved() {
		spec := sharedTheme.Spec()
		gtx = onCard(gtx)
		corner, bg, border = spec.Corner.Card, colors.surface, sharedTheme.Paint(spec.Paint.CardStroke, colors.bg)
	}
	return surface(gtx, bg, border, corner, content)
}

// onCard tells the controls inside that they stand on a card: their see-through
// fills are worked out over it. The kit only says so from its own slab, so an
// undrawn one is asked.
func onCard(gtx layout.Context) layout.Context {
	record := op.Record(gtx.Ops)
	kit.SlabContent(gtx, sharedTheme, func(inner layout.Context) layout.Dimensions {
		gtx.Values = inner.Values
		return layout.Dimensions{}
	})
	record.Stop()
	return gtx
}

// surface fills, clips and outlines content in one of the style's corners.
func surface(gtx layout.Context, bg, border color.NRGBA, corner float32, content layout.Widget) layout.Dimensions {
	record := op.Record(gtx.Ops)
	dims := content(gtx)
	call := record.Stop()
	bounds := image.Rectangle{Max: dims.Size}
	kit.FillPart(gtx, sharedTheme, bounds, corner, bg)
	mask := partClip(gtx, bounds, corner).Push(gtx.Ops)
	call.Add(gtx.Ops)
	mask.Pop()
	if border.A != 0 {
		kit.StrokePart(gtx, sharedTheme, bounds, corner, border)
	}
	return dims
}

// partClip is the area inside a corner, so a picture keeps its holder's shape.
func partClip(gtx layout.Context, bounds image.Rectangle, corner float32) clip.Op {
	side := min(gtx.Dp(unit.Dp(corner)), min(bounds.Dx(), bounds.Dy())/2)
	if sharedTheme.Spec().Round {
		return clip.UniformRRect(bounds, side).Op(gtx.Ops)
	}
	return clip.Outline{Path: kit.Shape(gtx, sharedTheme, bounds, side, side, side, side)}.Op()
}

// cardSurface is outlinedSurface with a cut per corner (px), for the creator
// cards whose one deep foot corner is their signature in Lithic.
func cardSurface(gtx layout.Context, bg, border color.NRGBA, northwest, northeast, southeast, southwest unit.Dp, content layout.Widget) layout.Dimensions {
	if !engraved() {
		return outlinedSurface(gtx, bg, border, northwest, content)
	}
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
	size       image.Point
	ink        color.NRGBA
	start, end float64
	vertical   bool
	card       bool
}

var featherTextures = map[featherKey]paint.ImageOp{}

func featherOpacity(t, start, end float64) float64 {
	x := max(0, min(1, (t-start)/(end-start)))
	return 1 - x*x*(3-2*x)
}

// featherImage is a fade at the size it is shown. A small one stretched would
// do, but Gio clips a scaled picture by a path, and on a page of cards those
// are most of a frame.
func featherImage(key featherKey) paint.ImageOp {
	if texture, ok := featherTextures[key]; ok {
		return texture
	}
	size := key.size
	texture := image.NewRGBA(image.Rectangle{Max: size}) // the one kind Gio takes as it is
	length := choose(key.vertical, size.Y, size.X)
	for i := range length {
		t := (float64(i) + 0.5) / float64(length)
		if key.vertical {
			t = 1 - t
		}
		shown := featherOpacity(t, key.start, key.end) * float64(key.ink.A) / 255
		if key.card {
			// twice, for one alone ends in a step: the eye tells the last two
			// shades apart. And a thin even one over the whole picture.
			shown = 1 - (1-shown)*(1-shown)*(1-36.0/255)
		}
		c := color.RGBAModel.Convert(withAlpha(key.ink, uint8(math.Round(255*shown)))).(color.RGBA)
		if key.vertical {
			row := texture.Pix[i*texture.Stride:][:size.X*4]
			for x := range size.X {
				copy(row[x*4:], []byte{c.R, c.G, c.B, c.A})
			}
		} else {
			texture.SetRGBA(i, 0, c)
		}
	}
	if !key.vertical {
		for y := 1; y < size.Y; y++ {
			copy(texture.Pix[y*texture.Stride:], texture.Pix[:size.X*4])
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
	paintFeather(gtx.Ops, featherKey{size: size, ink: ink, start: start, end: end, vertical: vertical})
}

func paintFeather(ops *op.Ops, key featherKey) {
	if key.size.X <= 0 || key.size.Y <= 0 || key.start >= key.end {
		return
	}
	defer clip.Rect{Max: key.size}.Push(ops).Pop()
	featherImage(key).Add(ops)
	paint.PaintOp{}.Add(ops)
}

// hatch is kit.Hatch as one shape. A shape for each line is a dozen textures as
// large as the card, on every card without a picture.
func hatch(gtx layout.Context, bounds image.Rectangle, spacing, width int, ink color.NRGBA) {
	if bounds.Empty() || spacing <= 0 || width <= 0 {
		return
	}
	defer clip.Rect(bounds).Push(gtx.Ops).Pop()
	height, across := float32(bounds.Dy()), float32(width)*math.Sqrt2
	var lines clip.Path
	lines.Begin(gtx.Ops)
	for x := bounds.Min.X - bounds.Dy(); x <= bounds.Max.X; x += spacing {
		left, foot := float32(x)-across/2, float32(bounds.Max.Y)
		lines.MoveTo(f32.Pt(left, foot))
		lines.LineTo(f32.Pt(left+height, foot-height))
		lines.LineTo(f32.Pt(left+height+across, foot-height))
		lines.LineTo(f32.Pt(left+across, foot))
		lines.Close()
	}
	paint.FillShape(gtx.Ops, ink, clip.Outline{Path: lines.End()}.Op())
}
