package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/Ryoku-dev/ryostore-attempt-3/internal/desktopcatalog"
)

const creatorPageSize = 12

// creatorItem is one submission as a square tile: an application or one
// customisation, with the group it filters under.
type creatorItem struct {
	key, group, name, meta string
	art                    func(gtx layout.Context, side int) layout.Dimensions
	open                   func(gtx layout.Context)
}

func (a *App) creatorItems(p creatorProfile, query string) []creatorItem {
	var items []creatorItem
	for _, app := range p.apps {
		if query != "" && !strings.Contains(app.SearchText(), query) {
			continue
		}
		app := app
		items = append(items, creatorItem{
			key: "app:" + app.ID, group: "apps", name: app.Name, meta: "Application",
			art: func(gtx layout.Context, side int) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(side, side))
				fill(gtx, colors.surface2)
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.applicationIcon(gtx, app, unit.Dp(float32(side)/max(gtx.Metric.PxPerDp, 1)*0.42))
				})
			},
			open: func(layout.Context) { a.openDetail(app) },
		})
	}
	all := append(append([]desktopcatalog.Entry(nil), p.desktop...), p.components...)
	for _, e := range desktopcatalog.Filter(all, "", query) {
		e := e
		label := e.Category
		for _, c := range desktopcatalog.Categories {
			if c.ID == e.Category {
				label = c.Label
			}
		}
		meta := label
		if e.Release.Version != "" {
			meta += "  ·  " + e.Release.Version
		}
		items = append(items, creatorItem{
			key: e.ID(), group: e.Category, name: e.Name, meta: meta,
			art: func(gtx layout.Context, side int) layout.Dimensions {
				return a.desktopArtwork(gtx, e, unit.Dp(float32(side)/max(gtx.Metric.PxPerDp, 1)), 0)
			},
			open: func(gtx layout.Context) { a.openDesktopEntry(e, gtx.Now) },
		})
	}
	return items
}

func (a *App) creatorTile(gtx layout.Context, it creatorItem) layout.Dimensions {
	click := a.desktopClickable("creator-tile:" + it.key)
	if click.Clicked(gtx) {
		it.open(gtx)
		gtx.Execute(op.InvalidateCmd{})
	}
	border := withAlpha(colors.line, 160)
	if click.Hovered() || gtx.Focused(click) {
		border = colors.accent
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(it.name + ", " + it.meta).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		return a.hoverLift(gtx, "ctile:"+it.key, click, func(gtx layout.Context) layout.Dimensions {
			return cardSurface(gtx, colors.surface, border, 8, 8, 18, 8, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					side := gtx.Constraints.Max.X
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(side, side))
							defer artClip(gtx, image.Pt(side, side)).Push(gtx.Ops).Pop()
							return it.art(gtx, side)
						}),
						layout.Rigid(layout.Spacer{Height: 10}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := heading(a.theme, 14, it.name, colors.bright)
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
						layout.Rigid(layout.Spacer{Height: 3}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := monoLabel(a.theme, 10, it.meta, colors.subtle)
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
					)
				})
			})
		})
	})
}

// creatorChip is a filter in the group row: quiet at rest, the accent when it
// is the one shown.
func (a *App) creatorChip(gtx layout.Context, id, text string, count int, on bool) layout.Dimensions {
	click := a.desktopClickable("creator-chip:" + id)
	if click.Clicked(gtx) {
		a.creatorFilter, a.creatorShown = id, creatorPageSize
		gtx.Execute(op.InvalidateCmd{})
	}
	bg, edge, ink := color.NRGBA{}, withAlpha(colors.line, 160), colors.subtle
	switch {
	case on:
		bg, edge, ink = colors.accent, colors.accent, colors.accentInk
	case click.Hovered() || gtx.Focused(click):
		edge, ink = colors.accent, colors.bright
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(fmt.Sprintf("%s, %d", text, count)).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		return cardSurface(gtx, bg, edge, 6, 6, 6, 6, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Bottom: 6, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := monoMediumLabel(a.theme, 11, fmt.Sprintf("%s  %02d", text, count), ink)
				l.MaxLines = 1
				return l.Layout(gtx)
			})
		})
	})
}

