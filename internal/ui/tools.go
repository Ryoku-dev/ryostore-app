package ui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/gpk"
	"github.com/Ryoku-dev/ryostore-app/internal/readme"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// The Tools page: command-line tools from the package managers this computer
// has, searched and installed through GlazePKG. Before a search it shows picks
// made by hand, each with a picture. A short wait and kept answers keep typing
// instant, and a stale answer never replaces a newer one.

type toolsState struct {
	client      *gpk.Client
	search      kit.Search
	lastQuery   string
	managers    []gpk.Manager
	managersErr string
	loading     bool
	filter      string // the one manager to show; empty is all
	answer      toolsAnswer
	shelved     bool // the page shows the shelves, not results
	seq         int
	cancel      context.CancelFunc
	timer       *time.Timer
	list        layout.List
	shelves     layout.List
	open        map[string]bool // shelves shown in full

	page      *toolPage
	installed map[string]bool // by source/name, and by name alone
	listing   bool
	// the pick on show, the one after it, and how far the shuffled deck is dealt
	pick, next *toolPick
	deck       []toolPick
	dealing    bool
}

// toolsAnswer is where the search stands. It is replaced under the app's lock.
type toolsAnswer struct {
	found    gpk.Found
	groups   []toolGroup // found, by name
	searched bool
	busy     bool
	err      string
}

// toolGroup is every package of one name.
type toolGroup struct {
	name  string
	found []gpk.Result
}

// lead is the package a row's button is about: the installed one, else the one
// gpk ranks first.
func (g toolGroup) lead() gpk.Result {
	if at := slices.IndexFunc(g.found, func(r gpk.Result) bool { return r.Installed }); at >= 0 {
		return g.found[at]
	}
	return g.found[0]
}

func groupTools(results []gpk.Result) []toolGroup {
	var out []toolGroup
	at := map[string]int{}
	for _, r := range results {
		i, ok := at[r.Name]
		if !ok {
			i = len(out)
			at[r.Name] = i
			out = append(out, toolGroup{name: r.Name})
		}
		out[i].found = append(out[i].found, r)
	}
	return out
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

func (a *App) toolsPage(gtx layout.Context) layout.Dimensions {
	if !a.toolsClient().Present() {
		return a.headedEmpty(gtx, pageFacts{}, "GlazePKG is not installed", "Tools come from the package managers GlazePKG detects on this computer. It ships with Ryoku; install it, then reopen this page.")
	}
	a.toolsLoadManagers()
	// a new word waits a moment, so typing never queues a search per letter
	if text := a.tools.search.Text(); text != a.tools.lastQuery {
		a.tools.lastQuery = text
		if a.tools.timer != nil {
			a.tools.timer.Stop()
		}
		a.tools.timer = time.AfterFunc(220*time.Millisecond, func() { a.toolsSearchText(text) })
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &a.tools.search.Editor, Name: key.NameReturn}, key.Filter{Focus: &a.tools.search.Editor, Name: key.NameEnter})
		if !ok {
			break
		}
		if ev, ok := ev.(key.Event); ok && ev.State == key.Press {
			a.toolsSearchText(a.tools.search.Text())
		}
	}

	a.mu.RLock()
	now := a.tools.answer
	a.mu.RUnlock()
	head := func(gtx layout.Context) layout.Dimensions { return a.toolsHead(gtx, now) }
	if a.tools.shelved = !now.searched && !now.busy && now.err == ""; a.tools.shelved {
		return a.toolsStart(gtx, head)
	}
	shown := toolsShown(now.groups, a.tools.filter)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(head),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			switch {
			case now.err != "":
				return a.empty(gtx, "The search failed", now.err)
			case !now.searched:
				return a.toolsWorking(gtx)
			case len(shown) == 0:
				return a.empty(gtx, "Nothing found", choose(len(now.found.Unreachable) > 0, "But "+silent(now.found.Unreachable)+" Try again in a moment.", "Try a shorter word, or a word for what it should do."))
			}
			a.tools.list.Axis = layout.Vertical
			return a.scrollList(gtx, &a.tools.list, len(shown), func(gtx layout.Context, i int) layout.Dimensions {
				return layout.Inset{Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.staggerReveal(gtx, a.motionStart, i, 0, 14, 260*time.Millisecond, 26*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
						return a.toolsRow(gtx, shown[i])
					})
				})
			})
		}),
	)
}

