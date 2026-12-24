package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

const desktopPrefix = "desktop:"

func isDesktopView(view string) bool { return strings.HasPrefix(view, desktopPrefix) }

func desktopViewLabel(view string) string {
	key := strings.TrimPrefix(view, desktopPrefix)
	if key == "all" {
		return i18n.T("Browse customisation")
	}
	if key == "installed" {
		return i18n.T("Installed components")
	}
	for _, category := range desktopcatalog.Categories {
		if category.ID == key {
			return category.Label
		}
	}
	return i18n.T("Customisation")
}

func (a *App) sourceChoices() state.SourceChoices {
	if a.state != nil && a.state.Data.Sources != nil {
		choices := *a.state.Data.Sources
		if !choices.ToolsKnown {
			choices.Tools = true
		}
		if !a.state.Data.SourcesExplicit && choices.Nix && a.selected != model.DistroNixOS {
			choices.Apps = true
		}
		return choices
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
	next := state.SourceChoices{Customisations: a.setupCustom.Value, Apps: a.setupApps.Value, Nix: a.setupNix.Value, Flatpak: a.setupFlatpak.Value, Tools: a.sourceChoices().Tools && a.setupDownload, ToolsKnown: true}

	previous := a.state.Data
	a.state.Data.Sources = &next
	a.state.Data.SourcesExplicit = true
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
	if a.win != nil {
		a.startCatalogRefresh()
		a.win.Invalidate()
	}
}

func (a *App) desktopPage(gtx layout.Context) layout.Dimensions {
	if !a.sourceChoices().Customisations {
		return layout.Dimensions{}
	}
	category := strings.TrimPrefix(a.view, desktopPrefix)
	if category == "all" {
		category = ""
	}
	entries := a.arrangedEntries(category)
	facts := pageFacts{count: itemCount(entries, choose(a.pageMaker == "", len(a.arrangedMakers), 1)), controls: a.makerMenus()}
	if category != "" && len(entries) > 0 {
		facts.art = &entries[0]
	}
	if len(entries) == 0 {
		if category == "rice" {
			return a.headedEmpty(gtx, pageFacts{}, i18n.T("No rices yet"), i18n.T("Share yours from Ryogami: open your rice and press Submit to the Store."))
		}
		return a.headedEmpty(gtx, facts, i18n.T("Nothing here yet"), i18n.T("Look in another category."))
	}
	cols := tileColumns(gtx)
	return a.headed(gtx, &a.desktopList, facts, (len(entries)+cols-1)/cols, func(gtx layout.Context, row int) layout.Dimensions {
		return a.tileRow(gtx, entries, cols, row*cols)
	})
}

// arrangedEntries are a category's items as the page's menus ask for them, and
// arrangedMakers everyone who made one. Both are kept until something changes.
func (a *App) arrangedEntries(category string) []desktopcatalog.Entry {
	key := fmt.Sprint(a.catalogEpoch, len(a.desktopEntries), category, "\x00", a.pageOrigin, "\x00", a.pageMaker, a.pageOrder)
	if key != a.arrangedKey {
		all := desktopcatalog.BrowseFilter(a.desktopEntries, category, "")
		a.arrangedOrigins = nil
		for _, e := range all {
			if label := originLabel(e); label != "" && !slices.Contains(a.arrangedOrigins, label) {
				a.arrangedOrigins = append(a.arrangedOrigins, label)
			}
		}
		slices.Sort(a.arrangedOrigins)
		if !slices.Contains(a.arrangedOrigins, a.pageOrigin) {
			a.pageOrigin = ""
		}
		if a.pageOrigin != "" {
			all = slices.DeleteFunc(all, func(e desktopcatalog.Entry) bool { return originLabel(e) != a.pageOrigin })
		}
		a.arrangedKey, a.arrangedMakers = key, makersOf(all)
		if !slices.Contains(a.arrangedMakers, a.pageMaker) {
			// a refresh can take the chosen maker away
			a.pageMaker = ""
		}
		a.arranged = arrange(all, a.pageMaker, a.pageOrder)
	}
	return a.arranged
}

func (a *App) openDesktopEntry(e desktopcatalog.Entry, now time.Time) {
	if !a.sourceChoices().Customisations {
		return
	}
	a.dropGalleries()
	a.desktopSelected, a.selectedID = e.ID(), ""
	if e.Category == "bundle" {
		a.readBundle(e)
	}
	a.navigationExpanded = a.navigationExpanded && !a.narrow
	a.desktopDetailList.Position = layout.Position{}
	a.galleryIndex = 0
	a.galleryFrom = 0
	a.galleryMotionStart = time.Time{}
	a.galleryList.Position = layout.Position{}
	a.detailMotionStart = now
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) desktopClickable(key string) *kit.Click {
	if a.desktopButtons == nil {
		a.desktopButtons = map[string]*kit.Click{}
	}
	click := a.desktopButtons[key]
	if click == nil {
		click = new(kit.Click)
		a.desktopButtons[key] = click
	}
	return click
}

func statusBadge(gtx layout.Context, th *material.Theme, text string, fg, bg color.NRGBA) layout.Dimensions {
	return surface(gtx, bg, color.NRGBA{}, sharedTheme.Spec().Corner.Badge, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 3, Bottom: 3, Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			l := monoMediumLabel(th, 10, text, fg)
			l.MaxLines = 1
			return l.Layout(gtx)
		})
	})
}

