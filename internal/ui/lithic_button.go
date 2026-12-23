package ui

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
)

type marketButton struct {
	plaque  *kit.Plaque
	text    string
	primary bool
	// quiet is for a state that asks for nothing
	quiet bool
	// small is the height of a button in a row or a card
	small bool
	// busy turns the button into its own progress mark
	busy bool
}

var iconBack, iconOpenLink = kit.Icon(symbols.ArrowBack), kit.Icon(symbols.OpenInNew)

// plaqueFace turns the arrow Lithic prints in a button's words into an icon.
func plaqueFace(text string) (string, *widget.Icon) {
	if words, ok := strings.CutPrefix(text, "←"); ok {
		return strings.TrimSpace(words), iconBack
	}
	if words, ok := strings.CutSuffix(text, "↗"); ok {
		return strings.TrimSpace(words), iconOpenLink
	}
	return text, nil
}

func (b marketButton) Layout(gtx layout.Context) layout.Dimensions {
	p := b.plaque
	p.Label, p.Icon = plaqueFace(b.text)
	p.Kind, p.Small, p.Busy = kit.PlaqueTonal, b.small, b.busy
	if paint := &sharedTheme.Spec().Paint; b.primary {
		p.Kind = kit.PlaqueGold
	} else if b.quiet {
		p.Kind = kit.PlaqueQuiet
	} else if sharedTheme.R.Paint(paint.ButtonTonal) == sharedTheme.R.Paint(paint.Card) {
		// the card's own tone would leave the button without an edge on it
		p.Kind = kit.PlaqueLine
	}
	return p.Layout(gtx, sharedTheme)
}
