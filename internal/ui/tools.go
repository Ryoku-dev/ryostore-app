package ui

import (
	"context"
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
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
	query       widget.Editor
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
}

func (a *App) toolsClient() *gpk.Client {
	if a.tools.client == nil {
		a.tools.client = gpk.New()
	}
	return a.tools.client
}

func (a *App) toolsPage(gtx layout.Context) layout.Dimensions {
	if !a.toolsClient().Present() {
		return a.empty(gtx, "GlazePKG is not installed", "Tools come from your system's package managers through gpk, which ships with Ryoku. Install it, then reopen this page.")
	}
	a.toolsLoadManagers()
	// a new word waits a moment, so typing never queues a search per letter
	if text := a.tools.query.Text(); text != a.tools.lastQuery {
		a.tools.lastQuery = text
		if a.tools.timer != nil {
			a.tools.timer.Stop()
		}
		a.tools.timer = time.AfterFunc(220*time.Millisecond, func() { a.toolsSearchText(text) })
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &a.tools.query, Name: key.NameReturn}, key.Filter{Focus: &a.tools.query, Name: key.NameEnter})
		if !ok {
			break
		}
		if ev, ok := ev.(key.Event); ok && ev.State == key.Press {
			a.toolsSearchText(a.tools.query.Text())
		}
	}

	shown := a.toolsShown()
	facts := pageFacts{}
	if a.tools.searched {
		facts.count = fmt.Sprintf("%d results", len(shown))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.pageHead(gtx, facts) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			a.tools.query.SingleLine = true
			editor := material.Editor(a.theme, &a.tools.query, "Search tools by name…")
			editor.TextSize = unit.Sp(15)
			return layout.Inset{Bottom: 12}.Layout(gtx, editor.Layout)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.toolsManagers(gtx) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			switch {
			case a.tools.err != "":
				return a.empty(gtx, "The search failed", a.tools.err)
			case a.tools.busy && !a.tools.searched:
				return layout.Center.Layout(gtx, label(a.theme, 14, "Searching…", colors.subtle).Layout)
			case a.tools.searched && len(shown) == 0:
				return a.empty(gtx, "Nothing found", "Try a shorter word, or another manager.")
			case !a.tools.searched:
				return a.empty(gtx, "Search your package managers", "ripgrep, neovim, htop — every system manager at once, through GlazePKG.")
			}
			a.tools.list.Axis = layout.Vertical
			return a.scrollList(gtx, &a.tools.list, len(shown), func(gtx layout.Context, i int) layout.Dimensions {
				return a.toolsRow(gtx, shown[i])
			})
		}),
	)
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
			p.Kind, p.Label, p.Small = kit.PlaqueLine, m.Name, true
			if on {
				p.Kind = kit.PlaqueOn
			}
			if p.Clicked(gtx) {
				a.toolsToggleManager(m.Name)
			}
			return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return p.Layout(gtx, sharedTheme)
			})
		}))
	}
	return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, chips...)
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
	return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Stack{}.Layout(gtx,
			layout.Expanded(func(gtx layout.Context) layout.Dimensions {
				defer clip.RRect{Rect: image.Rectangle{Max: gtx.Constraints.Max}, SE: 10, SW: 10, NE: 10, NW: 10}.Push(gtx.Ops).Pop()
				paint.FillShape(gtx.Ops, colors.surface, clip.Rect{Max: gtx.Constraints.Max}.Op())
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}),
			layout.Stacked(func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(heading(a.theme, 15, r.Name, colors.bright).Layout),
								layout.Rigid(layout.Spacer{Height: 2}.Layout),
								layout.Rigid(monoLabel(a.theme, 11, r.Version+"  ·  "+r.Source, colors.subtle).Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if r.Description == "" {
										return layout.Dimensions{}
									}
									return layout.Inset{Top: 5}.Layout(gtx, label(a.theme, 12.5, r.Description, colors.subtle).Layout)
								}),
							)
						}),
						layout.Rigid(layout.Spacer{Width: 12}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.toolsAction(gtx, r) }),
					)
				})
			}),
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
		p.Kind, p.Label = kit.PlaqueLine, jobWords[job.verb]+"…"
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
	a.addJob(&job{key: key, name: r.Name, verb: verb, lane: laneSystem, run: func(ctx context.Context) (string, error) {
		var out strings.Builder
		tell := func(e gpk.Event) {
			switch e.Event {
			case "log":
				out.WriteString(e.Line + "\n")
			case "progress":
				desktopcatalog.ReportProgress(ctx, desktopcatalog.Progress{Stage: "apply", Done: int64(e.Done), Total: int64(e.Total)})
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
	}})
}