// silent says which managers gave no answer.
func silent(managers []string) string {
	return strings.Join(managers, ", ") + " did not answer, so what " + choose(len(managers) == 1, "it has", "they have") + " is missing here."
}

// toolsHead is the title, the search and, over results, where they come from.
func (a *App) toolsHead(gtx layout.Context, now toolsAnswer) layout.Dimensions {
	a.mu.RLock()
	managers, failed := a.tools.managers, a.tools.managersErr
	a.mu.RUnlock()
	found := now.found
	centred := func(w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return w(gtx)
			})
		}
	}
	said := func(size unit.Sp, words string, ink color.NRGBA) layout.Widget {
		l := label(a.theme, size, words, ink)
		l.Alignment = text.Middle
		return l.Layout
	}
	gtx.Constraints.Min.Y = 0
	children := []layout.FlexChild{
		layout.Rigid(centred(heading(a.theme, 28, "Tools", colors.bright).Layout)),
		layout.Rigid(layout.Spacer{Height: 4}.Layout),
		layout.Rigid(centred(said(14, pageSentence(viewTools, a.source, a.category), colors.subtle))),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 22, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return toolsColumn(gtx, 640, func(gtx layout.Context) layout.Dimensions {
					a.tools.search.Placeholder = "Search by name or by what it does"
					return a.tools.search.Layout(gtx, sharedTheme)
				})
			})
		}),
	}
	switch {
	case failed != "":
		children = append(children, layout.Rigid(centred(said(13, failed, colors.bad))))
	case now.searched && len(found.Results) > 0:
		children = append(children, layout.Rigid(centred(func(gtx layout.Context) layout.Dimensions { return a.toolsFilter(gtx, now) })))
	case len(managers) > 0:
		children = append(children, layout.Rigid(centred(said(12, managersSentence(managers), colors.subtle))))
	}
	if len(found.Unreachable) > 0 && len(found.Results) > 0 && now.searched {
		children = append(children, layout.Rigid(layout.Spacer{Height: 8}.Layout), layout.Rigid(centred(said(12, silent(found.Unreachable), colors.subtle))))
	}
	children = append(children, layout.Rigid(layout.Spacer{Height: 20}.Layout))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func managersSentence(managers []gpk.Manager) string {
	const named = 6
	var names []string
	for _, m := range managers[:min(named, len(managers))] {
		names = append(names, m.Name)
	}
	if more := len(managers) - named; more > 0 {
		names = append(names, fmt.Sprintf("%d more", more))
	}
	last := len(names) - 1
	if last == 0 {
		return "Searches " + names[0] + "."
	}
	return "Searches " + strings.Join(names[:last], ", ") + " and " + names[last] + " at once."
}

// toolsFilter narrows the results to one manager.
func (a *App) toolsFilter(gtx layout.Context, now toolsAnswer) layout.Dimensions {
	labels, counts, chosen := []string{"All"}, []int{len(now.groups)}, 0
	for _, r := range now.found.Results {
		at := slices.Index(labels, r.Source)
		if at < 0 {
			at = len(labels)
			labels, counts = append(labels, r.Source), append(counts, 0)
			if r.Source == a.tools.filter {
				chosen = at
			}
		}
		counts[at]++
	}
	if chosen == 0 {
		a.tools.filter = "" // the new results have none from it
	}
	if len(labels) < 3 {
		return layout.Dimensions{}
	}
	return a.choiceChips(gtx, "tools", labels, counts, chosen, func(i int) {
		a.tools.filter = choose(i == 0, "", labels[i])
		a.tools.list.Position = layout.Position{}
	})
}

