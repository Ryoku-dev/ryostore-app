package ui

import (
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

// firstStart is a new computer in the middle of its first start: the Ryoku repository is
// there or not, it has no Nix anywhere on the path, and nothing is turned on yet.
func firstStart(t *testing.T, distro model.Distro, repo bool, from *state.SourceChoices) *ryokuMachine {
	t.Helper()
	m := ryokuHost(t, distro, false)
	was := catalog.RepositoryPresent
	catalog.RepositoryPresent = func() bool { return repo }
	t.Cleanup(func() { catalog.RepositoryPresent = was })
	// the machine the tests run on may have Nix: this one does not
	t.Setenv("PATH", m.dir)
	// a store that can actually be written, so the first start can leave its choices
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	st, err := state.Open()
	if err != nil {
		t.Fatal(err)
	}
	m.a.state = st
	m.a.state.Data.Sources = from
	m.a.state.Data.SourcesExplicit = from != nil
	m.a.welcome, m.a.view, m.a.welcomeStep = true, viewWelcome, 0
	m.a.loadSetupChoices()
	return m
}

// answers walks the steps of the first start, after the customisation question, and ends
// it: a check of Nix that is still running leaves its choices to the same finish.
func (m *ryokuMachine) answers(t *testing.T, yes ...bool) {
	t.Helper()
	m.a.setupChoice(true)
	for _, y := range yes {
		if !m.a.welcome {
			t.Fatal("the first start ended before its question")
		}
		m.a.setupChoice(y)
	}
	if m.a.welcome {
		m.a.finishSetup()
	}
}

func TestTheFirstStartKeepsRyokusOwnAppsWithoutNix(t *testing.T) {
	for _, want := range []struct {
		name           string
		distro         model.Distro
		repo           bool
		says           []bool
		apps, nix, pak bool
	}{
		{"arch flatpak only", model.DistroArch, true, []bool{true, false}, true, false, true},
		{"arch checks nix too", model.DistroArch, true, []bool{true, true}, true, false, true},
		{"fedora", model.DistroFedora, true, []bool{true, false}, true, false, true},
		{"void", model.DistroVoid, true, []bool{true, false}, true, false, true},
		{"arch not now", model.DistroArch, true, []bool{false}, false, false, false},
		{"no repository", model.DistroArch, false, []bool{true, false}, false, false, true},
		{"nixos", model.DistroNixOS, true, []bool{true}, true, true, true},
	} {
		t.Run(want.name, func(t *testing.T) {
			m := firstStart(t, want.distro, want.repo, nil)
			m.answers(t, want.says...)
			c := m.a.state.Data.Sources
			if c == nil || c.Apps != want.apps || c.Nix != want.nix || c.Flatpak != want.pak {
				t.Fatalf("the choices the first start left: %+v want apps %v nix %v flatpak %v", c, want.apps, want.nix, want.pak)
			}
			item := m.app(t, "ryoku:ryotunes")
			if !want.apps {
				if m.a.softwareVisible(item) {
					t.Errorf("an app of a source nobody turned on is still to be browsed")
				}
				return
			}
			if want.distro == model.DistroNixOS {
				return // its own source is Nix, which this machine does not have
			}
			if _, w := m.page(t, "ryoku:ryotunes"); !w.live("Install") {
				t.Errorf("the page of Ryotunes offers nothing: %s", w.labels())
			}
		})
	}
}

func TestSkippingTheFirstStartKeepsRyokusOwnApps(t *testing.T) {
	for _, repo := range []bool{true, false} {
		t.Run(choose(repo, "the repository is here", "it is not"), func(t *testing.T) {
			m := firstStart(t, model.DistroArch, repo, &state.SourceChoices{Customisations: true, Apps: true, Flatpak: true})
			m.a.skipOnboarding()
			c := m.a.state.Data.Sources
			if c == nil || c.Apps != repo {
				t.Fatalf("skipping left %+v, apps want %v", c, repo)
			}
			item := m.app(t, "ryoku:ryotunes")
			if m.a.softwareVisible(item) != repo {
				t.Errorf("the app is to be browsed for %v", repo)
			}
		})
	}
}
