package ui

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/gpk"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
)

// Programs are all there is to install: the apps of the catalogue and the
// packages of this computer's managers. A search looks through both and names
// each program once, with every place that has it behind the one name.

// nixSource marks a package the Store installs from Nixpkgs itself. It is listed
// among the managers' packages, for most of what Nixpkgs has is no app.
const nixSource = "nixpkgs"

type programs struct {
	q     string
	apps  []model.Application
	tools []toolGroup
	from  map[string][]gpk.Result // the packages that are one of the apps, by its ID
	// how well the best of each answers the words
	appScore, toolScore int
	needNix             int  // found in Nixpkgs, but Nix is not installed
	dnfUnread           bool // dnf is here and could not be read, so nothing found is no answer
}

// scoreRank is how close a name comes to the words: 0 is the name itself, 3 is
// nothing found.
func scoreRank(score int) int {
	switch {
	case score >= 1000:
		return 0
	case score >= 650:
		return 1
	case score > 0:
		return 2
	}
	return 3
}

// packagesOn is whether the managers of this computer can be asked.
func (a *App) packagesOn() bool {
	return a.sourceChoices().Tools && a.tools.client != nil && a.tools.client.Present()
}

func (a *App) nixUsable() bool { return a.sourceChoices().Nix && a.nixReady(time.Now()) }

func hasKind(item model.Application, d model.Distro, kind model.ProviderKind) bool {
	return slices.ContainsFunc(item.Variants[d], func(v model.Variant) bool { return v.Kind == kind })
}

// onlyNix is a package of Nixpkgs that no app of the catalogue is.
func (a *App) onlyNix(item model.Application) bool {
	return item.Ecosystem == nil && !hasKind(item, a.selected, model.ProviderFlatpak)
}

// hiddenRyokuApp says the words ask for one of Ryoku's own apps that only the turned-off
// application source keeps out of the results. 400 is a word of the name or of the short line
// under it; a word found only in the long description ("go", "local", "code") scores less.
func (a *App) hiddenRyokuApp(q string) bool {
	if q == "" || a.sourceChoices().Apps {
		return false
	}
	words := catalog.QueryWords(q)
	for _, item := range catalog.RyokuApplications() {
		if a.repositoryHasVariant(item) && catalog.ScoreApp(q, words, item) >= 400 {
			return true
		}
	}
	return false
}

// offered leaves out what this computer has no way to install.
func (a *App) offered(item model.Application) bool {
	return a.softwareVisible(item) && (item.Ecosystem != nil || a.sourceChoices().Flatpak && hasKind(item, a.selected, model.ProviderFlatpak) || a.nixUsable())
}

func (a *App) nixResult(item model.Application) (gpk.Result, bool) {
	for i, v := range item.Variants[a.selected] {
		if v.Kind == model.ProviderNixProfile {
			return gpk.Result{Name: v.Package, Version: v.Version, Source: nixSource, Description: item.Summary, Homepage: item.Homepage, Installed: a.service != nil && a.service.VariantInstalled(item.ID, i)}, true
		}
	}
	return gpk.Result{}, false
}

// nixNamed are the packages of Nixpkgs with one of these names.
func (a *App) nixNamed(names []string) []gpk.Result {
	if a.catalog == nil || !a.nixUsable() {
		return nil
	}
	var out []gpk.Result
	for _, name := range names {
		if item, _, ok := a.catalog.FindProvider(a.selected, model.ProviderNixProfile, name); ok {
			if r, ok := a.nixResult(item); ok {
				out = append(out, r)
			}
		}
	}
	return out
}

func (a *App) nixItem(r gpk.Result) (model.Application, int, bool) {
	if r.Source != nixSource || a.catalog == nil {
		return model.Application{}, -1, false
	}
	return a.catalog.FindProvider(a.selected, model.ProviderNixProfile, r.Name)
}

// changeNix installs or removes a package of Nixpkgs, the way its app page does.
func (a *App) changeNix(r gpk.Result, op provider.Operation) {
	if item, i, ok := a.nixItem(r); ok {
		a.changeApp(item, i, op)
	}
}

func (a *App) packageHere(r gpk.Result) bool {
	if item, i, ok := a.nixItem(r); ok {
		return a.service != nil && a.service.VariantInstalled(item.ID, i)
	}
	return r.Installed
}

// packageJob is the key of the job that changes a package.
func (a *App) packageJob(r gpk.Result) string {
	if item, _, ok := a.nixItem(r); ok {
		return item.ID
	}
	return "gpk:" + toolKey(r)
}

// sourceTrust orders the places a package comes from, the best looked after first.
func sourceTrust(source string) int {
	_, _, checked := toolOrigin(source)
	switch {
	case source == nixSource:
		return 1
	case checked:
		return 0
	case source == "aur":
		return 2
	}
	return 3
}

