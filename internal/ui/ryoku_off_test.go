package ui

import (
	"os"
	"strings"
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/gpk"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

const offLine = "Ryoku apps are turned off in the Store's settings."

// glaze answers one package for the searched word: a plain row to keep.
const glaze = `#!/bin/sh
case "$1" in
managers) echo '{"schema":1,"data":[{"name":"pacman","available":true}]}' ;;
search) echo '{"schema":1,"data":[{"name":"ryotunes","source":"pacman","description":"Music, at home in Ryoku."}]}' ;;
esac
`

// searchPage is a computer of Ryoku's repository, without Nix, on its search with these words: pick
// narrows the results, empty for all; glaze is its GlazePKG, empty when there is none to ask.
func searchPage(t *testing.T, distro model.Distro, nix, repo bool, choices state.SourceChoices, words, glaze string) (*ryokuMachine, *storeWindow) {
	t.Helper()
	m := ryokuHost(t, distro, nix)
	catalog.RepositoryPresent = func() bool { return repo }
	t.Setenv("PATH", m.dir)
	// as from New: the store saves what the person changes, and asks GlazePKG of the path
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	st, err := state.Open()
	if err != nil {
		t.Fatal(err)
	}
	m.a.state = st
	m.a.tools.client = gpk.New()
	if glaze != "" {
		if err := os.WriteFile(m.file("gpk"), []byte(glaze), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if !m.a.saveSourceChoices(choices) {
		t.Fatal(m.a.status)
	}
	m.a.openPrograms(kindAny, "All", words)
	w := newStoreWindow(m.a, pageSize)
	w.frames()
	return m, w
}

func TestTheSearchSaysRyokuAppsAreTurnedOff(t *testing.T) {
	off, managers := state.SourceChoices{Customisations: true, Flatpak: true}, state.SourceChoices{Customisations: true, Flatpak: true, Tools: true}
	for _, want := range []struct {
		name    string
		choices state.SourceChoices
		glaze   string
		row     string
	}{
		{"beside a plain package row", managers, glaze, "Music, at home in Ryoku."},
		{"with the managers off", off, "", ""},
		{"while the managers are asked", managers, "", ""},
	} {
		t.Run(want.name, func(t *testing.T) {
			_, w := searchPage(t, model.DistroArch, false, true, want.choices, "ryotunes", want.glaze)
			waitFor(t, w, choose(want.row != "", want.row, offLine))
			got := w.labels()
			if !strings.Contains(got, offLine) || !w.live("Turn on") {
				t.Fatalf("the search does not say why the app is missing: %s", got)
			}
			if strings.Contains(got, "Nothing found") || strings.Contains(got, "Did you mean") {
				t.Errorf("it guesses or gives up beside the sentence: %s", got)
			}
		})
	}
}

func TestTurningOnFromTheSearchChangesOnlyThatSource(t *testing.T) {
	m, w := searchPage(t, model.DistroArch, false, true, state.SourceChoices{Customisations: true, Flatpak: true}, "ryotunes", "")
	before := *m.a.state.Data.Sources
	w.pressLive(t, "Turn on")
	if got := m.a.sourceChoices(); got == before || got != (state.SourceChoices{Customisations: true, Flatpak: true, Apps: true, ToolsKnown: true}) {
		t.Fatalf("turning it on left %+v, want only Apps changed from %+v", got, before)
	}
	if ran := m.ran(); ran != "" || len(m.a.jobs) != 0 || m.a.selectedID != "" || m.a.tools.search.Text() != "ryotunes" {
		t.Fatalf("it ran, scheduled or opened something, or moved the words: %s jobs %d page %q words %q", ran, len(m.a.jobs), m.a.selectedID, m.a.tools.search.Text())
	}
	w.frames()
	if got := w.labels(); strings.Contains(got, offLine) || !strings.Contains(got, "Ryotunes") {
		t.Errorf("the app is still kept out of the results: %s", got)
	}
	if _, page := m.page(t, "ryoku:ryotunes"); !page.live("Install") {
		t.Errorf("no Install after the press: %s", page.labels())
	}
}

func TestTurningOnFromTheSearchLeavesTheMachineInCharge(t *testing.T) {
	for _, by := range []struct {
		name string
		nix  bool
		kind model.ProviderKind
	}{
		{"held by Nix", true, model.ProviderNixProfile},
		{"held by the repository", false, model.ProviderPacman},
	} {
		t.Run(by.name, func(t *testing.T) {
			m, w := searchPage(t, model.DistroArch, by.nix, true, state.SourceChoices{Customisations: true, Flatpak: true, Nix: by.nix}, "ryotunes", "")
			w.pressLive(t, "Turn on")
			item := m.app(t, "ryoku:ryotunes")
			v := item.Variants[model.DistroArch][m.at(t, item, by.kind)]
			if by.nix {
				m.put(m.own, v.ProfileName)
			} else {
				m.put(m.holds, v.Package)
			}
			if _, page := m.page(t, "ryoku:ryotunes"); !page.live("Remove") || page.live("Install") {
				t.Errorf("%s: the page does not read as one installed app: %s", by.name, page.labels())
			}
		})
	}
}

func TestTheSearchKeepsQuietWhenTheSettingIsNotTheReason(t *testing.T) {
	off, on := state.SourceChoices{Customisations: true, Flatpak: true}, state.SourceChoices{Customisations: true, Flatpak: true, Apps: true}
	withTools := state.SourceChoices{Customisations: true, Flatpak: true, Tools: true}
	for _, want := range []struct {
		name        string
		distro      model.Distro
		choices     state.SourceChoices
		pick, words string
		repo        bool
	}{
		{"ryoni on Fedora", model.DistroFedora, off, "", "ryoni", true},
		{"ryoni on Void", model.DistroVoid, off, "", "ryoni", true},
		{"no repository here", model.DistroArch, off, "", "ryotunes", false},
		{"the source is on", model.DistroArch, on, "", "ryotunes", true},
		{"another word", model.DistroArch, off, "", "firefox", true},
		{"a word of the long description alone", model.DistroArch, off, "", "player", true},
		{"narrowed to tools", model.DistroArch, withTools, "Tools", "ryotunes", true},
		{"narrowed to apps", model.DistroArch, off, "Apps", "ryotunes", true},
	} {
		t.Run(want.name, func(t *testing.T) {
			m, w := searchPage(t, want.distro, false, want.repo, want.choices, want.words, "")
			if want.pick != "" {
				m.a.openPrograms(kindAny, want.pick, want.words)
				w.frames()
			}
			if strings.Contains(w.labels(), offLine) {
				t.Errorf("it blames the setting for nothing: %s", w.labels())
			}
		})
	}
}
