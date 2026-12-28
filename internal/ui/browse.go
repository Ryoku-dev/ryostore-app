package ui

import (
	"cmp"
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/Ryoku-dev/ryostore-app/internal/gpk"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// The page Apps and tools is the one place to install a program. Nobody has to
// know beforehand if it is an app or a package, or who has it: a search goes
// through everything, and the filters are there for those who do know.

const (
	kindAny   = ""
	kindApps  = "apps"
	kindTools = "tools"
	kindRyoku = "ryoku"
)

var (
	appsTitle  = i18n.T("Apps")
	toolsTitle = i18n.T("Tools and packages")
)

const (
	// how much of each a search shows before "Show all"
	appRows  = 2
	toolRows = 6
)

func (a *App) browseKinds() (ids, labels []string) {
	c := a.sourceChoices()
	add := func(on bool, id, label string) {
		if on {
			ids, labels = append(ids, id), append(labels, label)
		}
	}
	add(true, kindAny, i18n.T("Everything"))
	add(a.softwareEnabled(), kindApps, appsTitle)
	add(c.Tools || a.nixUsable(), kindTools, toolsTitle)
	add(c.Apps, kindRyoku, i18n.T("Made for Ryoku"))
	return ids, labels
}

// appCategories are the catalogue's categories in the words of the page.
var appCategories = []struct{ id, title string }{
	{"All", i18n.T("Every category")},
	{"Internet", i18n.T("Internet")},
	{"Communication", i18n.T("Chat and calls")},
	{"Audio", i18n.T("Music and sound")},
	{"Video", i18n.T("Video")},
	{"Graphics", i18n.T("Drawing and photos")},
	{"Gaming", i18n.T("Games")},
	{"Office", i18n.T("Office")},
	{"Development", i18n.T("Programming")},
	{"System", i18n.T("System")},
	{"Utilities", i18n.T("Small helpers")},
}

// narrowed is what the page's filters leave of a search.
func (a *App) narrowed(p programs, kind string) (apps []model.Application, tools []toolGroup) {
	if kind != kindTools {
		for _, item := range p.apps {
			if kind == kindRyoku && item.Ecosystem == nil || a.category != "All" && !slices.Contains(item.Categories, a.category) {
				continue
			}
			if kinds := sourceKinds(a.source); a.source != sourceAll && !slices.ContainsFunc(kinds, func(k model.ProviderKind) bool { return hasKind(item, a.selected, k) }) &&
				!slices.ContainsFunc(p.from[item.ID], func(r gpk.Result) bool { return r.Source == a.source }) {
				continue
			}
			apps = append(apps, item)
		}
	}
	if kind == kindApps || kind == kindRyoku || a.category != "All" {
		return apps, nil
	}
	return apps, toolsShown(p.tools, a.source, a.tools.parts != "" && a.tools.parts == p.q)
}

func toolsShown(groups []toolGroup, source string, parts bool) []toolGroup {
	source = choose(source == "nix-profile", nixSource, source)
	var out []toolGroup
	for _, g := range groups {
		if source == sourceAll {
			if !g.weak || parts {
				out = append(out, g)
			}
			continue
		}
		if only := slices.DeleteFunc(slices.Clone(g.found), func(r gpk.Result) bool { return r.Source != source }); len(only) > 0 {
			g.found = only
			out = append(out, g)
		}
	}
	return out
}

// setBrowse changes a filter and starts at the top of what it leaves.
func (a *App) setBrowse(kind, category, source string) {
	kinds, _ := a.browseKinds()
	a.tabDir = cmp.Compare(slices.Index(kinds, kind), slices.Index(kinds, a.browseKind))
	a.browseKind, a.category, a.source = kind, category, source
	a.list.Position = layout.Position{}
	a.tabStart = time.Now()
	a.redraw()
}

// openPrograms opens the page on a filter, with words already typed or none.
func (a *App) openPrograms(kind, category, words string) {
	a.navigate(viewBrowse)
	a.tools.search.SetText(words)
	a.tools.shown = words
	a.setBrowse(kind, category, sourceAll)
}

func (a *App) browse(gtx layout.Context) layout.Dimensions {
	text := a.tools.search.Text()
	if text != a.tools.shown {
		// other words are another list
		a.tools.shown, a.list.Position = text, layout.Position{}
	}
	a.askPackages(text)
	a.loadInstalled()
	q := strings.ToLower(strings.TrimSpace(text))
	found := a.programs(text)
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &a.tools.search.Editor, Name: key.NameReturn}, key.Filter{Focus: &a.tools.search.Editor, Name: key.NameEnter})
		if !ok {
			break
		}
		if ev, ok := ev.(key.Event); ok && ev.State == key.Press {
			a.tools.enter = q
		}
	}
	if a.entered(q, min(scoreRank(found.appScore), scoreRank(found.toolScore))) {
		a.openBestProgram(found, a.browseKind)
		gtx.Execute(op.InvalidateCmd{})
	}

	rows := []layout.Widget{func(gtx layout.Context) layout.Dimensions { return a.browseHead(gtx, q, found) }}
	var grid []model.Application
	switch {
	case q != "":
		rows, grid = a.foundRows(gtx, rows, q, found)
	case a.source != sourceAll && (a.browseKind == kindTools || !a.sourceEnabled(a.source)):
		// no manager lists all it has, so its page waits for words
		name, sentence, _ := toolOrigin(choose(a.source == "nix-profile", nixSource, a.source))
		if gpk.Registry(a.source) {
			sentence += " " + i18n.T("Many are parts for programmers.")
		}
		rows = append(rows, a.nothing(i18n.Tf("Search %s", lowerFirst(name)), i18n.T("Type a name, or what the program should do.")+" "+sentence))
	case a.browseKind == kindTools:
		rows = a.toolsStart(gtx, rows, len(toolShelves))
	case a.browseKind == kindRyoku:
		rows = append(rows, a.sectionRows(a.ryokuSections())...)
	case a.browseKind == kindAny && a.category == "All" && a.source == sourceAll:
		rows = append(rows, a.sectionRows(append(a.softwareSections(), a.ryokuSections()...))...)
		if a.packagesOn() || a.nixUsable() || len(rows) == 1 {
			rows = a.toolsStart(gtx, rows, 2)
		}
	default:
		a.ensureDiscoverCache()
		if grid = a.discoverApps; len(grid) == 0 {
			rows = append(rows, a.nothing(i18n.T("Nothing here"), i18n.T("Try another category or another source.")))
		}
	}
	cols := tileColumns(gtx)
	return a.scrollList(gtx, &a.list, len(rows)+(len(grid)+cols-1)/cols, func(gtx layout.Context, i int) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		if i == 0 {
			return rows[0](gtx) // the search stays put while the rest comes in
		}
		row := func(gtx layout.Context) layout.Dimensions {
			if i < len(rows) {
				return rows[i](gtx)
			}
			return cellRow(gtx, cols, (i-len(rows))*cols, len(grid), func(gtx layout.Context, i int) layout.Dimensions { return a.appCard(gtx, grid[i]) })
		}
		if a.motionStart.IsZero() { // the page is here already, only its filter changed
			return a.tabReveal(gtx, row)
		}
		return a.staggerReveal(gtx, a.motionStart, i, 0, 14, 260*time.Millisecond, 40*time.Millisecond, row)
	})
}

