package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/gpk"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

// A gpk stand-in that finds nothing, the way the released gpk does when it cannot
// read dnf5: the manager is there, and the count it reports is what it could read.
const unreadFakeGpk = `#!/bin/sh
case "$1" in
managers)
  echo '{"gpk_version":"v0.7.0","schema":1,"data":[{"name":"%s","available":true,"count":%d},{"name":"flatpak","available":true,"count":318}]}' ;;
search)
  echo 'no packages found' >&2
  exit 2 ;;
list)
  echo '{"schema":1,"data":[]}' ;;
esac
exit 0
`

func unreadFixture(t *testing.T, manager string, count int) (*App, *storeWindow) {
	t.Helper()
	a := storefrontFixture(t)
	a.state.Data.Sources = &state.SourceChoices{Tools: true}
	dir := t.TempDir()
	bin := filepath.Join(dir, "gpk")
	if err := os.WriteFile(bin, []byte(fmt.Sprintf(unreadFakeGpk, manager, count)), 0o755); err != nil {
		t.Fatal(err)
	}
	fakePacman(t, dir)
	a.tools.client = &gpk.Client{Bin: bin}
	return a, newStoreWindow(a, image.Pt(1280, 820))
}

// A search that came back empty because the Store could not look does not say the
// package is not there.
func TestBrowseSaysWhenFedoraPackagesCannotBeRead(t *testing.T) {
	a, w := unreadFixture(t, "dnf", 0)
	a.navigate(viewBrowse)
	w.frames()
	if apps := len(a.programs("ripgrep").apps); apps != 0 {
		t.Fatalf("the stand-in catalog answers “ripgrep” with %d apps, so this is not the empty case", apps)
	}
	a.tools.search.SetText("ripgrep")
	waitFor(t, w, "sudo dnf install ripgrep")
	if said := w.labels(); strings.Contains(said, "Nothing found for") {
		t.Errorf("the page still says the package is not to be had: %s", said)
	}
}

// Once gpk is updated the count is above zero and the page means what it says.
func TestBrowseSaysNothingFoundWhenDnfCanBeRead(t *testing.T) {
	a, w := unreadFixture(t, "dnf", 170)
	a.navigate(viewBrowse)
	w.frames()
	a.tools.search.SetText("ripgrep")
	waitFor(t, w, "Nothing found for")
	if said := w.labels(); strings.Contains(said, "Fedora") {
		t.Errorf("a dnf that can be read was called one that cannot: %s", said)
	}
}

// An empty manager beside one that found apps is a note, not a page of its own.
func TestBrowseNotesFedoraWhenItFoundOtherThings(t *testing.T) {
	a, w := unreadFixture(t, "dnf", 0)
	a.state.Data.Sources = &state.SourceChoices{Apps: true, Flatpak: true, Tools: true}
	a.navigate(viewBrowse)
	w.frames()
	if apps := len(a.programs("blender").apps); apps == 0 {
		t.Fatal("the stand-in catalog answers “blender” with no app, so this is not the note case")
	}
	a.tools.search.SetText("blender")
	waitFor(t, w, "sudo dnf install blender")
	if said := w.labels(); strings.Contains(said, "Nothing found for") {
		t.Errorf("the page said nothing was found, and it found apps: %s", said)
	}
}

// The search above every page says it too, alone or below what it did find.
func TestTheMainSearchSaysWhenFedoraPackagesCannotBeRead(t *testing.T) {
	for query, sources := range map[string]*state.SourceChoices{
		"ripgrep": {Tools: true},
		"blender": {Apps: true, Flatpak: true, Tools: true},
	} {
		a, w := unreadFixture(t, "dnf", 0)
		a.state.Data.Sources = sources
		a.query.SetText(query)
		waitFor(t, w, "sudo dnf install "+query)
		if said := w.labels(); strings.Contains(said, "Nothing found for") {
			t.Errorf("%s: the search says it is not to be had: %s", query, said)
		}
	}
	a, w := unreadFixture(t, "dnf", 170)
	a.query.SetText("ripgrep")
	waitFor(t, w, "Nothing found for")
	if said := w.labels(); strings.Contains(said, "Fedora") {
		t.Errorf("a dnf that can be read was called one that cannot: %s", said)
	}
}

// A page that knows no package name still says it, with the tool's own name.
func TestAToolPageWithoutPackageNamesDoesNotCrash(t *testing.T) {
	a, w := unreadFixture(t, "dnf", 0)
	a.navigate(viewBrowse)
	a.tools.page = &toolPage{name: "ripgrep", dnfUnread: true}
	a.selectedID = toolPrefix + "ripgrep"
	waitFor(t, w, "sudo dnf install ripgrep")
}

// A tool's page says the same in place of its own untrue sentence, for its package.
func TestToolPageSaysWhenFedoraPackagesCannotBeRead(t *testing.T) {
	a, w := unreadFixture(t, "dnf", 0)
	a.navigate(viewBrowse)
	w.frames()
	a.openPick(toolPick{name: "ripgrep", pkg: "ripgrep", run: "rg", line: "Search through text."})
	waitFor(t, w, "sudo dnf install ripgrep")
	if said := w.labels(); strings.Contains(said, "None of the package managers") {
		t.Errorf("the page still says no manager has it: %s", said)
	}
}

func TestToolPageSaysSoWhenDnfCanBeRead(t *testing.T) {
	a, w := unreadFixture(t, "dnf", 170)
	a.navigate(viewBrowse)
	w.frames()
	a.openPick(toolPick{name: "ripgrep", pkg: "ripgrep", run: "rg", line: "Search through text."})
	waitFor(t, w, "None of the package managers on this computer has it")
	if said := w.labels(); strings.Contains(said, "Fedora") {
		t.Errorf("a dnf that can be read was called one that cannot: %s", said)
	}
}

// An empty count only means unread for dnf, whose list a Fedora never has none of.
func TestAnEmptyPacmanIsStillAnEmptyPacman(t *testing.T) {
	a, w := unreadFixture(t, "pacman", 0)
	a.navigate(viewBrowse)
	w.frames()
	a.tools.search.SetText("ripgrep")
	waitFor(t, w, "Nothing found for")
	if said := w.labels(); strings.Contains(said, "Fedora") {
		t.Errorf("pacman was called Fedora's packages: %s", said)
	}
}

// The word in the command is one dnf could take as it stands, else a stand-in.
func TestDnfWordTakesOnlyAPlainWord(t *testing.T) {
	for _, q := range []string{"ripgrep", "python3.12", "glib2-devel", "zstd", "C++"} {
		if got := dnfWord(q); got != q {
			t.Errorf("dnfWord(%q) = %q, want it back", q, got)
		}
	}
	for _, q := range []string{"", "-", "--help", "two words", "gtk/qmake", "ls;id", "$HOME", "a*b", "../x"} {
		if got := dnfWord(q); got != "NAME" {
			t.Errorf("dnfWord(%q) = %q, want NAME", q, got)
		}
	}
}
