package ui

import (
	"slices"
	"strings"

	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

// insteadOf are the programs people look for by the name they knew elsewhere,
// and what does the same job here. The best fit comes first.
var insteadOf = []struct {
	names []string
	ids   []string // on Flathub
}{
	{[]string{"photoshop"}, []string{"org.gimp.GIMP", "org.kde.krita", "com.github.PintaProject.Pinta"}},
	{[]string{"lightroom"}, []string{"org.darktable.Darktable", "com.rawtherapee.RawTherapee", "io.github.CyberTimon.RapidRAW"}},
	{[]string{"illustrator", "coreldraw"}, []string{"org.inkscape.Inkscape", "com.boxy_svg.BoxySVG"}},
	{[]string{"premiere", "premiere pro", "final cut", "final cut pro", "imovie", "capcut", "vegas"}, []string{"org.kde.kdenlive", "org.shotcut.Shotcut"}},
	{[]string{"after effects"}, []string{"fr.natron.Natron", "org.blender.Blender"}},
	{[]string{"indesign", "publisher"}, []string{"net.scribus.Scribus"}},
	{[]string{"office", "office 365", "word", "excel", "powerpoint"}, []string{"org.libreoffice.LibreOffice", "org.onlyoffice.desktopeditors"}},
	{[]string{"outlook"}, []string{"org.mozilla.thunderbird", "org.gnome.Evolution", "org.gnome.Geary"}},
	{[]string{"onenote", "evernote"}, []string{"net.cozic.joplin_desktop", "md.obsidian.Obsidian", "com.github.flxzt.rnote"}},
	{[]string{"notepad++", "notepad"}, []string{"com.github.dail8859.NotepadNext", "org.kde.kate", "org.gnome.TextEditor"}},
	{[]string{"itunes", "winamp", "foobar2000"}, []string{"org.strawberrymusicplayer.strawberry", "io.bassi.Amberol", "org.kde.elisa"}},
	{[]string{"winrar", "7-zip", "7zip", "winzip"}, []string{"io.github.peazip.PeaZip", "org.gnome.FileRoller"}},
	{[]string{"task manager"}, []string{"io.missioncenter.MissionCenter"}},
	{[]string{"paint", "paint.net"}, []string{"com.github.maoschanz.drawing", "org.kde.kolourpaint", "com.github.PintaProject.Pinta"}},
	{[]string{"autocad", "solidworks", "fusion 360"}, []string{"org.freecad.FreeCAD"}},
	{[]string{"sharex", "snipping tool", "greenshot"}, []string{"org.flameshot.Flameshot", "org.ksnip.ksnip", "be.alexandervanhee.gradia"}},
}

// inPlaceOf are the apps that do the job of the program that was typed.
func (a *App) inPlaceOf(q string) []model.Application {
	for _, maker := range []string{"adobe ", "microsoft ", "ms "} {
		q = strings.TrimPrefix(q, maker)
	}
	for _, known := range insteadOf {
		if !slices.Contains(known.names, q) || a.catalog == nil {
			continue
		}
		var out []model.Application
		for _, id := range known.ids {
			if item, _, ok := a.catalog.FindProvider(a.selected, model.ProviderFlatpak, id); ok && a.offered(item) {
				out = append(out, item)
			}
		}
		return out
	}
	return nil
}