func byTrust(x, y gpk.Result) int {
	if x.Installed != y.Installed {
		return choose(x.Installed, -1, 1)
	}
	return cmp.Compare(sourceTrust(x.Source), sourceTrust(y.Source))
}

// packagesWait is how long the answer of the managers may still change what
// comes first. Later it only adds to the page, or someone presses the wrong row.
const packagesWait = 1500 * time.Millisecond

// askPackages asks the managers for these words once the typing rests.
func (a *App) askPackages(text string) {
	text = strings.ToLower(strings.TrimSpace(text))
	if text == a.tools.asked || !a.packagesOn() {
		return
	}
	a.tools.asked = text
	if a.tools.timer != nil {
		a.tools.timer.Stop()
	}
	if text != "" {
		asked := time.Now()
		a.tools.timer = time.AfterFunc(220*time.Millisecond, func() { a.searchPackages(text, asked) })
	}
}

// waiting is true until the managers have answered for these words.
func (a *App) waiting(q string) bool {
	if q == "" || !a.packagesOn() {
		return false
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.tools.answer.query != q
}

func (a *App) searchPackages(text string, asked time.Time) {
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	if a.tools.cancel != nil {
		a.tools.cancel()
	}
	a.tools.cancel = cancel
	a.tools.seq++
	seq := a.tools.seq
	client := a.tools.client
	a.mu.Unlock()
	go func() {
		defer cancel()
		// the managers know nothing of "the" and "app"
		found, err := client.Search(ctx, strings.Join(catalog.QueryWords(text), " "), 60)
		a.mu.Lock()
		if seq == a.tools.seq {
			found.Results = slices.Clone(found.Results) // the client keeps its own
			a.tools.settle(found.Results)
			a.tools.answer = toolsAnswer{query: text, found: found, err: errorText(err), late: time.Since(asked) > packagesWait, n: a.tools.answer.n + 1}
		}
		a.mu.Unlock()
		a.redraw()
	}()
}

// programs is the search. The last answer is kept until the words, the sources,
// the catalogue or the managers' answer change.
func (a *App) programs(text string) programs {
	q := strings.ToLower(strings.TrimSpace(text))
	a.mu.RLock()
	answer, installs := a.tools.answer, a.tools.changes
	a.mu.RUnlock()
	nix, packages := a.nixUsable(), a.packagesOn()
	key := fmt.Sprint(a.catalogEpoch, a.sourceChoices(), a.selected, nix, packages, answer.n, installs, "\x00", q)
	if key == a.programsFor {
		return a.programsFound
	}
	out := programs{q: q, from: map[string][]gpk.Result{}, dnfUnread: answer.query == q && answer.found.DnfUnread}
	words := catalog.QueryWords(q)
	groups := map[string]*toolGroup{}
	var order []*toolGroup
	add := func(name string, r gpk.Result) {
		g := groups[name]
		if g == nil {
			g = &toolGroup{name: name}
			groups[name], order = g, append(order, g)
		}
		g.found = append(g.found, r)
	}

	listed := map[string]bool{}
	if q != "" && a.catalog != nil {
		scores := map[string]int{}
		list := func(item model.Application) {
			scores[item.ID], listed[item.ID] = catalog.ScoreApp(q, words, item), true
			if scores[item.ID] > 0 {
				out.apps = append(out.apps, item)
			}
		}
		if a.sourceChoices().Apps {
			for _, item := range append(a.officialShowcaseApps(), a.curatedApps(communityApps)...) {
				list(item)
			}
		}
		if a.softwareEnabled() {
			for _, item := range a.catalog.BrowseFilteredFor(a.selected, q, "All", a.browseProviders(), false, func(item model.Application) bool { return item.Ecosystem == nil }).Apps {
				switch {
				case !a.onlyNix(item) && a.offered(item):
					list(item)
				case !nix:
					out.needNix++
				default:
					if r, ok := a.nixResult(item); ok {
						add(r.Name, r)
					}
				}
			}
		}
		slices.SortStableFunc(out.apps, func(x, y model.Application) int { return scores[y.ID] - scores[x.ID] })
		if len(out.apps) > 0 {
			out.appScore = scores[out.apps[0].ID]
		}
	}
	if q != "" && packages {
		for _, r := range answer.found.Results {
			name := r.Name
			if r.Source == "aur" {
				name = catalog.PackageBase(name)
			}
			// until the new answer is here, the old one shows what still fits
			if answer.query != q && catalog.Score(q, words, []string{name}, r.Description, "") == 0 {
				continue
			}
			if !gpk.Registry(r.Source) && a.catalog != nil {
				if item, ok := a.catalog.ByPackage(r.Name, r.Description); ok && a.offered(item) && !a.onlyNix(item) {
					out.from[item.ID] = append(out.from[item.ID], r)
					if !listed[item.ID] {
						listed[item.ID], out.apps = true, append(out.apps, item)
					}
					continue
				}
			}
			add(name, r)
		}
	}
	for _, g := range order {
		slices.SortStableFunc(g.found, byTrust)
		names, line := []string{g.name}, g.found[0].Description
		if pick := pickOf(g.found); pick != nil {
			names, line = append(names, pick.name), line+" "+pick.line
		}
		g.score = catalog.Score(q, words, names, line, "")
		// a part for programmers is only for those who name it, and never on top:
		// npm has a "photoshop" too
		if !slices.ContainsFunc(g.found, func(r gpk.Result) bool { return !gpk.Registry(r.Source) }) {
			g.weak, g.score = g.score < 1000, min(g.score, 400)
		}
		out.tools = append(out.tools, *g)
	}
	slices.SortStableFunc(out.tools, func(x, y toolGroup) int {
		if x.weak != y.weak {
			return choose(x.weak, 1, -1)
		}
		return cmp.Or(y.score-x.score, sourceTrust(x.found[0].Source)-sourceTrust(y.found[0].Source))
	})
	if len(out.tools) > 0 && !out.tools[0].weak && !answer.late && (answer.query == q || !packages) {
		out.toolScore = out.tools[0].score
	}
	a.addPacks(out.from)
	a.programsFor, a.programsFound = key, out
	return out
}

// addPacks remembers packages that are an app of the catalogue.
func (a *App) addPacks(from map[string][]gpk.Result) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tools.packs == nil {
		a.tools.packs = map[string][]gpk.Result{}
	}
	for id, found := range from {
		packs := slices.Clone(a.tools.packs[id])
		for _, r := range found {
			if at := slices.IndexFunc(packs, func(p gpk.Result) bool { return toolKey(p) == toolKey(r) }); at < 0 {
				packs = append(packs, r)
			} else {
				packs[at] = r
			}
		}
		a.tools.packs[id] = packs
	}
}

