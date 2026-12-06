package ui

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/Ryoku-dev/ryomarket/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryomarket/internal/model"
	"github.com/Ryoku-dev/ryomarket/internal/state"
)

const desktopPrefix = "desktop:"

func isDesktopView(view string) bool { return strings.HasPrefix(view, desktopPrefix) }

func desktopViewLabel(view string) string {
	key := strings.TrimPrefix(view, desktopPrefix)
	if key == "all" {
		return "Browse customisation"
	}
	if key == "installed" {
		return "Installed components"
	}
	for _, category := range desktopcatalog.Categories {
		if category.ID == key {
			return category.Label
		}
	}
	return "Customisation"
}

func softwareViewLabel(source string) string {
	switch source {
	case "nix-flake":
		return "Ryoku apps"
	case "nix-profile":
		return "Nixpkgs"
	case "flatpak":
		return "Flatpak"
	default:
		return "Browse all"
	}
}

func (a *App) sourceChoices() state.SourceChoices {
	if a.state != nil && a.state.Data.Sources != nil {
		return *a.state.Data.Sources
	}
	return state.DefaultSources()
}

func (a *App) loadSetupChoices() {
	choices := a.sourceChoices()
	a.setupCustom.Value = choices.Customisations
	a.setupApps.Value = choices.Apps
	a.setupNix.Value = choices.Nix
	a.setupFlatpak.Value = choices.Flatpak
	a.setupDownload = choices.Apps || choices.Nix || choices.Flatpak
}

func (a *App) finishSetup() {
	next := state.SourceChoices{Customisations: a.setupCustom.Value, Apps: a.setupApps.Value, Nix: a.setupNix.Value, Flatpak: a.setupFlatpak.Value}

	previous := a.state.Data
	a.state.Data.Sources = &next
	a.state.Data.WelcomeDone = true
	if err := a.state.Save(); err != nil {
		a.state.Data = previous
		a.status, a.statusBad = err.Error(), true
		return
	}
	a.welcome = false
	a.status, a.statusBad = "", false
	a.navigate(viewDiscover)
	a.invalidateDiscoverCache()
	if a.catalog != nil {
		a.refreshCatalogStats()
	}
	if a.win != nil {
		a.startCatalogRefresh()
		a.win.Invalidate()
	}
}

type marketNav struct {
	id, title, source string
	heading           bool
	depth             int
	expanded          bool
}

func (a *App) marketNavigation() []marketNav {
	choices := a.sourceChoices()
	rows := []marketNav{{id: viewDiscover, title: "Discover"}}
	group := func(id, title string, children []marketNav) {
		if len(children) == 0 {
			return
		}
		open := !a.collapsedGroups[id]
		rows = append(rows, marketNav{id: id, title: title, heading: true, expanded: open})
		if open {
			rows = append(rows, children...)
		}
	}
	if choices.Customisations {
		children := []marketNav{{id: desktopPrefix + "all", title: "Browse all", depth: 1}}
		for _, c := range desktopcatalog.Categories[:6] {
			children = append(children, marketNav{id: desktopPrefix + c.ID, title: c.Label, depth: 1})
		}
		children = append(children, marketNav{id: "more-components", title: "More components", heading: true, depth: 1, expanded: a.moreDesktopCategories})
		if a.moreDesktopCategories {
			for _, c := range desktopcatalog.Categories[6:] {
				children = append(children, marketNav{id: desktopPrefix + c.ID, title: c.Label, depth: 2})
			}
		}
		group("group:custom", "Customisation", children)
	}
	if a.softwareEnabled() {
		children := []marketNav{{id: viewBrowse, title: "Browse all", depth: 1}}
		if choices.Apps && a.selected == model.DistroNixOS {
			children = append(children, marketNav{id: "software:apps", title: "Ryoku apps", source: "nix-flake", depth: 1})
		}
		if choices.Nix {
			children = append(children, marketNav{id: "software:nix", title: "Nixpkgs", source: "nix-profile", depth: 1})
		}
		if choices.Flatpak {
			children = append(children, marketNav{id: "software:flatpak", title: "Flatpak", source: "flatpak", depth: 1})
		}
		group("group:software", "Software", children)
	}
	var library []marketNav
	if a.softwareEnabled() || len(a.installedApps) > 0 {
		library = append(library, marketNav{id: viewInstalled, title: "Installed apps", depth: 1}, marketNav{id: viewUpdates, title: "Updates", depth: 1})
	}
	if choices.Customisations || len(a.desktopReceipts) > 0 {
		library = append(library, marketNav{id: "desktop:installed", title: "Installed desktop", depth: 1})
	}
	group("group:library", "Library", library)
	return rows
}