func (a *App) toolsWorking(gtx layout.Context) layout.Dimensions {
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Working{Active: true, Size: 30}.Layout(gtx, sharedTheme)
			}),
			layout.Rigid(layout.Spacer{Height: 14}.Layout),
			layout.Rigid(monoLabel(a.theme, 11, "Searching your package managers", colors.subtle).Layout),
		)
	})
}

// shelfRows is how many rows of a shelf are shown before "See all".
const shelfRows = 1

// toolsStart is the page before a search: one pick large, then the shelves.
func (a *App) toolsStart(gtx layout.Context, head layout.Widget) layout.Dimensions {
	a.toolsLoadInstalled()
	a.toolsDeal()
	a.mu.RLock()
	pick := a.tools.pick
	a.mu.RUnlock()
	cols := min(3, tileColumns(gtx))
	rows := []layout.Widget{head, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.ruledSectionHead(gtx, "Something to try", "") }),
			layout.Rigid(layout.Spacer{Height: 14}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.toolHero(gtx, pick) }),
		)
	}}
	for _, shelf := range toolShelves {
		picks := shelf.picks
		s := discoverSection{id: "tools-" + shelf.id, title: shelf.title}
		if n := shelfRows * cols; !a.tools.open[shelf.id] && len(picks) > n {
			s.all = fmt.Sprint(len(picks))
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
		rows = append(rows, func(gtx layout.Context) layout.Dimensions { return a.section(gtx, s, 0, 0) })
	}
	a.tools.shelves.Axis = layout.Vertical
	return a.scrollList(gtx, &a.tools.shelves, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return layout.Inset{Bottom: unit.Dp(choose(i == 0, 0, 22))}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return a.staggerReveal(gtx, a.motionStart, i, 0, 14, 260*time.Millisecond, 40*time.Millisecond, rows[i])
		})
	})
}

// toolsDeal keeps a pick on show and the next one ready. The deck is shuffled
// once, so nothing comes back before the rest was seen. A pick has to be in one
// of this computer's managers and not be installed yet.
func (a *App) toolsDeal() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tools.dealing || a.tools.pick != nil && a.tools.next != nil || a.tools.installed == nil {
		return
	}
	a.tools.dealing = true
	client := a.tools.client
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
			answer, err := client.Search(context.Background(), pick.pkg, 60)
			if err == nil && !slices.ContainsFunc(answer.Results, func(r gpk.Result) bool { return slices.Contains(pick.packages(), r.Name) }) {
				continue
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

// settle takes back "installed" from a package when the list says that another
// manager's package of that name is the one here. gpk 0.7 marks both.
func (t *toolsState) settle(results []gpk.Result) {
	for i, r := range results {
		if r.Installed && t.installed[r.Name] && !t.installed[toolKey(r)] {
			results[i].Installed = false
		}
	}
}

func (a *App) toolsLoadInstalled() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tools.installed != nil || a.tools.listing {
		return
	}
	a.tools.listing = true
	client := a.tools.client
	go func() {
		list, _ := client.Installed(context.Background())
		here := make(map[string]bool, 2*len(list))
		for _, r := range list {
			here[r.Name], here[toolKey(r)] = true, true
		}
		a.mu.Lock()
		a.tools.listing, a.tools.installed = false, here
		a.mu.Unlock()
		a.redraw()
	}()
}

