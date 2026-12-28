package ui

import (
	"context"
	"fmt"
	"image"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/gpk"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
	"github.com/Ryoku-dev/ryostore-app/internal/readme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// Tools and packages from the managers this computer has, searched and
// installed through GlazePKG. Before a search the page shows picks made by hand,
// each with a picture.

type toolsState struct {
	client *gpk.Client
	search kit.Search
	// shown are the words the page was last drawn for, asked those the managers
	// were last asked about, enter those Return was pressed on
	shown, asked, enter string
	answer              toolsAnswer
	seq                 int
	cancel              context.CancelFunc
	timer               *time.Timer
	open                map[string]bool // shelves shown in full

	sources      []string // the managers here that can be searched
	parts        string   // the search whose parts for programmers are shown too
	page         *toolPage
	installed    map[string]bool // by source/name, and by name alone; false: it was, and is gone
	whole        map[string]bool // sources read whole from their own database, not from gpk
	installedFor uint64          // the catalogue it was compared with
	listing      bool
	stale        bool // the Store changed a package, and others may have come or gone with it
	changes      int
	packs        map[string][]gpk.Result // packages that are an app, by its ID
	said         map[string]string       // what installed packages say they are
	// the pick on show, the one after it, and how far the shuffled deck is dealt
	pick, next *toolPick
	deck       []toolPick
	dealing    bool
}

// toolsAnswer is the last answer of the managers. It is replaced under the
// app's lock.
type toolsAnswer struct {
	query string
	found gpk.Found
	err   string
	late  bool // too late to change what is on top
	n     int
}

// toolGroup is every package of one name.
type toolGroup struct {
	name  string
	found []gpk.Result
	score int
	weak  bool
}

// lead is the package a row's button is about: the installed one, else the one
// gpk ranks first.
func (g toolGroup) lead() gpk.Result {
	if at := slices.IndexFunc(g.found, func(r gpk.Result) bool { return r.Installed }); at >= 0 {
		return g.found[at]
	}
	return g.found[0]
}

func (a *App) toolsClient() *gpk.Client {
	if a.tools.client == nil {
		a.tools.client = gpk.New()
	}
	return a.tools.client
}

// toolsColumn centers a bounded column, so the search surface reads as one
// composed object instead of a form stranded at the left of a wide page.
func toolsColumn(gtx layout.Context, maxW unit.Dp, content layout.Widget) layout.Dimensions {
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := gtx.Dp(maxW)
		if w > gtx.Constraints.Max.X {
			w = gtx.Constraints.Max.X
		}
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		return content(gtx)
	})
}

// silent says which managers gave no answer.
func silent(managers []string) string {
	return fmt.Sprintf(choose(len(managers) == 1, i18n.T("%s did not answer, so what it has is missing here."), i18n.T("%s did not answer, so what they have is missing here.")), strings.Join(managers, ", "))
}

// dnfNote is what to say where the Store would otherwise claim a package does not
// exist: the search could not look through Fedora's own packages at all. name is
// what to type after "sudo dnf install".
func dnfNote(name string) string {
	return i18n.Tf("The Store cannot look through Fedora's own packages yet. Apps from Flathub work. For the rest, use a terminal: sudo dnf install %s", name)
}

// dnfWord is the typed word when dnf could take it as it stands, else a stand-in:
// one word of letters, digits and . _ + -, and not one that starts as an option.
func dnfWord(q string) string {
	if q == "" || strings.HasPrefix(q, "-") {
		return i18n.T("NAME")
	}
	for _, r := range q {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("._+-", r) {
			return i18n.T("NAME")
		}
	}
	return q
}

// shelfRows is how many rows of a shelf are shown before "See all".
const shelfRows = 1

