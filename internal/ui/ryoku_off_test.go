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

// searchBoxes are the searches that answer typed words: the box in the sidebar, which lies over the page
// it began on, and the one of "Apps & tools". narrows is a filter only the second one has.
var searchBoxes = []struct {
	name    string
	open    func(a *App, words, narrows string)
	kept    func(a *App) string
	narrows bool
}{
	{"the sidebar", func(a *App, words, _ string) {
		a.navigate(viewDiscover)
		a.query.SetText(words)
	}, func(a *App) string { return a.query.Text() }, false},
	{"Apps & tools", func(a *App, words, narrows string) { a.openPrograms(kindAny, narrows, words) },
		func(a *App) string { return a.tools.search.Text() }, true},
}

// searchPage is a computer of Ryoku's repository, without Nix, searching these words in one box.
func searchPage(t *testing.T, box int, distro model.Distro, nix, repo bool, choices state.SourceChoices, words, narrows, glaze string) (*ryokuMachine, *storeWindow) {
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
	searchBoxes[box].open(m.a, words, narrows)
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
		for at := range searchBoxes {
			t.Run(want.name+" in "+searchBoxes[at].name, func(t *testing.T) {
				_, w := searchPage(t, at, model.DistroArch, false, true, want.choices, "ryotunes", "All", want.glaze)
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
}

func TestTurningOnFromTheSearchChangesOnlyThatSource(t *testing.T) {
	off := state.SourceChoices{Customisations: true, Flatpak: true}
	for at := range searchBoxes {
		t.Run(searchBoxes[at].name, func(t *testing.T) {
			m, w := searchPage(t, at, model.DistroArch, false, true, off, "ryotunes", "All", "")
			before, where := m.a.sourceChoices(), m.a.view
			w.pressLive(t, "Turn on")
			w.frames()
			if m.a.view != where {
				t.Fatalf("the press moved the page: %v after %v", m.a.view, where)
			}
			// the search keeps its answer only when nothing about it changed, so this proves it is dropped
			only := before
			only.Apps = true
			if next := m.a.sourceChoices(); next != only {
				t.Fatalf("it changed %v of %v", before, next)
			}
			if len(m.ran()) != 0 || len(m.a.jobs) != 0 || m.a.selectedID != "" {
				t.Fatalf("the press also acted on the computer: %v jobs %d chosen", m.ran(), len(m.a.jobs))
			}
			if kept := searchBoxes[at].kept(m.a); kept != "ryotunes" {
				t.Fatalf("the words left the box: %q", kept)
			}
			if got := w.labels(); !strings.Contains(got, "Ryotunes") || strings.Contains(got, offLine) {
				t.Fatalf("after the press the app is still missing: %s", got)
			}
			_, page := m.page(t, "ryoku:ryotunes")
			if !strings.Contains(page.labels(), "Ryoku's own packages") {
				t.Fatal("its page does not speak of the repository")
			}
			if !page.live("Install") {
				t.Fatalf("no Install after the press: %s", page.labels())
			}
		})
	}
}

func TestTurningOnFromTheSearchLeavesTheMachineInCharge(t *testing.T) {
	off := state.SourceChoices{Customisations: true, Flatpak: true}
	for _, want := range []struct {
		name   string
		own    bool
		method model.ProviderKind
	}{
		{"held by Nix", true, model.ProviderNixProfile},
		{"held by Ryoku's repository", false, model.ProviderPacman},
	} {
		for at := range searchBoxes {
			t.Run(want.name+" from "+searchBoxes[at].name, func(t *testing.T) {
				m, w := searchPage(t, at, model.DistroArch, true, true, off, "ryotunes", "All", "")
				item := m.app(t, "ryoku:ryotunes")
				v := item.Variants[model.DistroArch][m.at(t, item, want.method)]
				if want.own {
					m.put(m.own, v.ProfileName)
				} else {
					m.put(m.holds, v.Package)
				}
				m.scan(t)
				w.pressLive(t, "Turn on")
				_, page := m.page(t, "ryoku:ryotunes")
				if !page.live("Remove") || page.live("Install") {
					t.Fatalf("the page of an app the computer already has asks to install it again: %s", page.labels())
				}
			})
		}
	}
}

func TestTheSearchKeepsQuietWhenTheSettingIsNotTheReason(t *testing.T) {
	off := state.SourceChoices{Customisations: true, Flatpak: true}
	on := state.SourceChoices{Customisations: true, Flatpak: true, Apps: true}
	for _, want := range []struct {
		name    string
		distro  model.Distro
		repo    bool
		choices state.SourceChoices
		words   string
		narrows string
	}{
		{"ryoni on Fedora", model.DistroFedora, true, off, "ryoni", "All"},
		{"ryoni on Void", model.DistroVoid, true, off, "ryoni", "All"},
		{"no repository here", model.DistroArch, false, off, "ryotunes", "All"},
		{"the source is on", model.DistroArch, true, on, "ryotunes", "All"},
		{"another word", model.DistroArch, true, off, "firefox", "All"},
		{"a word of the long description alone", model.DistroArch, true, off, "player", "All"},
		{"narrowed to tools", model.DistroArch, true, off, "ryotunes", "tools"},
		{"narrowed to apps", model.DistroArch, true, off, "ryotunes", "apps"},
	} {
		for at := range searchBoxes {
			if want.narrows != "All" && !searchBoxes[at].narrows {
				continue
			}
			t.Run(want.name+" in "+searchBoxes[at].name, func(t *testing.T) {
				_, w := searchPage(t, at, want.distro, false, want.repo, want.choices, want.words, want.narrows, "")
				if got := w.labels(); strings.Contains(got, offLine) {
					t.Fatalf("it blames the setting where it is not the reason: %s", got)
				}
			})
		}
	}
}
