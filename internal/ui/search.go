package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
)

// searchGroups are the headings over what a search found.
var searchGroups = [4]string{i18n.T("For your desktop"), appsTitle, toolsTitle, i18n.T("Creators")}

// searchShown is how many of a group are on show before "Show all".
const searchShown = 6

type searchResult struct {
	programs
	items    []desktopcatalog.Entry
	creators []creatorProfile
}

// ranks are how close the best name in each group comes to the words.
func (r searchResult) ranks(q string) [4]int {
	out := [4]int{3, scoreRank(r.appScore), scoreRank(r.toolScore), 3}
	if len(r.items) > 0 {
		out[0] = nameRank(r.items[0].Name, q)
	}
	if len(r.creators) > 0 {
		out[3] = nameRank(r.creators[0].name, q)
	}
	return out
}

// order is the groups with the closest name first.
func (r searchResult) order(q string) [4]int {
	ranks, out := r.ranks(q), [4]int{0, 1, 2, 3}
	slices.SortStableFunc(out[:], func(x, y int) int { return ranks[x] - ranks[y] })
	return out
}

// searching is true while results lie over the page the search began on.
func (a *App) searching() bool {
	return strings.TrimSpace(a.query.Text()) != "" && a.view != viewWelcome && a.marketplaceEnabled() && a.selectedID == "" && a.desktopSelected == ""
}

// followSearch shows the results for new words, from an item's page as well.
func (a *App) followSearch() {
	if a.query.Text() == a.lastQuery {
		return
	}
	a.lastQuery = a.query.Text()
	a.searchList.Position = layout.Position{}
	a.searchOpen = [4]bool{}
	if strings.TrimSpace(a.lastQuery) != "" {
		a.selectedID, a.desktopSelected = "", ""
	}
}

// nameRank puts the name that was typed first, then the names that start so.
func nameRank(name, query string) int {
	name = strings.ToLower(name)
	switch {
	case name == query:
		return 0
	case strings.HasPrefix(name, query):
		return 1
	}
	return 2
}

// search looks through everything the chosen sources offer. The last answer is
// kept until the words, the sources or a catalogue change.
func (a *App) search(text string) searchResult {
	q := strings.ToLower(strings.TrimSpace(text))
	programs := a.programs(q)
	key := fmt.Sprint(len(a.desktopEntries), "\x00", a.programsFor)
	if key == a.foundFor {
		return a.found
	}
	var out searchResult
	if q != "" {
		out = searchResult{items: a.searchItems(q), programs: programs}
		for _, p := range a.creatorProfiles() {
			if strings.Contains(creatorKey(p.name), q) {
				out.creators = append(out.creators, p)
			}
		}
		slices.SortStableFunc(out.creators, func(x, y creatorProfile) int { return nameRank(x.name, q) - nameRank(y.name, q) })
	}
	a.foundFor, a.found = key, out
	return out
}

func (a *App) searchItems(q string) []desktopcatalog.Entry {
	if !a.sourceChoices().Customisations {
		return nil
	}
	words := strings.Fields(q)
	var out []desktopcatalog.Entry
	for _, e := range desktopcatalog.BrowseFilter(a.desktopEntries, "", "") {
		text := strings.Join([]string{e.Name, e.Release.Name, e.Release.Summary, e.Part}, " ")
		// a bar stands for its whole collection, the other parts come with theirs
		if e.Whole() || e.Part == "bar" {
			text += " " + e.Release.Author + " " + makerLogin(e) + " " + originLabel(e)
		}
		text = strings.ToLower(text)
		if !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(text, word) }) {
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, func(x, y desktopcatalog.Entry) int {
		if c := nameRank(x.Name, q) - nameRank(y.Name, q); c != 0 {
			return c
		}
		if x.Whole() != y.Whole() {
			return choose(x.Whole(), -1, 1)
		}
		return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
	})
	return out
}

// openBestResult opens the result whose name comes closest to the words.
func (a *App) openBestResult(now time.Time) {
	a.tools.enter = strings.ToLower(strings.TrimSpace(a.query.Text()))
	a.openEntered(now)
}

// openEntered does what Return asked for, once it is certain.
func (a *App) openEntered(now time.Time) {
	q, found := strings.ToLower(strings.TrimSpace(a.query.Text())), a.search(a.query.Text())
	best := found.order(q)[0]
	if !a.entered(q, found.ranks(q)[best]) {
		return
	}
	switch best {
	case 0:
		if len(found.items) > 0 {
			a.openDesktopEntry(found.items[0], now)
		}
	case 1:
		if len(found.apps) > 0 {
			a.openDetail(found.apps[0])
		}
	case 2:
		if len(found.tools) > 0 {
			a.openGroup(found.tools[0])
		}
	case 3:
		if len(found.creators) > 0 {
			a.openCreator(found.creators[0].name)
		}
	}
}

