package catalog

import (
	"runtime"
	"strings"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

// CommunityApplications are independent projects by Ryoku contributors.
func CommunityApplications() []model.Application {
	apps := []model.Application{
		{
			ID: "community:tendril", Name: "Tendril", Developer: "aethctl",
			Summary:     "Your entire GitHub workflow, natively.",
			Description: "A native GitHub desktop client for Linux, with repository browsing, pull requests, Actions, an embedded Neovim editor, a real terminal and extensible plugins.",
			Homepage:    "https://github.com/aethctl/Tendril",
			Categories:  []string{"Development"},
			Keywords:    []string{"git", "github", "neovim", "community"},
			Ecosystem:   &model.EcosystemInfo{Independent: true, Status: i18n.T("Unsupported"), Reason: i18n.T("Maintained by a Ryoku developer, not an official Ryoku application. Installed from the upstream flake in your user Nix profile.")},
		},
		{
			ID: "community:valen", Name: "Valen", Developer: "dodo986",
			Summary:     "One player. Your music, together.",
			Description: "A cross-platform music player bringing Spotify, YouTube Music, SoundCloud and local audio into one library and queue, with synchronised lyrics and a customisable interface.",
			Homepage:    "https://github.com/dodo986/valen",
			Categories:  []string{"Audio & Video"},
			Keywords:    []string{"music", "spotify", "youtube", "community"},
			Ecosystem:   &model.EcosystemInfo{Independent: true, Status: i18n.T("Unsupported"), Reason: i18n.T("Maintained by a Ryoku developer, not an official Ryoku application. Installed from the upstream flake in your user Nix profile.")},
		},
	}
	for i := range apps {
		app := &apps[i]
		if runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && (app.ID != "community:tendril" || runtime.GOARCH != "arm64")) {
			app.Ecosystem.Reason = i18n.T("The upstream flake has no package for this host architecture.")
			continue
		}
		name, ref, output := "tendril", "github:aethctl/Tendril", "tendril"
		if app.ID == "community:valen" {
			name, ref, output = "valen", "github:dodo986/valen", "default"
		}
		app.Ecosystem.Status = i18n.T("Available")
		app.Variants = map[model.Distro][]model.Variant{}
		for _, distro := range model.SupportedDistros() {
			app.Variants[distro] = []model.Variant{{
				Kind: model.ProviderNixProfile, Package: output, FlakeRef: ref, ProfileName: name,
				Label: "Upstream Nix flake", Channel: "community", Recommended: true,
			}}
		}
	}
	return apps
}

// CommunityVariant identifies the explicitly curated upstream install sources.
func CommunityVariant(v model.Variant) bool {
	if v.Kind != model.ProviderNixProfile || v.Official || v.Channel != "community" {
		return false
	}
	return (v.FlakeRef == "github:aethctl/Tendril" && v.Package == "tendril" && v.ProfileName == "tendril") ||
		(v.FlakeRef == "github:dodo986/valen" && v.Package == "default" && v.ProfileName == "valen")
}

func CommunityProfileSource(ref string) bool {
	ref, _, _ = strings.Cut(ref, "?")
	return strings.EqualFold(ref, "github:aethctl/Tendril") || strings.EqualFold(ref, "github:dodo986/valen")
}
