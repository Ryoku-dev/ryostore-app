package ui

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"github.com/go-text/typesetting/segmenter"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	lithictheme "github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

// reportRowParts, when a test sets it, receives the box of every part a full
// sidebar line places. The program leaves it nil, so drawing pays no call.
var reportRowParts func(id, kind, text string, box image.Rectangle)

// reportPart hands one placed part to the test hook, if the hook exists.
func reportPart(id, kind, text string, x, w, height int) {
	if reportRowParts != nil {
		reportRowParts(id, kind, text, image.Rect(x, 0, x+w, height))
	}
}

// measured lays w out in a throwaway recording and reports the width it asked
// for. Nothing reaches the frame; the shaper's own cache is all it keeps.
func measured(gtx layout.Context, w layout.Widget) int {
	ctx := gtx
	ctx.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	rec := op.Record(ctx.Ops)
	d := w(ctx)
	rec.Stop()
	return d.Size.X
}

// navTip is the tooltip slot of one sidebar name, keyed by row id.
func (a *App) navTip(id string) *kit.Tooltip {
	if a.navTips == nil {
		a.navTips = map[string]*kit.Tooltip{}
	}
	tip := a.navTips[id]
	if tip == nil {
		tip = new(kit.Tooltip)
		a.navTips[id] = tip
	}
	return tip
}

// navName returns the name widget, wrapped in the row's tooltip when the name
// was cut, so the whole text shows on hover.
func (a *App) navName(id, title string, cut bool, w layout.Widget) layout.Widget {
	if !cut {
		return w
	}
	tip := a.navTip(id)
	return func(gtx layout.Context) layout.Dimensions {
		return tip.Layout(gtx, sharedTheme, title, w)
	}
}

const ellipsis = "…"

// trackedWidth is the run width kit.LayoutSpacedCaps paints for value.
func trackedWidth(gtx layout.Context, style lithictheme.TextStyle, value string) int {
	return measured(gtx, func(gtx layout.Context) layout.Dimensions {
		return kit.LayoutSpacedCaps(gtx, sharedTheme, style, colors.bright, 1.2, value)
	})
}

// cutTracked returns the widest whole-grapheme-cluster prefix of value that
// still fits room with an ellipsis joined, "" if even the ellipsis would not.
// The caps run is laid out in one piece, so the cut is measured, not counted,
// and clusters (the Hindi matras) stay whole.
func cutTracked(gtx layout.Context, style lithictheme.TextStyle, value string, room int) string {
	var sg segmenter.Segmenter
	if err := sg.InitWithString(value); err != nil {
		return ""
	}
	var ends []int
	it := sg.GraphemeIterator()
	for it.Next() {
		g := it.Grapheme()
		ends = append(ends, g.OffsetInBytes+g.LengthInBytes)
	}
	// a longer prefix is never narrower, so the fit point binary-searches
	lo, hi := 0, len(ends)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if trackedWidth(gtx, style, value[:ends[mid-1]]+ellipsis) <= room {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo == 0 {
		if trackedWidth(gtx, style, ellipsis) <= room {
			return ellipsis
		}
		return ""
	}
	cut := strings.TrimRight(value[:ends[lo-1]], " ")
	return cut + ellipsis
}
