package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"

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

type navGroupSpec struct {
	head     marketNav
	children []marketNavNode
}

type marketNavNode struct {
	nav      marketNav
	children []marketNav
}

type animatedNavRow struct {
	nav            marketNav
	scale          float32
	expandProgress float32
}

func (a *App) marketNavGroups() []navGroupSpec {
	choices := a.sourceChoices()
	var groups []navGroupSpec
	addGroup := func(id, title string, children []marketNavNode) {
		if len(children) == 0 {
			return
		}
		open := !a.collapsedGroups[id]
		groups = append(groups, navGroupSpec{
			head:     marketNav{id: id, title: title, heading: true, expanded: open},
			children: children,
		})
	}
	if choices.Customisations {
		children := []marketNavNode{{nav: marketNav{id: desktopPrefix + "all", title: "Browse all", depth: 1}}}
		for _, c := range desktopcatalog.Categories[:6] {
			children = append(children, marketNavNode{nav: marketNav{id: desktopPrefix + c.ID, title: c.Label, depth: 1}})
		}
		var moreChildren []marketNav
		for _, c := range desktopcatalog.Categories[6:] {
			moreChildren = append(moreChildren, marketNav{id: desktopPrefix + c.ID, title: c.Label, depth: 2})
		}
		children = append(children, marketNavNode{
			nav:      marketNav{id: "more-components", title: "More components", heading: true, depth: 1, expanded: a.moreDesktopCategories},
			children: moreChildren,
		})
		addGroup("group:custom", "Customisation", children)
	}
	if a.softwareEnabled() {
		children := []marketNavNode{{nav: marketNav{id: viewBrowse, title: "Browse all", depth: 1}}}
		if choices.Apps && a.selected == model.DistroNixOS {
			children = append(children, marketNavNode{nav: marketNav{id: "software:apps", title: "Ryoku apps", source: "nix-flake", depth: 1}})
		}
		if choices.Nix {
			children = append(children, marketNavNode{nav: marketNav{id: "software:nix", title: "Nixpkgs", source: "nix-profile", depth: 1}})
		}
		if choices.Flatpak {
			children = append(children, marketNavNode{nav: marketNav{id: "software:flatpak", title: "Flatpak", source: "flatpak", depth: 1}})
		}
		addGroup("group:software", "Software", children)
	}
	var library []marketNavNode
	if a.softwareEnabled() || len(a.installedApps) > 0 {
		library = append(library,
			marketNavNode{nav: marketNav{id: viewInstalled, title: "Installed apps", depth: 1}},
			marketNavNode{nav: marketNav{id: viewUpdates, title: "Updates", depth: 1}},
		)
	}
	if choices.Customisations || len(a.desktopReceipts) > 0 {
		library = append(library, marketNavNode{nav: marketNav{id: "desktop:installed", title: "Installed desktop", depth: 1}})
	}
	addGroup("group:library", "Library", library)
	return groups
}

func (a *App) marketNavigation() []marketNav {
	rows := []marketNav{{id: viewDiscover, title: "Discover"}}
	for _, g := range a.marketNavGroups() {
		rows = append(rows, g.head)
		if !g.head.expanded {
			continue
		}
		for _, child := range g.children {
			rows = append(rows, child.nav)
			if child.nav.heading && child.nav.expanded {
				rows = append(rows, child.children...)
			}
		}
	}
	return rows
}

func (a *App) navGroupProgress(gtx layout.Context, id string, open bool) float32 {
	if a.navGroupMotion == nil {
		a.navGroupMotion = map[string]*anim.Tween{}
	}
	tween := a.navGroupMotion[id]
	if tween == nil {
		tween = &anim.Tween{
			Duration: 220 * time.Millisecond,
			Ease:     anim.EaseChisel,
		}
		a.navGroupMotion[id] = tween
	}
	target := float32(0)
	if open {
		target = 1
	}
	tween.Set(gtx, target)
	if a.motionReduced() {
		return target
	}
	return tween.Value(gtx)
}

func (a *App) animatedMarketNavigation(gtx layout.Context) []animatedNavRow {
	rows := []animatedNavRow{{nav: marketNav{id: viewDiscover, title: "Discover"}, scale: 1}}
	for _, g := range a.marketNavGroups() {
		groupScale := a.navGroupProgress(gtx, g.head.id, g.head.expanded)
		rows = append(rows, animatedNavRow{nav: g.head, scale: 1, expandProgress: groupScale})
		if groupScale <= 0.001 {
			continue
		}
		for _, child := range g.children {
			if !child.nav.heading {
				rows = append(rows, animatedNavRow{nav: child.nav, scale: groupScale})
				continue
			}
			childProgress := a.navGroupProgress(gtx, child.nav.id, child.nav.expanded)
			rows = append(rows, animatedNavRow{nav: child.nav, scale: groupScale, expandProgress: childProgress})
			nestedScale := groupScale * childProgress
			if nestedScale <= 0.001 {
				continue
			}
			for _, leaf := range child.children {
				rows = append(rows, animatedNavRow{nav: leaf, scale: nestedScale})
			}
		}
	}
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
	a.syncMotion()
	rawRows := a.animatedMarketNavigation(gtx)
	baseRowHeight := func(row marketNav) int {
		if compact {
			return gtx.Dp(44)
		}
		if row.heading && row.depth == 0 {
			return gtx.Dp(48)
		}
		return gtx.Dp(40)
	}
	type visibleNavRow struct {
		animatedNavRow
		baseHeight int
		height     int
		bottomGap  int
	}
	rows := make([]visibleNavRow, 0, len(rawRows))
	for _, r := range rawRows {
		bh := baseRowHeight(r.nav)
		gap := gtx.Dp(2)
		h, g := bh, gap
		if r.scale < 0.999 {
			h = int(math.Round(float64(bh) * float64(r.scale)))
			g = int(math.Round(float64(gap) * float64(r.scale)))
		}
		if h <= 0 {
			continue
		}
		rows = append(rows, visibleNavRow{
			animatedNavRow: r,
			baseHeight:     bh,
			height:         h,
			bottomGap:      g,
		})
	}
	offsets := make([]int, len(rows)+1)
	for i, row := range rows {
		offsets[i+1] = offsets[i] + row.height
	}
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Min
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		for i, row := range rows {
			if !a.navSelected(row.nav) {
				continue
			}
			first := min(max(a.navigationList.Position.First, 0), len(rows))
			scroll := offsets[first] + a.navigationList.Position.Offset
			a.navSelection.draw(gtx, float32(offsets[i]), float32(offsets[i+1]-row.bottomGap), scroll, a.motionReduced())
			break
		}
		return layout.Dimensions{Size: size}
	}, func(gtx layout.Context) layout.Dimensions {
		return a.navigationList.Layout(gtx, len(rows), func(gtx layout.Context, index int) layout.Dimensions {
			entry := rows[index]
			if a.navButtons == nil {
				a.navButtons = map[string]*widget.Clickable{}
			}
			click := a.navButtons[entry.nav.id]
			if click == nil {
				click = new(widget.Clickable)
				a.navButtons[entry.nav.id] = click
			}
			if entry.scale >= 0.5 && click.Clicked(gtx) {
				if entry.nav.heading {
					a.toggleNavGroup(entry.nav.id)
				} else if entry.nav.source != "" {
					a.navigate(viewBrowse)
					a.source = entry.nav.source
				} else {
					a.navigate(entry.nav.id)
				}
				gtx.Execute(op.InvalidateCmd{})
			}
			continues := index+1 < len(rows) && rows[index+1].nav.depth >= entry.nav.depth
			rowWidth := gtx.Constraints.Max.X
			rowGTX := gtx
			rowGTX.Constraints.Min = image.Pt(rowWidth, entry.baseHeight)
			rowGTX.Constraints.Max = image.Pt(rowWidth, entry.baseHeight)
			if entry.scale < 0.999 {
				defer clip.Rect{Max: image.Pt(rowWidth, entry.height)}.Push(gtx.Ops).Pop()
				defer paint.PushOpacity(gtx.Ops, entry.scale*entry.scale).Pop()
				yOff := -int(float32(entry.baseHeight-entry.height) * 0.25)
				defer op.Offset(image.Pt(0, yOff)).Push(gtx.Ops).Pop()
				layout.Inset{Bottom: 2}.Layout(rowGTX, func(gtx layout.Context) layout.Dimensions {
					return a.treeRow(gtx, click, entry.animatedNavRow, compact, continues)
				})
				return layout.Dimensions{Size: image.Pt(rowWidth, entry.height)}
			}
			return layout.Inset{Bottom: 2}.Layout(rowGTX, func(gtx layout.Context) layout.Dimensions {
				return a.treeRow(gtx, click, entry.animatedNavRow, compact, continues)
			})
		})
	})
}