// entered is true once Return was pressed on these words and what it should open
// is certain: a name that fits is, a guess waits for the managers.
func (a *App) entered(q string, rank int) bool {
	if a.tools.enter == "" {
		return false
	}
	if a.tools.enter == q && rank >= 2 && a.waiting(q) {
		return false
	}
	same := a.tools.enter == q
	a.tools.enter = ""
	return same
}

func (a *App) openBestProgram(p programs, kind string) {
	apps, tools := a.narrowed(p, kind)
	switch {
	case len(tools) > 0 && (len(apps) == 0 || p.toolScore > p.appScore):
		a.openGroup(tools[0])
	case len(apps) > 0:
		a.openDetail(apps[0])
	}
}

func (a *App) nothing(title, hint string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(260)))
		return a.empty(gtx, title, hint)
	}
}

func centred(w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return w(gtx)
		})
	}
}

func (a *App) said(size unit.Sp, words string, ink color.NRGBA) layout.Widget {
	l := label(a.theme, size, words, ink)
	l.Alignment = text.Middle
	return centred(l.Layout)
}

const pickerWidth = unit.Dp(190)

// browseHead is the title, the search, then what narrows it down.
func (a *App) browseHead(gtx layout.Context, q string, found programs) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(centred(heading(a.theme, 28, i18n.T("Apps and tools"), colors.bright).Layout)),
		layout.Rigid(layout.Spacer{Height: 4}.Layout),
		layout.Rigid(a.said(14, pageSentence(viewBrowse), colors.subtle)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 20, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return toolsColumn(gtx, 640, func(gtx layout.Context) layout.Dimensions {
					a.tools.search.Placeholder = i18n.T("Search by name or by what it does")
					return a.tools.search.Layout(gtx, sharedTheme)
				})
			})
		}),
		layout.Rigid(centred(func(gtx layout.Context) layout.Dimensions {
			chips := op.Record(gtx.Ops)
			kinds := a.kindChips(gtx, q, found)
			call := chips.Stop()
			// room is kept for both pickers: the second comes with the results, and
			// must not push the page down
			axis := choose(kinds.Size.X+2*gtx.Dp(pickerWidth+10)+gtx.Dp(10) > gtx.Constraints.Max.X, layout.Vertical, layout.Horizontal)
			parts := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 10, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					call.Add(gtx.Ops)
					return kinds
				})
			})}
			if pickers := a.browsePickers(); len(pickers) > 0 {
				parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return controlRow(gtx, pickers) }))
			}
			return layout.Flex{Axis: axis, Alignment: layout.Middle}.Layout(gtx, parts...)
		})),
		layout.Rigid(layout.Spacer{Height: 16}.Layout),
	)
}

