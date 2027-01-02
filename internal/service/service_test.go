package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
)

type fakeBackend struct {
	kind      model.ProviderKind
	installed map[string]bool
	updates   map[string]bool
}

func (b fakeBackend) Kind() model.ProviderKind { return b.kind }
func (b fakeBackend) Available() bool          { return true }
func (b fakeBackend) Installed(_ context.Context, v model.Variant) bool {
	return b.installed[v.Package]
}
func (b fakeBackend) UpdateAvailable(_ context.Context, v model.Variant) bool {
	return b.updates[v.Package]
}
func (b fakeBackend) Plan(app model.Application, distro model.Distro, v model.Variant, op provider.Operation) (provider.Plan, error) {
	return provider.Plan{AppID: app.ID, AppName: app.Name, Distro: distro, Variant: v, Operation: op}, nil
}

func TestDetectInstalledTracksProvidersIndependently(t *testing.T) {
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	obs, ok := c.App("obs-studio")
	if !ok {
		t.Fatal("missing OBS catalog entry")
	}

	s := New(c)
	s.Backends = map[model.ProviderKind]provider.Backend{
		model.ProviderDNF:     fakeBackend{kind: model.ProviderDNF, installed: map[string]bool{"obs-studio": true}},
		model.ProviderFlatpak: fakeBackend{kind: model.ProviderFlatpak, installed: map[string]bool{"com.obsproject.Studio": true}},
	}

	if _, ok := s.DetectInstalled(context.Background(), obs, model.DistroFedora); !ok {
		t.Fatal("expected OBS to be detected")
	}
	indexes := s.InstalledVariants(obs.ID)
	if len(indexes) != 2 || indexes[0] != 0 || indexes[1] != 1 {
		t.Fatalf("unexpected installed variants: %v", indexes)
	}
	if !s.VariantInstalled(obs.ID, 0) || !s.VariantInstalled(obs.ID, 1) {
		t.Fatal("expected both providers to be independently installed")
	}
}