func treeIconX(depth int) unit.Dp { return unit.Dp(18 + depth*19) }

func (a *App) navRowHoverLean(gtx layout.Context, id string, lit bool) int {
	if a.motionReduced() {
		return 0
	}
	if a.navHoverLean == nil {
		a.navHoverLean = map[string]*anim.Tween{}
	}
	tw := a.navHoverLean[id]
	if tw == nil {
		tw = &anim.Tween{Duration: 180 * time.Millisecond, Ease: anim.EaseChisel}
		a.navHoverLean[id] = tw
	}
	target := float32(0)
	if lit {
		target = 1
	}
	tw.Set(gtx, target)
	return int(math.Round(float64(gtx.Dp(2)) * float64(tw.Value(gtx))))
}

func (a *App) navGroupHoldsSelection(groupID string) bool {
	switch groupID {
	case "group:custom":
		return isDesktopView(a.view) && a.view != "desktop:installed"
	case "group:software":
		return a.view == viewBrowse || a.selectedID != ""
	case "group:library":
		return a.view == viewInstalled || a.view == viewUpdates || a.view == "desktop:installed"
	case "more-components":
		for _, c := range desktopcatalog.Categories[6:] {
			if a.view == desktopPrefix+c.ID {
				return true
			}
		}
	}
	return false
}

func (a *App) navRowDecoration(row marketNav) (numeral, gloss, trailing string, trailingLit, holds bool) {
	switch row.id {
	case viewDiscover:
		numeral = "00"
	case "group:custom":
		numeral = "01"
		holds = a.navGroupHoldsSelection("group:custom")
		trailing = fmt.Sprintf("%d", len(desktopcatalog.Categories)+1)
	case "group:software":
		numeral = "02"
		holds = a.navGroupHoldsSelection("group:software")
	case "group:library":
		numeral = "03"
		holds = a.navGroupHoldsSelection("group:library")
	case "more-components":
		holds = a.navGroupHoldsSelection("more-components")
		trailing = fmt.Sprintf("%d", len(desktopcatalog.Categories[6:]))
	case viewInstalled:
		if len(a.installedApps) > 0 {
			trailing = fmt.Sprintf("%d", len(a.installedApps))
		}
	case viewUpdates:
		if len(a.updateApps) > 0 {
			trailing = fmt.Sprintf("%d", len(a.updateApps))
			trailingLit = true
		}
	case "desktop:installed":
		if len(a.desktopReceipts) > 0 {
			trailing = fmt.Sprintf("%d", len(a.desktopReceipts))
		}
	}
	if desktopLook.Gloss && row.depth == 0 {
		gloss = navGloss(row.id)
	}
	return numeral, gloss, trailing, trailingLit, holds
}

