package catalog

import (
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

func onFlathub(id, name, summary string, keywords ...string) model.Application {
	return model.Application{ID: "flathub:" + id, Name: name, Summary: summary, Keywords: keywords,
		Variants: map[model.Distro][]model.Variant{model.DistroArch: {{Kind: model.ProviderFlatpak, Package: id}}}}
}

func TestWordsFindAppsInAnyOrder(t *testing.T) {
	c := &Catalog{byID: map[string]int{}, curated: map[string]bool{}}
	c.Merge([]model.Application{
		onFlathub("org.example.Tunes", "Tunes", "Plays your music"),
		onFlathub("org.gimp.GIMP", "GNU Image Manipulation Program", "Create images and edit photographs", "photo", "editor"),
		onFlathub("org.example.Player", "Music Player Deluxe", "Plays songs"),
		onFlathub("org.example.Fire", "Firefighter", "A game"),
		onFlathub("org.mozilla.firefox", "Firefox", "Web browser"),
	})
	for query, want := range map[string]string{
		"player for music": "Music Player Deluxe",
		"gimp":             "GNU Image Manipulation Program",
		"editor photo":     "GNU Image Manipulation Program",
		"fire":             "Firefighter", // both begin so; the catalogue's order settles it
		"firefox":          "Firefox",
		"web browsers":     "Firefox",
	} {
		found := c.BrowseFor(model.DistroArch, query, "All", nil, false).Apps
		if len(found) == 0 || found[0].Name != want {
			t.Errorf("%q finds %+v, want %s", query, found, want)
		}
	}
	all := func(model.Application) bool { return true }
	for typed, want := range map[string]string{"frefox": "Firefox", "fierfox": "Firefox", "tnues": "Tunes", "zzzzzz": "", "fox": ""} {
		if got, _ := c.Near(typed, all); got.Name != want {
			t.Errorf("%q is near %q, want %q", typed, got.Name, want)
		}
	}
}

// The names and descriptions are real. An equal name is not the same program.
func TestAPackageIsAnAppOnlyWhenBothSaySo(t *testing.T) {
	c := &Catalog{byID: map[string]int{}, curated: map[string]bool{}}
	c.Merge([]model.Application{
		onFlathub("im.riot.Riot", "Element", "Create, share, communicate, chat and call securely"),
		onFlathub("org.gnome.Boxes", "Boxes", "Virtualization made simple", "virtual machine"),
		onFlathub("org.mozilla.firefox", "Firefox", "Fast, Private & Safe Web Browser"),
		onFlathub("me.proton.Pass", "Proton Pass", "Secure password manager and more"),
	})
	for _, tc := range []struct{ name, description, want string }{
		{"firefox", "Fast, Private & Safe Web Browser", "Firefox"},
		{"firefox-bin", "Standalone web browser from mozilla.org", "Firefox"},
		{"gnome-boxes", "Simple GNOME application to access virtual systems", "Boxes"},
		{"boxes", "Draw any kind of box around your text", ""},
		{"element", "Periodic table on the command line", ""},
		{"pass", "Stores, retrieves, generates, and synchronizes passwords securely", ""},
		{"firefox", "", ""},
	} {
		app, ok := c.ByPackage(tc.name, tc.description)
		if app.Name != tc.want || ok != (tc.want != "") {
			t.Errorf("%s (%s) is taken for %q, want %q", tc.name, tc.description, app.Name, tc.want)
		}
	}
}

func TestAPackageDoesNotRenameAnApp(t *testing.T) {
	c := &Catalog{byID: map[string]int{}, curated: map[string]bool{}}
	app := onFlathub("org.libreoffice.LibreOffice", "LibreOffice", "The office suite")
	app.Variants[model.DistroArch] = append(app.Variants[model.DistroArch], model.Variant{Kind: model.ProviderNixProfile, Package: "libreoffice"})
	c.Merge([]model.Application{app})
	c.Merge([]model.Application{{ID: "nixpkgs:libreoffice", Name: "Libreoffice", Summary: "Comprehensive, professional-quality productivity suite",
		Variants: map[model.Distro][]model.Variant{model.DistroArch: {{Kind: model.ProviderNixProfile, Package: "libreoffice", Version: "25.8"}}}}})
	if got := c.All(); len(got) != 1 || got[0].Name != "LibreOffice" || got[0].Summary != "The office suite" {
		t.Errorf("Nixpkgs renamed it: %+v", got)
	}
}