// desktopPlaque is desktopClickable for a button.
func (a *App) desktopPlaque(key string) *kit.Plaque {
	if a.desktopPlaques == nil {
		a.desktopPlaques = map[string]*kit.Plaque{}
	}
	plaque := a.desktopPlaques[key]
	if plaque == nil {
		plaque = new(kit.Plaque)
		a.desktopPlaques[key] = plaque
	}
	return plaque
}

func (a *App) desktopEntryInstalled(e desktopcatalog.Entry) bool {
	for _, r := range a.desktopReceipts {
		if r.Holds(e) {
			return true
		}
	}
	return false
}

func (a *App) softwareVisible(item model.Application) bool {
	choices := a.sourceChoices()
	if item.Ecosystem != nil {
		return choices.Apps
	}
	for _, v := range item.Variants[a.selected] {
		if choices.Nix && (v.Kind == model.ProviderNixProfile || v.Kind == model.ProviderNixConfig) || choices.Flatpak && v.Kind == model.ProviderFlatpak {
			return true
		}
	}
	return false
}

func (a *App) featuredDesktopEntries() []desktopcatalog.Entry {
	var entries []desktopcatalog.Entry
	for _, id := range []string{"glasspane", "tansu", "iris"} {
		for _, e := range a.desktopEntries {
			if e.Category == "subshells" && e.Part == "" && e.Release.ID == id {
				entries = append(entries, e)
				break
			}
		}
	}
	return entries
}

// desktopEntryForReceipt is what was installed: the whole item, or the first
// part of it. Failing both it is the item those parts came from.
func (a *App) desktopEntryForReceipt(r desktopcatalog.Receipt) (desktopcatalog.Entry, bool) {
	var from desktopcatalog.Entry
	found := false
	for _, e := range a.desktopEntries {
		if r.HoldsAll(e) {
			return e, true
		}
		if !found && e.Whole() && r.Holds(e) {
			from, found = e, true
		}
	}
	return from, found
}

type installedReceiptItem struct {
	receipt     desktopcatalog.Receipt
	name        string
	entry       desktopcatalog.Entry
	hasEntry    bool
	hasUpdate   bool
	baseBucket  string // "subshells", "components", "legacy", "other"
	partLabels  []string
	isFullShell bool
}

func desktopCategoryLabel(kind string) (string, bool) {
	for _, c := range desktopcatalog.Categories {
		if c.ID == kind {
			return c.Label, true
		}
	}
	return "", false
}

func (a *App) classifyReceipt(r desktopcatalog.Receipt) installedReceiptItem {
	name := r.Name
	if name == "" {
		name = r.ID
	}
	entry, hasEntry := a.desktopEntryForReceipt(r)
	hasUpdate := hasEntry && r.HoldsAll(entry) && r.Source == "" && storeorigin.Newer(entry.Release.Version, r.Version)

	isFullShell := false
	if r.Category == "subshells" && (!hasEntry || !entry.Release.Metadata.ComponentsOnly) {
		if r.Parts == nil || slices.Contains(r.Parts, "desktop") {
			isFullShell = true
		}
	}

	var partLabels []string
	if !isFullShell && r.Category != "barstyles" {
		seen := map[string]bool{}
		for _, p := range r.Parts {
			kind, _, _ := strings.Cut(p, "/")
			if kind == "" || kind == "core" || kind == "desktop" || seen[kind] {
				continue
			}
			if lbl, ok := desktopCategoryLabel(kind); ok {
				seen[kind] = true
				partLabels = append(partLabels, lbl)
			}
		}
	}

	baseBucket := "components"
	switch {
	case r.Category == "barstyles":
		baseBucket = "legacy"
	case !hasEntry:
		baseBucket = "other"
	case isFullShell:
		baseBucket = "subshells"
	}

	return installedReceiptItem{
		receipt:     r,
		name:        name,
		entry:       entry,
		hasEntry:    hasEntry,
		hasUpdate:   hasUpdate,
		baseBucket:  baseBucket,
		partLabels:  partLabels,
		isFullShell: isFullShell,
	}
}