func (a *App) navSelected(entry marketNav) bool {
	if entry.heading {
		return false
	}
	if entry.source != "" {
		return a.view == viewBrowse && a.source == entry.source
	}
	if entry.id == viewBrowse {
		return a.view == viewBrowse && a.source == sourceAll
	}
	return a.view == entry.id
}

func (a *App) toggleNavGroup(id string) {
	if id == "more-components" {
		a.moreDesktopCategories = !a.moreDesktopCategories
		return
	}
	if a.collapsedGroups == nil {
		a.collapsedGroups = map[string]bool{}
	}
	a.collapsedGroups[id] = !a.collapsedGroups[id]
}

func (a *App) marketNavRows(gtx layout.Context, compact bool) layout.Dimensions {
	rows := a.marketNavigation()
	rowHeight := func(row marketNav) int {
		if compact {
			return gtx.Dp(44)
		}
		if row.heading && row.depth == 0 {
			return gtx.Dp(48)
		}
		return gtx.Dp(40)
	}
	offsets := make([]int, len(rows)+1)
	for i, row := range rows {
		offsets[i+1] = offsets[i] + rowHeight(row)
	}
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		for i, row := range rows {
			if !a.navSelected(row) {
				continue
			}
			first := min(max(a.navigationList.Position.First, 0), len(rows))
			scroll := offsets[first] + a.navigationList.Position.Offset
			a.navSelection.draw(gtx, float32(offsets[i]), float32(offsets[i+1]-gtx.Dp(2)), scroll, a.motionReduced())
			break
		}
		return layout.Dimensions{Size: size}
	}, func(gtx layout.Context) layout.Dimensions {
		return a.navigationList.Layout(gtx, len(rows), func(gtx layout.Context, index int) layout.Dimensions {
			entry := rows[index]
			height := rowHeight(entry)
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			gtx.Constraints.Min.Y = height
			gtx.Constraints.Max.Y = height
			if a.navButtons == nil {
				a.navButtons = map[string]*widget.Clickable{}
			}
			click := a.navButtons[entry.id]
			if click == nil {
				click = new(widget.Clickable)
				a.navButtons[entry.id] = click
			}
			if click.Clicked(gtx) {
				if entry.heading {
					a.toggleNavGroup(entry.id)
				} else if entry.source != "" {
					a.navigate(viewBrowse)
					a.source = entry.source
				} else {
					a.navigate(entry.id)
				}
				gtx.Execute(op.InvalidateCmd{})
			}
			return layout.Inset{Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.treeRow(gtx, click, entry, compact, index+1 < len(rows) && rows[index+1].depth >= entry.depth)
			})
		})
	})
}

func treeIconX(depth int) unit.Dp { return unit.Dp(18 + depth*19) }

func (a *App) treeRow(gtx layout.Context, click *widget.Clickable, row marketNav, compact, continues bool) layout.Dimensions {
	selected := a.navSelected(row)
	fg := colors.subtle
	if selected {
		fg = colors.accent
	} else if row.heading || click.Hovered() {
		fg = colors.bright
	}
	size := gtx.Constraints.Min
	if !compact && row.depth > 0 {
		line := blendColor(colors.rail, colors.subtle, 0.23)
		for level := 1; level <= row.depth; level++ {
			x := gtx.Dp(treeIconX(level) - 12)
			bottom := size.Y + gtx.Dp(2)
			if level == row.depth && !continues {
				bottom = size.Y / 2
			}
			paint.FillShape(gtx.Ops, line, clip.Rect(image.Rect(x, 0, x+1, bottom)).Op())
			if level == row.depth {
				y := size.Y / 2
				paint.FillShape(gtx.Ops, line, clip.Rect(image.Rect(x, y, x+gtx.Dp(8), y+1)).Op())
			}
		}
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(row.title).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		bg := colors.rail
		if click.Hovered() || gtx.Focused(click) {
			if selected {
				bg = blendColor(colors.rail, colors.accent, 0.12)
			} else {
				bg = colors.surface2
			}
		} else {
			bg.A = 0
		}
		return roundedBackground(gtx, bg, 5, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			glyph := row.id
			if row.heading {
				glyph = "tree-folder"
				if row.expanded {
					glyph = "tree-folder-open"
				}
			}
			drawIcon := func(id string, x int, edge unit.Dp) {
				side := gtx.Dp(edge)
				off := op.Offset(image.Pt(x, (size.Y-side)/2)).Push(gtx.Ops)
				ctx := gtx
				ctx.Constraints = layout.Exact(image.Pt(side, side))
				navIcon(ctx, id, fg)
				off.Pop()
			}
			if compact {
				drawIcon(glyph, (size.X-gtx.Dp(22))/2, 22)
				return layout.Dimensions{Size: size}
			}
			iconX := gtx.Dp(treeIconX(row.depth))
			if row.heading {
				arrow := "expand"
				if row.expanded {
					arrow = "tree-down"
				}
				drawIcon(arrow, iconX-gtx.Dp(17), 14)
			}
			drawIcon(glyph, iconX, 20)
			labelX := iconX + gtx.Dp(30)
			labelGTX := gtx
			labelGTX.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-labelX-gtx.Dp(6)), size.Y)}
			record := op.Record(gtx.Ops)
			style := mediumLabel(a.theme, 13, row.title, fg)
			style.MaxLines = 1
			d := style.Layout(labelGTX)
			call := record.Stop()
			off := op.Offset(image.Pt(labelX, max(0, (size.Y-d.Size.Y)/2))).Push(gtx.Ops)
			call.Add(gtx.Ops)
			off.Pop()
			return layout.Dimensions{Size: size}
		})
	})
}

