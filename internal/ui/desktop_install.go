package ui

import (
	"context"
	"os"
	"time"

	"gioui.org/layout"
	"github.com/Ryoku-dev/ryomarket/internal/desktopcatalog"
)

type desktopInstallResult struct {
	name string
	err  error
}

func (a *App) desktopInstallInfo(e desktopcatalog.Entry) (action, message string, enabled, ownedElsewhere bool) {
	message = "Install this content from the bundled Ryostore catalogue. Your active desktop will not be changed."
	action = "Install"
	if e.Category == "fastfetch" {
		message = "Install this Fastfetch style locally. Apply it separately in Ryoku Settings."
	}
	if e.Part == "" && e.Release.Metadata.ComponentsOnly {
		action = "Install collection"
	}
	for _, r := range a.desktopReceipts {
		if r.Holds(e) {
			if r.Source != "" {
				ownedElsewhere = true
				message = "Already installed from " + r.Source + ". Remove or migrate that source's copy before installing from Ryostore."
			}
			if r.Version == e.Release.Version {
				action = "Reinstall"
			} else {
				action = "Update"
			}
			if e.Part == "" && r.Parts != nil && r.Version == e.Release.Version {
				action = "Install remaining components"
			}
			break
		}
	}
	enabled = a.desktopJob == "" && a.sourceChoices().Customisations && !ownedElsewhere && !a.busy
	if a.desktopJob != "" {
		message = "Installing " + a.desktopJob + "…"
	}
	if e.Release.DownloadPaused {
		enabled = false
		message = e.Release.DownloadPauseReason
	}
	if os.Getenv("RYOMARKET_PREVIEW") == "1" {
		enabled = false
		message = "Installation is disabled in this isolated visual preview."
	}
	return action, message, enabled, ownedElsewhere
}

func (a *App) desktopInstallPanel(gtx layout.Context, e desktopcatalog.Entry) layout.Dimensions {
	action, message, enabled, _ := a.desktopInstallInfo(e)
	return boxed(gtx, colors.surface2, mediaBorder(), 16, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(label(a.theme, 13, message, colors.subtle).Layout),
			layout.Rigid(layout.Spacer{Height: 12}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if enabled && a.desktopInstallButton.Clicked(gtx) {
					a.installDesktop(e)
				}
				if !enabled {
					gtx = gtx.Disabled()
				}
				return button(a.theme, &a.desktopInstallButton, action, true).Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.desktopMessage == "" {
					return layout.Dimensions{}
				}
				ink := colors.ok
				if a.desktopMessageBad {
					ink = colors.bad
				}
				return layout.Inset{Top: 12}.Layout(gtx, label(a.theme, 13, a.desktopMessage, ink).Layout)
			}),
		)
	})
}

func (a *App) installDesktop(e desktopcatalog.Entry) {
	if a.desktopJob != "" || a.busy || a.win == nil {
		return
	}
	a.desktopJob = e.Name
	a.desktopMessage = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		err := desktopcatalog.Install(ctx, e)
		a.desktopResult <- desktopInstallResult{e.Name, err}
		a.win.Invalidate()
	}()
}