func (a *App) treeRow(gtx layout.Context, click *widget.Clickable, animRow animatedNavRow, compact, continues bool) layout.Dimensions {
	row := animRow.nav
	selected := a.navSelected(row)
	hovered := click.Hovered() || gtx.Focused(click)
	numeral, gloss, trailing, trailingLit, holds := a.navRowDecoration(row)
	fg := colors.subtle
	if selected {
		fg = colors.accent
	} else if row.heading || hovered {
		fg = colors.bright
	}
	size := gtx.Constraints.Min
	if !compact && row.depth > 0 {
		line := blendColor(colors.rail, colors.subtle, 0.23)
		activeGuide := a.navGroupHoldsSelection("group:custom") || a.navGroupHoldsSelection("group:software") || a.navGroupHoldsSelection("group:library")
		if activeGuide && (selected || row.depth == 1 && a.navGroupHoldsSelection("group:custom") && strings.HasPrefix(row.id, desktopPrefix) ||
			row.depth == 1 && a.navGroupHoldsSelection("group:software") && (row.id == viewBrowse || row.source != "") ||
			row.depth == 1 && a.navGroupHoldsSelection("group:library") && (row.id == viewInstalled || row.id == viewUpdates || row.id == "desktop:installed") ||
			row.depth == 2 && a.navGroupHoldsSelection("more-components")) {
			line = blendColor(colors.rail, colors.accent, 0.45)
		}
		for level := 1; level <= row.depth; level++ {
			x := gtx.Dp(treeIconX(level) - 12)
			bottom := size.Y + gtx.Dp(2)
			if level == row.depth && !continues {
				bottom = size.Y / 2
			}
			paint.FillShape(gtx.Ops, line, clip.Rect(image.Rect(x, 0, x+1, bottom)).Op())
			if level == row.depth {
				y := size.Y / 2
				branchColor := line
				if selected {
					branchColor = colors.accent
				}
				paint.FillShape(gtx.Ops, branchColor, clip.Rect(image.Rect(x, y, x+gtx.Dp(8), y+1)).Op())
			}
		}
	}
	lean := 0
	if !compact {
		lean = a.navRowHoverLean(gtx, row.id, hovered && !selected)
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(row.title).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		bg := colors.rail
		if hovered {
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
				if animRow.expandProgress >= 0.5 {
					glyph = "tree-folder-open"
				}
			}
			drawIcon := func(id string, x int, edge unit.Dp, angle float32) {
				side := gtx.Dp(edge)
				y := (size.Y - side) / 2
				off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
				if angle != 0 {
					c := f32.Pt(float32(side)/2, float32(side)/2)
					rot := op.Affine(f32.Affine2D{}.Rotate(c, angle)).Push(gtx.Ops)
					ctx := gtx
					ctx.Constraints = layout.Exact(image.Pt(side, side))
					navIcon(ctx, id, fg)
					rot.Pop()
				} else {
					ctx := gtx
					ctx.Constraints = layout.Exact(image.Pt(side, side))
					navIcon(ctx, id, fg)
				}
				off.Pop()
			}
			if compact {
				drawIcon(glyph, (size.X-gtx.Dp(22))/2, 22, 0)
				return layout.Dimensions{Size: size}
			}
			iconX := gtx.Dp(treeIconX(row.depth)) + lean
			if row.heading {
				angle := animRow.expandProgress * float32(math.Pi/2)
				drawIcon("expand", iconX-gtx.Dp(17), 14, angle)
			}

			labelX := iconX
			if numeral != "" {
				numColor := colors.dim
				if selected || holds || (row.heading && animRow.expandProgress >= 0.5) {
					numColor = colors.accent
				} else if hovered {
					numColor = colors.bright
				}
				numGtx := gtx
				numGtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(26), size.Y)}
				numRec := op.Record(gtx.Ops)
				numDims := monoMediumLabel(a.theme, 11, numeral, numColor).Layout(numGtx)
				numCall := numRec.Stop()
				off := op.Offset(image.Pt(iconX, max(0, (size.Y-numDims.Size.Y)/2))).Push(gtx.Ops)
				numCall.Add(gtx.Ops)
				off.Pop()
				labelX = iconX + numDims.Size.X + gtx.Dp(9)
			} else {
				drawIcon(glyph, iconX, 18, 0)
				labelX = iconX + gtx.Dp(26)
			}

			rightEnd := size.X - gtx.Dp(8)
			if trailing != "" {
				trailColor := colors.dim
				if trailingLit {
					trailColor = colors.accent
				}
				trailGtx := gtx
				trailGtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(40), size.Y)}
				trailRec := op.Record(gtx.Ops)
				trailDims := monoLabel(a.theme, 10, trailing, trailColor).Layout(trailGtx)
				trailCall := trailRec.Stop()
				rightEnd -= trailDims.Size.X
				off := op.Offset(image.Pt(rightEnd, max(0, (size.Y-trailDims.Size.Y)/2))).Push(gtx.Ops)
				trailCall.Add(gtx.Ops)
				off.Pop()
				rightEnd -= gtx.Dp(6)
			}

			if gloss != "" && rightEnd-labelX > gtx.Dp(110) {
				glossGtx := gtx
				glossGtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(40), size.Y)}
				glossRec := op.Record(gtx.Ops)
				glossDims := jpLabel(a.theme, 10, gloss, colors.dim).Layout(glossGtx)
				glossCall := glossRec.Stop()
				rightEnd -= glossDims.Size.X
				off := op.Offset(image.Pt(rightEnd, max(0, (size.Y-glossDims.Size.Y)/2))).Push(gtx.Ops)
				glossCall.Add(gtx.Ops)
				off.Pop()
				rightEnd -= gtx.Dp(6)
			}

			labelGTX := gtx
			labelGTX.Constraints = layout.Constraints{Max: image.Pt(max(0, rightEnd-labelX), size.Y)}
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
						return layout.Inset{Right: 10, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.staggerReveal(gtx, a.motionStart, i, 0, 16, 280*time.Millisecond, 32*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
								return a.desktopTile(gtx, entries[i])
							})
						})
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

func (a *App) openDesktopEntry(e desktopcatalog.Entry, now time.Time) {
	if !isDesktopView(a.view) || a.view == "desktop:installed" {
		a.navigate(desktopPrefix + e.Category)
	}
	a.desktopSelected = e.ID()
	a.desktopDetailList.Position = layout.Position{}
	a.detailRailList.Position = layout.Position{}
	a.galleryIndex = 0
	a.desktopMessage = ""
	a.desktopMessageBad = false
	a.detailMotionStart = now
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) desktopTile(gtx layout.Context, e desktopcatalog.Entry) layout.Dimensions {
	click := a.desktopClickable(e.ID())
	if click.Clicked(gtx) {
		a.openDesktopEntry(e, gtx.Now)
		gtx.Execute(op.InvalidateCmd{})
	}
	border := mediaBorder()
	if click.Hovered() || gtx.Focused(click) {
		border = colors.accent
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return a.hoverLift(gtx, "tile:"+e.ID(), click, func(gtx layout.Context) layout.Dimensions {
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
	})
}

func (a *App) desktopClickable(key string) *widget.Clickable {
	if a.desktopButtons == nil {
		a.desktopButtons = map[string]*widget.Clickable{}
	}
	click := a.desktopButtons[key]
	if click == nil {
		click = new(widget.Clickable)
		a.desktopButtons[key] = click
	}
	return click
}

func statusBadge(gtx layout.Context, th *material.Theme, text string, fg, bg color.NRGBA) layout.Dimensions {
	return cutPanel(gtx, bg, color.NRGBA{}, 6, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 3, Bottom: 3, Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			l := monoMediumLabel(th, 10, text, fg)
			l.MaxLines = 1
			return l.Layout(gtx)
		})
	})
}

func (a *App) desktopEntryInstalled(e desktopcatalog.Entry) bool {
	for _, r := range a.desktopReceipts {
		if r.Holds(e) {
			return true
		}
	}
	return false
}