func (a *App) desktopPage(gtx layout.Context) layout.Dimensions {
	if !a.sourceChoices().Customisations {
		return a.empty(gtx, "Customisation disabled", "Enable customisations in Preferences.")
	}
	if a.desktopSelected != "" {
		for _, entry := range a.desktopEntries {
			if entry.ID() == a.desktopSelected {
				return a.desktopDetail(gtx, entry)
			}
		}
		a.desktopSelected = ""
	}
	category := strings.TrimPrefix(a.view, desktopPrefix)
	if category == "all" {
		category = ""
	}
	if a.lastQuery != a.query.Text() {
		a.desktopList.Position = layout.Position{}
		a.lastQuery = a.query.Text()
	}
	entries := desktopcatalog.Filter(a.desktopEntries, category, a.query.Text())
	if len(entries) == 0 {
		return a.empty(gtx, "No matches", "Try another name.")
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			cols := max(1, min(3, gtx.Constraints.Max.X/gtx.Dp(270)))
			return a.desktopList.Layout(gtx, (len(entries)+cols-1)/cols, func(gtx layout.Context, row int) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				children := make([]layout.FlexChild, 0, cols)
				for col := 0; col < cols; col++ {
					i := row*cols + col
					children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if i >= len(entries) {
							return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
						}
						return layout.Inset{Right: 10, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.desktopTile(gtx, entries[i]) })
					}))
				}
				return layout.Flex{}.Layout(gtx, children...)
			})
		}),
	)
}

func (a *App) desktopArtwork(gtx layout.Context, e desktopcatalog.Entry, height unit.Dp, index int) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, min(gtx.Dp(height), gtx.Constraints.Max.Y))
	if size.X <= 0 || size.Y <= 0 {
		return layout.Dimensions{}
	}
	gtx.Constraints = layout.Exact(size)
	urls := e.Artwork()
	id := "desktop:" + e.Release.ID
	if index < len(urls) && a.win != nil {
		a.loadDesktopArtwork(id, index, urls[index])
	}
	if a.desktopSelected == e.ID() {
		defer artClip(gtx, size).Push(gtx.Ops).Pop()
	}
	if art, ok := a.screenshot(id, index); ok && len(urls) > index {
		fit := widget.Cover
		if a.desktopSelected == e.ID() {
			fit = widget.Contain
		}
		return widget.Image{Src: art, Fit: fit, Position: layout.Center}.Layout(gtx)
	}
	fill(gtx, colors.surface2)
	return layout.Center.Layout(gtx, heading(a.theme, 15, e.Release.Name, colors.subtle).Layout)
}