func (a *App) kindChips(gtx layout.Context, q string, found programs) layout.Dimensions {
	ids, labels := a.browseKinds()
	var counts []int
	if q != "" {
		for _, id := range ids {
			apps, tools := a.narrowed(found, id)
			counts = append(counts, len(apps)+len(tools))
		}
	}
	return a.choiceChips(gtx, "programs", labels, counts, max(0, slices.Index(ids, a.browseKind)), func(i int) {
		// what one kind does not have does not follow to it
		keep := ids[i] == kindAny || ids[i] == kindApps
		sources, _ := a.browseSources(ids[i])
		a.setBrowse(ids[i], choose(keep, a.category, "All"), choose(slices.Contains(sources, a.source), a.source, sourceAll))
	})
}

// browsePickers are the categories, which only apps have, and the sources.
func (a *App) browsePickers() []layout.Widget {
	var out []layout.Widget
	if a.browseKind == kindAny && a.softwareEnabled() || a.browseKind == kindApps {
		titles := make([]string, len(appCategories))
		at := 0
		for i, c := range appCategories {
			if titles[i] = c.title; c.id == a.category {
				at = i
			}
		}
		out = append(out, a.picker(&a.categoryPicker, pickerWidth, titles, at, func(i int) { a.setBrowse(a.browseKind, appCategories[i].id, a.source) }))
	}
	ids, names := a.browseSources(a.browseKind)
	if !slices.Contains(ids, a.source) {
		name, _, _ := toolOrigin(a.source)
		ids, names = append(ids, a.source), append(names, name) // chosen while it was here
	}
	if len(ids) > 2 || a.source != sourceAll {
		out = append(out, a.picker(&a.sourcePicker, pickerWidth, names, max(0, slices.Index(ids, a.source)), func(i int) { a.setBrowse(a.browseKind, a.category, ids[i]) }))
	}
	return out
}