func (a *App) desktopStageArtwork(gtx layout.Context, e desktopcatalog.Entry, index int, tickProgress float32) layout.Dimensions {
	width := gtx.Constraints.Max.X
	height := min(gtx.Dp(460), max(gtx.Dp(220), width*9/16))
	size := image.Pt(width, min(height, gtx.Constraints.Max.Y))
	if size.X <= 0 || size.Y <= 0 {
		return layout.Dimensions{}
	}
	gtx.Constraints = layout.Exact(size)
	urls := e.Artwork()
	id := "desktop:" + e.Release.ID
	if index < len(urls) && a.win != nil {
		a.loadDesktopArtwork(id, index, urls[index])
	}
	return mediaSurface(gtx, colors.surface2, mediaBorder(), func(gtx layout.Context) layout.Dimensions {
		drawSlide := func(slideIdx int) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				if slideIdx >= 0 && slideIdx < len(urls) && a.win != nil {
					a.loadDesktopArtwork(id, slideIdx, urls[slideIdx])
				}
				if art, ok := a.screenshot(id, slideIdx); ok && len(urls) > slideIdx {
					return widget.Image{Src: art, Fit: widget.Cover, Position: layout.Center}.Layout(gtx)
				}
				fill(gtx, colors.surface2)
				return layout.Center.Layout(gtx, heading(a.theme, 18, e.Release.Name, colors.subtle).Layout)
			}
		}
		fromIdx := min(a.galleryFrom, max(0, len(urls)-1))
		a.gallerySlide(gtx, drawSlide(fromIdx), drawSlide(index))
		if len(urls) > 1 {
			side := gtx.Dp(34)
			for i, click := range []*widget.Clickable{&a.galleryPrevious, &a.galleryNext} {
				x := gtx.Dp(10)
				iconID, name := "collapse", "Previous image"
				if i == 1 {
					x = size.X - side - gtx.Dp(10)
					iconID, name = "expand", "Next image"
				}
				off := op.Offset(image.Pt(x, (size.Y-side)/2)).Push(gtx.Ops)
				ctx := gtx
				ctx.Constraints = layout.Exact(image.Pt(side, side))
				click.Layout(ctx, func(gtx layout.Context) layout.Dimensions {
					semantic.LabelOp(name).Add(gtx.Ops)
					bg := withAlpha(colors.bg, 150)
					fg := colors.bright
					if click.Hovered() || gtx.Focused(click) {
						bg = withAlpha(colors.bg, 220)
						fg = colors.accent
					}
					kit.Fill(gtx, sharedTheme, image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(6), bg)
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
						return navigationIcons[iconID].Layout(gtx, fg)
					})
				})
				off.Pop()
			}
			// Bottom slide pip indicators
			pipGap := gtx.Dp(6)
			totalW := 0
			for i := range urls {
				if i == index {
					totalW += gtx.Dp(20)
				} else {
					totalW += gtx.Dp(6)
				}
				if i < len(urls)-1 {
					totalW += pipGap
				}
			}
			px := (size.X - totalW) / 2
			py := size.Y - gtx.Dp(16)
			for i := range urls {
				pw := gtx.Dp(6)
				ink := withAlpha(colors.bright, 140)
				if i == index {
					pw = gtx.Dp(20)
					ink = colors.accent
				}
				kit.FillCut(gtx.Ops, image.Rect(px, py, px+pw, py+gtx.Dp(4)), 2, ink)
				px += pw + pipGap
			}
		}
		drawAnimatedCornerTicks(gtx, size, colors.strong, tickProgress)
		return layout.Dimensions{Size: size}
	})
}

