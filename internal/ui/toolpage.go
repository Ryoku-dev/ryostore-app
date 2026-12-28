package ui

import (
	"cmp"
	"context"
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/Ryoku-dev/ryostore-app/internal/gpk"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/readme"
	"github.com/Ryoku-dev/ryostore-app/internal/registry"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// toolPrefix marks a tool in selectedID, so the way back, Escape and the arrows
// treat its page like any other product's.
const toolPrefix = "tool:"

// toolPage is one tool: every package of that name, and what its project says.
// Its goroutines change it under the app's lock; slices and maps are replaced,
// never written into, so the page may be drawn from a copy.
type toolPage struct {
	pick    *toolPick
	name    string
	names   []string
	found   []gpk.Result
	inNix   []gpk.Result // what Nixpkgs has by these names
	chosen  int
	looking bool
	err     string
	// dnfUnread is true when the managers were asked and dnf could not be read, so
	// an empty answer does not say the package is nowhere to be had.
	dnfUnread bool
	details   map[string]gpk.Detail

	repo    readme.Repo
	known   bool // repo is one
	reading bool
	text    readme.Page
}

func toolKey(r gpk.Result) string { return r.Source + "/" + r.Name }

// source is the package the page's button is about.
func (p toolPage) source() (gpk.Result, bool) {
	if p.chosen < 0 || p.chosen >= len(p.found) {
		return gpk.Result{}, false
	}
	return p.found[p.chosen], true
}

// picked is whether the page's package is the pick itself, not another manager's
// package of the same name.
func (p toolPage) picked() bool {
	r, ok := p.source()
	return p.pick != nil && (!ok || pickOf([]gpk.Result{r}) != nil)
}

// pictures are the recordings first, for they show a tool best, then the picked
// picture, then the rest of the README's.
func (p toolPage) pictures() []string {
	var out []string
	if p.pick != nil && p.pick.picture != "" && p.repo.URL() == p.pick.repo {
		out = append(out, p.pick.picture)
	}
	for _, url := range p.text.Pictures {
		if !slices.Contains(out, url) {
			out = append(out, url)
		}
	}
	slices.SortStableFunc(out, func(x, y string) int {
		moves := func(url string) int { return choose(strings.HasSuffix(strings.ToLower(url), ".gif"), 0, 1) }
		return moves(x) - moves(y)
	})
	return out
}

func (a *App) openPick(pick toolPick) {
	a.openTool(&toolPage{pick: &pick, name: pick.name, names: pick.packages()})
}

func (a *App) openTool(page *toolPage) {
	a.dropGalleries()
	a.toolsClient()
	page.inNix = a.nixNamed(page.names)
	page.looking = len(page.found) == 0
	if at := slices.IndexFunc(page.found, func(r gpk.Result) bool { return r.Installed }); at > 0 {
		page.chosen = at
	}
	home := ""
	if page.pick != nil {
		home = page.pick.repo
	}
	a.mu.Lock()
	page.repo, page.known = readme.ParseRepo(home)
	a.tools.page = page
	a.mu.Unlock()
	a.selectedID, a.desktopSelected = toolPrefix+page.name, ""
	a.navigationExpanded = a.navigationExpanded && !a.narrow
	a.galleryIndex, a.galleryFrom = 0, 0
	a.galleryMotionStart = time.Time{}
	a.galleryList.Position, a.detailList.Position = layout.Position{}, layout.Position{}
	a.appDetailMotionStart = time.Now()
	go func() {
		if page.known {
			go a.readTool(page, page.repo)
		}
		a.findTool(page)
		a.detailTool(page)
	}()
}

// findTool asks every manager for the page's tool by its exact name.
func (a *App) findTool(page *toolPage) {
	if !page.looking {
		return
	}
	var found []gpk.Result
	var failed error
	var unread bool
	for _, name := range page.names {
		answer, err := a.tools.client.Search(context.Background(), name, 60)
		if err != nil {
			failed = err
		}
		unread = unread || answer.DnfUnread
		for _, r := range answer.Results {
			if r.Name == name {
				found = append(found, r)
			}
		}
	}
	found = append(found, page.inNix...)
	slices.SortStableFunc(found, byTrust)
	a.mu.Lock()
	a.tools.settle(found)
	page.looking, page.found = false, found
	page.dnfUnread = unread
	if page.pick == nil {
		page.pick = pickOf(found)
	}
	page.chosen = max(0, slices.IndexFunc(found, func(r gpk.Result) bool { return r.Installed }))
	if len(found) == 0 && failed != nil {
		page.err = failed.Error()
	}
	a.mu.Unlock()
	a.redraw()
}

// detailTool reads the chosen package's size and needs, and its project when the
// page is not already about it.
func (a *App) detailTool(page *toolPage) {
	a.mu.RLock()
	r, ok := page.source()
	detail, have := page.details[toolKey(r)]
	picked := page.picked()
	a.mu.RUnlock()
	if !ok {
		return
	}
	if !have && r.Source == nixSource {
		detail.Homepage = r.Homepage
	} else if !have {
		var err error
		if detail, err = a.tools.client.Info(context.Background(), r.Name, r.Source); err != nil {
			detail.Homepage = r.Homepage
		}
		if detail.Homepage == "" {
			detail.Homepage = r.Homepage
		}
		if detail.Homepage == "" || detail.Description == "" {
			about, _ := registry.Find(context.Background(), r.Source, r.Name)
			detail.Homepage, detail.Description = cmp.Or(detail.Homepage, about.Home), cmp.Or(detail.Description, about.Line)
		}
	}
	home := detail.Homepage
	if picked {
		home = page.pick.repo
	}
	repo, known := readme.ParseRepo(home)
	a.mu.Lock()
	details := map[string]gpk.Detail{toolKey(r): detail}
	for key, d := range page.details {
		details[key] = d
	}
	page.details = details
	// another manager's package of this name can be another project, so the page
	// never keeps the last one's pictures and words for it.
	other := known != page.known || known && !strings.EqualFold(repo.URL(), page.repo.URL())
	if other {
		page.repo, page.known, page.text, page.reading = repo, known, readme.Page{}, false
	}
	a.mu.Unlock()
	a.redraw()
	if other && known {
		a.readTool(page, repo)
	}
}

func (a *App) readTool(page *toolPage, repo readme.Repo) {
	a.mu.Lock()
	page.reading = true
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	text, _ := readme.Fetch(ctx, repo, filepath.Join(filepath.Dir(filepath.Dir(imageCachePath(""))), "readme"))
	a.mu.Lock()
	if page.repo == repo {
		page.reading, page.text = false, text
	}
	a.mu.Unlock()
	a.redraw()
}

// chooseTool makes the page about another manager's package.
func (a *App) chooseTool(page *toolPage, i int) {
	a.mu.Lock()
	page.chosen = i
	a.mu.Unlock()
	go a.detailTool(page)
}

func (a *App) toolDetail(gtx layout.Context) layout.Dimensions {
	page := a.tools.page
	if a.backButton.Clicked(gtx) || page == nil {
		a.selectedID = ""
		gtx.Execute(op.InvalidateCmd{})
		return layout.Dimensions{}
	}
	a.mu.RLock()
	shown := *page
	a.mu.RUnlock()
	r, found := shown.source()
	summary := cmp.Or(r.Description, shown.details[toolKey(r)].Description)
	if shown.picked() {
		summary = shown.pick.line
	}
	id := toolPrefix + shown.repo.Owner + "/" + shown.repo.Name
	urls := shown.pictures()
	var here []int
	for i, url := range urls {
		if art, ok := a.screenshot(id, i); ok {
			if showsTool(art.Size()) {
				here = append(here, i)
			}
			continue
		}
		a.loadImageAsset(id, "screenshot", i, []string{url})
		if shown.pick != nil && url == shown.pick.picture {
			here = append(here, i) // it was looked at, so its place is kept
		}
	}
	a.keepPlace(urls, here)
	p := product{
		id: id, name: shown.name, summary: summary,
		icon: func(gtx layout.Context) layout.Dimensions {
			return a.toolIcon(gtx, shown.name, shown.repo, shown.known, 88)
		},
		maker: func(gtx layout.Context) layout.Dimensions {
			if !shown.known {
				return layout.Dimensions{}
			}
			return besides(gtx, label(a.theme, 13, i18n.Tf("By %s", shown.repo.Owner), colors.bright).Layout,
				func(gtx layout.Context) layout.Dimensions { return a.starMark(gtx, shown.repo.URL(), 13) })
		},
		pictures: len(here),
		picture:  func(i int, _ bool) (paint.ImageOp, bool) { return a.screenshot(id, here[i]) },
		film:     func(i int) string { return urls[here[i]] },
		buy:      func(gtx layout.Context) layout.Dimensions { return a.toolBuy(gtx, page, shown) },
		back:     &a.backButton, list: &a.detailList, start: a.appDetailMotionStart,
	}
	if found {
		p.facts = toolFacts(r, shown.details[toolKey(r)])
		if shown.known {
			p.facts = append(p.facts, a.starFacts(gtx, shown.repo.URL())...)
		}
	}
	if len(shown.text.Usage) > 0 || shown.starts() != "" {
		p.body = append(p.body, func(gtx layout.Context) layout.Dimensions { return a.toolUsage(gtx, shown) })
	}
	if len(shown.text.Blocks) > 0 || shown.reading {
		p.body = append(p.body, func(gtx layout.Context) layout.Dimensions { return a.toolReadme(gtx, shown) })
	}
	if _, told := shown.details[toolKey(r)]; len(p.body) == 0 && told && !shown.known {
		p.body = append(p.body, func(gtx layout.Context) layout.Dimensions {
			why := choose(toolHome(shown, r) == "", i18n.T("This package does not say where its project lives, so there are no pictures and no description to show."), i18n.T("Its project's code is not somewhere the Store can read, so there are no pictures and no description to show."))
			return label(a.theme, 14, why, colors.subtle).Layout(gtx)
		})
	}
	if shown.pick != nil {
		if kin := toolKin(*shown.pick, tileColumns(gtx)); len(kin) > 0 {
			p.more = []discoverSection{{id: "tool-kin", title: i18n.T("More like this"), build: func(gtx layout.Context) layout.Dimensions {
				return cellGrid(gtx, tileColumns(gtx), len(kin), func(gtx layout.Context, i int) layout.Dimensions { return a.toolCard(gtx, kin[i]) })
			}}}
		}
	}
	return a.productPage(gtx, p)
}

// keepPlace holds on to the picture someone turned to when another comes in
// before it.
func (a *App) keepPlace(urls []string, here []int) {
	now := make([]string, len(here))
	for i, at := range here {
		now[i] = urls[at]
	}
	if at := a.galleryIndex; at > 0 && at < len(a.galleryURLs) && !slices.Equal(now, a.galleryURLs) {
		if moved := slices.Index(now, a.galleryURLs[at]); moved >= 0 {
			a.galleryIndex, a.galleryMotionStart = moved, time.Time{}
		}
	}
	a.galleryURLs = now
}

// showsTool is false for logos, badges and banners, which a README is full of.
func showsTool(px image.Point) bool {
	return px.X >= 480 && px.Y >= 180 && px.X <= 4*px.Y && px.Y <= 2*px.X
}

// toolKin are the other tools of a pick's shelf.
func toolKin(pick toolPick, n int) []toolPick {
	for _, shelf := range toolShelves {
		if at := slices.IndexFunc(shelf.picks, func(p toolPick) bool { return p.pkg == pick.pkg }); at >= 0 {
			kin := append(slices.Clone(shelf.picks[at+1:]), shelf.picks[:at]...)
			return kin[:min(n, len(kin))]
		}
	}
	return nil
}

func toolFacts(r gpk.Result, d gpk.Detail) []kit.Fact {
	name, _, _ := toolOrigin(r.Source)
	facts := []kit.Fact{{Label: i18n.T("Comes from"), Value: name}}
	if r.Version != "" {
		facts = append(facts, kit.Fact{Label: i18n.T("Version"), Value: r.Version, Mono: engraved()})
	}
	facts = append(facts, kit.Fact{Label: i18n.T("Package"), Value: r.Name, Mono: engraved()})
	if d.Size != "" {
		facts = append(facts, kit.Fact{Label: i18n.T("Size"), Value: d.Size})
	}
	if n := len(d.DependsOn); n > 0 {
		facts = append(facts, kit.Fact{Label: i18n.T("Needs"), Value: choose(n == 1, i18n.T("1 other package"), i18n.Tf("%d other packages", n))})
	}
	return facts
}

// toolOrigin says who stands behind a manager's packages. checked is false where
// anyone can publish and nobody looks first.
func toolOrigin(source string) (name, sentence string, checked bool) {
	switch source {
	case "pacman", "apt", "dnf", "xbps", "apk", "portage", "nix", "guix", "pkg", "pkgsrc", "macports":
		return i18n.Tf("Your system (%s)", source), i18n.T("From your system's own packages. Its maintainers look after them."), true
	case nixSource, "nix-profile":
		return "Nixpkgs", i18n.T("From Nixpkgs. Its maintainers look after the packages."), true
	case "aur":
		return i18n.T("The AUR"), i18n.T("Built on your computer from a recipe that another user wrote. Nobody checks it first."), false
	case "brew", "brew-cask":
		return "Homebrew", i18n.T("From Homebrew. Its maintainers look after the packages."), true
	case "flatpak":
		return "Flatpak", i18n.T("From the Flatpak sources you added, kept apart from your system."), true
	case "snap":
		return i18n.T("The Snap Store"), i18n.T("From the Snap Store."), true
	case "npm", "pnpm", "bun":
		return choose(source == "npm", "npm", "npm ("+source+")"), i18n.T("From the npm registry, where anyone can publish. Look at the project first."), false
	case "pip", "pipx", "uv":
		return "PyPI (" + source + ")", i18n.T("From the Python Package Index, where anyone can publish. Look at the project first."), false
	case "cargo":
		return "crates.io (cargo)", i18n.T("Built on your computer from crates.io, where anyone can publish. Look at the project first."), false
	}
	return source, i18n.Tf("From %s, where anyone may be able to publish. Look at the project first.", source), false
}

// toolBuy is what can be done with a tool, then where it can come from.
func (a *App) toolBuy(gtx layout.Context, page *toolPage, shown toolPage) layout.Dimensions {
	var children []layout.FlexChild
	add := func(w layout.Widget) {
		if len(children) > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Height: 10}.Layout))
		}
		children = append(children, layout.Rigid(w))
	}
	act := func(action, text string, primary, enabled bool, press func()) {
		plaque := a.managementControl("tool-page", action)
		if enabled && plaque.Clicked(gtx) {
			press()
			gtx.Execute(op.InvalidateCmd{})
		}
		add(func(gtx layout.Context) layout.Dimensions { return a.wideButton(gtx, plaque, text, primary, enabled) })
	}
	say := func(text string, ink color.NRGBA) { add(label(a.theme, 13, text, ink).Layout) }

	r, found := shown.source()
	key := a.packageJob(r)
	switch job := a.activeJob(key); {
	case shown.looking:
		act("install", i18n.T("Looking for it…"), true, false, nil)
	case !found:
		act("install", i18n.T("Install"), true, false, nil)
		why := i18n.T("None of the package managers on this computer has it. Its project says how to get it.")
		if shown.dnfUnread {
			why = dnfNote(append(slices.Clone(shown.names), shown.name)[0]) // the package's name, else the tool's
		}
		say(choose(shown.err != "", shown.err, why), colors.subtle)
	case job != nil:
		add(func(gtx layout.Context) layout.Dimensions { return a.jobNote(gtx, job) })
	case a.packageHere(r):
		if start := shown.starts(); start != "" {
			say(i18n.T("It is on this computer. Start it in a terminal:"), colors.bright)
			add(func(gtx layout.Context) layout.Dimensions {
				return a.commandLines(gtx, []readme.Line{{Command: start}})
			})
		} else {
			say(i18n.T("It is on this computer."), colors.bright)
		}
		act("remove", i18n.T("Remove"), false, true, func() { a.toolsRemove(r) })
	default:
		act("install", i18n.T("Install"), true, true, func() { a.toolsInstall(r) })
	}
	if item, _, ok := a.nixItem(r); ok && a.selected == model.DistroNixOS {
		if at := slices.IndexFunc(item.Variants[a.selected], func(v model.Variant) bool { return v.Kind == model.ProviderNixConfig }); at >= 0 {
			act("config", choose(a.showConfig, i18n.T("Hide the lines to add"), i18n.T("Add it to your NixOS configuration")), false, true, func() { a.showConfig = !a.showConfig })
			if a.showConfig {
				add(func(gtx layout.Context) layout.Dimensions {
					return a.nixConfigGuide(gtx, item.Variants[a.selected][at])
				})
			}
		}
	}
	if home := toolHome(shown, r); home != "" {
		act("site", choose(strings.HasPrefix(home, hub), i18n.T("GitHub  ↗"), i18n.T("Website  ↗")), false, true, func() { openLink(home) })
	}
	if j := a.jobFor(key); found && j != nil && j.state == jobFailed {
		text, ink := a.jobText(j)+". "+errorText(j.err), colors.bad
		if sentence, quiet, shown := jobFailure(j); shown {
			ink = choose(quiet, colors.subtle, colors.bad)
			text = choose(quiet, sentence, a.jobText(j)+". "+sentence)
		}
		say(text, ink)
	}
	if found {
		if _, sentence, checked := toolOrigin(r.Source); checked {
			say(sentence, colors.subtle)
		} else {
			add(func(gtx layout.Context) layout.Dimensions { return a.outsideNote(gtx, sentence) })
		}
	}
	if len(shown.found) > 1 {
		add(label(a.theme, 12, i18n.T("Packages with this name"), colors.subtle).Layout)
		for i, r := range shown.found {
			id := "tool-from:" + toolKey(r)
			click := a.desktopClickable(id)
			if click.Clicked(gtx) && i != shown.chosen {
				a.chooseTool(page, i)
				gtx.Execute(op.InvalidateCmd{})
			}
			name, _, _ := toolOrigin(r.Source)
			detail := strings.Join(slices.DeleteFunc([]string{r.Version, choose(a.packageHere(r), i18n.T("installed"), ""), choose(r.Name == shown.name, "", r.Name), r.Description}, func(s string) bool { return s == "" }), " · ")
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(choose(i == 0, 8, 0))}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.choiceCard(gtx, id, click, name, detail, i == shown.chosen, true)
				})
			}))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// toolHome is where the project lives, if that is known.
