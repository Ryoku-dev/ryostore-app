package ui

import (
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"gioui.org/layout"
	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/service"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

func (a *App) marketplaceEnabled() bool {
	return a.sourceChoices().Customisations || a.softwareEnabled() || a.sourceChoices().Tools
}

func (a *App) landingView() string {
	if a.marketplaceEnabled() {
		return viewDiscover
	}
	return viewPreferences
}

func (a *App) viewEnabled(view string) bool {
	switch {
	case view == viewDiscover:
		return a.marketplaceEnabled()
	case view == viewDevApps:
		return len(a.curatedApps(communityApps)) > 0
	case view == viewBrowse:
		return a.softwareEnabled() || a.sourceChoices().Tools
	case view == viewInstalled:
		return a.softwareEnabled()
	case view == viewUpdates:
		return a.marketplaceEnabled()
	case view == viewCreators:
		c := a.sourceChoices()
		return c.Customisations || c.Apps
	case isDesktopView(view):
		return a.sourceChoices().Customisations
	default:
		return true
	}
}

func (a *App) sourceEnabled(source string) bool {
	for _, s := range a.visibleSources() {
		if s.ID == source {
			return true
		}
	}
	return false
}

func (a *App) installedSourceEnabled(entry service.Installed) bool {
	variants := entry.App.Variants[a.selected]
	return entry.VariantIndex >= 0 && entry.VariantIndex < len(variants) &&
		a.softwareVisible(entry.App) && a.variantEnabled(variants[entry.VariantIndex])
}

func (a *App) visibleInstalled(items []service.Installed) []service.Installed {
	var out []service.Installed
	for _, entry := range items {
		if a.installedSourceEnabled(entry) {
			out = append(out, entry)
		}
	}
	return out
}

func (a *App) refreshVisibleInstalledIDs() {
	a.installedIDs = make(map[string]struct{})
	for _, entry := range a.visibleInstalled(a.installed) {
		a.installedIDs[entry.App.ID] = struct{}{}
	}
}

func (a *App) visibleInstalledCount(updates bool) int {
	items := a.installed
	if updates {
		items = nil
		for _, u := range a.updates {
			items = append(items, u.Installed)
		}
	}
	return len(uniqueApplicationsFromInstalled(a.visibleInstalled(items)))
}

// turnOnRyokuApps opens the one source a search just missed, and changes nothing else.
func (a *App) turnOnRyokuApps() {
	next := a.sourceChoices()
	next.Apps = true
	a.saveSourceChoices(next)
}

func (a *App) saveSourceChoices(next state.SourceChoices) bool {
	if a.state == nil {
		return false
	}
	next.ToolsKnown = true
	previous := a.state.Data
	a.state.Data.Sources = &next
	a.state.Data.SourcesExplicit = true
	if err := a.state.Save(); err != nil {
		a.state.Data = previous
		a.status, a.statusBad = err.Error(), true
		return false
	}
	a.status, a.statusBad = i18n.T("Marketplace preferences saved."), false
	if (a.silent.source == "Flathub" && !next.Flatpak) || (a.silent.source == "Nixpkgs" && !next.Nix) {
		a.silent = silentSource{} // its source was switched off, so its line goes
	}
	a.invalidateDiscoverCache()
	a.refreshVisibleInstalledIDs()
	a.promoIndex, a.promoFrom = 0, 0
	a.promoDeadline, a.promoStart = time.Time{}, time.Time{}
	a.variantSelection = nil
	a.selectedID, a.desktopSelected, a.creatorSelected = "", "", ""
	a.navigationList.Position = layout.Position{}
	a.storefrontList.Position = layout.Position{}
	a.list.Position = layout.Position{}
	if !a.viewEnabled(a.view) {
		a.navigate(a.landingView())
	} else if !a.sourceEnabled(a.source) {
		a.source = sourceAll
		a.category = "All"
	}
	if a.win != nil {
		if next.Apps || next.Nix {
			catalog.DiscoverNix()
		}
		a.startCatalogRefresh()
		a.win.Invalidate()
	}
	return true
}
