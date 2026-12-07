package ui

import (
	"gioui.org/layout"
	"gioui.org/op"
	"github.com/Ryoku-dev/ryomarket/internal/updater"
	"time"
)

func (a *App) updatePreferences(gtx layout.Context) layout.Dimensions {
	available := updater.Available()
	if a.updateDone == nil {
		a.updateDone = make(chan error, 1)
	}
	select {
	case err := <-a.updateDone:
		a.updateBusy = false
		a.updateReadAt = time.Time{}
		if err != nil {
			a.updateMessage = err.Error()
		}
	default:
	}
	if !gtx.Now.Before(a.updateReadAt) {
		a.updateReadAt = gtx.Now.Add(time.Second)
		a.updateMessage = updater.Message()
	}
	if available {
		gtx.Execute(op.InvalidateCmd{At: a.updateReadAt})
	}
	enabled := updater.Automatic()
	if available && a.updateToggle.Clicked(gtx) {
		if err := updater.SetAutomatic(!enabled); err != nil {
			a.updateMessage = err.Error()
		} else {
			enabled = !enabled
		}
	}
	if available && !a.updateBusy && a.updateCheck.Clicked(gtx) {
		a.updateBusy = true
		go func() {
			a.updateDone <- updater.CheckNow()
			if a.win != nil {
				a.win.Invalidate()
			}
		}()
	}
	revision := updater.Revision()
	if len(revision) > 8 {
		revision = revision[:8]
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(heading(a.theme, 16, "Current build: "+revision, colors.bright).Layout),
		layout.Rigid(layout.Spacer{Height: 8}.Layout),
		layout.Rigid(label(a.theme, 13, a.updateMessage, colors.subtle).Layout),
		layout.Rigid(layout.Spacer{Height: 12}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !available {
				gtx = gtx.Disabled()
			}
			return button(a.theme, &a.updateToggle, choose(enabled, "Automatic downloads: On", "Automatic downloads: Off"), false).Layout(gtx)
		}),
		layout.Rigid(layout.Spacer{Height: 8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !available || a.updateBusy {
				gtx = gtx.Disabled()
			}
			return button(a.theme, &a.updateCheck, choose(a.updateBusy, "Checking…", "Check for updates"), true).Layout(gtx)
		}),
	)
}