func (a *App) desktopTile(gtx layout.Context, e desktopcatalog.Entry) layout.Dimensions {
	if a.desktopButtons == nil {
		a.desktopButtons = map[string]*widget.Clickable{}
	}
	click := a.desktopButtons[e.ID()]
	if click == nil {
		click = new(widget.Clickable)
		a.desktopButtons[e.ID()] = click
	}
	if click.Clicked(gtx) {
		if !isDesktopView(a.view) {
			a.navigate(desktopPrefix + e.Category)
		}
		a.desktopSelected = e.ID()
		a.desktopDetailList.Position = layout.Position{}
		a.galleryIndex = 0
		gtx.Execute(op.InvalidateCmd{})
	}
	border := mediaBorder()
	if click.Hovered() || gtx.Focused(click) {
		border = colors.accent
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return mediaSurface(gtx, colors.surface, border, func(gtx layout.Context) layout.Dimensions {
			info := e.Release.Version
			if e.Part != "" {
				info = e.Release.Name + " · " + info
			} else if e.Release.Metadata.ComponentsOnly {
				info += " · Component collection"
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.desktopArtwork(gtx, e, unit.Dp(float32(gtx.Constraints.Max.X)/max(gtx.Metric.PxPerDp, 1)*0.5625), 0)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(heading(a.theme, 16, e.Name, colors.bright).Layout), layout.Rigid(layout.Spacer{Height: 4}.Layout), layout.Rigid(label(a.theme, 11, info, colors.subtle).Layout))
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					for _, r := range a.desktopReceipts {
						if r.Holds(e) {
							return layout.Inset{Left: 12, Right: 12, Bottom: 12}.Layout(gtx, label(a.theme, 11, r.Label(), colors.subtle).Layout)
						}
					}
					return layout.Dimensions{}
				}),
			)
		})
	})
}

func (a *App) desktopDetail(gtx layout.Context, e desktopcatalog.Entry) layout.Dimensions {
	if a.desktopBack.Clicked(gtx) {
		a.desktopSelected = ""
		gtx.Execute(op.InvalidateCmd{})
	}
	if a.galleryPrevious.Clicked(gtx) {
		a.galleryIndex = max(0, a.galleryIndex-1)
	}
	if a.galleryNext.Clicked(gtx) {
		a.galleryIndex = min(max(0, len(e.Artwork())-1), a.galleryIndex+1)
	}
	rows := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return button(a.theme, &a.desktopBack, "Back to listings", false).Layout(gtx)
		},
		func(gtx layout.Context) layout.Dimensions {
			return heading(a.theme, 28, e.Name, colors.bright).Layout(gtx)
		},
		label(a.theme, 13, e.Release.Author+" · "+e.Release.Version, colors.subtle).Layout,
		func(gtx layout.Context) layout.Dimensions { return a.desktopArtwork(gtx, e, 340, a.galleryIndex) },
		func(gtx layout.Context) layout.Dimensions {
			if len(e.Artwork()) < 2 {
				return layout.Dimensions{}
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(button(a.theme, &a.galleryPrevious, "Previous", false).Layout), layout.Rigid(layout.Spacer{Width: 12}.Layout), layout.Rigid(label(a.theme, 12, fmt.Sprintf("%d of %d", a.galleryIndex+1, len(e.Artwork())), colors.subtle).Layout), layout.Rigid(layout.Spacer{Width: 12}.Layout), layout.Rigid(button(a.theme, &a.galleryNext, "Next", false).Layout))
		},
		label(a.theme, 14, e.Release.Description, colors.bright).Layout,
		func(gtx layout.Context) layout.Dimensions {
			return a.desktopInstallPanel(gtx, e)
		},
	}
	for _, r := range a.desktopReceipts {
		if r.Holds(e) {
			rows = append(rows, label(a.theme, 13, r.Label(), colors.subtle).Layout)
		}
	}
	if e.Part == "" {
		rows = append(rows, heading(a.theme, 18, "Included components", colors.bright).Layout)
		for _, part := range a.desktopEntries {
			if part.Release.ID != e.Release.ID || part.Part == "" {
				continue
			}
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				if a.desktopButtons == nil {
					a.desktopButtons = map[string]*widget.Clickable{}
				}
				key := "included:" + part.ID()
				click := a.desktopButtons[key]
				if click == nil {
					click = new(widget.Clickable)
					a.desktopButtons[key] = click
				}
				if click.Clicked(gtx) {
					a.desktopSelected = part.ID()
					a.desktopDetailList.Position = layout.Position{}
					a.galleryIndex = 0
					gtx.Execute(op.InvalidateCmd{})
				}
				return button(a.theme, click, part.Name+" · "+desktopViewLabel(desktopPrefix+part.Category), false).Layout(gtx)
			})
		}
	}
	return a.desktopDetailList.Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Bottom: 14}.Layout(gtx, rows[i])
	})
}

