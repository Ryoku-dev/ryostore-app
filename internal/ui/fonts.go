package ui

import (
	"embed"

	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/text"
	lithicfonts "github.com/ryoku-dev/ryoku/docs/lithic/library/go/fonts"
)

//go:embed assets/SpaceGrotesk-*.ttf assets/SPACE-GROTESK-OFL.txt assets/Fraunces-Regular.ttf assets/FRAUNCES-OFL.txt
var typeAssets embed.FS

// shippedFonts are the faces the store brings along.
var shippedFonts = func() []font.FontFace {
	collection := append([]font.FontFace(nil), lithicfonts.Collection()...)
	for _, name := range []string{"SpaceGrotesk-Regular.ttf", "SpaceGrotesk-SemiBold.ttf", "Fraunces-Regular.ttf"} {
		data, err := typeAssets.ReadFile("assets/" + name)
		if err != nil {
			continue
		}
		faces, err := opentype.ParseCollection(data)
		if err != nil {
			continue
		}
		for i := range faces {
			faces[i].Font.Typeface = "Space Grotesk"
			if name == "Fraunces-Regular.ttf" {
				faces[i].Font.Typeface = "Fraunces"
			}
		}
		collection = append(collection, faces...)
	}
	return collection
}()

var appShaper = text.NewShaper(text.WithCollection(shippedFonts))
