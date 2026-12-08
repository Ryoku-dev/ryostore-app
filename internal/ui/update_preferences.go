package ui

import (
	"gioui.org/layout"
	"gioui.org/op"
	"github.com/Ryoku-dev/ryostore-attempt-3/internal/updater"
	"strings"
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
		a.updateError = ""
		a.updateReadAt = time.Time{}
		if err != nil {
			a.updateError = err.Error()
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
		a.updateError = ""
		if err := updater.SetAutomatic(!enabled); err != nil {
			a.updateError = err.Error()
		} else {
			enabled = !enabled
		}
	}
	if available && !a.updateBusy && a.updateCheck.Clicked(gtx) {
		a.updateBusy = true
		a.updateError = ""
		a.updateMessage = "Checking GitHub for tested updates…"
		gtx.Execute(op.InvalidateCmd{})
		go func() {
			a.updateDone <- updater.CheckNow()
			if a.win != nil {
				a.win.Invalidate()
			}
		}()
	}
	message := a.updateMessage
	if a.updateError != "" {
		message = a.updateError
	}
	if a.updateBusy && !strings.HasPrefix(message, "Preparing update") {
		message = "Checking GitHub for tested updates…"
	}
	checked := updater.LastChecked()
	revision := updater.Revision()
	if len(revision) > 8 {
		revision = revision[:8]
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(heading(a.theme, 16, "Current build: "+revision, colors.bright).Layout),
		layout.Rigid(layout.Spacer{Height: 8}.Layout),
		layout.Rigid(label(a.theme, 13, message, colors.subtle).Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if checked.IsZero() || a.updateBusy {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 6}.Layout(gtx, monoLabel(a.theme, 11, "Last checked: "+checked.Local().Format("02 Jan 2006 15:04:05"), colors.subtle).Layout)
		}),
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
