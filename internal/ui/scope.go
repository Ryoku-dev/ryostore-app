package ui

import (
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

const sourceAll = "all"

type sourceFilter struct {
	ID    string
	Label string
	Kinds []model.ProviderKind
}

var sourceFilters = []sourceFilter{
	{ID: sourceAll, Label: "All"},
	{ID: "nix-flake", Label: "Nix flake", Kinds: []model.ProviderKind{model.ProviderNixFlake}},
	{ID: "nix-profile", Label: "Nix", Kinds: []model.ProviderKind{model.ProviderNixProfile}},
	{ID: "nix-config", Label: "Nix Configuration", Kinds: []model.ProviderKind{model.ProviderNixConfig}},
	{ID: "flatpak", Label: "Flatpak", Kinds: []model.ProviderKind{model.ProviderFlatpak}},
	{ID: "appimage", Label: "AppImage", Kinds: []model.ProviderKind{model.ProviderAppImage}},
	{ID: "upstream", Label: "Direct download", Kinds: []model.ProviderKind{model.ProviderUpstream}},
	{ID: "dnf", Label: "DNF", Kinds: []model.ProviderKind{model.ProviderDNF}},
	{ID: "pacman", Label: "Pacman", Kinds: []model.ProviderKind{model.ProviderPacman}},
	{ID: "xbps", Label: "XBPS", Kinds: []model.ProviderKind{model.ProviderXBPS}},
}

func sourceKinds(id string) []model.ProviderKind {
	for _, source := range sourceFilters {
		if source.ID == id {
			return source.Kinds
		}
	}
	return nil
}

// busyButton stands where the action was while it runs.
func (a *App) busyButton(gtx layout.Context, text string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			style := button(a.theme, &a.actionButton, text, false)
			style.busy = true
			style.Inset = layout.Inset{Top: unit.Dp(7), Bottom: unit.Dp(7), Left: unit.Dp(24), Right: unit.Dp(24)}
			return style.Layout(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Min} }),
	)
}

func providerMatchesHost(d model.Distro, kind model.ProviderKind) bool {
	switch kind {
	case model.ProviderDNF:
		return d == model.DistroFedora
	case model.ProviderPacman:
		return d == model.DistroArch || d == model.DistroCachyOS
	case model.ProviderXBPS:
		return d == model.DistroVoid
	case model.ProviderNixFlake, model.ProviderNixConfig:
		return d == model.DistroNixOS
	default:
		return kind == model.ProviderNixProfile || kind == model.ProviderFlatpak || kind == model.ProviderAppImage || kind == model.ProviderUpstream
	}
}

func (a *App) visibleSources() []sourceFilter {
	choices := a.sourceChoices()
	out := []sourceFilter{sourceFilters[0]}
	for _, source := range sourceFilters[1:] {
		if source.ID == "nix-flake" && choices.Apps || source.ID == "nix-profile" && choices.Nix || source.ID == "flatpak" && choices.Flatpak {
			out = append(out, source)
		}
	}
	return out
}

func (a *App) browseProviders() []model.ProviderKind {
	var kinds []model.ProviderKind
	for _, source := range a.visibleSources()[1:] {
		kinds = append(kinds, source.Kinds...)
	}
	if len(kinds) == 0 {
		return []model.ProviderKind{"unavailable"}
	}
	return kinds
}
