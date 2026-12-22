package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/bundles"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

func bundleFixture(t *testing.T, host string) (*App, desktopcatalog.Entry) {
	t.Helper()
	old := bundles.Host
	t.Cleanup(func() { bundles.Host = old })
	bundles.Host = func() string { return host }
	entries, err := desktopcatalog.ParseBundles([]desktopcatalog.Release{{
		ID: "gamer", Name: "Gamer", Version: "1.0.0", Author: "Ryoku Team", Official: true, Path: "bundles/gamer", Manifest: "manifest.json", ManifestSHA: strings.Repeat("a", 64),
		PackageManagers: []string{"pacman", "dnf"}, PackageManagersReason: "Not on NixOS.",
		Choices: []desktopcatalog.Choice{
			{ID: "steam", Name: "Steam", Group: "Play", Default: true},
			{ID: "gamemode", Name: "GameMode", Group: "Play", Default: true, PackageManagers: []string{"pacman"}},
			{ID: "heroic", Name: "Heroic", Group: "More"},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	a := treeFixture(t)
	entries[0].Release.StoreBase, _ = storeorigin.PinnedBase(strings.Repeat("2", 40))
	a.desktopEntries = append(slices.Clone(a.desktopEntries), entries[0])
	return a, entries[0]
}

func TestBundleSetsUpWhatIsPicked(t *testing.T) {
	a, e := bundleFixture(t, "pacman")
	if !a.teamItem(e) {
		t.Error("the team's own bundle is called a community submission")
	}
	if !slices.ContainsFunc(a.tree(), func(f treeFolder) bool { return f.id == desktopPrefix+"bundle" && f.title == "Bundles" }) {
		t.Error("the sidebar has no Bundles page")
	}
	action := func() desktopActionState { return a.bundleAction(e, a.desktopAction(e)) }
	if got := action(); got.action != "Set up 2 items" || !got.enabled {
		t.Errorf("a new bundle offers %+v", got)
	}
	page := a.bundlePage(e)
	page.switched["steam"], page.switched["heroic"] = false, true
	if got := a.bundlePicks(e); !slices.Equal(got, []string{"gamemode", "heroic"}) {
		t.Errorf("picked %v", got)
	}
	page.switched = map[string]bool{"steam": false, "gamemode": false}
	if got := action(); got.enabled {
		t.Errorf("an empty choice can be set up: %+v", got)
	}

	// after a setup, what is missing was skipped and what is there is not counted again
	page.switched = map[string]bool{}
	a.desktopReceipts = []desktopcatalog.Receipt{{Category: "bundles", ID: "gamer", Version: "1.0.0"}}
	if got := action(); got.enabled || got.action != "Checking…" {
		t.Errorf("before mise answered: %+v", got)
	}
	page.installed = map[string]bool{"steam": true}
	if got := action(); got.action != "Check again" || !got.enabled || !got.showRemove {
		t.Errorf("a finished bundle offers %+v", got)
	}
	page.switched["heroic"] = true
	if got := action(); got.action != "Set up 1 item" {
		t.Errorf("one more choice offers %+v", got)
	}
}

func TestBundleKnowsTheComputerItIsOn(t *testing.T) {
	a, e := bundleFixture(t, "dnf")
	if got := a.bundlePicks(e); !slices.Equal(got, []string{"steam"}) {
		t.Errorf("Fedora was offered %v", got)
	}
	bundles.Host = func() string { return "" }
	if got := a.bundleAction(e, a.desktopAction(e)); got.enabled || got.message != "Not on NixOS." {
		t.Errorf("NixOS was offered %+v", got)
	}
}