// toolHero is one pick over its own picture. It opens the tool's page; what goes
// on the computer is decided there.
func (a *App) toolHero(gtx layout.Context, pick *toolPick) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, min(gtx.Dp(300), max(gtx.Dp(220), gtx.Constraints.Max.X*3/10)))
	gtx.Constraints = layout.Exact(size)
	return mediaSurface(gtx, colors.surface2, mediaBorder(), func(gtx layout.Context) layout.Dimensions {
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
					layout.Rigid(heading(a.theme, 30, pick.name, colors.bright).Layout),
					layout.Rigid(layout.Spacer{Height: 8}.Layout),
					layout.Rigid(label(a.theme, 14, pick.line, colors.bright).Layout),
					layout.Rigid(layout.Spacer{Height: 16}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return wrapRow(gtx, []layout.Widget{
							func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Right: 10, Bottom: 6}.Layout(gtx, button(a.theme, see, "Take a look", true).Layout)
							},
							func(gtx layout.Context) layout.Dimensions {
								if !ready {
									gtx = gtx.Disabled()
								}
								return layout.Inset{Bottom: 6}.Layout(gtx, button(a.theme, another, "Show another", false).Layout)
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
	border := choose(lit(gtx, click), colors.accent, mediaBorder())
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
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(name.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !installed {
										return layout.Dimensions{}
									}
									return layout.Inset{Left: 8}.Layout(gtx, monoLabel(a.theme, 11, "Installed", colors.ok).Layout)
								}),
							)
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

func toolsShown(groups []toolGroup, source string) []toolGroup {
	if source == "" {
		return groups
	}
	var out []toolGroup
	for _, g := range groups {
		if only := slices.DeleteFunc(slices.Clone(g.found), func(r gpk.Result) bool { return r.Source != source }); len(only) > 0 {
			out = append(out, toolGroup{name: g.name, found: only})
		}
	}
	return out
}

func (a *App) toolsLoadManagers() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tools.managers != nil || a.tools.managersErr != "" || a.tools.loading {
		return
	}
	a.tools.loading = true
	go func() {
		list, err := a.toolsClient().Managers(context.Background())
		a.mu.Lock()
		a.tools.loading = false
		if err != nil {
			a.tools.managersErr = err.Error()
		} else {
			a.tools.managers = list
		}
		a.mu.Unlock()
		a.redraw()
	}()
}

func (a *App) toolsSearchText(text string) {
	a.mu.Lock()
	if a.tools.cancel != nil {
		a.tools.cancel()
	}
	text = strings.TrimSpace(text)
	if text == "" {
		a.tools.answer = toolsAnswer{}
		a.tools.seq++ // an answer still under way is for a word that is gone
		a.mu.Unlock()
		a.redraw()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.tools.cancel = cancel
	a.tools.seq++
	seq := a.tools.seq
	a.tools.answer.busy, a.tools.answer.err = true, ""
	a.mu.Unlock()
	a.redraw()
	go func() {
		found, err := a.toolsClient().Search(ctx, text, 60)
		a.mu.Lock()
		if seq == a.tools.seq {
			a.tools.answer.busy, a.tools.answer.searched = false, true
			if err != nil {
				a.tools.answer.err = err.Error()
			} else {
				found.Results = slices.Clone(found.Results) // the client keeps its own
				a.tools.settle(found.Results)
				a.tools.answer = toolsAnswer{found: found, groups: groupTools(found.Results), searched: true}
			}
		}
		a.mu.Unlock()
		a.redraw()
	}()
}

// toolsRow is one name in the results. The words open its page; the button is
// about the package named under it.
func (a *App) toolsRow(gtx layout.Context, g toolGroup) layout.Dimensions {
	r := g.lead()
	click := a.desktopClickable("tool-row:" + g.name)
	if click.Clicked(gtx) {
		found := a.everyPackage(g)
		a.openTool(&toolPage{pick: pickOf(found), name: g.name, names: []string{g.name}, found: found})
		gtx.Execute(op.InvalidateCmd{})
	}
	border := choose(lit(gtx, click), colors.accent, mediaBorder())
	return a.hoverLift(gtx, "tool-row:"+g.name, click, func(gtx layout.Context) layout.Dimensions {
		return outlinedSurface(gtx, colors.surface, border, 8, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						semantic.LabelOp(g.name + ", " + r.Description).Add(gtx.Ops)
						pointer.CursorPointer.Add(gtx.Ops)
						return layout.UniformInset(14).Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.toolsRowWords(gtx, g, r) })
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.toolsAction(gtx, r) })
				}),
			)
		})
	})
}

