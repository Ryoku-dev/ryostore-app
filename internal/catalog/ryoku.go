package catalog

import (
	"github.com/Ryoku-dev/ryomarket/internal/model"
	"os"
	"runtime"
)

func RyokuApplications() []model.Application {
	if os.Getenv("RYOMARKET_EDITION") == "hyperion" {
		return hyperionApplications()
	}

	entries := []struct{ id, name, summary, description, homepage string }{
		{"ryotunes", "Ryotunes", "Your music, at home in Ryoku.", "Bring your local library and Spotify listening together, settle into Focus Mode, and shape your sound with the built-in equaliser.", "https://github.com/Ryoku-dev/RyotunesNix"},
		{"ryomanager", "RyoManager", "See what your system is doing.", "Monitor running processes and resource usage, find demanding applications, and keep an eye on your machine through a task manager designed for Ryoku.", "https://github.com/aethctl/ryomanager"},
		{"ryostore", "RyoStore", "Make your Ryoku desktop your own.", "Explore subshells, desktop components and customisations, then manage supported additions from one dedicated storefront.", "https://github.com/Ryoku-dev/ryoku"},
		{"ryomotion", "RyoMotion", "Turn screen recordings into polished demos.", "Record and refine walkthroughs, feature showcases and quick explanations with recording and editing tools in one place.", "https://github.com/neur0map/ryomotion"},
		{"rashin", "Rashin", "A local assistant for your Ryoku desktop.", "Ask questions, inspect activity and work with agent tools through a companion window and dashboard connected to your configured model provider.", "https://github.com/Ryoku-dev/ryoku"},
		{"ryoport", "Ryoport", "Your virtual machines and remote hosts, together.", "Monitor local VMs, manage remote servers and access SSH connections from a single fleet dashboard.", "https://github.com/Ryoku-dev/ryoku"},
	}
	ref := os.Getenv("RYOMARKET_APPS_FLAKE")
	apps := make([]model.Application, 0, len(entries))
	for _, e := range entries {
		app := model.Application{ID: "ryoku:" + e.id, Name: e.name, Summary: e.summary, Description: e.description, Developer: "Ryoku", Homepage: e.homepage, Categories: []string{"Ryoku"}, Ecosystem: &model.EcosystemInfo{Status: "Upcoming", Reason: "Run the packaged Ryostore to use the bundled application recipes.", PackageOutput: "packages.x86_64-linux." + e.id}}
		if ref != "" && runtime.GOARCH == "amd64" {
			app.Ecosystem.Status = "Available"
			app.Ecosystem.Reason = "Packaged independently for your Nix profile."
			notes := ""
			switch e.id {
			case "ryotunes":
				notes = "Local music is ready to use. Spotify requires the optional Soloist backend setup."
			case "rashin":
				notes = "The launcher starts its bundled backend. Configure a model provider to use the assistant."
			case "ryoport":
				notes = "Local VMs need KVM access. GPU passthrough and remote hosts need separate system or credential setup."
			}
			program := e.id
			if e.id == "ryostore" {
				program = "ryostore-ui"
			}
			if e.id == "rashin" {
				program = "rashin-app"
			}
			app.Variants = map[model.Distro][]model.Variant{model.DistroNixOS: {
				{Kind: model.ProviderNixFlake, Package: e.id, FlakeRef: ref, Entrypoint: program, Official: true, Notes: notes, Recommended: true},
				{Kind: model.ProviderNixProfile, Package: e.id, FlakeRef: ref, ProfileName: e.id, Official: true, Notes: notes},
				{Kind: model.ProviderNixConfig, Package: e.id, FlakeRef: ref, Official: true, Notes: notes},
			}}
		}
		apps = append(apps, app)
	}
	return apps
}

func hyperionApplications() []model.Application {
	ref := os.Getenv("RYOMARKET_APPS_FLAKE")
	entries := []struct{ id, name, summary, description string }{
		{"ryotunes", "Ryotunes", "Your music, at home in Ryoku.", "Listen to local music and streaming services with Hyperion's native music player."},
		{"ryomanager", "RyoManager", "See what your system is doing.", "Monitor processes and system resources."},
		{"ryoport", "Ryoport", "Your virtual machines and remote hosts, together.", "Manage VMs and remote SSH connections. Local virtual machines require KVM access."},
		{"waifu2x-ncnn-vulkan", "waifu2x", "Sharper screenshots and wallpapers.", "GPU image upscaling for Ryoshot and Ryowalls."},
		{"qmk-hid", "QMK HID", "Talk to your QMK keyboard.", "Manage supported keyboard lighting and layers."},
	}
	apps := make([]model.Application, 0, len(entries))
	for _, e := range entries {
		item := model.Application{ID: "ryoku:" + e.id, Name: e.name, Summary: e.summary, Description: e.description, Developer: "Ryoku", Homepage: "https://github.com/Ryoku-dev/Ryoku-on-NixOS/tree/feature/hyperion-v2-nixos", Categories: []string{"Ryoku"}, Ecosystem: &model.EcosystemInfo{Status: "Upcoming", Reason: "Hyperion NixOS packages require the packaged store on x86_64.", PackageOutput: "packages.x86_64-linux." + e.id}}
		if ref != "" && runtime.GOARCH == "amd64" {
			item.Ecosystem.Status = "Available"
			item.Ecosystem.Reason = "Install independently from the Hyperion NixOS package set."
			item.Variants = map[model.Distro][]model.Variant{model.DistroNixOS: {{Kind: model.ProviderNixProfile, Package: e.id, FlakeRef: ref, ProfileName: e.id, Label: "Hyperion v2", Official: true, Recommended: true}}}
		}
		apps = append(apps, item)
	}
	return apps
}