func (a *App) creatorDetail(gtx layout.Context, profiles []creatorProfile, query string) []layout.Widget {
	p := creatorProfile{name: a.creatorName}
	for _, profile := range profiles {
		if creatorKey(profile.name) == a.creatorSelected {
			p = profile
			break
		}
	}
	items := a.creatorItems(p, query)
	counts := map[string]int{}
	for _, it := range items {
		counts[it.group]++
	}
	if a.creatorShown <= 0 {
		a.creatorShown = creatorPageSize
	}
	if a.creatorFilter != "" && counts[a.creatorFilter] == 0 {
		a.creatorFilter = ""
	}
	var shown []creatorItem
	for _, it := range items {
		if a.creatorFilter == "" || it.group == a.creatorFilter {
			shown = append(shown, it)
		}
	}
	more := max(0, len(shown)-a.creatorShown)
	if more > 0 {
		shown = shown[:a.creatorShown]
	}

	var rows []layout.Widget
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		back := a.desktopClickable("creators:back")
		gh := a.desktopClickable("creator-github-head:" + creatorKey(p.name))
		if back.Clicked(gtx) {
			a.navigate(viewCreators)
			gtx.Execute(op.InvalidateCmd{})
		}
		if gh.Clicked(gtx) {
			openLink(creatorGitHubURL(p.name))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(button(a.theme, back, "←  All creators", false).Layout),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(button(a.theme, gh, "GitHub  ↗", false).Layout),
				)
			}),
			layout.Rigid(layout.Spacer{Height: 18}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.creatorAvatar(gtx, p.name, 72) }),
					layout.Rigid(layout.Spacer{Width: 16}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(heading(a.theme, 28, p.name, colors.bright).Layout),
							layout.Rigid(layout.Spacer{Height: 6}.Layout),
							layout.Rigid(monoLabel(a.theme, 12, fmt.Sprintf("%02d submissions  ·  %s  ·  %d add-ons", p.total(), plural(len(p.apps), "app"), p.addons()), colors.subtle).Layout),
						)
					}),
				)
			}),
		)
	})

	if len(items) == 0 {
		return append(rows, func(gtx layout.Context) layout.Dimensions {
			return a.empty(gtx, "No matching submissions", "Try a different search or enable the relevant source in Preferences.")
		})
	}

	type chip struct{ id, text string }
	chips := []chip{{"", "All"}}
	if counts["apps"] > 0 {
		chips = append(chips, chip{"apps", "Apps"})
	}
	for _, c := range desktopcatalog.Categories {
		if counts[c.ID] > 0 {
			chips = append(chips, chip{c.ID, c.Label})
		}
	}
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		var children []layout.Widget
		for _, c := range chips {
			c := c
			n := len(items)
			if c.id != "" {
				n = counts[c.id]
			}
			children = append(children, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.creatorChip(gtx, "x:"+c.id, c.text, n, a.creatorFilter == c.id)
				})
			})
		}
		return wrapRow(gtx, children)
	})

	cols := max(1, min(4, gtx.Constraints.Max.X/gtx.Dp(200)))
	for start := 0; start < len(shown); start += cols {
		batch := shown[start:min(start+cols, len(shown))]
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, cols)
			for i := 0; i < cols; i++ {
				i := i
				children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if i >= len(batch) {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.creatorTile(gtx, batch[i]) })
				}))
			}
			return layout.Flex{Alignment: layout.Start}.Layout(gtx, children...)
		})
	}
	if more > 0 {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			click := a.desktopClickable("creator-more")
			if click.Clicked(gtx) {
				a.creatorShown += creatorPageSize
				gtx.Execute(op.InvalidateCmd{})
			}
			return layout.Center.Layout(gtx, button(a.theme, click, fmt.Sprintf("Show %d more", more), false).Layout)
		})
	}
	return rows
}

// wrapRow lays widgets left to right at their own size and starts a new line
// when the next one would pass the right edge.
func wrapRow(gtx layout.Context, widgets []layout.Widget) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	x, y, line, width := 0, 0, 0, 0
	for _, w := range widgets {
		rec := op.Record(gtx.Ops)
		d := w(gtx)
		call := rec.Stop()
		if x > 0 && x+d.Size.X > gtx.Constraints.Max.X {
			x, y, line = 0, y+line, 0
		}
		off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
		x += d.Size.X
		line = max(line, d.Size.Y)
		width = max(width, x)
	}
	return layout.Dimensions{Size: image.Pt(width, y+line)}
}