func (a *App) desktopDetail(gtx layout.Context, e desktopcatalog.Entry) layout.Dimensions {
	if a.desktopBack.Clicked(gtx) {
		a.desktopSelected = ""
		a.desktopMessage = ""
		gtx.Execute(op.InvalidateCmd{})
		return layout.Dimensions{}
	}
	if a.galleryPrevious.Clicked(gtx) {
		a.setGalleryIndex(a.galleryIndex-1, len(e.Artwork()), gtx.Now)
	}
	if a.galleryNext.Clicked(gtx) {
		a.setGalleryIndex(a.galleryIndex+1, len(e.Artwork()), gtx.Now)
	}

	var matchingReceipts []desktopcatalog.Receipt
	for _, r := range a.desktopReceipts {
		if r.Holds(e) {
			matchingReceipts = append(matchingReceipts, r)
		}
	}

	var relatedParts []desktopcatalog.Entry
	relatedTitle := "Included components"
	if e.Part == "" {
		for _, part := range a.desktopEntries {
			if part.Release.ID == e.Release.ID && part.Part != "" {
				relatedParts = append(relatedParts, part)
			}
		}
	} else {
		relatedTitle = "More from " + e.Release.Name
		for _, part := range a.desktopEntries {
			if part.Release.ID == e.Release.ID && part.Part != "" && part.ID() != e.ID() {
				relatedParts = append(relatedParts, part)
			}
		}
	}

	var parentCollection *desktopcatalog.Entry
	if e.Part != "" {
		for i := range a.desktopEntries {
			if a.desktopEntries[i].Release.ID == e.Release.ID && a.desktopEntries[i].Part == "" {
				parentCollection = &a.desktopEntries[i]
				break
			}
		}
	}

	kindLabel := "SUBSHELL"
	if e.Part != "" {
		kindLabel = strings.ToUpper(desktopViewLabel(desktopPrefix + e.Category))
	} else if e.Release.Metadata.ComponentsOnly {
		kindLabel = "COMPONENT COLLECTION"
	}

	action, message, enabled, _ := a.desktopInstallInfo(e)

	buildPrimaryRows := func(colGTX layout.Context) []layout.Widget {
		rows := []layout.Widget{
			// Compact top utility bar
			func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return marketButton{theme: a.theme, click: &a.desktopBack, text: "← Back to listings", Inset: layout.Inset{Top: 6, Bottom: 6, Left: 12, Right: 12}}.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if parentCollection == nil {
							return layout.Dimensions{}
						}
						pc := *parentCollection
						btn := a.desktopClickable("parent:" + pc.ID())
						if btn.Clicked(gtx) {
							a.openDesktopEntry(pc, gtx.Now)
						}
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return marketButton{theme: a.theme, click: btn, text: "← " + pc.Name, Inset: layout.Inset{Top: 6, Bottom: 6, Left: 12, Right: 12}}.Layout(gtx)
						})
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return statusBadge(gtx, a.theme, kindLabel, colors.subtle, colors.surface2)
					}),
				)
			},
			// Beat 1: 16:9 Media Stage with aperture reveal + animated corner ticks
			func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						dims, _ := a.apertureReveal(gtx, a.detailMotionStart, func(gtx layout.Context) layout.Dimensions {
							return a.desktopStageArtwork(gtx, e, a.galleryIndex, 1)
						})
						if !a.motionReduced() && !a.detailMotionStart.IsZero() {
							elapsed := float32(gtx.Now.Sub(a.detailMotionStart)) / float32(360*time.Millisecond)
							if elapsed < 1 {
								drawAnimatedCornerTicks(gtx, dims.Size, colors.strong, anim.EaseChisel(max(0, elapsed)))
							}
						}
						return dims
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						total := max(1, len(e.Artwork()))
						idx := min(a.galleryIndex+1, total)
						caption := fmt.Sprintf("FIG. %s · %s · v%s", kit.Ordinal(idx, total), strings.ToUpper(e.Release.Author), e.Release.Version)
						return layout.Inset{Top: 6}.Layout(gtx, monoLabel(a.theme, 10, caption, colors.dim).Layout)
					}),
				)
			},
			// Beat 2: YouTube Title + Creator & Action Row
			func(gtx layout.Context) layout.Dimensions {
				return a.staggerReveal(gtx, a.detailMotionStart, 1, 0, 14, 280*time.Millisecond, 55*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(heading(a.theme, 24, e.Name, colors.bright).Layout),
						layout.Rigid(layout.Spacer{Height: 10}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return cutPanel(gtx, blendColor(colors.surface2, colors.accent, 0.16), colors.line, 6, func(gtx layout.Context) layout.Dimensions {
										side := gtx.Dp(38)
										gtx.Constraints = layout.Exact(image.Pt(side, side))
										return layout.Center.Layout(gtx, monoMediumLabel(a.theme, 13, initials(e.Release.Author), colors.accent).Layout)
									})
								}),
								layout.Rigid(layout.Spacer{Width: 12}.Layout),
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									subLine := "v" + e.Release.Version + " · " + strings.ToLower(kindLabel)
									if e.Release.Author != "" {
										subLine = "v" + e.Release.Version
									}
									return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											authorName := e.Release.Author
											if authorName == "" {
												authorName = "Ryoku Catalogue"
											}
											l := mediumLabel(a.theme, 14, authorName, colors.bright)
											l.MaxLines = 1
											return l.Layout(gtx)
										}),
										layout.Rigid(layout.Spacer{Height: 2}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											children := []layout.FlexChild{
												layout.Rigid(monoLabel(a.theme, 11, subLine, colors.subtle).Layout),
											}
											for _, r := range matchingReceipts {
												r := r
												children = append(children,
													layout.Rigid(layout.Spacer{Width: 8}.Layout),
													layout.Rigid(func(gtx layout.Context) layout.Dimensions {
														return statusBadge(gtx, a.theme, r.Label(), colors.ok, blendColor(colors.surface2, colors.ok, 0.14))
													}),
												)
											}
											return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
										}),
									)
								}),
								layout.Rigid(layout.Spacer{Width: 12}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									btnGtx := gtx
									if enabled && a.desktopInstallButton.Clicked(btnGtx) {
										a.installDesktop(e)
									}
									if !enabled {
										btnGtx = btnGtx.Disabled()
									}
									return button(a.theme, &a.desktopInstallButton, action, true).Layout(btnGtx)
								}),
							)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if a.desktopMessage == "" && a.desktopJob == "" {
								return layout.Dimensions{}
							}
							txt := a.desktopMessage
							ink := colors.ok
							if a.desktopMessageBad {
								ink = colors.bad
							}
							if a.desktopJob != "" {
								txt = "Installing " + a.desktopJob + "…"
								ink = colors.accent
							}
							return layout.Inset{Top: 10}.Layout(gtx, label(a.theme, 12, txt, ink).Layout)
						}),
					)
				})
			},
			// Beat 3: YouTube-style Description Box
			func(gtx layout.Context) layout.Dimensions {
				return a.staggerReveal(gtx, a.detailMotionStart, 2, 0, 14, 280*time.Millisecond, 55*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
					partCount := 0
					for _, p := range a.desktopEntries {
						if p.Release.ID == e.Release.ID && p.Part != "" {
							partCount++
						}
					}
					spec := fmt.Sprintf("v%s  ·  %s  ·  BUNDLED CATALOGUE", e.Release.Version, kindLabel)
					if partCount > 0 && e.Part == "" {
						spec = fmt.Sprintf("v%s  ·  %d COMPONENTS  ·  %s", e.Release.Version, partCount, kindLabel)
					}
					return cutPanel(gtx, colors.surface, colors.line, 8, func(gtx layout.Context) layout.Dimensions {
						return layout.UniformInset(14).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(monoMediumLabel(a.theme, 11, spec, colors.subtle).Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if e.Release.Description == "" {
										return layout.Dimensions{}
									}
									return layout.Inset{Top: 8}.Layout(gtx, label(a.theme, 13, e.Release.Description, colors.bright).Layout)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Inset{Top: 10}.Layout(gtx, label(a.theme, 12, message, colors.dim).Layout)
								}),
							)
						})
					})
				})
			},
		}

		// Beat 4: Included / Sibling Components
		if len(relatedParts) > 0 {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return a.staggerReveal(gtx, a.detailMotionStart, 3, 0, 14, 280*time.Millisecond, 55*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return a.ruledSectionHead(gtx, relatedTitle, kit.Pad2(len(relatedParts)))
					})
				})
			})
			cols := 2
			if colGTX.Constraints.Max.X < colGTX.Dp(520) {
				cols = 1
			}
			for start := 0; start < len(relatedParts); start += cols {
				end := min(len(relatedParts), start+cols)
				slice := relatedParts[start:end]
				rowOrder := 3 + start/cols
				rows = append(rows, func(gtx layout.Context) layout.Dimensions {
					return a.staggerReveal(gtx, a.detailMotionStart, rowOrder, 0, 12, 260*time.Millisecond, 45*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
						children := make([]layout.FlexChild, 0, cols)
						for c := 0; c < cols; c++ {
							c := c
							children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								if c >= len(slice) {
									return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
								}
								right := unit.Dp(10)
								if c == cols-1 {
									right = 0
								}
								return layout.Inset{Right: right}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return a.includedComponentCard(gtx, slice[c])
								})
							}))
						}
						return layout.Flex{}.Layout(gtx, children...)
					})
				})
			}
		}
		return rows
	}

	recommendations := a.detailRecommendations(e)

	if gtx.Constraints.Max.X >= gtx.Dp(860) {
		railW := min(gtx.Dp(360), max(gtx.Dp(280), gtx.Constraints.Max.X*33/100))
		gap := gtx.Dp(20)
		primaryW := max(1, gtx.Constraints.Max.X-railW-gap)
		primaryGTX := gtx
		primaryGTX.Constraints.Max.X = primaryW
		rows := buildPrimaryRows(primaryGTX)

		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return a.desktopDetailList.Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
					return layout.Inset{Bottom: 14}.Layout(gtx, rows[i])
				})
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(20)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = railW
				gtx.Constraints.Max.X = railW
				return a.detailRecommendationRail(gtx, recommendations)
			}),
		)
	}

	// Narrow stacked fallback
	rows := buildPrimaryRows(gtx)
	if len(recommendations) > 0 {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.ruledSectionHead(gtx, "Up next", kit.Pad2(len(recommendations)))
			})
		})
		for i, rec := range recommendations {
			if i >= 6 {
				break
			}
			rec := rec
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return a.desktopRailCard(gtx, rec)
			})
		}
	}
	return a.desktopDetailList.Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Bottom: 14}.Layout(gtx, rows[i])
	})
}