// browseSources are the places a kind can come from: every one this computer
// has, with or without a search.
func (a *App) browseSources(kind string) (ids, names []string) {
	add := func(id, name string) { ids, names = append(ids, id), append(names, name) }
	add(sourceAll, i18n.T("From anywhere"))
	if kind == kindRyoku {
		return ids, names
	}
	if a.sourceChoices().Flatpak && kind != kindTools {
		add("flatpak", "Flathub")
	}
	if a.nixUsable() {
		add("nix-profile", "Nixpkgs")
	}
	if a.packagesOn() {
		a.mu.RLock()
		sources := slices.Clone(a.tools.sources)
		a.mu.RUnlock()
		slices.SortStableFunc(sources, func(x, y string) int { return sourceTrust(x) - sourceTrust(y) })
		for _, source := range sources {
			if kind == kindApps && gpk.Registry(source) {
				continue
			}
			name, _, _ := toolOrigin(source)
			add(source, name)
		}
	}
	return ids, names
}

// quietLine is a small grey sentence over the results, with an action beside it when there is one.
func (a *App) quietLine(page, text, action string, do func()) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			words := label(a.theme, 13, text, colors.subtle)
			if action == "" {
				return words.Layout(gtx)
			}
			press := a.managementControl(page, action)
			if press.Clicked(gtx) {
				do()
				gtx.Execute(op.InvalidateCmd{})
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(words.Layout), layout.Rigid(layout.Spacer{Width: 12}.Layout), layout.Rigid(small(press, action, false)))
		})
	}
}

// ryokuOffLine is that sentence over a search, with the choice to turn the source on.
func (a *App) ryokuOffLine(page string) layout.Widget {
	return a.quietLine(page, i18n.T("Ryoku apps are turned off in the Store's settings."), i18n.T("Turn on"), a.turnOnRyokuApps)
}