func toolHome(p toolPage, r gpk.Result) string {
	if p.known {
		return p.repo.URL()
	}
	if home := p.details[toolKey(r)].Homepage; strings.HasPrefix(home, "https://") || strings.HasPrefix(home, "http://") {
		return home
	}
	return ""
}

// toolReadme is what the project says about itself, in the page's own type.
func (a *App) toolReadme(gtx layout.Context, shown toolPage) layout.Dimensions {
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return a.ruledSectionHead(gtx, i18n.T("From the project"), "")
	})}
	add := func(gap unit.Dp, w layout.Widget) { children = append(children, readable(gap, w)...) }
	if len(shown.text.Blocks) == 0 {
		add(14, func(gtx layout.Context) layout.Dimensions {
			return kit.Working{Active: true, Size: 24}.Layout(gtx, sharedTheme)
		})
	}
	children = append(children, a.readmeBlocks(shown.text.Blocks)...)
	if shown.text.Cut {
		more := a.managementControl("tool-page", "readme")
		if more.Clicked(gtx) {
			openLink(shown.repo.URL() + "#readme")
		}
		add(16, small(more, i18n.T("Read the rest  ↗"), false))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// toolIcon is the picture of the people behind a tool, or its first letter.
func (a *App) toolIcon(gtx layout.Context, name string, repo readme.Repo, known bool, side unit.Dp) layout.Dimensions {
	size := image.Pt(gtx.Dp(side), gtx.Dp(side))
	return surface(gtx, colors.surface2, color.NRGBA{}, sharedTheme.Spec().Corner.Tile, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(size)
		if known {
			id := toolPrefix + repo.Host + "/" + repo.Owner
			if art, ok := a.artwork(id); ok {
				return widget.Image{Src: art, Fit: widget.Cover, Position: layout.Center}.Layout(gtx)
			}
			if avatar := repo.Avatar(); avatar != "" && a.lingers(gtx, id) {
				a.loadImageAsset(id, "icon", 0, []string{avatar})
			}
		}
		letter := strings.ToUpper(strings.TrimLeft(name, "@-_."))
		if letter == "" {
			letter = "?"
		}
		return layout.Center.Layout(gtx, monoLabel(a.theme, unit.Sp(side/3), string([]rune(letter)[:1]), colors.bright).Layout)
	})
}