// toolsStart adds the tools before a search: one pick large, then the shelves.
func (a *App) toolsStart(gtx layout.Context, rows []layout.Widget, shelves int) []layout.Widget {
	if !a.packagesOn() && !a.nixUsable() {
		return append(rows, a.nothing(i18n.T("GlazePKG is not installed"), i18n.T("Tools come from the package managers GlazePKG finds on this computer. It ships with Ryoku. Install it, then come back.")))
	}
	a.toolsDeal()
	a.mu.RLock()
	pick := a.tools.pick
	a.mu.RUnlock()
	cols := min(3, tileColumns(gtx))
	hero := discoverSection{id: "tools-hero", title: i18n.T("Something to try in your terminal"), build: func(gtx layout.Context) layout.Dimensions { return a.toolHero(gtx, pick) }}
	if shelves < len(toolShelves) {
		hero.all, hero.open = i18n.T("See all tools"), func() { a.setBrowse(kindTools, "All", sourceAll) }
	}
	sections := []discoverSection{hero}
	for _, shelf := range toolShelves[:shelves] {
		picks := shelf.picks
		s := discoverSection{id: "tools-" + shelf.id, title: shelf.title}
		if n := shelfRows * cols; !a.tools.open[shelf.id] && len(picks) > n {
			s.all = i18n.Tf("See all %d", len(picks))
			s.open = func() {
				if a.tools.open == nil {
					a.tools.open = map[string]bool{}
				}
				a.tools.open[shelf.id] = true
			}
			picks = picks[:n]
		}
		s.build = func(gtx layout.Context) layout.Dimensions {
			return cellGrid(gtx, cols, len(picks), func(gtx layout.Context, i int) layout.Dimensions { return a.toolCard(gtx, picks[i]) })
		}
		sections = append(sections, s)
	}
	return append(rows, a.sectionRows(sections)...)
}

// toolsDeal keeps a pick on show and the next one ready. The deck is shuffled
// once, so nothing comes back before the rest was seen. A pick has to be in one
// of this computer's managers and not be installed yet.
func (a *App) toolsDeal() {
	client, nix := a.toolsClient(), a.nixUsable()
	packages := a.packagesOn()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tools.dealing || a.tools.pick != nil && a.tools.next != nil || packages && a.tools.installed == nil {
		return
	}
	a.tools.dealing = true
	go func() {
		var dealt *toolPick
		for range 12 {
			a.mu.Lock()
			if len(a.tools.deck) == 0 {
				for _, shelf := range toolShelves {
					a.tools.deck = append(a.tools.deck, shelf.picks...)
				}
				rand.Shuffle(len(a.tools.deck), func(i, j int) {
					a.tools.deck[i], a.tools.deck[j] = a.tools.deck[j], a.tools.deck[i]
				})
			}
			pick := a.tools.deck[0]
			a.tools.deck = a.tools.deck[1:]
			here := pick.picture == "" || a.tools.has(pick) || a.tools.pick != nil && a.tools.pick.pkg == pick.pkg
			a.mu.Unlock()
			if here {
				continue
			}
			inNix := nix && slices.ContainsFunc(pick.packages(), func(name string) bool {
				_, _, ok := a.catalog.FindProvider(a.selected, model.ProviderNixProfile, name)
				return ok
			})
			if !inNix {
				answer, err := client.Search(context.Background(), pick.pkg, 60)
				if err == nil && !slices.ContainsFunc(answer.Results, func(r gpk.Result) bool { return slices.Contains(pick.packages(), r.Name) }) {
					continue
				}
			}
			dealt = &pick
			break
		}
		a.mu.Lock()
		if dealt == nil { // everything is installed or out of reach; show one anyway
			dealt = &toolShelves[0].picks[rand.IntN(len(toolShelves[0].picks))]
		}
		if a.tools.pick == nil {
			a.tools.pick = dealt
		} else {
			a.tools.next = dealt
		}
		a.tools.dealing = false
		a.mu.Unlock()
		a.redraw()
	}()
}

// has reports whether a pick is installed, whoever installed it.
func (t *toolsState) has(pick toolPick) bool {
	return slices.ContainsFunc(pick.packages(), func(name string) bool { return t.installed[name] })
}

// settle marks each row from the installed map. A source read whole from its own
// database (t.whole) is decided by its own key alone, both ways. The others keep
// gpk's marks, taken back when another manager's package of that name is the one
// here or the name is gone, save for Nixpkgs, where the Store's own record counts.
func (t *toolsState) settle(results []gpk.Result) {
	for i, r := range results {
		here := t.installed[toolKey(r)]
		if t.whole[r.Source] {
			results[i].Installed = here
			continue
		}
		if _, known := t.installed[r.Name]; here || known && r.Source != nixSource {
			results[i].Installed = here
		}
	}
}

