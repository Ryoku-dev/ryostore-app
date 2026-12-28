package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/gpk"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

func (a *App) galleryThumbButton(id string, index int) *kit.Click {
	if a.galleryThumbButtons == nil {
		a.galleryThumbButtons = map[string]*kit.Click{}
	}
	key := fmt.Sprintf("%s:%d", id, index)
	click := a.galleryThumbButtons[key]
	if click == nil {
		click = new(kit.Click)
		a.galleryThumbButtons[key] = click
	}
	return click
}

func (a *App) appCategoryLabel(item model.Application) string {
	if item.Ecosystem != nil && !item.Ecosystem.Independent {
		return "Ryoku"
	}
	if len(item.Categories) > 0 && item.Categories[0] != "" {
		return item.Categories[0]
	}
	return "Application"
}

func (a *App) similarApplications(item model.Application, n int) []model.Application {
	var from []model.Application
	if item.Ecosystem != nil {
		from = append(a.officialShowcaseApps(), a.curatedApps(communityApps)...)
	} else if a.catalog != nil {
		from = a.catalog.BrowseFor(a.selected, "", a.appCategoryLabel(item), a.browseProviders(), false).Apps
	}
	var out []model.Application
	for _, other := range from {
		if len(out) < n && other.ID != item.ID && !bundledApp(other.ID) && a.softwareVisible(other) && (item.Ecosystem != nil || other.Ecosystem == nil) {
			out = append(out, other)
		}
	}
	return out
}

func (a *App) applicationDetail(gtx layout.Context, item model.Application) layout.Dimensions {
	if a.backButton.Clicked(gtx) {
		a.selectedID = ""
		gtx.Execute(op.InvalidateCmd{})
		return layout.Dimensions{}
	}
	a.loadMetadata(item)
	a.updateMethodSelection(gtx, item)
	// what was chosen on this page stays; until then the page follows what the check of
	// what is installed found, which may still be coming in
	selected, ok := a.variantSelection[item.ID]
	if variants := item.Variants[a.selected]; !ok || selected < 0 || selected >= len(variants) {
		selected = a.preferredVariant(item)
	}
	shown, pictures := a.enriched(item), a.appPictures(item)
	p := product{
		id: item.ID, name: shown.Name, summary: shown.Summary, about: shown.Description,
		icon:     func(gtx layout.Context) layout.Dimensions { return a.applicationIcon(gtx, item, 88) },
		maker:    func(gtx layout.Context) layout.Dimensions { return a.appMaker(gtx, shown) },
		pictures: len(pictures),
		picture:  func(i int, _ bool) (paint.ImageOp, bool) { return a.screenshot(item.ID, pictures[i]) },
		buy:      func(gtx layout.Context) layout.Dimensions { return a.appBuy(gtx, item, selected) },
		facts:    append(a.appFacts(item, selected), a.starFacts(gtx, a.appHome(item))...),
		back:     &a.backButton, list: &a.detailList, start: a.appDetailMotionStart,
	}
	if others := a.similarApplications(item, tileColumns(gtx)); len(others) > 0 {
		title := i18n.Tf("More %s apps", strings.ToLower(categoryWord(a.appCategoryLabel(item))))
		if item.Ecosystem != nil {
			title = i18n.T("More made for Ryoku")
		} else if a.appCategoryLabel(item) == "Application" {
			title = i18n.T("More apps")
		}
		p.more = append(p.more, discoverSection{id: "kin", title: title, build: func(gtx layout.Context) layout.Dimensions {
			return cellGrid(gtx, tileColumns(gtx), len(others), func(gtx layout.Context, i int) layout.Dimensions { return a.appCard(gtx, others[i]) })
		}})
	}
	return a.productPage(gtx, p)
}

// appPictures are the numbers of an app's screenshots, without those that could
// not be fetched.
func (a *App) appPictures(item model.Application) []int {
	if item.Ecosystem != nil {
		return a.screenshotIndices(item.ID)
	}
	n := min(4, len(item.Screenshots))
	if data, ok := a.metadataFor(item.ID); ok {
		n = max(n, min(4, len(data.Screenshots)))
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	var out []int
	for i := range n {
		if _, here := a.screenshots[item.ID][i]; here || a.imageFailedAt[imageAssetKey(item.ID, "screenshot", i)].IsZero() {
			out = append(out, i)
		}
	}
	return out
}

func (a *App) appMaker(gtx layout.Context, item model.Application) layout.Dimensions {
	var children []layout.FlexChild
	switch name := strings.TrimSpace(item.Developer); {
	case item.Ecosystem != nil && item.Ecosystem.Independent:
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.makerLink(gtx, "app:"+item.ID, name, colors.bright)
		}))
	case name != "":
		l := label(a.theme, 13, i18n.Tf("By %s", name), colors.bright)
		l.MaxLines = 1
		children = append(children, layout.Rigid(l.Layout))
	}
	if a.teamApp(item) {
		children = append(children, layout.Rigid(layout.Spacer{Width: 10}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.teamBadge(gtx, false) }))
	}
	children = append(children, layout.Rigid(layout.Spacer{Width: 12}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.starMark(gtx, a.appHome(item), 13) }))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

