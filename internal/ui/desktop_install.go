package ui

import (
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/i18n"
	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

// desktopActionState is what an item's page offers to do with it.
type desktopActionState struct {
	action, verb, message     string
	enabled                   bool
	showRemove, removeEnabled bool
}

func (a *App) desktopAction(e desktopcatalog.Entry) desktopActionState {
	free := a.activeJob(e.ID()) == nil && !previewBuild()
	get := free && a.sourceChoices().Customisations && !e.Release.DownloadPaused
	state := desktopActionState{action: i18n.T("Install"), verb: "install", enabled: get, message: i18n.T("Nothing on your desktop changes until you apply it.")}
	if !desktopcatalog.CanApply(e) {
		state.message = i18n.T("Nothing on your desktop changes until you use it.")
	}

	var held *desktopcatalog.Receipt
	for i := range a.desktopReceipts {
		if r := &a.desktopReceipts[i]; r.Holds(e) && (held == nil || r.Source == "" && held.Source != "") {
			held = r
		}
	}
	switch {
	case held == nil:
	case held.Source == "" && !held.HoldsAll(e):
		state.message = i18n.Tf("You have only part of %s. Install adds the rest, and Remove takes out the part you have.", e.Name)
	case held.Source == "" && storeorigin.Newer(e.Release.Version, held.Version):
		state.action, state.message = i18n.T("Update"), i18n.Tf("Version %s is ready. You have %s.", e.Release.Version, held.Version)
	case held.Source == "" && storeorigin.Newer(held.Version, e.Release.Version):
		state.action, state.verb, state.enabled, state.message = i18n.T("Installed"), "", false, i18n.T("Your version is newer than the one in the store.")
	case desktopcatalog.CanApply(e):
		state.action, state.verb, state.enabled, state.message = i18n.T("Apply"), "apply", free, i18n.T("Installed. Apply switches your desktop to it.")
		if e.Category == "rice" {
			state.message = i18n.T("Installed. Ryogami can put your own look back.")
		}
	case held.Source != "":
		state.action, state.verb, state.enabled, state.message = i18n.T("Installed"), "", false, i18n.Tf("Already installed from %s.", held.Source)
	default:
		state.action, state.message = i18n.T("Install again"), i18n.T("Installed. Install it again if its files were changed.")
	}
	if held != nil {
		state.showRemove = desktopcatalog.CanRemove(e, a.desktopReceipts)
		state.removeEnabled = state.showRemove && free
	}
	if state.verb == "install" && e.Release.Unstable {
		state.message = i18n.T("This version is still being tested on the unstable track.")
	}
	if state.verb == "install" && e.Release.DownloadPaused {
		state.message = e.Release.DownloadPauseReason
	}
	if previewBuild() {
		state.message = i18n.T("Installing is turned off in this preview.")
	}
	return state
}