// toolHero is one pick over its own picture. It opens the tool's page; what goes
// on the computer is decided there.
func (a *App) toolHero(gtx layout.Context, pick *toolPick) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, min(gtx.Dp(300), max(gtx.Dp(220), gtx.Constraints.Max.X*3/10)))
	gtx.Constraints = layout.Exact(size)
	return mediaSurface(gtx, colors.surface, cardEdge(), func(gtx layout.Context) layout.Dimensions {
		if pick == nil {
			fill(gtx, colors.surface2)
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return kit.Working{Active: true, Size: 30}.Layout(gtx, sharedTheme)
			})
		}
		see, another := a.managementControl("tool-hero", "see"), a.managementControl("tool-hero", "another")
		if see.Clicked(gtx) {
			a.openPick(*pick)
			gtx.Execute(op.InvalidateCmd{})
		}
		a.mu.RLock()
		ready := a.tools.next != nil
		a.mu.RUnlock()
		if another.Clicked(gtx) && ready {
			a.mu.Lock()
			a.tools.pick, a.tools.next = a.tools.next, nil
			a.mu.Unlock()
			gtx.Execute(op.InvalidateCmd{})
		}
		if art, ok := a.toolPicture(gtx, *pick); ok {
			w := size.X * 62 / 100
			clipped := clip.Rect{Max: size}.Push(gtx.Ops)
			moved := op.Offset(image.Pt(size.X-w, 0)).Push(gtx.Ops)
			inner := gtx
			inner.Constraints = layout.Exact(image.Pt(w, size.Y))
			widget.Image{Src: art, Fit: widget.Cover, Position: layout.NW}.Layout(inner)
			moved.Pop()
			clipped.Pop()
		}
		featherScrim(gtx, size, colors.surface2, 0.46, 0.76, false)
		layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Constraints{Max: image.Pt(min(size.X/2, gtx.Dp(400)), size.Y)}
			return layout.Inset{Left: 24, Right: 20, Top: 12, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return besides(gtx, heading(a.theme, 30, pick.name, colors.bright).Layout, func(gtx layout.Context) layout.Dimensions { return a.starMark(gtx, pick.repo, 14) })
					}),
					layout.Rigid(layout.Spacer{Height: 8}.Layout),
					layout.Rigid(label(a.theme, 14, pick.line, colors.bright).Layout),
					layout.Rigid(layout.Spacer{Height: 16}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return wrapRow(gtx, []layout.Widget{
							func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Right: 10, Bottom: 6}.Layout(gtx, button(see, i18n.T("Take a look"), true).Layout)
							},
							func(gtx layout.Context) layout.Dimensions {
								if !ready {
									gtx = gtx.Disabled()
								}
								return layout.Inset{Bottom: 6}.Layout(gtx, button(another, i18n.T("Show another"), false).Layout)
							},
						})
					}),
				)
			})
		})
		drawCornerTicks(gtx, size, colors.strong)
		return layout.Dimensions{Size: size}
	})
}

// toolPicture is a pick's picture at the size of a card.
func (a *App) toolPicture(gtx layout.Context, pick toolPick) (paint.ImageOp, bool) {
	id := toolPrefix + pick.pkg + smallPicture
	if art, ok := a.screenshot(id, 0); ok {
		return art, true
	}
	if pick.picture != "" && a.lingers(gtx, id) {
		a.loadImageAsset(id, "screenshot", 0, []string{pick.picture})
	}
	return paint.ImageOp{}, false
}

// toolCard is a pick over its own picture, which fades into the card under the
// words. The whole card opens the tool's page.
func (a *App) toolCard(gtx layout.Context, pick toolPick) layout.Dimensions {
	click := a.desktopClickable(toolPrefix + pick.pkg)
	if click.Clicked(gtx) {
		a.openPick(pick)
		gtx.Execute(op.InvalidateCmd{})
	}
	a.mu.RLock()
	installed := a.tools.has(pick)
	a.mu.RUnlock()
	size := image.Pt(gtx.Constraints.Max.X, max(gtx.Dp(180), min(gtx.Dp(260), gtx.Constraints.Max.X*58/100)))
	border := litEdge(gtx, click)
	gtx.Constraints = layout.Exact(size)
	return a.hoverLift(gtx, toolPrefix+pick.pkg, click, func(gtx layout.Context) layout.Dimensions {
		return mediaSurface(gtx, colors.surface, border, func(gtx layout.Context) layout.Dimensions {
			return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.LabelOp(pick.name + ", " + pick.line).Add(gtx.Ops)
				pointer.CursorPointer.Add(gtx.Ops)
				gtx.Constraints = layout.Exact(size)
				paint.Fill(gtx.Ops, colors.surface2)
				if art, ok := a.toolPicture(gtx, pick); ok {
					widget.Image{Src: art, Fit: widget.Cover, Position: layout.NW}.Layout(gtx)
				} else if pick.picture == "" {
					top := gtx
					top.Constraints = layout.Exact(image.Pt(size.X, size.Y*62/100))
					layout.Center.Layout(top, func(gtx layout.Context) layout.Dimensions {
						repo, known := readme.ParseRepo(pick.repo)
						return a.toolIcon(gtx, pick.name, repo, known, 64)
					})
				}
				a.fadeToCard(gtx, size, 0.30)
				words := func(gtx layout.Context) layout.Dimensions {
					name, line := heading(a.theme, 16, pick.name, colors.bright), label(a.theme, 12.5, pick.line, colors.subtle)
					name.MaxLines, line.MaxLines = 1, 2
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return besides(gtx, name.Layout, func(gtx layout.Context) layout.Dimensions {
								return a.starMark(gtx, pick.repo, 12)
							}, func(gtx layout.Context) layout.Dimensions {
								if !installed {
									return layout.Dimensions{}
								}
								return monoLabel(a.theme, 11, i18n.T("Installed"), colors.ok).Layout(gtx)
							})
						}),
						layout.Rigid(layout.Spacer{Height: 3}.Layout),
						layout.Rigid(line.Layout),
					)
				}
				layout.SW.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Point{}
					return layout.UniformInset(14).Layout(gtx, words)
				})
				return layout.Dimensions{Size: size}
			})
		})
	})
}