func (a *App) appFacts(item model.Application, selected int) []kit.Fact {
	facts := []kit.Fact{{Label: i18n.T("Category"), Value: categoryWord(a.appCategoryLabel(item))}}
	if name, ok := strings.CutPrefix(item.ID, "ryoku:"); ok && item.Ecosystem != nil && a.counts.enabled {
		if n := a.counts.totals["apps/"+name]; n >= 5 {
			facts = append(facts, kit.Fact{Label: i18n.T("Reported installs"), Value: formatCount(int(n-n%5)) + "+"})
		}
	}
	if pack, ok := a.chosenPack(item, selected); ok {
		facts = append(facts, toolFacts(pack, gpk.Detail{})...)
	} else if variants := item.Variants[a.selected]; selected >= 0 && selected < len(variants) {
		v := variants[selected]
		if v.Version != "" {
			facts = append(facts, kit.Fact{Label: i18n.T("Version"), Value: v.Version, Mono: engraved()})
		}
		from := sourceName(v)
		facts = append(facts, kit.Fact{Label: i18n.T("Comes from"), Value: upperFirst(from)})
		if v.Package != "" && !catalog.CommunityVariant(v) {
			facts = append(facts, kit.Fact{Label: i18n.T("Package"), Value: v.Package, Mono: engraved()})
		}
	}
	return facts
}

