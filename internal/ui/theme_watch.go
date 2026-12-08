package ui

import (
	"context"

	lithicpalette "github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
)

// watchTheme follows the desktop's look until ctx ends. The palette package
// watches shell.json, theme.json, matugen.json and colors.json and calls back
// only when the look differs, so the daemon's many unrelated shell.json writes
// cost nothing. The callback runs on this goroutine: it hands the reading to
// the window, which applies it on its own goroutine at the next frame.
func (a *App) watchTheme(ctx context.Context) {
	_ = lithicpalette.WatchDesktop(ctx, func(d lithicpalette.Desktop) {
		a.pendingLook.Store(&d)
		if a.win != nil {
			a.win.Invalidate()
		}
	})
}