func (a *App) prepareInstalledReceipts() []installedReceiptItem {
	items := make([]installedReceiptItem, 0, len(a.desktopReceipts))
	for _, r := range a.desktopReceipts {
		items = append(items, a.classifyReceipt(r))
	}
	sort.Slice(items, func(i, j int) bool {
		aName := strings.ToLower(items[i].name)
		bName := strings.ToLower(items[j].name)
		if aName != bName {
			if a.installedDesktopReverse {
				return aName > bName
			}
			return aName < bName
		}
		ka := items[i].receipt.ID + ":" + items[i].receipt.Source + ":" + items[i].receipt.Category
		kb := items[j].receipt.ID + ":" + items[j].receipt.Source + ":" + items[j].receipt.Category
		return ka < kb
	})
	return items
}

type installedFilterTab struct {
	id, label string
	count     int
	accent    bool
}

// chipRow is the style's own filter row; it scrolls sideways when it is wider
// than its place.
type chipRow struct {
	kit.Filters
	list layout.List
}

// choiceChips lays out labels as the style's filter chips and calls choose with
// the one that was pressed.
func (a *App) choiceChips(gtx layout.Context, id string, labels []string, counts []int, selected int, choose func(int)) layout.Dimensions {
	if a.chipRows == nil {
		a.chipRows = map[string]*chipRow{}
	}
	row := a.chipRows[id]
	if row == nil {
		row = new(chipRow)
		a.chipRows[id] = row
	}
	row.Labels, row.Counts, row.Selected = labels, counts, selected
	gtx.Constraints.Min = image.Point{}
	dims := row.list.Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		return row.Filters.Layout(gtx, sharedTheme)
	})
	if chosen, ok := row.Changed(); ok && chosen < len(labels) {
		choose(chosen)
		gtx.Execute(op.InvalidateCmd{})
	}
	return dims
}

func (a *App) chooseInstalledTab(id string, now time.Time) {
	a.installedDesktopFilter = id
	a.desktopList.Position = layout.Position{}
	a.installedTabMotion = now
}

func (a *App) installedTabStrip(gtx layout.Context, tabs []installedFilterTab) layout.Dimensions {
	labels, counts, selected := make([]string, len(tabs)), make([]int, len(tabs)), 0
	for i, tab := range tabs {
		labels[i], counts[i] = tab.label, tab.count
		if tab.id == a.installedDesktopFilter {
			selected = i
		}
	}
	return a.choiceChips(gtx, "installed", labels, counts, selected, func(i int) { a.chooseInstalledTab(tabs[i].id, gtx.Now) })
}

// sortChip turns the order of the installed list around.
func (a *App) sortChip(gtx layout.Context, title string) layout.Dimensions {
	plaque := a.desktopPlaque("installed-sort")
	if plaque.Clicked(gtx) {
		a.installedDesktopReverse = !a.installedDesktopReverse
		a.installedTabMotion = gtx.Now
		a.desktopList.Position = layout.Position{}
		gtx.Execute(op.InvalidateCmd{})
	}
	plaque.Label, plaque.Kind, plaque.Small = title, kit.PlaqueQuiet, true
	return plaque.Layout(gtx, sharedTheme)
}

