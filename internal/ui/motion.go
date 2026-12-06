package ui

import (
	"gioui.org/layout"
	"gioui.org/widget"
)

type hoverState struct{}

func (a *App) hoverLift(gtx layout.Context, id string, click *widget.Clickable, content layout.Widget) layout.Dimensions {
	return content(gtx)
}