// foundRows are the results of a search: what was typed most likely first.
func (a *App) foundRows(gtx layout.Context, rows []layout.Widget, q string, found programs) ([]layout.Widget, []model.Application) {
	apps, tools := a.narrowed(found, a.browseKind)
	waiting := a.waiting(q) && a.browseKind != kindApps && a.browseKind != kindRyoku && a.category == "All"
	filtered := a.browseKind != kindAny || a.category != "All" || a.source != sourceAll
	cols := tileColumns(gtx)
	quiet := func(text string, action string, do func()) {
		rows = append(rows, a.quietLine("browse", text, action, do))
	}
	head := func(title string, n int) {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.ruledSectionHead(gtx, title, choose(n > 0, thousands(n), ""))
			})
		})
	}
	all := func(id string, n int, kind string) {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			press := a.desktopPlaque("browse-all:" + id)
			if press.Clicked(gtx) {
				a.setBrowse(kind, a.category, a.source)
				gtx.Execute(op.InvalidateCmd{})
			}
			return layout.Inset{Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.W.Layout(gtx, button(press, i18n.Tf("Show all %s", thousands(n)), false).Layout)
			})
		})
	}
	cards := func(apps []model.Application) {
		for start := 0; start < len(apps); start += cols {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return cellRow(gtx, cols, start, len(apps), func(gtx layout.Context, i int) layout.Dimensions { return a.appCard(gtx, apps[i]) })
			})
		}
	}

	// what the words ask for may sit in Ryoku's own repository, kept out by one setting
	hidden := !filtered && a.hiddenRyokuApp(q)
	if hidden {
		rows = append(rows, a.ryokuOffLine("browse"))
	}

	near := false
	if rank := min(scoreRank(found.appScore), scoreRank(found.toolScore)); rank > 0 && !filtered && !hidden {
		if others := a.inPlaceOf(q); len(others) > 0 {
			head(i18n.Tf("In place of %s", strings.TrimSpace(a.tools.search.Text())), 0)
			cards(others)
			apps = slices.DeleteFunc(slices.Clone(apps), func(x model.Application) bool {
				return slices.ContainsFunc(others, func(y model.Application) bool { return x.ID == y.ID })
			})
		} else if rank > 1 && !waiting && a.catalog != nil {
			if app, ok := a.catalog.Near(q, a.offered); ok {
				near = true
				head(i18n.Tf("Did you mean %s?", app.Name), 0)
				cards([]model.Application{app})
				quiet(i18n.Tf("Nothing is called “%s”.", strings.TrimSpace(a.tools.search.Text())), i18n.Tf("Search for %s", app.Name), func() { a.tools.search.SetText(app.Name) })
			}
		}
	}

	below := len(tools) > 0 || waiting // or the apps have the page to themselves
	if !below && len(apps) > 0 {
		a.browseNotes(q, found, quiet)
	}
	var grid []model.Application
	showApps := func() {
		switch n := appRows * cols; {
		case len(apps) == 0:
			return
		case !below:
			grid = apps
			head(appsTitle, len(apps))
		default:
			head(appsTitle, len(apps))
			cards(apps[:min(n, len(apps))])
			if len(apps) > n {
				all("apps", len(apps), kindApps)
			}
		}
	}
	showTools := func() {
		if !below {
			return
		}
		head(toolsTitle, len(tools))
		shown := tools
		if a.browseKind == kindAny && len(apps) > 0 {
			shown = tools[:min(toolRows, len(tools))]
		}
		for _, g := range shown {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.toolsRow(gtx, g) })
			})
		}
		if waiting {
			rows = append(rows, a.toolsWorking)
		}
		if len(shown) < len(tools) {
			all("tools", len(tools), kindTools)
		}
	}
	if found.toolScore > found.appScore {
		showTools()
		showApps()
	} else {
		showApps()
		showTools()
	}
	switch {
	case below:
		a.browseNotes(q, found, quiet)
	case len(apps) > 0 || near:
	case filtered:
		rows = append(rows, a.nothing(i18n.T("Nothing found with these filters"), i18n.T("It may be there without them.")), centred(func(gtx layout.Context) layout.Dimensions {
			press := a.managementControl("browse", i18n.T("Show everything"))
			if press.Clicked(gtx) {
				a.setBrowse(kindAny, "All", sourceAll)
				gtx.Execute(op.InvalidateCmd{})
			}
			return button(press, i18n.T("Show everything"), true).Layout(gtx)
		}))
	default:
		// with dnf unread, nothing found only says the Store could not look
		if !found.dnfUnread && !hidden {
			rows = append(rows, a.nothing(i18n.Tf("Nothing found for “%s”", strings.TrimSpace(a.tools.search.Text())), i18n.T("Try a shorter word, or a word for what it should do.")))
		}
		a.browseNotes(q, found, quiet)
	}
	return rows, grid
}

