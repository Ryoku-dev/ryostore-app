package ui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/gpk"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// The Tools page: CLI tools from the machine's real package managers — pacman,
// the AUR, XBPS, apt, dnf and the rest — searched and installed through GlazePKG.
// Queries go to gpk scoped to the system managers, which answers from its own
// scan cache in well under a second; a short debounce and a result cache keep
// typing instant, and a stale answer never replaces a newer one.

type toolsState struct {
	client      *gpk.Client
	search      kit.Search
	lastQuery   string
	managers    []gpk.Manager
	managersErr string
	loading     bool
	filter      map[string]bool // nil means every manager
	results     []gpk.Result
	searched    bool
	busy        bool
	err         string
	seq         int
	cancel      context.CancelFunc
	timer       *time.Timer
	list        layout.List
	actions     map[string]*kit.Plaque
	chips       map[string]*kit.Plaque
	suggest     map[string]*kit.Plaque
}

// toolsSuggestions fill the page before the first search with one-tap queries.
var toolsSuggestions = []string{"ripgrep", "neovim", "htop", "bat", "fd", "fzf", "jq", "tmux", "git", "curl"}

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
		return a.headedEmpty(gtx, pageFacts{}, "GlazePKG is not installed", "Tools come from your system's package managers through gpk, which ships with Ryoku. Install it, then reopen this page.")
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

	shown := a.toolsShown()
	facts := pageFacts{}
	if a.tools.searched {
		facts.count = plural(len(shown), "result")
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 18}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(heading(a.theme, 28, "Tools", colors.bright).Layout),
						layout.Rigid(layout.Spacer{Height: 4}.Layout),
						layout.Rigid(label(a.theme, 14, pageSentence(viewTools, a.source, a.category), colors.subtle).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if facts.count == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Top: 10}.Layout(gtx, monoLabel(a.theme, 11, caps(facts.count), colors.subtle).Layout)
						}),
					)
				})
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8, Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return toolsColumn(gtx, 640, func(gtx layout.Context) layout.Dimensions {
					a.tools.search.Placeholder = "Search tools by name"
					return a.tools.search.Layout(gtx, sharedTheme)
				})
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return toolsColumn(gtx, 760, func(gtx layout.Context) layout.Dimensions { return a.toolsManagers(gtx) })
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			switch {
			case a.tools.err != "":
				return a.empty(gtx, "The search failed", a.tools.err)
			case a.tools.busy && !a.tools.searched:
				return a.toolsWorking(gtx)
			case a.tools.searched && len(shown) == 0:
				return a.empty(gtx, "Nothing found", "Try a shorter word, or another manager.")
			case !a.tools.searched:
				return a.toolsStart(gtx)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return a.ruledSectionHead(gtx, "Results", plural(len(shown), "tool"))
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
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
		}),
	)
}

func (a *App) toolsWorking(gtx layout.Context) layout.Dimensions {
	names := make([]string, len(a.tools.managers))
	for i, m := range a.tools.managers {
		names[i] = m.Name
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Working{Active: true, Size: 30}.Layout(gtx, sharedTheme)
			}),
			layout.Rigid(layout.Spacer{Height: 14}.Layout),
			layout.Rigid(monoLabel(a.theme, 11, "Searching "+strings.Join(names, ", "), colors.subtle).Layout),
		)
	})
}

func (a *App) toolsStart(gtx layout.Context) layout.Dimensions {
	if a.tools.suggest == nil {
		a.tools.suggest = map[string]*kit.Plaque{}
	}
	pill := func(name string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			p := a.tools.suggest[name]
			if p == nil {
				p = &kit.Plaque{}
				a.tools.suggest[name] = p
			}
			p.Kind, p.Label, p.Small = kit.PlaqueLine, name, true
			if p.Clicked(gtx) {
				a.tools.search.SetText(name)
				a.toolsSearchText(name)
			}
			return layout.Inset{Right: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return p.Layout(gtx, sharedTheme)
			})
		}
	}
	var rows []layout.Widget
	for i := 0; i < len(toolsSuggestions); i += 5 {
		end := min(i+5, len(toolsSuggestions))
		var chips []layout.FlexChild
		for _, name := range toolsSuggestions[i:end] {
			chips = append(chips, layout.Rigid(pill(name)))
		}
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, chips...)
		})
	}
	return toolsColumn(gtx, 720, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.ruledSectionHead(gtx, "Quick searches", "")
			}),
			layout.Rigid(layout.Spacer{Height: 14}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				var children []layout.FlexChild
				for _, row := range rows {
					r := row
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = 0
							return r(gtx)
						})
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			}),
			layout.Rigid(layout.Spacer{Height: 16}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, label(a.theme, 12.5, "Every system package manager at once, through GlazePKG. Each result names the manager that owns it; installing asks first and shows its progress in Downloads.", colors.subtle).Layout)
			}),
		)
	})
}

func (a *App) toolsShown() []gpk.Result {
	if a.tools.filter == nil {
		return a.tools.results
	}
	var out []gpk.Result
	for _, r := range a.tools.results {
		if a.tools.filter[r.Source] {
			out = append(out, r)
		}
	}
	return out
}