// fakeFlatpak puts a flatpak in PATH that holds the ids in the file it returns, and logs
// each start in the second one.
func fakeFlatpak(t *testing.T, list string) (here, calls string) {
	t.Helper()
	dir := t.TempDir()
	here, calls = filepath.Join(dir, "here"), filepath.Join(dir, "calls")
	script := `#!/bin/sh
echo "$*" >>'` + calls + `'
case "$1 $2" in
list*) ` + list + `; while read -r id; do echo "$id"; done <'` + here + `' ;;
"info --user") while read -r id; do [ "$id" = "$3" ] && exit 0; done <'` + here + `'; exit 1 ;;
*) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "flatpak"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("XDG_STATE_HOME", dir) // no portable apps of the person running this
	return here, calls
}

func holdFlatpaks(t *testing.T, here string, ids ...string) {
	t.Helper()
	if err := os.WriteFile(here, []byte(strings.Join(append(ids, ""), "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The list rules out the Flatpaks that are not here. Without it each app is asked about.
func TestScanInstalledAsksOnlyAboutListedFlatpaks(t *testing.T) {
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		list     string
		here     []string
		min, max int
	}{
		"one":     {":", []string{"com.obsproject.Studio", "org.example.Unknown"}, 3, 3},
		"nothing": {":", nil, 2, 2},
		"no list": {"exit 1", []string{"com.obsproject.Studio"}, 20, 100},
		"hangs":   {`[ -e "$0.listed" ] || { : >"$0.listed"; while :; do :; done; }`, []string{"com.obsproject.Studio"}, 20, 100},
	} {
		t.Run(name, func(t *testing.T) {
			if name == "hangs" {
				defer func(d time.Duration) { listWait = d }(listWait)
				listWait = 200 * time.Millisecond
			}
			here, calls := fakeFlatpak(t, tc.list)
			holdFlatpaks(t, here, tc.here...)
			s := New(c)
			s.Backends = map[model.ProviderKind]provider.Backend{model.ProviderFlatpak: provider.Flatpak()}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			got := s.ScanInstalled(ctx, model.DistroFedora)
			log, _ := os.ReadFile(calls)
			if n := strings.Count(string(log), "\n"); n < tc.min || n > tc.max {
				t.Errorf("flatpak was started %d times:\n%s", n, log)
			}
			if len(tc.here) == 0 && len(got) != 0 || len(tc.here) > 0 && (len(got) != 1 || got[0].App.ID != "obs-studio") {
				t.Errorf("found %v with %v here", got, tc.here)
			}
		})
	}
}

// midScan runs once, at the first question the scan asks after it has its list.
type midScan struct {
	fakeBackend
	run *func()
}

func (b midScan) Installed(ctx context.Context, v model.Variant) bool {
	if run := *b.run; run != nil {
		*b.run = nil
		run()
	}
	return b.fakeBackend.Installed(ctx, v)
}

// An install or a removal during the scan is newer than the scan's list.
func TestScanInstalledKeepsChangesMadeMeanwhile(t *testing.T) {
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	other := model.Application{ID: "flathub:org.example.Other", Name: "Other", Variants: map[model.Distro][]model.Variant{
		model.DistroFedora: {{Kind: model.ProviderFlatpak, Package: "org.example.Other"}},
	}}
	c.Merge([]model.Application{other})
	obs, _ := c.App("obs-studio")
	for name, tc := range map[string]struct {
		list          string
		app           model.Application
		before, after []string
	}{
		"installed":                 {":", obs, nil, []string{"com.obsproject.Studio"}},
		"installed, one list only":  {`[ -e "$0.listed" ] && exit 1; : >"$0.listed"`, obs, nil, []string{"com.obsproject.Studio"}},
		"removed":                   {":", obs, []string{"com.obsproject.Studio"}, nil},
		"removed, not in the picks": {":", other, []string{"org.example.Other"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			here, _ := fakeFlatpak(t, tc.list)
			holdFlatpaks(t, here, tc.before...)
			s := New(c)
			change := func() {
				holdFlatpaks(t, here, tc.after...)
				s.DetectInstalled(context.Background(), tc.app, model.DistroFedora)
			}
			s.Backends = map[model.ProviderKind]provider.Backend{
				model.ProviderDNF:     midScan{fakeBackend{kind: model.ProviderDNF}, &change},
				model.ProviderFlatpak: provider.Flatpak(),
			}
			got := s.ScanInstalled(context.Background(), model.DistroFedora)
			if change != nil {
				t.Fatal("nothing changed during the scan")
			}
			want := len(tc.after) > 0
			if known := len(s.InstalledVariants(tc.app.ID)) > 0; known != want || len(got) > 0 != want {
				t.Errorf("known as installed: %v, found %v, want %v", known, got, want)
			}
		})
	}
}

func TestScanUpdatesKeepsProviderIdentity(t *testing.T) {
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	obs, _ := c.App("obs-studio")
	s := New(c)
	s.Backends = map[model.ProviderKind]provider.Backend{
		model.ProviderDNF: fakeBackend{kind: model.ProviderDNF, installed: map[string]bool{"obs-studio": true}},
		model.ProviderFlatpak: fakeBackend{
			kind:      model.ProviderFlatpak,
			installed: map[string]bool{"com.obsproject.Studio": true},
			updates:   map[string]bool{"com.obsproject.Studio": true},
		},
	}
	installed := []Installed{{App: obs, VariantIndex: 0}, {App: obs, VariantIndex: 1}}
	updates := s.ScanUpdates(context.Background(), model.DistroFedora, installed)
	if len(updates) != 1 || updates[0].VariantIndex != 1 {
		t.Fatalf("unexpected updates: %#v", updates)
	}
}

type countingBackend struct {
	kind  model.ProviderKind
	calls int
}

func (b *countingBackend) Kind() model.ProviderKind { return b.kind }
func (b *countingBackend) Available() bool {
	b.calls++
	return true
}
func (b *countingBackend) Installed(context.Context, model.Variant) bool { return false }
func (b *countingBackend) Plan(app model.Application, distro model.Distro, v model.Variant, op provider.Operation) (provider.Plan, error) {
	return provider.Plan{AppID: app.ID, AppName: app.Name, Distro: distro, Variant: v, Operation: op}, nil
}

func TestBackendAvailabilityIsCached(t *testing.T) {
	c, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	backend := &countingBackend{kind: model.ProviderNixProfile}
	s := New(c)
	s.Backends = map[model.ProviderKind]provider.Backend{model.ProviderNixProfile: backend}
	for i := 0; i < 100; i++ {
		if _, ok := s.Backend(model.ProviderNixProfile); !ok {
			t.Fatal("available backend was reported unavailable")
		}
	}
	if backend.calls != 1 {
		t.Fatalf("availability probed %d times, want 1", backend.calls)
	}
}