func (a *App) toolsRowWords(gtx layout.Context, g toolGroup, r gpk.Result) layout.Dimensions {
	name, line := heading(a.theme, 15, g.name, colors.bright), label(a.theme, 13, r.Description, colors.subtle)
	name.MaxLines, line.MaxLines = 1, 2
	from := r.Source
	if n := len(g.found) - 1; n > 0 {
		from += fmt.Sprintf(" and %d more", n)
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
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(name.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !r.Installed {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: 8}.Layout(gtx, monoLabel(a.theme, 11, "Installed", colors.ok).Layout)
						}),
					)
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

// everyPackage is a group as the search found it, before the manager filter.
func (a *App) everyPackage(g toolGroup) []gpk.Result {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, whole := range a.tools.answer.groups {
		if whole.name == g.name {
			return whole.found
		}
	}
	return g.found
}

func (a *App) toolsAction(gtx layout.Context, r gpk.Result) layout.Dimensions {
	if job := a.activeJob("gpk:" + toolKey(r)); job != nil {
		return a.jobMark(gtx, job, 92)
	}
	p := a.managementControl("tool:"+toolKey(r), "get")
	p.Kind, p.Label = kit.PlaqueGold, "Get"
	if r.Installed {
		p.Kind, p.Label = kit.PlaqueDangerLine, "Remove"
	}
	if p.Clicked(gtx) {
		if r.Installed {
			a.toolsRemove(r)
		} else {
			a.toolsInstall(r)
		}
	}
	return p.Layout(gtx, sharedTheme)
}

func (a *App) toolsInstall(r gpk.Result) {
	_, origin, _ := toolOrigin(r.Source)
	a.ask(question{
		title:  "Install " + r.Name + "?",
		body:   "With " + r.Source + choose(r.Version == "", "", ", version "+r.Version) + ". " + origin + " You may be asked for your password.",
		action: "Install",
		yes:    func() { a.toolsJob(r, "install") },
	})
}

func (a *App) toolsRemove(r gpk.Result) {
	a.ask(question{
		title:  "Remove " + r.Name + "?",
		body:   "The " + r.Source + " package will be removed from this computer.",
		action: "Remove package",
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
						set("Building")
					} else {
						set("Preparing")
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

// toolChanged notes on the open page and the shelves that a package came or went.
func (a *App) toolChanged(r gpk.Result, here bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	installed := maps.Clone(a.tools.installed)
	if installed != nil {
		installed[r.Name], installed[toolKey(r)] = here, here
		a.tools.installed = installed
	}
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
// the row and Downloads say what is happening rather than a flat "Installing".
func toolsActivity(line string) string {
	l := strings.ToLower(strings.TrimSpace(line))
	switch {
	case l == "" || strings.Contains(l, "[y/n]") || strings.Contains(l, "proceed with"):
		return ""
	case strings.Contains(l, "download"):
		return "Downloading"
	case strings.Contains(l, "building") || strings.Contains(l, "making package") || strings.Contains(l, "compiling") || strings.Contains(l, "==>"):
		return "Building"
	case strings.Contains(l, "installing") || strings.Contains(l, "upgrading"):
		return "Installing"
	case strings.Contains(l, "checking") || strings.Contains(l, "verifying") || strings.Contains(l, "integrity"):
		return "Checking"
	case strings.Contains(l, "removing"):
		return "Removing"
	}
	t := strings.TrimPrefix(strings.TrimSpace(line), ":: ")
	if len(t) > 64 {
		t = t[:64] + "…"
	}
	return t
}
