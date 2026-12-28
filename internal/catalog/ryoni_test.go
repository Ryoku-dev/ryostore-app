package catalog

import (
	"slices"
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

// Adding a manager to ryoniRepository is the one change that brings Ryoni back.
func TestRyoniReturnsWithTheRepository(t *testing.T) {
	present, holds := RepositoryPresent, ryoniRepository
	t.Cleanup(func() { RepositoryPresent, ryoniRepository = present, holds })
	RepositoryPresent = func() bool { return true }
	ryoni := func() model.Application {
		apps := RyokuApplications()
		return apps[slices.IndexFunc(apps, func(a model.Application) bool { return a.ID == "ryoku:ryoni" })]
	}
	if len(ryoni().Variants) == 0 {
		t.Skip("no packages for this architecture")
	}
	if ryoni().Blocked(model.DistroFedora) == "" {
		t.Fatal("offered before the repository holds it")
	}
	ryoniRepository = append(slices.Clone(holds), model.ProviderDNF)
	got := ryoni()
	list := got.Variants[model.DistroFedora]
	if got.Blocked(model.DistroFedora) != "" || len(list) != 2 || list[0].Channel != "ryoku" || !list[0].Recommended || list[1].Blocked == "" {
		t.Fatalf("Fedora: %+v", list)
	}
	if got.Blocked(model.DistroVoid) == "" {
		t.Fatal("Void came back without a package")
	}
}