func (a *App) desktopInstalled(gtx layout.Context) layout.Dimensions {
	if a.receiptRefresh.Clicked(gtx) {
		a.desktopReceipts, a.receiptProblems = desktopcatalog.ReadReceipts(desktopcatalog.StoreStateRoot())
	}
	allItems := a.prepareInstalledReceipts()
	counts := map[string]int{}
	for _, item := range allItems {
		if item.hasUpdate {
			counts["updates"]++
		}
		counts[item.baseBucket]++
	}
	if a.installedDesktopFilter != "" && counts[a.installedDesktopFilter] == 0 {
		a.installedDesktopFilter = ""
	}

	a.syncMotion()
	tabs := []installedFilterTab{{id: "", label: i18n.T("All"), count: len(allItems)}}
	for _, spec := range []struct {
		id, label string
		accent    bool
	}{
		{"updates", i18n.T("Updates"), true},
		{"subshells", i18n.T("Subshells"), false},
		{"components", i18n.T("Component collections"), false},
		{"legacy", i18n.T("Legacy bars"), false},
		{"other", i18n.T("Other"), false},
	} {
		if counts[spec.id] > 0 {
			tabs = append(tabs, installedFilterTab{id: spec.id, label: spec.label, count: counts[spec.id], accent: spec.accent})
		}
	}

	facts := pageFacts{count: plural(len(allItems), "item"), controls: append(a.installedSwitch(), button(&a.receiptRefresh, i18n.T("Refresh"), false).Layout)}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.pageHead(gtx, facts) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(allItems) == 0 {
				return layout.Dimensions{}
			}
			sortLabel := i18n.T("Sort: A–Z")
			if a.installedDesktopReverse {
				sortLabel = i18n.T("Sort: Z–A")
			}
			return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						dims := a.installedTabStrip(gtx, tabs)
						dims.Size.X = gtx.Constraints.Max.X
						return dims
					}),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.sortChip(gtx, sortLabel)
					}),
				)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(a.receiptProblems) == 0 {
				return layout.Dimensions{}
			}
			return layout.Inset{Bottom: 12}.Layout(gtx, label(a.theme, 12, count(len(a.receiptProblems), i18n.T("1 unreadable receipt. Existing files have not been changed."), i18n.T("%d unreadable receipts. Existing files have not been changed.")), colors.bad).Layout)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(a.desktopReceipts) == 0 {
				return a.empty(gtx, i18n.T("No existing component receipts"), i18n.T("Installed components will appear here."))
			}
			cols := max(1, min(3, gtx.Constraints.Max.X/gtx.Dp(270)))
			var rows []layout.Widget
			appendGrid := func(items []installedReceiptItem) {
				for start := 0; start < len(items); start += cols {
					end := min(len(items), start+cols)
					slice := items[start:end]
					rows = append(rows, func(gtx layout.Context) layout.Dimensions {
						children := make([]layout.FlexChild, 0, cols)
						for col := 0; col < cols; col++ {
							col := col
							children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								if col >= len(slice) {
									return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
								}
								right := unit.Dp(10)
								if col == cols-1 {
									right = 0
								}
								return layout.Inset{Right: right, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return a.installedReceiptTile(gtx, slice[col])
								})
							}))
						}
						return layout.Flex{}.Layout(gtx, children...)
					})
				}
			}

			if a.installedDesktopFilter != "" {
				var filtered []installedReceiptItem
				for _, item := range allItems {
					if (a.installedDesktopFilter == "updates" && item.hasUpdate) || item.baseBucket == a.installedDesktopFilter {
						filtered = append(filtered, item)
					}
				}
				appendGrid(filtered)
			} else {
				grouped := map[string][]installedReceiptItem{}
				for _, item := range allItems {
					key := item.baseBucket
					if item.hasUpdate {
						key = "updates"
					}
					grouped[key] = append(grouped[key], item)
				}
				sections := []struct {
					key, title string
				}{
					{"updates", i18n.T("Updates available")},
					{"subshells", i18n.T("Subshells")},
					{"components", i18n.T("Component collections")},
					{"legacy", i18n.T("Legacy bars")},
					{"other", i18n.T("Other installed")},
				}
				var visibleSections []struct {
					title string
					items []installedReceiptItem
				}
				for _, sec := range sections {
					if items := grouped[sec.key]; len(items) > 0 {
						visibleSections = append(visibleSections, struct {
							title string
							items []installedReceiptItem
						}{sec.title, items})
					}
				}
				for secIdx, sec := range visibleSections {
					topPad := unit.Dp(12)
					if secIdx == 0 && engraved() {
						topPad = 0
					}
					title := sec.title
					mark := fmt.Sprintf("%s · %d", kit.Ordinal(secIdx+1, len(visibleSections)), len(sec.items))
					rows = append(rows, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: topPad, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.ruledSectionHead(gtx, title, mark)
						})
					})
					appendGrid(sec.items)
				}
			}
			listStart := a.motionStart
			if a.installedTabMotion.After(listStart) {
				listStart = a.installedTabMotion
			}
			return a.scrollList(gtx, &a.desktopList, len(rows), func(gtx layout.Context, row int) layout.Dimensions {
				return a.staggerReveal(gtx, listStart, row, 0, 14, 260*time.Millisecond, 28*time.Millisecond, rows[row])
			})
		}),
	)
}

