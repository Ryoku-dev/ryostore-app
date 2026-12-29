package ui

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	lithicpalette "github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
)

// A port's page thanks the project it is built on, an original's shows its
// author's support page, never both, and nothing opens until it is pressed.
func TestTheThanksCard(t *testing.T) {
	var opened []string
	browser := openLink
	openLink = func(url string) { opened = append(opened, url) }
	defer func() { openLink = browser }()

	files := newDesktopFiles(t)
	const kofi = "https://ko-fi.com/somebody"
	for _, style := range []design.Style{design.Lithic, design.Material, design.Adwaita, design.Fluent} {
		a := treeFixture(t)
		files.write(t, "shell.json", "")
		t.Setenv("LITHIC_DESIGN", style.String())
		applyDesktop(lithicpalette.ReadDesktop())
		if now := sharedTheme.Design; now != style {
			t.Fatalf("drawn in %v, not %v", now, style)
		}
		a.navButtons, a.providerButtons = map[string]*kit.Click{}, map[string]*kit.Click{}
		for _, tc := range []struct {
			id, support, press, to string
			says                   []string
		}{
			{"iris", kofi, "See the original", "https://github.com/snowarch/iNiR", []string{"Thank the makers", "This shell is built on iNiR by snowarch"}},
			{"caelestia", "", "See the original", "https://github.com/caelestia-dots/shell", []string{"This shell is built on Caelestia by caelestia-dots contributors"}},
			{"glasspane", kofi, "Open their page", kofi, []string{"Support aethctl", kofi}},
			{"glasspane", "", "", "", nil},
		} {
			for _, size := range []image.Point{{800, 5000}, {1280, 5000}} {
				opened = nil
				e := wholeEntry(t, a, tc.id)
				e.Release.Support = tc.support
				for i := range a.desktopEntries {
					if a.desktopEntries[i].ID() == e.ID() {
						a.desktopEntries[i] = e
					}
				}
				a.openDesktopEntry(e, time.Now())
				w := newStoreWindow(a, size)
				said := w.labels()
				for _, words := range tc.says {
					if !strings.Contains(said, words) {
						t.Errorf("%v %s %v: the page does not say %q", style, tc.id, size, words)
					}
				}
				if port := strings.HasPrefix(tc.press, "See"); strings.Contains(said, "Thank the makers") != port || strings.Contains(said, "ko-fi") == (port || tc.support == "") {
					t.Errorf("%v %s %v: the wrong card", style, tc.id, size)
				}
				if len(opened) != 0 {
					t.Fatalf("%s opened %v by itself", tc.id, opened)
				}
				if tc.press == "" {
					continue
				}
				w.click(t, tc.press)
				if !slices.Equal(opened, []string{tc.to}) {
					t.Errorf("%v %s %v: opened %v", style, tc.id, size, opened)
				}
			}
		}
	}
}

// Every port in the catalogue names a project and the people behind it.
func TestEveryPortCanThankSomebody(t *testing.T) {
	a := treeFixture(t)
	ports := 0
	for _, e := range a.desktopEntries {
		if e.Category != "subshells" || e.Release.Origin != "upstream" {
			continue
		}
		ports++
		if !thanksTo(e) || projectName(e) == "" {
			t.Errorf("%s has nobody to thank", e.Release.ID)
		}
	}
	if ports == 0 {
		t.Error("no ports")
	}
}