// packsOf are the packages an app can come from: one of each manager, and the
// AUR's only when nobody better has it.
func (a *App) packsOf(item model.Application) []gpk.Result {
	if !a.sourceChoices().Tools {
		return nil
	}
	a.mu.RLock()
	packs := slices.Clone(a.tools.packs[item.ID])
	a.mu.RUnlock()
	slices.SortStableFunc(packs, func(x, y gpk.Result) int { return cmp.Or(byTrust(x, y), len(x.Name)-len(y.Name)) })
	var out []gpk.Result
	for _, r := range packs {
		if !r.Installed && slices.ContainsFunc(out, func(o gpk.Result) bool {
			return o.Source == r.Source || r.Source == "aur" && sourceTrust(o.Source) == 0
		}) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// appHere is whether an app is on this computer, whoever put it there.
func (a *App) appHere(item model.Application) bool {
	if a.appInstalled(item.ID) {
		return true
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	return slices.ContainsFunc(a.tools.packs[item.ID], func(r gpk.Result) bool { return r.Installed })
}

// chosenPack is the package an app's page is about, if it is about one: the one
// taken there, else the one installed, else the only way to get the app.
func (a *App) chosenPack(item model.Application, selected int) (gpk.Result, bool) {
	packs := a.packsOf(item)
	if key, taken := a.packChosen[item.ID]; taken {
		at := slices.IndexFunc(packs, func(r gpk.Result) bool { return toolKey(r) == key })
		if at < 0 {
			return gpk.Result{}, false
		}
		return packs[at], true
	}
	variants := item.Variants[a.selected]
	usable := selected >= 0 && selected < len(variants) && a.methodAvailable(variants[selected])
	if len(packs) == 0 || usable && (a.service.VariantInstalled(item.ID, selected) || !packs[0].Installed) {
		return gpk.Result{}, false
	}
	return packs[0], true
}

func (a *App) choosePack(item model.Application, key string) {
	if a.packChosen == nil {
		a.packChosen = map[string]string{}
	}
	a.packChosen[item.ID] = key
}

// findPacks asks the system's managers for an app by the names it goes by.
func (a *App) findPacks(item model.Application) {
	if item.Ecosystem != nil || !a.packagesOn() {
		return
	}
	client := a.tools.client
	go func() {
		managers, _ := client.Managers(context.Background())
		names := catalog.PackageNames(item)
		names = names[:min(5, len(names))]
		look := func(source string, names []string) bool {
			for _, name := range names {
				d, err := client.Info(context.Background(), name, source)
				if err != nil || d.Name != name || !catalog.SamePackage(item, d.Name, d.Description) {
					continue
				}
				a.mu.RLock()
				d.Installed = a.tools.installed[source+"/"+name]
				a.mu.RUnlock()
				d.Source = source
				a.addPacks(map[string][]gpk.Result{item.ID: {d.Result}})
				a.redraw()
				return true
			}
			return false
		}
		found, aur := false, false
		for _, m := range managers {
			switch {
			case m.Name == "aur":
				aur = true
			case sourceTrust(m.Name) == 0 && m.Name != "flatpak" && m.Name != "nix":
				found = look(m.Name, names) || found
			}
		}
		if aur && !found {
			var built []string
			for _, name := range names[:min(3, len(names))] {
				built = append(built, name+"-bin", name)
			}
			look("aur", built)
		}
	}()
}

// loadInstalled reads what the managers have installed, and which apps of the
// catalogue those packages are.
func (a *App) loadInstalled() {
	if !a.packagesOn() {
		return
	}
	epoch := a.catalogEpoch
	a.mu.Lock()
	defer a.mu.Unlock()
	again := a.tools.installed != nil && a.tools.installedFor == epoch
	if a.tools.listing || again && !a.tools.stale {
		return
	}
	a.tools.listing, a.tools.installedFor, a.tools.stale = true, epoch, false
	client := a.tools.client
	go func() {
		if sources, err := client.Sources(context.Background()); err == nil {
			a.mu.Lock()
			a.tools.sources = sources
			a.mu.Unlock()
			a.redraw()
		}
		mark := func(list []gpk.Result) {
			dbs := client.Databases(context.Background())
			here, whole := make(map[string]bool, 2*len(list)), make(map[string]bool, len(dbs))
			for _, r := range list {
				if _, whole := dbs[r.Source]; whole {
					continue // the database says all there is to say about this source
				}
				here[r.Name], here[toolKey(r)] = true, true
			}
			for source, names := range dbs {
				whole[source] = true
				for _, name := range names {
					here[name], here[source+"/"+name] = true, true
				}
			}
			a.mu.Lock()
			for name := range a.tools.installed {
				here[name] = here[name] // named before and not now: gone, which settle must know
			}
			a.tools.installed, a.tools.whole = here, whole
			// what is on the page already was marked from the list before
			answer := &a.tools.answer
			answer.found.Results, answer.n = slices.Clone(answer.found.Results), answer.n+1
			a.tools.settle(answer.found.Results)
			if page := a.tools.page; page != nil {
				page.found = slices.Clone(page.found)
				a.tools.settle(page.found)
			}
			a.mu.Unlock()
			a.redraw()
		}
		// the kept scan answers at once and the fresh one is the truth; a fresh scan
		// that fails keeps what the kept list said
		kept, _ := client.InstalledKept(context.Background())
		mark(kept)
		list, err := client.Installed(context.Background())
		if err != nil {
			list = kept // already drawn; again would undo an install that ended meanwhile
		} else {
			mark(list)
		}
		if !again {
			a.findPacked(client, list)
		}
		a.mu.Lock()
		a.tools.listing = false
		a.mu.Unlock()
		a.redraw()
	}()
}

// findPacked finds the apps among installed packages. gpk's list has no
// descriptions, so each package that goes by an app's name is asked about once:
// the system's first, for the AUR answers over the network.
func (a *App) findPacked(client *gpk.Client, list []gpk.Result) {
	if a.catalog == nil {
		return
	}
	slices.SortStableFunc(list, func(x, y gpk.Result) int { return sourceTrust(x.Source) - sourceTrust(y.Source) })
	var wait sync.WaitGroup
	slots := make(chan struct{}, 3)
	for _, r := range list {
		if gpk.Registry(r.Source) || r.Source == "flatpak" || r.Source == "nix" || !a.catalog.MayBePackage(r.Name) {
			continue
		}
		slots <- struct{}{}
		wait.Go(func() {
			defer func() { <-slots }()
			a.mu.RLock()
			said, known := a.tools.said[toolKey(r)]
			a.mu.RUnlock()
			if !known {
				d, err := client.Info(context.Background(), r.Name, r.Source)
				if err != nil {
					return
				}
				said = d.Description
				a.mu.Lock()
				if a.tools.said == nil {
					a.tools.said = map[string]string{}
				}
				a.tools.said[toolKey(r)] = said
				a.mu.Unlock()
			}
			if item, ok := a.catalog.ByPackage(r.Name, said); ok {
				r.Installed, r.Description = true, said
				a.addPacks(map[string][]gpk.Result{item.ID: {r}})
				a.redraw()
			}
		})
	}
	wait.Wait()
}