func (a *App) searchBox(gtx layout.Context) layout.Dimensions {
	for a.searching() {
		ev, ok := gtx.Event(key.Filter{Focus: &a.query.Editor, Name: key.NameReturn}, key.Filter{Focus: &a.query.Editor, Name: key.NameEnter})
		if !ok {
			break
		}
		if ev, ok := ev.(key.Event); ok && ev.State == key.Press {
			a.openBestResult(gtx.Now)
			// Escape then belongs to the page that opened
			gtx.Execute(key.FocusCmd{})
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	if a.tools.enter != "" && a.searching() {
		a.openEntered(gtx.Now)
	}
	a.query.Placeholder, a.query.Hint = i18n.T("Search Ryostore"), "/"
	if a.searchAsked {
		a.searchAsked = false
		a.query.Focus(gtx)
	}
	return a.query.Layout(gtx, sharedTheme)
}

func (a *App) searchPage(gtx layout.Context) layout.Dimensions {
	text := strings.TrimSpace(a.query.Text())
	a.askPackages(text)
	a.loadInstalled()
	found := a.search(text)
	waiting := a.waiting(strings.ToLower(text))
	tools := toolsShown(found.tools, sourceAll, false)
	// what the words ask for may sit in Ryoku's own repository, kept out by one setting
	hidden := a.hiddenRyokuApp(strings.ToLower(text))
	if len(found.items)+len(found.apps)+len(tools)+len(found.creators) == 0 && !waiting && !hidden {
		hint := i18n.T("Try a shorter word.")
		if !a.softwareEnabled() {
			hint += " " + i18n.T("Apps are turned off in Settings, so they were not searched.")
		} else if !a.sourceChoices().Customisations {
			hint += " " + i18n.T("Desktop items are turned off in Settings, so they were not searched.")
		}
		if found.dnfUnread {
			return a.empty(gtx, "“"+text+"”", dnfNote(dnfWord(text)))
		}
		return a.empty(gtx, i18n.Tf("Nothing found for “%s”", text), hint)
	}
	wide := tileColumns(gtx)
	var rows []layout.Widget
	if hidden {
		rows = append(rows, a.ryokuOffLine("search"))
	}
	group := func(at, n, cols int, cell func(gtx layout.Context, i int) layout.Dimensions) {
		if n == 0 {
			return
		}
		top := choose[unit.Dp](len(rows) > 0, 20, 0)
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: top, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.ruledSectionHead(gtx, searchGroups[at], fmt.Sprint(n))
			})
		})
		shown := choose(a.searchOpen[at], n, min(n, searchShown))
		for start := 0; start < shown; start += cols {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions { return cellRow(gtx, cols, start, shown, cell) })
		}
		if shown < n {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				all := a.desktopPlaque("search-all:" + searchGroups[at])
				if all.Clicked(gtx) {
					// the page for programs has the filters a long list needs
					switch at {
					case 1:
						a.openPrograms(kindApps, "All", text)
					case 2:
						a.openPrograms(kindTools, "All", text)
					default:
						a.searchOpen[at] = true
					}
					gtx.Execute(op.InvalidateCmd{})
				}
				return layout.W.Layout(gtx, button(all, i18n.Tf("Show all %d", n), false).Layout)
			})
		}
	}
	for _, at := range found.order(strings.ToLower(text)) {
		switch at {
		case 0:
			group(at, len(found.items), wide, func(gtx layout.Context, i int) layout.Dimensions { return a.desktopTile(gtx, found.items[i]) })
		case 1:
			group(at, len(found.apps), wide, func(gtx layout.Context, i int) layout.Dimensions { return a.appCard(gtx, found.apps[i]) })
		case 2:
			group(at, len(tools), 1, func(gtx layout.Context, i int) layout.Dimensions { return a.toolsRow(gtx, tools[i]) })
			if waiting {
				rows = append(rows, a.toolsWorking)
			}
		case 3:
			group(at, len(found.creators), wide, func(gtx layout.Context, i int) layout.Dimensions {
				return a.creatorLine(gtx, found.creators[i])
			})
		}
	}
	if found.dnfUnread && !waiting {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 14, Bottom: 14}.Layout(gtx, label(a.theme, 13, dnfNote(dnfWord(text)), colors.subtle).Layout)
		})
	}
	a.searchList.Axis = layout.Vertical
	return a.scrollList(gtx, &a.searchList, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return rows[i](gtx)
	})
}

// cellRow is one line of a grid of n cells, from the cell at start.
func cellRow(gtx layout.Context, cols, start, n int, cell func(gtx layout.Context, i int) layout.Dimensions) layout.Dimensions {
	gtx.Constraints.Min.Y = 0
	children := make([]layout.FlexChild, 0, 2*cols)
	for i := start; i < start+cols; i++ {
		if i > start {
			children = append(children, layout.Rigid(layout.Spacer{Width: 10}.Layout))
		}
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if i >= n {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
			}
			return cell(gtx, i)
		}))
	}
	return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return layout.Flex{}.Layout(gtx, children...) })
}

func cellGrid(gtx layout.Context, cols, n int, cell func(gtx layout.Context, i int) layout.Dimensions) layout.Dimensions {
	var rows []layout.FlexChild
	for start := 0; start < n; start += cols {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return cellRow(gtx, cols, start, n, cell) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

// creatorLine is a creator on one line: picture, name and how much they made.
func (a *App) creatorLine(gtx layout.Context, p creatorProfile) layout.Dimensions {
	click := a.desktopClickable("creator-line:" + creatorKey(p.name))
	if click.Clicked(gtx) {
		a.openCreator(p.name)
		gtx.Execute(op.InvalidateCmd{})
	}
	border := litEdge(gtx, click)
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(i18n.Tf("View submissions by %s", p.name)).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		return a.hoverLift(gtx, "creator-line:"+creatorKey(p.name), click, func(gtx layout.Context) layout.Dimensions {
			return mediaSurface(gtx, colors.surface, border, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.creatorAvatar(gtx, p.name, 44) }),
						layout.Rigid(layout.Spacer{Width: 12}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							name, made := heading(a.theme, 15, p.name, colors.bright), monoLabel(a.theme, 11, plural(p.items(), "item"), colors.subtle)
							name.MaxLines, made.MaxLines = 1, 1
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(name.Layout), layout.Rigid(layout.Spacer{Height: 4}.Layout), layout.Rigid(made.Layout))
						}),
					)
				})
			})
		})
	})
}