// browseNotes say what a search could not look through.
func (a *App) browseNotes(q string, found programs, say func(text, action string, do func())) {
	if a.browseKind == kindApps || a.browseKind == kindRyoku {
		return
	}
	a.mu.RLock()
	answer := a.tools.answer
	a.mu.RUnlock()
	if found.dnfUnread {
		say(dnfNote(dnfWord(q)), "", nil)
	}
	switch {
	case a.sourceChoices().Tools && !a.packagesOn():
		say(i18n.T("Your system's own packages were not searched: GlazePKG is not installed."), "", nil)
	case answer.query == q && answer.err != "":
		say(i18n.T("Your package managers did not answer, so what they have is missing here."), "", nil)
	case answer.query == q && len(answer.found.Unreachable) > 0:
		say(silent(answer.found.Unreachable), "", nil)
	}
	if a.source == sourceAll && a.category == "All" && a.tools.parts != q {
		if n := len(toolsShown(found.tools, sourceAll, true)) - len(toolsShown(found.tools, sourceAll, false)); n > 0 {
			say(count(n, i18n.T("1 package more from the registries of programming languages. Most are parts for programmers."), i18n.T("%d packages more from the registries of programming languages. Most are parts for programmers.")), i18n.T("Show them too"), func() { a.tools.parts = q })
		}
	}
	if found.needNix > 0 {
		say(i18n.Tf("Nixpkgs has %s more, but Nix is not installed.", thousands(found.needNix)), i18n.T("Open Settings"), func() { a.navigate(viewPreferences) })
	}
}

func (a *App) sectionRows(sections []discoverSection) []layout.Widget {
	var rows []layout.Widget
	for _, s := range sections {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 22}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.section(gtx, s, 0, 0) })
		})
	}
	return rows
}

// softwareSections are shelves of apps chosen by hand.
func (a *App) softwareSections() []discoverSection {
	var out []discoverSection
	for _, spec := range []struct {
		id, title, category, all string
		ids                      []string
	}{
		{"everyday", i18n.T("For every day"), "All", i18n.T("See all apps"), []string{"firefox", "libreoffice", "md.obsidian.Obsidian", "thunderbird", "com.vscodium.codium", "dev.zed.Zed"}},
		{"creative", i18n.T("Make something"), "Graphics", i18n.T("See all drawing and photos"), []string{"krita", "inkscape", "kdenlive", "obs-studio", "audacity", "io.github.mifi.losslesscut"}},
		{"gaming", i18n.T("Play"), "Gaming", i18n.T("See all games"), []string{"com.valvesoftware.Steam", "net.lutris.Lutris", "com.heroicgameslauncher.hgl", "com.usebottles.bottles", "org.prismlauncher.PrismLauncher", "godot"}},
	} {
		if apps := a.curatedApps(spec.ids); len(apps) > 0 {
			out = append(out, discoverSection{id: spec.id, title: spec.title,
				build: func(gtx layout.Context) layout.Dimensions { return a.appTiles(gtx, apps) },
				all:   spec.all, open: func() { a.openPrograms(kindApps, spec.category, "") }})
		}
	}
	return out
}

// ryokuSections are what the team makes, together and on their own.
func (a *App) ryokuSections() []discoverSection {
	var out []discoverSection
	if apps := a.officialShowcaseApps(); len(apps) > 0 {
		out = append(out, discoverSection{id: "ryoku", title: i18n.T("Made for Ryoku"), build: func(gtx layout.Context) layout.Dimensions { return a.appTiles(gtx, apps) }})
	}
	if apps := a.curatedApps(communityApps); len(apps) > 0 {
		out = append(out, a.devSection(apps))
	}
	return out
}

func (a *App) devSection(apps []model.Application) discoverSection {
	return discoverSection{"devs", i18n.T("By Ryoku devs"), func(gtx layout.Context) layout.Dimensions {
		return cellGrid(gtx, max(1, min(2, gtx.Constraints.Max.X/gtx.Dp(420))), len(apps), func(gtx layout.Context, i int) layout.Dimensions { return a.devAppTile(gtx, apps[i]) })
	}, i18n.T("See all apps by Ryoku devs"), func() { a.navigate(viewDevApps) }}
}

func (a *App) toolsWorking(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Top: 4, Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Working{Active: true, Size: 22}.Layout(gtx, sharedTheme)
			}),
			layout.Rigid(layout.Spacer{Width: 12}.Layout),
			layout.Rigid(label(a.theme, 13, i18n.T("Looking through your package managers"), colors.subtle).Layout),
		)
	})
}
