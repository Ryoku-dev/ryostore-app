package ui

import (
	"testing"

	"gioui.org/font"
	"gioui.org/text"
	"gioui.org/widget/material"
	"golang.org/x/image/math/fixed"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	lithicpalette "github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
)

// boxes reports whether the app's shaper draws any letter of s in f as a box.
func boxes(f font.Font, s string) bool {
	appShaper.LayoutString(text.Parameters{Font: f, PxPerEm: fixed.I(16), MaxWidth: 1 << 20}, s)
	for g, ok := appShaper.NextGlyph(); ok; g, ok = appShaper.NextGlyph() {
		if uint64(g.ID)&(1<<32-1) == 0 {
			return true
		}
	}
	return false
}

// An item named in Hindi drew as boxes: Gio's system font lookup ignores the script, so the
// labels' "Geologica" never reached a Devanagari font. Every label kind in every style must.
func TestLabelsShapeHindiWithASystemFont(t *testing.T) {
	const word = "प्यार"
	if boxes(font.Font{Typeface: "Noto Sans Devanagari"}, word) {
		t.Skip("no Devanagari font installed")
	}
	files := newDesktopFiles(t)
	kinds := map[string]func(*material.Theme) material.LabelStyle{
		"label":   func(th *material.Theme) material.LabelStyle { return label(th, 14, word, colors.bright) },
		"caption": func(th *material.Theme) material.LabelStyle { return label(th, 11, word, colors.bright) },
		"heading": func(th *material.Theme) material.LabelStyle { return heading(th, 28, word, colors.bright) },
		"medium":  func(th *material.Theme) material.LabelStyle { return mediumLabel(th, 14, word, colors.bright) },
		"mono":    func(th *material.Theme) material.LabelStyle { return monoLabel(th, 12, word, colors.bright) },
	}
	for _, style := range []design.Style{design.Lithic, design.Material, design.Adwaita, design.Fluent} {
		files.write(t, "shell.json", "")
		t.Setenv("LITHIC_DESIGN", style.String())
		applyDesktop(lithicpalette.ReadDesktop())
		th := newTheme()
		for name, kind := range kinds {
			if l := kind(th); boxes(l.Font, word) {
				t.Errorf("%v %s (%q) draws %q as boxes", style, name, l.Font.Typeface, word)
			}
		}
	}
}