// openGroup opens what a row stands for. A package only Nixpkgs has is an entry
// of the catalogue, with a page there.
func (a *App) openGroup(g toolGroup) {
	for _, whole := range a.programsFound.tools {
		if whole.name == g.name {
			g = whole // the page lists every place, whatever the filter
		}
	}
	pick := pickOf(g.found)
	if item, _, ok := a.nixItem(g.found[0]); ok && pick == nil && len(g.found) == 1 {
		a.openDetail(item)
		return
	}
	a.openTool(&toolPage{pick: pick, name: g.name, names: []string{g.name}, found: slices.Clone(g.found)})
}

// toolsRow is one name in the results. The words open its page; the button is
// about the package named under it.
func (a *App) toolsRow(gtx layout.Context, g toolGroup) layout.Dimensions {
	r := g.lead()
	click := a.desktopClickable("tool-row:" + g.name)
	if click.Clicked(gtx) {
		a.openGroup(g)
		gtx.Execute(op.InvalidateCmd{})
	}
	border := litEdge(gtx, click)
	return a.hoverLift(gtx, "tool-row:"+g.name, click, func(gtx layout.Context) layout.Dimensions {
		return mediaSurface(gtx, colors.surface, border, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						semantic.LabelOp(g.name + ", " + r.Description).Add(gtx.Ops)
						pointer.CursorPointer.Add(gtx.Ops)
						return layout.UniformInset(14).Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.toolsRowWords(gtx, g, r) })
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.toolsAction(gtx, g, r) })
				}),
			)
		})
	})
}

func (a *App) toolsRowWords(gtx layout.Context, g toolGroup, r gpk.Result) layout.Dimensions {
	name, line := heading(a.theme, 15, g.name, colors.bright), label(a.theme, 13, r.Description, colors.subtle)
	name.MaxLines, line.MaxLines = 1, 2
	from, _, _ := toolOrigin(r.Source)
	if n := len(g.found) - 1; n > 0 {
		from += " " + i18n.Tf("and %d more", n)
	}
	if r.Version != "" {
		from = r.Version + "  ·  " + from
	}
	about := monoLabel(a.theme, 11, from, colors.subtle)
	about.MaxLines = 1
	home := ""
	if pick := pickOf(g.found); pick != nil {
		home = pick.repo
	}
	for _, other := range g.found {
		if home == "" {
			home = other.Homepage
		}
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			repo, known := readme.ParseRepo(home)
			return a.toolIcon(gtx, g.name, repo, known, 44)
		}),
		layout.Rigid(layout.Spacer{Width: 14}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return besides(gtx, name.Layout, func(gtx layout.Context) layout.Dimensions { return a.starMark(gtx, home, 12) })
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if r.Description == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: 3}.Layout(gtx, line.Layout)
				}),
				layout.Rigid(layout.Spacer{Height: 5}.Layout),
				layout.Rigid(about.Layout),
			)
		}),
	)
}

