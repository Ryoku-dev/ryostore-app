package ui

import (
	"context"
	"os"
	"slices"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"gioui.org/layout"

	"github.com/Ryoku-dev/ryostore-app/internal/bundles"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// bundlePage is what a bundle's page remembers: what was switched, and what
// mise found on this computer.
type bundlePage struct {
	rows     map[string]*kit.SettingRow
	switches map[string]*kit.Toggle
	switched map[string]bool // the choices moved off where they started

	reading   bool            // under App.mu
	installed map[string]bool // under App.mu; nil until read
}

func (a *App) bundlePage(e desktopcatalog.Entry) *bundlePage {
	p := a.bundlePages[e.ID()]
	if p == nil {
		p = &bundlePage{rows: map[string]*kit.SettingRow{}, switches: map[string]*kit.Toggle{}, switched: map[string]bool{}}
		for _, c := range e.Release.Choices {
			p.rows[c.ID], p.switches[c.ID] = new(kit.SettingRow), new(kit.Toggle)
		}
		if a.bundlePages == nil {
			a.bundlePages = map[string]*bundlePage{}
		}
		a.bundlePages[e.ID()] = p
	}
	return p
}

// readBundle asks mise again what is installed.
func (a *App) readBundle(e desktopcatalog.Entry) {
	p := a.bundlePage(e)
	a.mu.Lock()
	busy := p.reading
	p.reading = true
	a.mu.Unlock()
	if busy {
		return
	}
	go func() {
		found := bundles.Installed(context.Background(), bundles.Dir(e.Release.ID), choiceIDs(bundleChoices(e)))
		a.mu.Lock()
		p.installed, p.reading = found, false
		a.mu.Unlock()
		a.redraw()
	}()
}

// bundleChoices are the ones for this computer's package manager.
func bundleChoices(e desktopcatalog.Entry) []desktopcatalog.Choice {
	var out []desktopcatalog.Choice
	for _, c := range e.Release.Choices {
		if len(c.PackageManagers) == 0 || slices.Contains(c.PackageManagers, bundles.Host()) {
			out = append(out, c)
		}
	}
	return out
}

func choiceIDs(choices []desktopcatalog.Choice) []string {
	ids := make([]string, len(choices))
	for i, c := range choices {
		ids[i] = c.ID
	}
	return ids
}

func (a *App) bundleInstalled(e desktopcatalog.Entry) (found map[string]bool, known bool) {
	p := a.bundlePage(e)
	a.mu.RLock()
	defer a.mu.RUnlock()
	return p.installed, p.installed != nil && !p.reading
}

// chosen says whether a choice is on. Once the bundle was set up, what is not
// there was skipped, so it starts off.
func (a *App) chosen(e desktopcatalog.Entry, c desktopcatalog.Choice) bool {
	if on, ok := a.bundlePage(e).switched[c.ID]; ok {
		return on
	}
	return c.Default && !a.desktopEntryInstalled(e)
}

// bundlePicks are the choices that are on and not installed yet.
func (a *App) bundlePicks(e desktopcatalog.Entry) []string {
	installed, _ := a.bundleInstalled(e)
	var picks []string
	for _, c := range bundleChoices(e) {
		if a.chosen(e, c) && !installed[c.ID] {
			picks = append(picks, c.ID)
		}
	}
	return picks
}

// bundleAction is desktopAction for a bundle, whose button says how much it does.
func (a *App) bundleAction(e desktopcatalog.Entry, s desktopActionState) desktopActionState {
	held := a.desktopEntryInstalled(e)
	installed, known := a.bundleInstalled(e)
	picks := len(a.bundlePicks(e))
	s.verb, s.enabled = "install", a.activeJob(e.ID()) == nil && !previewBuild() && a.sourceChoices().Customisations && !e.Release.DownloadPaused
	switch {
	case !slices.Contains(e.Release.PackageManagers, bundles.Host()):
		s.action, s.enabled = i18n.T("Not for this computer"), false
		s.message = choose(e.Release.PackageManagersReason == "", i18n.T("This bundle needs Ryoku."), e.Release.PackageManagersReason)
		return s
	case held && !known:
		s.action, s.enabled = i18n.T("Checking…"), false
	case picks > 0:
		s.action = count(picks, i18n.T("Set up 1 item"), i18n.T("Set up %d items"))
	case held && len(installed) > 0:
		s.action = i18n.T("Check again")
	default:
		s.action, s.enabled = i18n.T("Set up"), false
	}
	switch {
	case previewBuild() || e.Release.DownloadPaused:
		return s // the message says why already
	case picks > 0:
		s.message = i18n.T("A terminal opens, asks for your password and shows what it does.")
		if bundles.Host() == "pacman" {
			s.message += " " + i18n.T("Arch installs pending system updates at the same time.")
		}
	case !held || known && len(installed) == 0:
		s.message = i18n.T("Turn on at least one item.")
	default:
		s.message = i18n.T("What you chose is installed. Check again repairs it and gets newer versions.")
	}
	if held {
		s.message += " " + i18n.T("Remove keeps your apps and games.")
	}
	return s
}

// setupBundle downloads the bundle and runs it. What is installed already goes
// along, so its setup is repaired too.
func (a *App) setupBundle(e desktopcatalog.Entry) {
	picks, offered := a.bundlePicks(e), choiceIDs(bundleChoices(e))
	for _, id := range picks {
		a.bundlePage(e).switched[id] = true // stays on if the setup is stopped halfway
	}
	j := &job{key: e.ID(), name: e.Name, verb: "setup", lane: laneSystem, entry: &e}
	j.run = func(ctx context.Context) (string, error) {
		had := slices.ContainsFunc(receiptsNow(), func(r desktopcatalog.Receipt) bool { return r.Holds(e) })
		if err := desktopcatalog.Install(ctx, e); err != nil {
			return "", err
		}
		dir := bundles.Dir(e.Release.ID)
		installed := bundles.Installed(ctx, dir, offered)
		run := slices.DeleteFunc(slices.Clone(offered), func(id string) bool { return !installed[id] && !slices.Contains(picks, id) })
		if len(run) == 0 {
			return "", nil
		}
		a.mu.Lock()
		j.progress, j.activity = desktopcatalog.Progress{}, i18n.T("Continue in the terminal window")
		a.mu.Unlock()
		a.redraw()
		// someone may be reading a question in there, so no time limit
		err := bundles.Setup(context.WithoutCancel(ctx), dir, e.Name, run)
		if err != nil && !had {
			_ = desktopcatalog.Remove(ctx, e, receiptsNow()) // not set up, so not shown as installed
		}
		return "", err
	}
	a.addJob(j)
}

func removeBundle(ctx context.Context, e desktopcatalog.Entry) error {
	dir := bundles.Dir(e.Release.ID)
	if _, err := os.Stat(dir); err == nil {
		if err := bundles.Undo(ctx, dir); err != nil {
			return err
		}
	}
	return desktopcatalog.Remove(ctx, e, receiptsNow())
}

// bundleSection is the list of what a bundle installs, each with its switch.
func (a *App) bundleSection(gtx layout.Context, e desktopcatalog.Entry) layout.Dimensions {
	p, choices := a.bundlePage(e), bundleChoices(e)
	installed, _ := a.bundleInstalled(e)
	if a.activeJob(e.ID()) != nil {
		gtx = gtx.Disabled()
	}
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return a.ruledSectionHead(gtx, i18n.T("Choose what to install"), "")
	})}
	for len(choices) > 0 {
		group := choices[0].Group
		n := slices.IndexFunc(choices, func(c desktopcatalog.Choice) bool { return c.Group != group })
		if n < 0 {
			n = len(choices)
		}
		var rows []layout.Widget
		for i, c := range choices[:n] {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				row := p.rows[c.ID]
				row.NoReset, row.Last = true, i == n-1
				if installed[c.ID] {
					row.Title, row.Detail, row.First, row.Activatable = c.Name, c.Summary, i == 0, false
					return row.Layout(gtx, sharedTheme, func(gtx layout.Context) layout.Dimensions {
						return statusBadge(gtx, a.theme, i18n.T("Installed"), colors.bright, blendColor(colors.surface, colors.bright, 0.12))
					})
				}
				dims, event := switchRow(gtx, sharedTheme, row, p.switches[c.ID], switchSpec{title: c.Name, detail: c.Summary, on: a.chosen(e, c), first: i == 0})
				if event.changed {
					p.switched[c.ID] = event.on
				}
				return dims
			})
		}
		choices = choices[n:]
		children = append(children,
			layout.Rigid(layout.Spacer{Height: 14}.Layout),
			layout.Rigid(mediumLabel(a.theme, 13, group, colors.subtle).Layout),
			layout.Rigid(layout.Spacer{Height: 8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return settingsSlab(gtx, sharedTheme, rows...) }),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