func (a *App) toolsLoadManagers() {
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

func (a *App) toolsManagers(gtx layout.Context) layout.Dimensions {
	if len(a.tools.managers) == 0 {
		if a.tools.managersErr != "" {
			return layout.Inset{Bottom: 12}.Layout(gtx, label(a.theme, 13, a.tools.managersErr, colors.bad).Layout)
		}
		return layout.Dimensions{}
	}
	if a.tools.chips == nil {
		a.tools.chips = map[string]*kit.Plaque{}
	}
	var chips []layout.FlexChild
	for _, m := range a.tools.managers {
		m := m
		chips = append(chips, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			p := a.tools.chips[m.Name]
			if p == nil {
				p = &kit.Plaque{}
				a.tools.chips[m.Name] = p
			}
			on := a.tools.filter == nil || a.tools.filter[m.Name]
			p.Kind, p.Small = kit.PlaqueLine, true
			p.Label = fmt.Sprintf("%s · %d", m.Name, m.Count)
			if on {
				p.Kind = kit.PlaqueTonal
			}
			if p.Clicked(gtx) {
				a.toolsToggleManager(m.Name)
			}
			return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return p.Layout(gtx, sharedTheme)
			})
		}))
	}
	return layout.Inset{Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, chips...)
		})
	})
}

func (a *App) toolsToggleManager(name string) {
	filter := a.tools.filter
	if filter == nil {
		filter = map[string]bool{}
		for _, m := range a.tools.managers {
			filter[m.Name] = true
		}
	}
	filter[name] = !filter[name]
	all, none := true, true
	for _, m := range a.tools.managers {
		if filter[m.Name] {
			none = false
		} else {
			all = false
		}
	}
	if all || none {
		a.tools.filter = nil
	} else {
		a.tools.filter = filter
	}
	a.redraw()
}

func (a *App) toolsSearchText(text string) {
	a.mu.Lock()
	if a.tools.cancel != nil {
		a.tools.cancel()
	}
	text = strings.TrimSpace(text)
	if text == "" {
		a.tools.results, a.tools.searched, a.tools.err, a.tools.busy = nil, false, "", false
		a.mu.Unlock()
		a.redraw()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.tools.cancel = cancel
	a.tools.seq++
	seq := a.tools.seq
	a.tools.busy, a.tools.err = true, ""
	a.mu.Unlock()
	a.redraw()
	go func() {
		results, err := a.toolsClient().Search(ctx, text, 60)
		a.mu.Lock()
		if seq == a.tools.seq {
			a.tools.busy, a.tools.searched = false, true
			if err != nil {
				a.tools.err = err.Error()
			} else {
				a.tools.results, a.tools.err = results, ""
			}
		}
		a.mu.Unlock()
		a.redraw()
	}()
}

func (a *App) toolsRow(gtx layout.Context, r gpk.Result) layout.Dimensions {
	corner := choose(engraved(), 6, sharedTheme.Spec().Corner.Tile)
	return panel(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return surface(gtx, colors.surface2, color.NRGBA{}, corner, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(44), gtx.Dp(44)))
					return layout.Center.Layout(gtx, monoLabel(a.theme, 15, strings.ToUpper(r.Source[:1]), colors.bright).Layout)
				})
			}),
			layout.Rigid(layout.Spacer{Width: 14}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(heading(a.theme, 15, r.Name, colors.bright).Layout),
					layout.Rigid(layout.Spacer{Height: 4}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(monoLabel(a.theme, 11, r.Version, colors.subtle).Layout),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return surface(gtx, colors.surface2, color.NRGBA{}, corner, func(gtx layout.Context) layout.Dimensions {
									return layout.Inset{Left: 6, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, monoLabel(a.theme, 10, r.Source, colors.subtle).Layout)
								})
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if !r.Installed {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: 8}.Layout(gtx, monoLabel(a.theme, 10, "installed", colors.ok).Layout)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if r.Description == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Top: 6}.Layout(gtx, label(a.theme, 12.5, r.Description, colors.subtle).Layout)
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Width: 14}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.toolsAction(gtx, r) }),
		)
	})
}

func (a *App) toolsAction(gtx layout.Context, r gpk.Result) layout.Dimensions {
	if a.tools.actions == nil {
		a.tools.actions = map[string]*kit.Plaque{}
	}
	key := r.Source + "/" + r.Name
	p := a.tools.actions[key]
	if p == nil {
		p = &kit.Plaque{}
		a.tools.actions[key] = p
	}
	job := a.activeJob("gpk:" + key)
	p.Busy = job != nil && job.active()
	switch {
	case p.Busy:
		p.Kind, p.Label = kit.PlaqueLine, a.jobShort(job)
	case r.Installed:
		p.Kind, p.Label = kit.PlaqueDangerLine, "Remove"
	default:
		p.Kind, p.Label = kit.PlaqueGold, "Get"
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
	a.ask(question{
		title:  "Install " + r.Name + "?",
		body:   "From " + r.Source + ", version " + r.Version + ". Your package manager may ask for your password.",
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
			// the next search must see the new installed state, not the cached one
			a.toolsClient().Reset()
		}
		return out.String(), err
	}
	a.addJob(j)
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