func (a *App) detailRecommendations(current desktopcatalog.Entry) []desktopcatalog.Entry {
	var all []desktopcatalog.Entry
	for _, entry := range a.desktopEntries {
		if entry.Part != "" || entry.Release.ID == current.Release.ID {
			continue
		}
		all = append(all, entry)
	}
	sort.Slice(all, func(i, j int) bool {
		score := func(x desktopcatalog.Entry) int {
			s := 0
			if x.Release.Author == current.Release.Author && current.Release.Author != "" {
				s += 2
			}
			if x.Release.Metadata.ComponentsOnly == current.Release.Metadata.ComponentsOnly {
				s++
			}
			return s
		}
		si, sj := score(all[i]), score(all[j])
		if si != sj {
			return si > sj
		}
		return strings.ToLower(all[i].Name) < strings.ToLower(all[j].Name)
	})
	return all
}

func (a *App) detailRailTabStrip(gtx layout.Context, tabs []installedFilterTab) layout.Dimensions {
	type measuredTab struct {
		call        op.CallOp
		left, width int
		height      int
		hovered     bool
		active      bool
	}
	measured := make([]measuredTab, len(tabs))
	x := 0
	gap := gtx.Dp(6)
	maxH := 0
	activeLeft, activeRight := 0, 0
	foundActive := false

	for i, tab := range tabs {
		click := a.desktopClickable("rail-filter:" + tab.id)
		if click.Clicked(gtx) {
			if a.detailRailFilter != tab.id {
				a.detailRailFilter = tab.id
				a.detailRailList.Position = layout.Position{}
			}
			gtx.Execute(op.InvalidateCmd{})
		}
		active := a.detailRailFilter == tab.id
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
			return layout.Inset{Top: 4, Bottom: 4, Left: 9, Right: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := mediumLabel(a.theme, 11, tab.label, fg)
				l.MaxLines = 1
				return l.Layout(gtx)
			})
		})
		call := rec.Stop()
		measured[i] = measuredTab{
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
		if i < len(tabs)-1 {
			x += gap
		}
	}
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
		a.detailRailTabSel.draw(gtx, float32(activeLeft), float32(activeRight), maxH, a.motionReduced())
	}
	for _, m := range measured {
		off := op.Offset(image.Pt(m.left, max(0, (maxH-m.height)/2))).Push(gtx.Ops)
		m.call.Add(gtx.Ops)
		off.Pop()
	}
	return layout.Dimensions{Size: image.Pt(x, maxH)}
}

func (a *App) detailRecommendationRail(gtx layout.Context, all []desktopcatalog.Entry) layout.Dimensions {
	installedCount := 0
	for _, e := range all {
		if a.desktopEntryInstalled(e) {
			installedCount++
		}
	}
	tabs := []installedFilterTab{
		{id: "", label: "All"},
		{id: "subshells", label: "Subshells"},
		{id: "packs", label: "Packs"},
	}
	if installedCount > 0 {
		tabs = append(tabs, installedFilterTab{id: "installed", label: "Installed"})
	}
	if a.detailRailFilter == "installed" && installedCount == 0 {
		a.detailRailFilter = ""
	}
	var filtered []desktopcatalog.Entry
	for _, e := range all {
		switch a.detailRailFilter {
		case "subshells":
			if e.Release.Metadata.ComponentsOnly {
				continue
			}
		case "packs":
			if !e.Release.Metadata.ComponentsOnly {
				continue
			}
		case "installed":
			if !a.desktopEntryInstalled(e) {
				continue
			}
		}
		filtered = append(filtered, e)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.ruledSectionHead(gtx, "Up next", kit.Pad2(len(filtered)))
		}),
		layout.Rigid(layout.Spacer{Height: 10}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.detailRailTabStrip(gtx, tabs)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(filtered) == 0 {
				return label(a.theme, 12, "No matching collections.", colors.subtle).Layout(gtx)
			}
			return a.detailRailList.Layout(gtx, len(filtered), func(gtx layout.Context, i int) layout.Dimensions {
				return layout.Inset{Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.staggerReveal(gtx, a.detailMotionStart, i+1, 18, 0, 280*time.Millisecond, 30*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
						return a.desktopRailCard(gtx, filtered[i])
					})
				})
			})
		}),
	)
}

func (a *App) desktopRailCard(gtx layout.Context, e desktopcatalog.Entry) layout.Dimensions {
	click := a.desktopClickable("rail:" + e.ID())
	if click.Clicked(gtx) {
		a.openDesktopEntry(e, gtx.Now)
		gtx.Execute(op.InvalidateCmd{})
	}
	hovered := click.Hovered() || gtx.Focused(click)
	installed := a.desktopEntryInstalled(e)
	bg := colors.surface
	border := colors.line
	if hovered {
		bg = blendColor(colors.surface, colors.surface2, 0.55)
		border = colors.accent
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return a.hoverLift(gtx, "rail:"+e.ID(), click, func(gtx layout.Context) layout.Dimensions {
			return cutPanel(gtx, bg, border, 6, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						thumbSize := image.Pt(gtx.Dp(132), gtx.Dp(74))
						gtx.Constraints = layout.Exact(thumbSize)
						return mediaSurface(gtx, colors.surface2, mediaBorder(), func(gtx layout.Context) layout.Dimensions {
							return a.desktopArtwork(gtx, e, 74, 0)
						})
					}),
					layout.Rigid(layout.Spacer{Width: 10}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := mediumLabel(a.theme, 13, e.Name, colors.bright)
								l.MaxLines = 2
								return l.Layout(gtx)
							}),
							layout.Rigid(layout.Spacer{Height: 3}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								author := e.Release.Author
								if author == "" {
									author = "Ryoku"
								}
								l := label(a.theme, 11, author, colors.subtle)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
							layout.Rigid(layout.Spacer{Height: 5}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								children := []layout.FlexChild{
									layout.Rigid(monoLabel(a.theme, 10, "v"+e.Release.Version, colors.dim).Layout),
								}
								if installed {
									children = append(children,
										layout.Rigid(layout.Spacer{Width: 6}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return statusBadge(gtx, a.theme, "Installed", colors.ok, blendColor(colors.surface2, colors.ok, 0.14))
										}),
									)
								}
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
							}),
						)
					}),
				)
			})
		})
		})
	})
}

