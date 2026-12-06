package ui

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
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
}

func (a *App) marketNavigation() []marketNav {
	choices := a.sourceChoices()
	rows := []marketNav{{id: viewDiscover, title: "Discover"}}
	if choices.Customisations {
		rows = append(rows, marketNav{title: "Customisation", heading: true}, marketNav{id: desktopPrefix + "all", title: "Browse all"})
		for i, c := range desktopcatalog.Categories {
			if i >= 6 && !a.moreDesktopCategories {
				break
			}
			rows = append(rows, marketNav{id: desktopPrefix + c.ID, title: c.Label})
		}
		rows = append(rows, marketNav{id: "more-components", title: choose(a.moreDesktopCategories, "Fewer components", "More components")})
	}
	if choices.Apps || choices.Nix || choices.Flatpak {
		rows = append(rows, marketNav{title: "Software", heading: true}, marketNav{id: viewBrowse, title: "Browse all"})
		if choices.Apps && a.selected == model.DistroNixOS {
			rows = append(rows, marketNav{id: "software:apps", title: "Ryoku apps", source: "nix-flake"})
		}
		if choices.Nix {
			rows = append(rows, marketNav{id: "software:nix", title: "Nixpkgs", source: "nix-profile"})
		}
		if choices.Flatpak {
			rows = append(rows, marketNav{id: "software:flatpak", title: "Flatpak", source: "flatpak"})
		}
	}
	rows = append(rows, marketNav{title: "Library", heading: true})
	if a.softwareEnabled() || len(a.installedApps) > 0 {
		rows = append(rows, marketNav{id: viewInstalled, title: "Installed apps"}, marketNav{id: viewUpdates, title: "Updates"})
	}
	if choices.Customisations || len(a.desktopReceipts) > 0 {
		rows = append(rows, marketNav{id: "desktop:installed", title: "Installed desktop"})
	}
	return rows
}

func (a *App) navSelected(entry marketNav) bool {
	if entry.heading || entry.id == "more-components" {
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

func (a *App) marketNavRows(gtx layout.Context, compact bool) layout.Dimensions {
	rows := a.marketNavigation()
	rowHeight := func(row marketNav) int {
		if row.heading {
			if compact {
				return gtx.Dp(12)
			}
			return gtx.Dp(30)
		}
		return gtx.Dp(42)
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
			a.navSelection.draw(gtx, float32(offsets[i]), float32(offsets[i+1]-gtx.Dp(3)), scroll, a.motionReduced())
			break
		}
		return layout.Dimensions{Size: size}
	}, func(gtx layout.Context) layout.Dimensions {
		return a.navigationList.Layout(gtx, len(rows), func(gtx layout.Context, index int) layout.Dimensions {
			entry := rows[index]
			height := rowHeight(entry)
			gtx.Constraints.Min.Y = height
			gtx.Constraints.Max.Y = height
			if entry.heading {
				if compact {
					return layout.Dimensions{Size: gtx.Constraints.Min}
				}
				return layout.Inset{Top: 9, Left: 12}.Layout(gtx, label(a.theme, 11, entry.title, colors.dim).Layout)
			}
			if a.navButtons == nil {
				a.navButtons = map[string]*widget.Clickable{}
			}
			click := a.navButtons[entry.id]
			if click == nil {
				click = new(widget.Clickable)
				a.navButtons[entry.id] = click
			}
			if click.Clicked(gtx) {
				if entry.id == "more-components" {
					a.moreDesktopCategories = !a.moreDesktopCategories
				} else if entry.source != "" {
					a.navigate(viewBrowse)
					a.source = entry.source
				} else {
					a.navigate(entry.id)
				}
				gtx.Execute(op.InvalidateCmd{})
			}
			return layout.Inset{Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.railAction(gtx, click, entry.id, entry.title, compact, a.navSelected(entry))
			})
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
		layout.Rigid(label(a.theme, 12, fmt.Sprintf("%d listings · imported catalogue · preview build", len(entries)), colors.subtle).Layout),
		layout.Rigid(layout.Spacer{Height: 14}.Layout),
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
		a.loadImageAsset(id, "screenshot", index, []string{urls[index]})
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
			message := "Installation is not connected in this development build. Your existing Ryoku installation is untouched."
			if e.Release.DownloadPaused {
				message = e.Release.DownloadPauseReason
			}
			return boxed(gtx, colors.surface2, colors.line, 14, label(a.theme, 13, message, colors.subtle).Layout)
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
			rows = append(rows, label(a.theme, 13, part.Name+" · "+desktopViewLabel(desktopPrefix+part.Category), colors.subtle).Layout)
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
	for _, id := range []string{"tansu", "iris", "chroma"} {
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
		layout.Rigid(heading(a.theme, 20, "Discover a different desktop", colors.bright).Layout),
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
				layout.Flexed(1, label(a.theme, 12, fmt.Sprintf("%d existing installations · read-only", len(a.desktopReceipts)), colors.subtle).Layout),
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
		layout.Rigid(heading(a.theme, 21, "Make it your own", colors.bright).Layout),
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