// toolsAction gets a package, or says that it is here and leads to its page,
// like the button of an app's card.
func (a *App) toolsAction(gtx layout.Context, g toolGroup, r gpk.Result) layout.Dimensions {
	if job := a.activeJob(a.packageJob(r)); job != nil {
		return a.jobMark(gtx, job, 92)
	}
	get, here := a.managementControl("tool:"+toolKey(r), "get"), a.packageHere(r)
	if get.Clicked(gtx) {
		if here {
			a.openGroup(g)
		} else {
			a.toolsInstall(r)
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	return a.cardButton(get, choose(here, cardInstalled, cardGet)).Layout(gtx)
}

func (a *App) toolsInstall(r gpk.Result) {
	if r.Source == nixSource {
		a.changeNix(r, provider.Install)
		return
	}
	_, origin, _ := toolOrigin(r.Source)
	a.ask(question{
		title:  i18n.Tf("Install %s?", r.Name),
		body:   choose(r.Version == "", i18n.Tf("With %s.", r.Source), i18n.Tf("With %s, version %s.", r.Source, r.Version)) + " " + origin + " " + i18n.T("You may be asked for your password."),
		action: i18n.T("Install"),
		yes:    func() { a.toolsJob(r, "install") },
	})
}

func (a *App) toolsRemove(r gpk.Result) {
	if r.Source == nixSource {
		a.changeNix(r, provider.Remove)
		return
	}
	a.ask(question{
		title:  i18n.Tf("Remove %s?", r.Name),
		body:   i18n.Tf("The %s package will be removed from this computer.", r.Source),
		action: i18n.T("Remove package"),
		danger: true,
		yes:    func() { a.toolsJob(r, "remove") },
	})
}

func (a *App) toolsJob(r gpk.Result, verb string) {
	key := "gpk:" + r.Source + "/" + r.Name
	j := &job{key: key, name: r.Name, verb: verb, lane: laneSystem}
	j.run = func(ctx context.Context) (string, error) {
		var out strings.Builder
		set := func(act string) {
			a.mu.Lock()
			j.activity = act
			a.mu.Unlock()
		}
		tell := func(e gpk.Event) {
			switch e.Event {
			case "log":
				out.WriteString(e.Line + "\n")
				if act := toolsActivity(e.Line); act != "" {
					set(act)
				}
			case "progress":
				desktopcatalog.ReportProgress(ctx, desktopcatalog.Progress{Stage: "download", Done: int64(e.Done), Total: int64(e.Total)})
			case "step":
				if e.Phase == "start" {
					if r.Source == "aur" {
						set(i18n.T("Building"))
					} else {
						set(i18n.T("Preparing"))
					}
				}
			}
		}
		var err error
		if verb == "remove" {
			err = a.toolsClient().Remove(ctx, r.Name, r.Source, tell)
		} else {
			err = a.toolsClient().Install(ctx, r.Name, r.Source, tell)
		}
		if err == nil {
			// the next search must see the new installed state, not the kept one
			a.toolsClient().Reset()
			a.toolChanged(r, verb == "install")
		}
		return out.String(), err
	}
	a.addJob(j)
}

// toolChanged notes on the open pages and the shelves that a package came or went.
func (a *App) toolChanged(r gpk.Result, here bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	installed := maps.Clone(a.tools.installed)
	if installed != nil {
		installed[r.Name], installed[toolKey(r)] = here, here
		a.tools.installed = installed
	}
	a.tools.changes++
	packs := maps.Clone(a.tools.packs)
	for id, found := range packs {
		if at := slices.IndexFunc(found, func(p gpk.Result) bool { return toolKey(p) == toolKey(r) }); at >= 0 {
			packs[id] = slices.Clone(found)
			packs[id][at].Installed = here
		}
	}
	a.tools.packs = packs
	if page := a.tools.page; page != nil {
		page.found = slices.Clone(page.found)
		for i := range page.found {
			if toolKey(page.found[i]) == toolKey(r) {
				page.found[i].Installed = here
			}
		}
	}
}

// toolsActivity turns a manager log line into a short present-tense stage, so
// the row and Downloads say what is happening rather than a flat i18n.T("Installing").
func toolsActivity(line string) string {
	l := strings.ToLower(strings.TrimSpace(line))
	switch {
	case l == "" || strings.Contains(l, "[y/n]") || strings.Contains(l, "proceed with"):
		return ""
	case strings.Contains(l, "download"):
		return i18n.T("Downloading")
	case strings.Contains(l, "building") || strings.Contains(l, "making package") || strings.Contains(l, "compiling") || strings.Contains(l, "==>"):
		return i18n.T("Building")
	case strings.Contains(l, "installing") || strings.Contains(l, "upgrading"):
		return i18n.T("Installing")
	case strings.Contains(l, "checking") || strings.Contains(l, "verifying") || strings.Contains(l, "integrity"):
		return i18n.T("Checking")
	case strings.Contains(l, "removing"):
		return i18n.T("Removing")
	}
	t := strings.TrimPrefix(strings.TrimSpace(line), ":: ")
	if len(t) > 64 {
		t = t[:64] + "…"
	}
	return t
}