func (a *App) includedComponentCard(gtx layout.Context, part desktopcatalog.Entry) layout.Dimensions {
	click := a.desktopClickable("included:" + part.ID())
	if click.Clicked(gtx) {
		a.openDesktopEntry(part, gtx.Now)
		gtx.Execute(op.InvalidateCmd{})
	}
	hovered := click.Hovered() || gtx.Focused(click)
	installed := a.desktopEntryInstalled(part)
	bg := colors.surface
	border := mediaBorder()
	chevronColor := colors.dim
	if hovered {
		bg = blendColor(colors.surface, colors.surface2, 0.55)
		border = colors.accent
		chevronColor = colors.accent
	}
	iconBg := colors.surface2
	iconFg := colors.bright
	if installed {
		iconBg = blendColor(colors.surface2, colors.accent, 0.14)
		iconFg = colors.accent
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return a.hoverLift(gtx, "included:"+part.ID(), click, func(gtx layout.Context) layout.Dimensions {
			return mediaSurface(gtx, bg, border, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 12, Bottom: 12, Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return cutPanel(gtx, iconBg, color.NRGBA{}, 8, func(gtx layout.Context) layout.Dimensions {
							side := gtx.Dp(36)
							gtx.Constraints = layout.Exact(image.Pt(side, side))
							return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								iconSize := gtx.Dp(18)
								gtx.Constraints = layout.Exact(image.Pt(iconSize, iconSize))
								return navIcon(gtx, desktopPrefix+part.Category, iconFg)
							})
						})
					}),
					layout.Rigid(layout.Spacer{Width: 12}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := mediumLabel(a.theme, 14, part.Name, colors.bright)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
							layout.Rigid(layout.Spacer{Height: 2}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := label(a.theme, 12, desktopViewLabel(desktopPrefix+part.Category), colors.subtle)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !installed {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return statusBadge(gtx, a.theme, "Installed", colors.ok, blendColor(colors.surface2, colors.ok, 0.14))
						})
					}),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						side := gtx.Dp(16)
						gtx.Constraints = layout.Exact(image.Pt(side, side))
						return navIcon(gtx, "expand", chevronColor)
					}),
				)
			})
		})
		})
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

func (a *App) featuredDesktopEntries() []desktopcatalog.Entry {
	var entries []desktopcatalog.Entry
	for _, id := range []string{"glasspane", "tansu", "iris"} {
		for _, e := range a.desktopEntries {
			if e.Part == "" && e.Release.ID == id {
				entries = append(entries, e)
				break
			}
		}
	}
	return entries
}

func (a *App) desktopCollection(gtx layout.Context) layout.Dimensions {
	return a.desktopCollectionWithMark(gtx, "")
}

func (a *App) desktopCollectionWithMark(gtx layout.Context, mark string) layout.Dimensions {
	if !a.sourceChoices().Customisations {
		return layout.Dimensions{}
	}
	entries := a.featuredDesktopEntries()
	if len(entries) == 0 {
		return layout.Dimensions{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.ruledSectionHead(gtx, "Featured subshells", mark)
		}),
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

func (a *App) desktopEntryForReceipt(r desktopcatalog.Receipt) (desktopcatalog.Entry, bool) {
	for _, e := range a.desktopEntries {
		if e.Release.ID == r.ID && e.Part == "" {
			return e, true
		}
	}
	if r.Category == "barstyles" {
		for _, e := range a.desktopEntries {
			if e.Release.ID == r.ID && e.Part == "bar" {
				return e, true
			}
		}
	}
	return desktopcatalog.Entry{}, false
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
	hasUpdate := hasEntry && r.Source == "" && entry.Release.Version != "" && entry.Release.Version != r.Version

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

func (a *App) prepareInstalledReceipts(query string) []installedReceiptItem {
	q := strings.ToLower(strings.TrimSpace(query))
	items := make([]installedReceiptItem, 0, len(a.desktopReceipts))
	for _, r := range a.desktopReceipts {
		item := a.classifyReceipt(r)
		if q != "" {
			haystack := strings.ToLower(item.name + " " + r.ID + " " + r.Source + " " + r.Category + " " + item.entry.Release.Author + " " + strings.Join(item.partLabels, " "))
			if !strings.Contains(haystack, q) {
				continue
			}
		}
		items = append(items, item)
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

func (a *App) installedTabStrip(gtx layout.Context, tabs []installedFilterTab) layout.Dimensions {
	type measuredTab struct {
		call        op.CallOp
		left, width int
		height      int
		hovered     bool
		active      bool
	}
	measured := make([]measuredTab, len(tabs))
	x := 0
	gap := gtx.Dp(6)
	maxH := 0
	activeLeft, activeRight := 0, 0
	foundActive := false

	for i, tab := range tabs {
		click := a.desktopClickable("installed-filter:" + tab.id)
		if click.Clicked(gtx) {
			if a.installedDesktopFilter != tab.id {
				a.installedDesktopFilter = tab.id
				a.desktopList.Position = layout.Position{}
				a.installedTabMotion = gtx.Now
			}
			gtx.Execute(op.InvalidateCmd{})
		}
		active := a.installedDesktopFilter == tab.id
		hovered := click.Hovered() || gtx.Focused(click)
		fg := colors.subtle
		if active || tab.accent {
			fg = colors.accent
		} else if hovered {
			fg = colors.bright
		}
		labelText := fmt.Sprintf("%s (%d)", tab.label, tab.count)

		rec := op.Record(gtx.Ops)
		tabGTX := gtx
		tabGTX.Constraints.Min = image.Point{}
		dims := click.Layout(tabGTX, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 5, Bottom: 5, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := mediumLabel(a.theme, 12, labelText, fg)
				l.MaxLines = 1
				return l.Layout(gtx)
			})
		})
		call := rec.Stop()
		measured[i] = measuredTab{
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
		if i < len(tabs)-1 {
			x += gap
		}
	}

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
		a.installedTabSelection.draw(gtx, float32(activeLeft), float32(activeRight), maxH, a.motionReduced())
	}
	for _, m := range measured {
		off := op.Offset(image.Pt(m.left, max(0, (maxH-m.height)/2))).Push(gtx.Ops)
		m.call.Add(gtx.Ops)
		off.Pop()
	}
	return layout.Dimensions{Size: image.Pt(x, maxH)}
}

func (a *App) filterChip(gtx layout.Context, key, title string, count int, active, accent bool) layout.Dimensions {
	click := a.desktopClickable(key)
	if click.Clicked(gtx) {
		if strings.HasPrefix(key, "installed-filter:") {
			a.installedDesktopFilter = strings.TrimPrefix(key, "installed-filter:")
		} else if key == "installed-sort" {
			a.installedDesktopReverse = !a.installedDesktopReverse
			a.installedTabMotion = gtx.Now
		}
		a.desktopList.Position = layout.Position{}
		gtx.Execute(op.InvalidateCmd{})
	}
	hovered := click.Hovered() || gtx.Focused(click)
	fg := colors.subtle
	bg := colors.surface
	border := colors.line
	if active {
		fg = colors.accent
		bg = blendColor(colors.surface2, colors.accent, 0.18)
		border = colors.accent
	} else if hovered {
		fg = colors.bright
		bg = colors.surface2
	} else if accent {
		fg = colors.accent
	}
	labelText := title
	if count >= 0 {
		labelText = fmt.Sprintf("%s (%d)", title, count)
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return cutPanel(gtx, bg, border, 6, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 5, Bottom: 5, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := mediumLabel(a.theme, 12, labelText, fg)
				l.MaxLines = 1
				return l.Layout(gtx)
			})
		})
	})
}

