package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
	"github.com/Ryoku-dev/ryostore-app/internal/service"
)

const noRyoni = "Ryoni does not open on this system yet, so the Store does not offer it here."

var noWindow = []model.Distro{model.DistroFedora, model.DistroVoid}

// behind is a Nix profile that says everything it holds has a newer build.
type behind struct{ provider.Backend }

func (behind) UpdateAvailable(context.Context, model.Variant) bool { return true }

// Ryoni from Nix opens no window on Fedora or Void, so no way there installs it.
func TestRyoniIsNotOfferedWhereItCannotOpen(t *testing.T) {
	for _, distro := range noWindow {
		for _, nix := range []bool{false, true} {
			t.Run(string(distro)+map[bool]string{true: " with Nix", false: " without Nix"}[nix], func(t *testing.T) {
				m := ryokuHost(t, distro, nix)
				m.scan(t)
				item, w := m.pageAt(t, "ryoku:ryoni", 3000)
				for i := range item.Variants[distro] {
					for _, op := range []provider.Operation{provider.Install, provider.Update} {
						if _, err := m.a.service.Plan(item, distro, i, op); err == nil || err.Error() != noRyoni {
							t.Errorf("%s of variant %d planned: %v", op, i, err)
						}
					}
					if m.a.methodAvailable(item.Variants[distro][i]) {
						t.Errorf("variant %d is listed as usable", i)
					}
				}
				page := w.labels()
				if w.live("Install") || !strings.Contains(page, "Install") || !strings.Contains(page, noRyoni) {
					t.Errorf("want a grey Install and the reason: %s", page)
				}
				if strings.Contains(page, "This needs Nix") {
					t.Errorf("the Nix sentence still shows: %s", page)
				}
				m.a.navigate(viewDiscover)
				m.a.query.SetText("ryoni")
				card := newStoreWindow(m.a, pageSize)
				if card.live("Get") || !strings.Contains(card.labels(), "Get") {
					t.Errorf("want a grey Get on the card: %s", card.labels())
				}
				if len(m.a.jobs) != 0 || m.ran() != "" {
					t.Errorf("something ran: %s", m.ran())
				}
			})
		}
	}
}

// Whoever has it from Nix is told why, is offered no update, and can remove it.
func TestRyoniFromNixCanOnlyBeRemoved(t *testing.T) {
	for _, distro := range noWindow {
		t.Run(string(distro), func(t *testing.T) {
			m := ryokuHost(t, distro, true)
			m.put(m.own, "ryoni")
			t.Setenv("XDG_DATA_DIRS", t.TempDir())
			menu := filepath.Join(m.dir, "share/applications/ryoku-ryoni.desktop")
			gio := os.WriteFile(filepath.Join(m.dir, "gio"), []byte("#!/bin/sh\n"), 0o700)
			if err := errors.Join(gio, os.MkdirAll(filepath.Dir(menu), 0o700), os.WriteFile(menu, []byte("[Desktop Entry]\nType=Application\nExec=ryoni\n"), 0o600)); err != nil {
				t.Fatal(err)
			}
			nixBackend := m.a.service.Backends[model.ProviderNixProfile]
			m.a.service.Backends[model.ProviderNixProfile] = behind{nixBackend}
			installed := m.scan(t)
			if !slices.ContainsFunc(installed, func(e service.Installed) bool { return e.App.ID == "ryoku:ryoni" }) {
				t.Fatalf("the Nix copy is not seen: %+v", installed)
			}
			m.a.updates = m.a.service.ScanUpdates(context.Background(), distro, installed)
			if len(m.a.updates) != 0 || m.a.visibleInstalledCount(true) != 0 {
				t.Errorf("an update is counted: %+v", m.a.updates)
			}
			item, w := m.page(t, "ryoku:ryoni")
			at := m.shown(t, item)
			if _, err := m.a.service.Plan(item, distro, at, provider.Update); err == nil {
				t.Error("an update can be planned")
			}
			if _, opens := launchCommand(item, item.Variants[distro][at]); opens || w.live("Open") {
				t.Errorf("Open is offered for a window that never comes: %s", w.labels())
			}
			if w.live("Install") || w.live("Update") || !w.live("Remove") || !strings.Contains(w.labels(), noRyoni) {
				t.Errorf("want Remove and the reason only: %s", w.labels())
			}
			if j := m.agree(t, w, "Remove"); j.err != nil {
				t.Fatalf("the removal failed: %v", j.err)
			}
			if !strings.Contains(m.ran(), "profile remove ryoni") {
				t.Errorf("ran: %s", m.ran())
			}
		})
	}
}

// Only Fedora and Void are shut, and only for Ryoni.
func TestRyoniIsStillOfferedElsewhere(t *testing.T) {
	for _, distro := range model.SupportedDistros() {
		m := ryokuHost(t, distro, true)
		for _, id := range []string{"ryoku:ryoni", "ryoku:ryotunes", "ryoku:ryoport", "ryoku:ryomanager"} {
			item := m.app(t, id)
			shut := id == "ryoku:ryoni" && slices.Contains(noWindow, distro)
			for _, v := range item.Variants[distro] {
				if (v.Blocked != "") != shut {
					t.Errorf("%s on %s: blocked %q", id, distro, v.Blocked)
				}
			}
		}
	}
}

// Once Ryoku's repository holds ryoni for a system, the Store offers it from there.
// The catalogue's own test flips the switch; this is the list it then makes.
func TestRyoniFromTheRepositoryIsOfferedAgain(t *testing.T) {
	m := ryokuHost(t, model.DistroFedora, true)
	item := m.app(t, "ryoku:ryoni")
	nix := item.Variants[model.DistroFedora][0]
	nix.Recommended = false
	item.Variants[model.DistroFedora] = []model.Variant{{Kind: model.ProviderDNF, Package: "ryoni", Channel: "ryoku", Official: true, Recommended: true}, nix}
	m.a.navigate(viewBrowse)
	m.a.openDetail(item)
	m.rest(t, item.ID)
	m.a.variantSelection = map[string]int{}
	if at := m.a.preferredVariant(item); at != 0 || item.Blocked(model.DistroFedora) != "" {
		t.Fatalf("the page opens on %d, blocked %q", at, item.Blocked(model.DistroFedora))
	}
	plan, err := m.a.service.Plan(item, model.DistroFedora, 0, provider.Install)
	if err != nil || plan.Variant.Kind != model.ProviderDNF {
		t.Fatalf("plan %+v: %v", plan.Variant, err)
	}
	if _, err := m.a.service.Plan(item, model.DistroFedora, 1, provider.Install); err == nil {
		t.Error("the Nix way came back with it")
	}
}
