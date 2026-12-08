package ui

import (
	"io"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/Ryoku-dev/ryomarket/internal/catalog"
	"github.com/Ryoku-dev/ryomarket/internal/model"
	"github.com/Ryoku-dev/ryomarket/internal/service"
	"github.com/Ryoku-dev/ryomarket/internal/state"
)

func (a *App) marketplaceEnabled() bool {
	return a.sourceChoices().Customisations || a.softwareEnabled()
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
	case view == viewBrowse || view == viewInstalled || view == viewUpdates:
		return a.softwareEnabled()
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
			return a.softwareEnabled()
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

func (a *App) saveSourceChoices(next state.SourceChoices) bool {
	if a.state == nil {
		return false
	}
	previous := a.state.Data
	a.state.Data.Sources = &next
	a.state.Data.SourcesExplicit = true
	if err := a.state.Save(); err != nil {
		a.state.Data = previous
		a.status, a.statusBad = err.Error(), true
		return false
	}
	a.status, a.statusBad = "Marketplace preferences saved.", false
	a.invalidateDiscoverCache()
	a.refreshVisibleInstalledIDs()
	a.promoIndex, a.promoFrom, a.featureIndex, a.featureFrom = 0, 0, 0, 0
	a.promoDeadline, a.promoStart, a.featureMotionStart = time.Time{}, time.Time{}, time.Time{}
	a.variantSelection = nil
	a.pending = nil
	a.sourcesOpen = false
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
	if a.catalog != nil {
		a.refreshCatalogStats()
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

func (a *App) sourcePreferences(gtx layout.Context) layout.Dimensions {
	current := a.sourceChoices()
	a.sourceCustom.Value = current.Customisations
	a.sourceApps.Value = current.Apps
	a.sourceNix.Value = current.Nix
	a.sourceFlatpak.Value = current.Flatpak
	changed := false
	for _, toggle := range []*widget.Bool{&a.sourceCustom, &a.sourceApps, &a.sourceNix, &a.sourceFlatpak} {
		changed = toggle.Update(gtx) || changed
	}
	if changed {
		next := state.SourceChoices{Customisations: a.sourceCustom.Value, Apps: a.sourceApps.Value, Nix: a.sourceNix.Value, Flatpak: a.sourceFlatpak.Value}
		if !a.saveSourceChoices(next) {
			a.sourceCustom.Value, a.sourceApps.Value = current.Customisations, current.Apps
			a.sourceNix.Value, a.sourceFlatpak.Value = current.Nix, current.Flatpak
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	rows := []struct {
		title, description string
		toggle             *widget.Bool
	}{
		{"Customisation", "Subshells, bars, Fastfetch and desktop components.", &a.sourceCustom},
		{"Ryoku apps", "Official Hyperion applications. Requires Nix for installation.", &a.sourceApps},
		{"Nixpkgs", "Browse and install packages from Nixpkgs.", &a.sourceNix},
		{"Flatpak", "Browse and install applications from Flathub.", &a.sourceFlatpak},
	}
	children := []layout.FlexChild{
		layout.Rigid(label(a.theme, 13, "Changes apply immediately. Hidden sources remain installed and can be restored here at any time.", colors.subtle).Layout),
		layout.Rigid(layout.Spacer{Height: 12}.Layout),
	}
	for _, row := range rows {
		row := row
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(heading(a.theme, 15, row.title, colors.bright).Layout),
							layout.Rigid(layout.Spacer{Height: 4}.Layout),
							layout.Rigid(label(a.theme, 12, row.description, colors.subtle).Layout),
						)
					}),
					layout.Rigid(layout.Spacer{Width: 16}.Layout),
					layout.Rigid(material.Switch(a.theme, row.toggle, row.title).Layout),
				)
			})
		}))
	}
	if (a.sourceApps.Value || a.sourceNix.Value) && a.host.Distro != model.DistroNixOS && !catalog.NixAvailable() {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.sourceNixCopy.Clicked(gtx) {
				gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(hostNixInstallCommand()))})
			}
			return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(label(a.theme, 12, "Nix is not installed. Run the copied command in your terminal to enable Nix installations.", colors.subtle).Layout),
					layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
					layout.Rigid(button(a.theme, &a.sourceNixCopy, "Copy Nix install command", false).Layout),
				)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
