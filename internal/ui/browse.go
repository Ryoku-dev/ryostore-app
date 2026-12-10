package ui

import (
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

func (a *App) browse(gtx layout.Context) layout.Dimensions {
	if a.query.Text() != a.lastQuery {
		a.lastQuery = a.query.Text()
		a.list.Position = layout.Position{}
	}
	a.ensureDiscoverCache()
	return layout.Stack{Alignment: layout.NE}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(a.categoryControls),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if len(a.discoverApps) == 0 && len(a.communityPromotions()) == 0 {
						return a.empty(gtx, "No matches", "Try a different name, category or source.")
					}
					return a.appGrid(gtx, a.discoverApps)
				}),
			)
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			if !a.sourcesOpen {
				return layout.Dimensions{}
			}
			gtx.Constraints.Min = gtx.Constraints.Max
			return layout.Stack{Alignment: layout.NE}.Layout(gtx,
				layout.Expanded(func(gtx layout.Context) layout.Dimensions {
					if a.sourceDismiss.Clicked(gtx) {
						a.sourcesOpen = false
					}
					return a.sourceDismiss.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Max} })
				}),
				layout.Stacked(a.sourcePopover),
			)
		}),
	)
}

func (a *App) sourcePopover(gtx layout.Context) layout.Dimensions {
	if !a.motionReduced() && !a.sourcePopoverMotion.IsZero() {
		t := float32(gtx.Now.Sub(a.sourcePopoverMotion)) / float32(200*time.Millisecond)
		if t >= 1 {
			a.sourcePopoverMotion = time.Time{}
		} else {
			t = max(0, t)
			v := anim.EaseChisel(t)
			dy := -int(float32(gtx.Dp(10)) * (1 - v))
			defer paint.PushOpacity(gtx.Ops, anim.EaseOutCubic(t)).Pop()
			defer op.Offset(image.Pt(0, dy)).Push(gtx.Ops).Pop()
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	width := min(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(340)))
	gtx.Constraints.Min.X = width
	gtx.Constraints.Max.X = width
	gtx.Constraints.Min.Y = 0
	a.sourceSurface.Clicked(gtx)
	return a.sourceSurface.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return widget.Border{Color: colors.strong, Width: unit.Dp(1), CornerRadius: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return roundedBackground(gtx, colors.raised, unit.Dp(8), func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(unit.Dp(18)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(heading(a.theme, unit.Sp(16), "Installation sources", colors.bright).Layout),
						layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
						layout.Rigid(a.sourceRail),
						layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if a.advanced.Update(gtx) {
								a.source = sourceAll
								a.invalidateDiscoverCache()
								a.refreshCatalogStats()
							}
							style := material.CheckBox(a.theme, &a.advanced, "Advanced sources")
							style.TextSize = unit.Sp(13)
							return style.Layout(gtx)
						}),
						layout.Rigid(label(a.theme, unit.Sp(11), "Compatible with this system. Esc to close.", colors.subtle).Layout),
					)
				})
			})
		})
	})
}

func (a *App) categoryControls(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Bottom: unit.Dp(18)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				cats := a.discoverCats
				if !a.moreCategories {
					var selected []string
					for _, wanted := range []string{"All", "Development", "Graphics", "Gaming"} {
						for _, cat := range cats {
							if strings.EqualFold(cat, wanted) {
								selected = append(selected, cat)
								break
							}
						}
					}
					cats = selected
				}
				gtx.Constraints.Max.Y = gtx.Dp(unit.Dp(38))
				return a.browseCatTabStrip(gtx, cats)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.moreCategoriesButton.Clicked(gtx) {
					a.moreCategories = !a.moreCategories
				}
				return button(a.theme, &a.moreCategoriesButton, choose(a.moreCategories, "Fewer", "More categories"), false).Layout(gtx)
			}),
		)
	})
}

func (a *App) browseCatTabStrip(gtx layout.Context, cats []string) layout.Dimensions {
	if len(cats) == 0 {
		return layout.Dimensions{}
	}
	type measuredCat struct {
		call        op.CallOp
		left, width int
		height      int
		hovered     bool
		active      bool
	}
	measured := make([]measuredCat, len(cats))
	x := 0
	gap := gtx.Dp(6)
	maxH := 0
	activeLeft, activeRight := 0, 0
	foundActive := false

	for i, cat := range cats {
		if a.categoryButtons[cat] == nil {
			a.categoryButtons[cat] = new(widget.Clickable)
		}
		click := a.categoryButtons[cat]
		if click.Clicked(gtx) {
			if !strings.EqualFold(a.category, cat) {
				a.category = cat
				a.list.Position = layout.Position{}
				a.browseCatMotion = gtx.Now
			}
			gtx.Execute(op.InvalidateCmd{})
		}
		active := strings.EqualFold(a.category, cat)
		hovered := click.Hovered() || gtx.Focused(click)
		fg := colors.subtle
		if active {
			fg = colors.accent
		} else if hovered {
			fg = colors.bright
		}
		rec := op.Record(gtx.Ops)
		tabGTX := gtx
		tabGTX.Constraints.Min = image.Point{}
		dims := click.Layout(tabGTX, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Bottom: 6, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := mediumLabel(a.theme, 12, cat, fg)
				l.MaxLines = 1
				return l.Layout(gtx)
			})
		})
		call := rec.Stop()
		measured[i] = measuredCat{
			call:    call,
			left:    x,
			width:   dims.Size.X,
			height:  dims.Size.Y,
			hovered: hovered,
			active:  active,
		}
		if dims.Size.Y > maxH {
			maxH = dims.Size.Y
		}
		if active {
			activeLeft = x
			activeRight = x + dims.Size.X
			foundActive = true
		}
		x += dims.Size.X
		if i < len(cats)-1 {
			x += gap
		}
	}

	return a.categoryList.Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		for _, m := range measured {
			bounds := image.Rect(m.left, 0, m.left+m.width, maxH)
			cut := min(gtx.Dp(6), min(bounds.Dx(), bounds.Dy())/2)
			bg := colors.surface
			if m.hovered && !m.active {
				bg = colors.surface2
			}
			kit.Fill(gtx, sharedTheme, bounds, cut, bg)
			kit.Stroke(gtx, sharedTheme, bounds, cut, max(1, gtx.Dp(1)), colors.line)
		}
		if foundActive && maxH > 0 {
			a.browseCatTabSel.draw(gtx, float32(activeLeft), float32(activeRight), maxH, a.motionReduced())
		}
		for _, m := range measured {
			off := op.Offset(image.Pt(m.left, max(0, (maxH-m.height)/2))).Push(gtx.Ops)
			m.call.Add(gtx.Ops)
			off.Pop()
		}
		return layout.Dimensions{Size: image.Pt(x, maxH)}
	})
}
