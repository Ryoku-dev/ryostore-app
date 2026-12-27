package service

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/installcounts"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
)

type countRunner func() error

func (r countRunner) Run(context.Context, provider.Step) ([]byte, error) { return nil, r() }

func TestOfficialInstallRequiresAConfirmedTransition(t *testing.T) {
	for _, name := range []string{"fresh", "off", "existing", "different-provider", "other", "update", "failed", "unknown", "no-change", "unofficial"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			t.Setenv("RYOSTORE_APP_PREVIEW", "")
			bin := t.TempDir()
			t.Setenv("PATH", bin)
			if name == "different-provider" {
				if err := os.WriteFile(bin+"/ryotunes", []byte("#!/bin/sh\n"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			if name != "off" {
				if err := installcounts.SetEnabled(true); err != nil {
					t.Fatal(err)
				}
			}
			// "no-change" starts with the package in place: an install that leaves
			// nothing behind is an error now, not a quiet no-count
			installed := map[string]bool{"ryotunes": name == "existing" || name == "no-change"}
			plan := provider.Plan{Operation: provider.Install, AppID: "ryoku:ryotunes", Steps: []provider.Step{{}}, Variant: model.Variant{Kind: model.ProviderDNF, Package: "ryotunes", Official: name != "unofficial"}}
			switch name {
			case "update":
				plan.Operation = provider.Update
			case "other":
				plan.AppID = "flathub:ryotunes"
			case "unknown":
				plan.AppID = "ryoku:unlisted"
				plan.Variant.Package = "unlisted"
			}
			s := New(nil)
			s.Backends[model.ProviderDNF] = fakeBackend{kind: model.ProviderDNF, installed: installed}
			s.Runner = countRunner(func() error {
				if name == "failed" {
					return errors.New("cancelled")
				}
				if name != "no-change" {
					installed[plan.Variant.Package] = true
				}
				return nil
			})
			if _, err := s.Execute(t.Context(), plan); (err != nil) != (name == "failed") {
				t.Fatal(err)
			}
			data, _ := os.ReadFile(installcounts.LogPath())
			if strings.Contains(string(data), "apps/ryotunes") != (name == "fresh") {
				t.Fatal("incorrect install report", string(data))
			}
		})
	}
}

// The plan finished without an error and the package is not there: that is the
// Void case, where xbps aborts on its own prompt and still exits 0.
func TestInstallIsNotBelievedWithoutThePackage(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	if err := installcounts.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	s := New(nil)
	s.Backends[model.ProviderDNF] = fakeBackend{kind: model.ProviderDNF, installed: map[string]bool{}}
	s.Runner = countRunner(func() error { return nil })
	plan := provider.Plan{Operation: provider.Install, AppID: "ryoku:ryotunes", Steps: []provider.Step{{}}, Variant: model.Variant{Kind: model.ProviderDNF, Package: "ryotunes", Official: true}}
	if _, err := s.Execute(t.Context(), plan); err == nil || err.Error() != "ryotunes is not installed. The package manager finished without an error, but the package is not there." {
		t.Fatalf("got %v", err)
	}
	data, _ := os.ReadFile(installcounts.LogPath())
	if strings.Contains(string(data), "apps/ryotunes") {
		t.Fatal("an absent package was counted as an install", string(data))
	}
}