// appBuy is what can be done with an app: its buttons, then where it comes from
// when there is a choice.
func (a *App) appBuy(gtx layout.Context, item model.Application, selected int) layout.Dimensions {
	pack, packed := a.chosenPack(item, selected)
	job := item.ID
	if packed {
		job = a.packageJob(pack)
	}
	if j := a.activeJob(job); j != nil {
		return a.jobNote(gtx, j)
	}
	variants := item.Variants[a.selected]
	var children []layout.FlexChild
	add := func(w layout.Widget) {
		if len(children) > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Height: 10}.Layout))
		}
		children = append(children, layout.Rigid(w))
	}
	say := func(text string) {
		if text != "" {
			add(label(a.theme, 13, text, colors.subtle).Layout)
		}
	}
	act := func(plaque *kit.Plaque, text string, primary, enabled bool, press func()) {
		if enabled && plaque.Clicked(gtx) {
			press()
			gtx.Execute(op.InvalidateCmd{})
		}
		add(func(gtx layout.Context) layout.Dimensions { return a.wideButton(gtx, plaque, text, primary, enabled) })
	}
	control := func(action string) *kit.Plaque { return a.managementControl("page:"+item.ID, action) }
	site := func(primary bool) {
		if home := a.appHome(item); home != "" {
			act(control("site"), choose(strings.HasPrefix(home, hub), i18n.T("GitHub  ↗"), i18n.T("Website  ↗")), primary, true, func() { openLink(home) })
		}
	}

	fits := selected >= 0 && selected < len(variants)
	blocked := item.Blocked(a.selected)
	switch {
	case packed && a.packageHere(pack):
		if command, ok := launchCommand(item, model.Variant{Kind: model.ProviderPacman, Package: pack.Name}); ok {
			act(control("open"), i18n.T("Open"), true, true, func() { a.launchApplication(item.Name, command) })
		}
		act(control("remove"), i18n.T("Remove"), false, true, func() { a.toolsRemove(pack) })
	case packed:
		act(&a.actionButton, i18n.T("Install"), true, true, func() { a.toolsInstall(pack) })
	case !fits:
		if item.Ecosystem != nil && item.Ecosystem.Independent && len(variants) > 0 {
			say(i18n.T("Install Nix from the store's Settings first, then come back here."))
		} else if item.Ecosystem != nil {
			say(item.Ecosystem.Reason)
		} else {
			say(i18n.T("No source you turned on has this app for your computer."))
		}
	case variants[selected].Kind == model.ProviderNixConfig:
		act(&a.actionButton, choose(a.showConfig, i18n.T("Hide the lines to add"), i18n.T("Show the lines to add")), true, true, func() { a.showConfig = !a.showConfig })
		if a.showConfig {
			add(func(gtx layout.Context) layout.Dimensions { return a.nixConfigGuide(gtx, variants[selected]) })
		}
	case a.isChecking(item.ID):
		act(&a.actionButton, i18n.T("Checking…"), true, false, nil)
	case a.service.VariantInstalled(item.ID, selected):
		if command, ok := launchCommand(item, variants[selected]); ok {
			act(control("open"), i18n.T("Open"), true, true, func() { a.launchApplication(item.Name, command) })
		}
		if a.hasUpdate(item.ID, selected) {
			act(control("update"), i18n.T("Update"), true, true, func() { a.changeApp(item, selected, provider.Update) })
		}
		act(control("remove"), i18n.T("Remove"), false, true, func() { a.changeApp(item, selected, provider.Remove) })
	case blocked != "":
		act(&a.actionButton, i18n.T("Install"), true, false, nil)
	case !a.methodAvailable(variants[selected]):
		act(&a.actionButton, i18n.T("Install"), true, false, nil)
		say(choose(variants[selected].Kind == model.ProviderNixProfile, i18n.T("This needs Nix. Install it from the store's Settings, then come back here."), i18n.T("Your computer cannot use this source yet. Choose another one below.")))
	default:
		act(&a.actionButton, i18n.T("Install"), true, true, func() { a.changeApp(item, selected, provider.Install) })
		// a source that never answered is not a source that said "not here", so the page
		// says so beside the button instead of blocking it
		if a.service.NixUnknown(item.ID) && variants[selected].Kind != model.ProviderNixProfile {
			say(i18n.T("The Store could not check whether you already have this from Nix."))
		}
	}
	say(blocked)
	site(false)
	if j := a.jobFor(job); j != nil && j.state == jobFailed {
		text, ink := a.jobText(j)+". "+transactionError(j.err, j.output), colors.bad
		if sentence, quiet, shown := jobFailure(j); shown {
			ink = choose(quiet, colors.subtle, colors.bad)
			text = choose(quiet, sentence, a.jobText(j)+". "+sentence)
		}
		add(label(a.theme, 13, text, ink).Layout)
	}
	if packed {
		if _, sentence, checked := toolOrigin(pack.Source); checked {
			say(sentence)
		} else {
			add(func(gtx layout.Context) layout.Dimensions { return a.outsideNote(gtx, sentence) })
		}
	} else if fits {
		say(variants[selected].Notes)
	}
	if !a.teamApp(item) {
		add(func(gtx layout.Context) layout.Dimensions {
			return a.outsideNote(gtx, i18n.T("Not made by the Ryoku team."))
		})
	}
	var from []int
	for i, v := range variants {
		if a.variantEnabled(v) {
			from = append(from, i)
		}
	}
	packs := a.packsOf(item)
	// what cannot be used here is only listed when nothing else can
	if usable := slices.DeleteFunc(slices.Clone(from), func(i int) bool {
		return !a.methodAvailable(variants[i]) && variants[i].Kind == model.ProviderNixProfile
	}); len(usable)+len(packs) > 0 {
		from = usable
	}
	if len(from)+len(packs) > 1 {
		add(label(a.theme, 12, i18n.T("Where to get it"), colors.subtle).Layout)
		for _, i := range from {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: choose(i == from[0], layout.Inset{Top: 8}.Top, 0)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.methodOption(gtx, item, i, !packed && i == selected)
				})
			}))
		}
		for i, r := range packs {
			id := "pack:" + item.ID + ":" + toolKey(r)
			click := a.desktopClickable(id)
			if click.Clicked(gtx) {
				a.choosePack(item, toolKey(r))
				a.showConfig = false
				gtx.Execute(op.InvalidateCmd{})
			}
			name, _, _ := toolOrigin(r.Source)
			detail := choose(r.Source == "aur", i18n.T("Built on your computer. Nobody checks it first."), i18n.T("Part of your system. Asks for your password."))
			detail = strings.Join(slices.DeleteFunc([]string{r.Version, choose(r.Installed, i18n.T("installed"), ""), detail}, func(s string) bool { return s == "" }), " · ")
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: choose(i == 0 && len(from) == 0, layout.Inset{Top: 8}.Top, 0)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.choiceCard(gtx, id, click, name, detail, packed && toolKey(r) == toolKey(pack), true)
				})
			}))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// bundledApps come with every Ryoku desktop, so the store does not offer them.
// They stay in the catalogue for what is already installed.
var bundledApps = []string{"ryoku:ryostore", "ryoku:ryoku-settings", "ryoku:ryoku-hub", "ryoku:waifu2x-ncnn-vulkan"}

func bundledApp(id string) bool { return slices.Contains(bundledApps, id) }

func (a *App) openDetail(item model.Application) {
	if !a.softwareVisible(item) {
		return
	}
	a.dropGalleries()
	a.selectedID, a.desktopSelected = item.ID, ""
	a.navigationExpanded = a.navigationExpanded && !a.narrow
	a.galleryIndex, a.galleryFrom = 0, 0
	a.galleryMotionStart = time.Time{}
	a.galleryList.Position = layout.Position{}
	a.appDetailMotionStart = time.Now()
	if a.variantSelection == nil {
		a.variantSelection = map[string]int{}
	}
	delete(a.packChosen, item.ID)
	a.loadInstalled()
	a.findPacks(item)
	a.showConfig = false
	a.detailList.Position = layout.Position{}
	a.inspect(item)
	a.loadMetadata(item)
}