func (a *App) installedReceiptTile(gtx layout.Context, item installedReceiptItem) layout.Dimensions {
	r := item.receipt
	name := item.name
	entry, hasEntry := item.entry, item.hasEntry

	var metaParts []string
	if hasEntry && originLabel(entry) != "" {
		metaParts = append(metaParts, originWord(originLabel(entry)))
	}
	if hasEntry && entry.Release.Author != "" {
		metaParts = append(metaParts, entry.Release.Author)
	}
	switch {
	case r.Category == "barstyles":
		metaParts = append(metaParts, i18n.T("Legacy bar"))
	case item.isFullShell:
		metaParts = append(metaParts, i18n.T("Full subshell"))
	case len(item.partLabels) > 0 && len(item.partLabels) <= 2:
		metaParts = append(metaParts, strings.Join(item.partLabels, ", "))
	case len(item.partLabels) > 2:
		metaParts = append(metaParts, i18n.Tf("%d components (%s, +%d)", len(r.Parts), item.partLabels[0], len(item.partLabels)-1))
	case len(r.Parts) == 1:
		metaParts = append(metaParts, i18n.T("1 component"))
	case len(r.Parts) > 1:
		metaParts = append(metaParts, i18n.Tf("%d components", len(r.Parts)))
	}
	meta := strings.Join(metaParts, " · ")

	var click *kit.Click
	hovered := false
	if hasEntry {
		click = a.desktopClickable("receipt:" + r.Category + ":" + r.Source + ":" + r.ID)
		if click.Clicked(gtx) {
			a.openDesktopEntry(entry, gtx.Now)
			gtx.Execute(op.InvalidateCmd{})
		}
		hovered = lit(gtx, click)
	}
	bg := colors.surface
	border := cardEdge()
	chevronColor := colors.dim
	if hovered {
		bg = blendColor(colors.surface, colors.surface2, 0.35)
		border = litEdge(gtx, click)
		chevronColor = colors.accent
	}

	card := func(gtx layout.Context) layout.Dimensions {
		return mediaSurface(gtx, bg, border, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					size := image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.X*9/16)
					if hasEntry {
						return a.cardPicture(gtx, entry, size)
					}
					if size.X <= 0 || size.Y <= 0 {
						return layout.Dimensions{}
					}
					gtx.Constraints = layout.Exact(size)
					fill(gtx, colors.surface2)
					return layout.Center.Layout(gtx, heading(a.theme, 15, name, colors.subtle).Layout)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										l := heading(a.theme, 16, name, colors.bright)
										l.MaxLines = 1
										return l.Layout(gtx)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if !hasEntry {
											return layout.Dimensions{}
										}
										side := gtx.Dp(15)
										gtx.Constraints = layout.Exact(image.Pt(side, side))
										return navIcon(gtx, "expand", chevronColor)
									}),
								)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if meta == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									l := label(a.theme, 12, meta, colors.subtle)
									l.MaxLines = 1
									return l.Layout(gtx)
								})
							}),
							layout.Rigid(layout.Spacer{Height: 10}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								badges := []layout.FlexChild{
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return statusBadge(gtx, a.theme, i18n.Tf("Installed %s", r.Version), colors.ok, blendColor(colors.surface2, colors.ok, 0.14))
									}),
								}
								if item.hasUpdate {
									badges = append(badges,
										layout.Rigid(layout.Spacer{Width: 6}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return statusBadge(gtx, a.theme, i18n.Tf("Update %s", entry.Release.Version), colors.accent, blendColor(colors.surface2, colors.accent, 0.16))
										}),
									)
								} else if r.Source != "" {
									badges = append(badges,
										layout.Rigid(layout.Spacer{Width: 6}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return statusBadge(gtx, a.theme, r.Source, colors.subtle, colors.surface2)
										}),
									)
								}
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx, badges...)
							}),
						)
					})
				}),
			)
		})
	}
	if click != nil {
		return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return a.hoverLift(gtx, "receipt:"+r.Category+":"+r.Source+":"+r.ID, click, card)
		})
	}
	return card(gtx)
}