func (a *App) softwareVisible(item model.Application) bool {
	choices := a.sourceChoices()
	if item.Ecosystem != nil {
		return choices.Apps && item.ID != "ryoku:ryostore"
	}
	for _, v := range item.Variants[a.selected] {
		if choices.Nix && (v.Kind == model.ProviderNixProfile || v.Kind == model.ProviderNixConfig) || choices.Flatpak && v.Kind == model.ProviderFlatpak {
			return true
		}
	}
	return false
}

func (a *App) desktopCollection(gtx layout.Context) layout.Dimensions {
	if !a.sourceChoices().Customisations {
		return layout.Dimensions{}
	}
	var entries []desktopcatalog.Entry
	for _, id := range []string{"glasspane", "tansu", "iris"} {
		for _, e := range a.desktopEntries {
			if e.Part == "" && e.Release.ID == id {
				entries = append(entries, e)
				break
			}
		}
	}
	if len(entries) == 0 {
		return layout.Dimensions{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(heading(a.theme, 20, "Featured subshells", colors.bright).Layout),
		layout.Rigid(layout.Spacer{Height: 14}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, len(entries))
			for _, e := range entries {
				children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.desktopTile(gtx, e) })
				}))
			}
			return layout.Flex{}.Layout(gtx, children...)
		}),
	)
}

func (a *App) desktopInstalled(gtx layout.Context) layout.Dimensions {
	if a.receiptRefresh.Clicked(gtx) {
		a.desktopReceipts, a.receiptProblems = desktopcatalog.ReadReceipts(desktopcatalog.StoreStateRoot())
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, label(a.theme, 12, fmt.Sprintf("%d installed collections", len(a.desktopReceipts)), colors.subtle).Layout),
				layout.Rigid(button(a.theme, &a.receiptRefresh, "Refresh", false).Layout))
		}),
		layout.Rigid(layout.Spacer{Height: 12}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(a.receiptProblems) == 0 {
				return layout.Dimensions{}
			}
			return label(a.theme, 12, fmt.Sprintf("%d unreadable receipts. Existing files have not been changed.", len(a.receiptProblems)), colors.bad).Layout(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(a.desktopReceipts) == 0 {
				return a.empty(gtx, "No existing component receipts", "Installed components will appear here.")
			}
			return a.desktopList.Layout(gtx, len(a.desktopReceipts), func(gtx layout.Context, i int) layout.Dimensions {
				r := a.desktopReceipts[i]
				name := r.Name
				if name == "" {
					name = r.ID
				}
				return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return boxed(gtx, colors.surface, colors.line, 12, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(heading(a.theme, 15, name, colors.bright).Layout), layout.Rigid(label(a.theme, 12, r.Label(), colors.subtle).Layout))
					})
				})
			})
		}),
	)
}

func (a *App) componentDiscovery(gtx layout.Context) layout.Dimensions {
	if !a.sourceChoices().Customisations {
		return layout.Dimensions{}
	}
	categories := desktopcatalog.Categories[1:6]
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(heading(a.theme, 21, "Popular Categories", colors.bright).Layout),
		layout.Rigid(layout.Spacer{Height: 14}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			cols := min(len(categories), max(2, gtx.Constraints.Max.X/gtx.Dp(132)))
			rows := []layout.FlexChild{}
			for row := 0; row < (len(categories)+cols-1)/cols; row++ {
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					children := []layout.FlexChild{}
					for col := 0; col < cols; col++ {
						i := row*cols + col
						children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if i >= len(categories) {
								return layout.Dimensions{}
							}
							c := categories[i]
							id := desktopPrefix + c.ID
							if a.desktopButtons == nil {
								a.desktopButtons = map[string]*widget.Clickable{}
							}
							click := a.desktopButtons["category:"+id]
							if click == nil {
								click = new(widget.Clickable)
								a.desktopButtons["category:"+id] = click
							}
							if click.Clicked(gtx) {
								a.navigate(id)
							}
							return layout.Inset{Right: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return boxed(gtx, colors.surface2, colors.line, 14, func(gtx layout.Context) layout.Dimensions {
										return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(27), gtx.Dp(27)))
												return navigationIcons[id].Layout(gtx, colors.accent)
											}),
											layout.Rigid(layout.Spacer{Height: 10}.Layout),
											layout.Rigid(label(a.theme, 13, c.Label, colors.bright).Layout))
									})
								})
							})
						}))
					}
					return layout.Flex{}.Layout(gtx, children...)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		}),
	)
}