func (a *App) desktopInstalled(gtx layout.Context) layout.Dimensions {
	if a.receiptRefresh.Clicked(gtx) {
		a.desktopReceipts, a.receiptProblems = desktopcatalog.ReadReceipts(desktopcatalog.StoreStateRoot())
	}
	if a.lastQuery != a.query.Text() {
		a.desktopList.Position = layout.Position{}
		a.lastQuery = a.query.Text()
	}
	allItems := a.prepareInstalledReceipts(a.query.Text())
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
	tabs := []installedFilterTab{{id: "", label: "All", count: len(allItems)}}
	for _, spec := range []struct {
		id, label string
		accent    bool
	}{
		{"updates", "Updates", true},
		{"subshells", "Subshells", false},
		{"components", "Component collections", false},
		{"legacy", "Legacy bars", false},
		{"other", "Other", false},
	} {
		if counts[spec.id] > 0 {
			tabs = append(tabs, installedFilterTab{id: spec.id, label: spec.label, count: counts[spec.id], accent: spec.accent})
		}
	}

	countLabel := fmt.Sprintf("%d installed collections", len(a.desktopReceipts))
	if len(allItems) != len(a.desktopReceipts) {
		countLabel = fmt.Sprintf("%d of %d installed collections", len(allItems), len(a.desktopReceipts))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, label(a.theme, 12, countLabel, colors.subtle).Layout),
				layout.Rigid(button(a.theme, &a.receiptRefresh, "Refresh", false).Layout))
		}),
		layout.Rigid(layout.Spacer{Height: 10}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(allItems) == 0 {
				return layout.Dimensions{}
			}
			sortLabel := "Sort: A–Z"
			if a.installedDesktopReverse {
				sortLabel = "Sort: Z–A"
			}
			return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.installedTabStrip(gtx, tabs)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.filterChip(gtx, "installed-sort", sortLabel, -1, false, false)
					}),
				)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(a.receiptProblems) == 0 {
				return layout.Dimensions{}
			}
			return layout.Inset{Bottom: 12}.Layout(gtx, label(a.theme, 12, fmt.Sprintf("%d unreadable receipts. Existing files have not been changed.", len(a.receiptProblems)), colors.bad).Layout)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(a.desktopReceipts) == 0 {
				return a.empty(gtx, "No existing component receipts", "Installed components will appear here.")
			}
			if len(allItems) == 0 {
				return a.empty(gtx, "No matches", "Try another name.")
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
					{"updates", "Updates available"},
					{"subshells", "Subshells"},
					{"components", "Component collections"},
					{"legacy", "Legacy bars"},
					{"other", "Other installed"},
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
					if secIdx == 0 {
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
			return a.desktopList.Layout(gtx, len(rows), func(gtx layout.Context, row int) layout.Dimensions {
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
	if hasEntry && entry.Release.Author != "" {
		metaParts = append(metaParts, entry.Release.Author)
	}
	switch {
	case r.Category == "barstyles":
		metaParts = append(metaParts, "Legacy bar")
	case item.isFullShell:
		metaParts = append(metaParts, "Full subshell")
	case len(item.partLabels) > 0 && len(item.partLabels) <= 2:
		metaParts = append(metaParts, strings.Join(item.partLabels, ", "))
	case len(item.partLabels) > 2:
		metaParts = append(metaParts, fmt.Sprintf("%d components (%s, +%d)", len(r.Parts), item.partLabels[0], len(item.partLabels)-1))
	case len(r.Parts) == 1:
		metaParts = append(metaParts, "1 component")
	case len(r.Parts) > 1:
		metaParts = append(metaParts, fmt.Sprintf("%d components", len(r.Parts)))
	}
	meta := strings.Join(metaParts, " · ")

	var click *widget.Clickable
	hovered := false
	if hasEntry {
		click = a.desktopClickable("receipt:" + r.Category + ":" + r.Source + ":" + r.ID)
		if click.Clicked(gtx) {
			a.openDesktopEntry(entry, gtx.Now)
			gtx.Execute(op.InvalidateCmd{})
		}
		hovered = click.Hovered() || gtx.Focused(click)
	}
	bg := colors.surface
	border := mediaBorder()
	chevronColor := colors.dim
	if hovered {
		bg = blendColor(colors.surface, colors.surface2, 0.35)
		border = colors.accent
		chevronColor = colors.accent
	}

	card := func(gtx layout.Context) layout.Dimensions {
		return mediaSurface(gtx, bg, border, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					artH := unit.Dp(float32(gtx.Constraints.Max.X) / max(gtx.Metric.PxPerDp, 1) * 0.5625)
					if hasEntry {
						return a.desktopArtwork(gtx, entry, artH, 0)
					}
					size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(artH))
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
										return statusBadge(gtx, a.theme, "Installed "+r.Version, colors.ok, blendColor(colors.surface2, colors.ok, 0.14))
									}),
								}
								if item.hasUpdate {
									badges = append(badges,
										layout.Rigid(layout.Spacer{Width: 6}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return statusBadge(gtx, a.theme, "Update "+entry.Release.Version, colors.accent, blendColor(colors.surface2, colors.accent, 0.16))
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

func (a *App) componentDiscovery(gtx layout.Context) layout.Dimensions {
	return a.componentDiscoveryWithMark(gtx, "")
}

func (a *App) componentDiscoveryWithMark(gtx layout.Context, mark string) layout.Dimensions {
	if !a.sourceChoices().Customisations {
		return layout.Dimensions{}
	}
	categories := desktopcatalog.Categories[1:6]
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.ruledSectionHead(gtx, "Popular Categories", mark)
		}),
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
									return a.hoverLift(gtx, "category:"+id, click, func(gtx layout.Context) layout.Dimensions {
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
