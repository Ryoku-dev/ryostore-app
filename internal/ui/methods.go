package ui

import (
	"fmt"
	"image"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
)

var iconChosen = kit.Icon(symbols.Check)

func methodName(kind model.ProviderKind) string {
	switch kind {
	case model.ProviderNixFlake:
		return i18n.T("Nix flake")
	case model.ProviderNixProfile:
		return i18n.T("Nix profile")
	case model.ProviderNixConfig:
		return i18n.T("Nix configuration")
	case model.ProviderFlatpak:
		return "Flatpak"
	case model.ProviderAppImage:
		return "AppImage"
	case "":
		return i18n.T("Automatic")
	default:
		return kind.DisplayName()
	}
}

// variantName names the source of a variant. Ryoku's own repository keeps one
// translated title on every system, not the manager's untranslated label.
func variantName(variant model.Variant) string {
	if variant.Official && variant.Channel == "ryoku" {
		return i18n.T("Ryoku's repository")
	}
	return methodName(variant.Kind)
}

func methodDescription(kind model.ProviderKind) string {
	switch kind {
	case model.ProviderNixFlake:
		return i18n.T("Install from a pinned flake into a separate Ryostore profile.")
	case model.ProviderNixProfile:
		return i18n.T("Install in your user profile without rebuilding NixOS.")
	case model.ProviderNixConfig:
		return i18n.T("Add to your NixOS configuration. Rebuild when you choose.")
	case model.ProviderFlatpak:
		return i18n.T("Isolated applications from Flathub.")
	case model.ProviderAppImage:
		return i18n.T("Portable applications managed for your user.")
	case "":
		return i18n.T("Use a compatible recommended source for each application.")
	default:
		return i18n.T("Use this application's supported installation source.")
	}
}

func (a *App) providerEnabled(kind model.ProviderKind) bool {
	choices := a.sourceChoices()
	switch kind {
	case model.ProviderNixFlake:
		return choices.Apps && a.selected == model.DistroNixOS
	case model.ProviderNixProfile:
		return choices.Nix
	case model.ProviderNixConfig:
		return choices.Nix && a.selected == model.DistroNixOS
	case model.ProviderFlatpak:
		return choices.Flatpak
	default:
		return false
	}
}

func (a *App) variantEnabled(variant model.Variant) bool {
	if catalog.CommunityVariant(variant) {
		return a.sourceChoices().Apps
	}
	if variant.Official && (variant.FlakeRef == catalog.HyperionAppsFlake || variant.Channel == "ryoku") {
		return a.sourceChoices().Apps
	}
	return a.providerEnabled(variant.Kind)
}

// repositoryHasApps says Ryoku's own package repository has something for this
// computer, which needs no Nix.
func (a *App) repositoryHasApps() bool {
	for _, item := range catalog.RyokuApplications() {
		if a.repositoryHasVariant(item) {
			return true
		}
	}
	return false
}

func (a *App) repositoryHasVariant(item model.Application) bool {
	for _, variant := range item.Variants[a.host.Distro] {
		if variant.Official && variant.Channel == "ryoku" {
			return true
		}
	}
	return false
}

func (a *App) methodAvailable(variant model.Variant) bool {
	if variant.Blocked != "" || !a.variantEnabled(variant) {
		return false
	}
	if variant.Kind == model.ProviderNixConfig {
		return a.selected == model.DistroNixOS
	}
	return a.service != nil && a.service.VariantAvailable(a.selected, variant)
}

func (a *App) preferenceAvailable(kind model.ProviderKind) bool {
	if kind == "" {
		return true
	}
	if !a.providerEnabled(kind) && !(kind == model.ProviderNixProfile && a.sourceChoices().Apps) {
		return false
	}
	if kind == model.ProviderNixConfig {
		return a.selected == model.DistroNixOS
	}
	if a.service == nil {
		return false
	}
	if kind == model.ProviderAppImage || kind == model.ProviderNixFlake {
		_, ok := a.service.Backend(kind)
		return ok
	}
	return a.service.VariantAvailable(a.selected, model.Variant{Kind: kind})
}

func (a *App) methodControl(item model.Application, index int) *kit.Click {
	if a.providerButtons == nil {
		a.providerButtons = map[string]*kit.Click{}
	}
	key := fmt.Sprintf("%s:%s:%d", item.ID, a.selected, index)
	click := a.providerButtons[key]
	if click == nil {
		click = new(kit.Click)
		a.providerButtons[key] = click
	}
	return click
}

func (a *App) updateMethodSelection(gtx layout.Context, item model.Application) {
	for index, variant := range item.Variants[a.selected] {
		if a.methodControl(item, index).Clicked(gtx) && a.activeJob(item.ID) == nil && a.methodAvailable(variant) {
			a.variantSelection[item.ID] = index
			a.choosePack(item, "")
			a.showConfig = false
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

func (a *App) methodOption(gtx layout.Context, item model.Application, index int, selected bool) layout.Dimensions {
	variant := item.Variants[a.selected][index]
	name, detail := variantName(variant), methodDescription(variant.Kind)
	if catalog.CommunityVariant(variant) {
		name = i18n.T("Upstream Nix flake")
		detail = i18n.T("Install directly from the developer’s flake into your user Nix profile.")
	}
	switch variant.Kind {
	case model.ProviderFlatpak:
		name, detail = "Flathub", i18n.T("Kept apart from your system. No password needed.")
	case model.ProviderNixProfile:
		if !catalog.CommunityVariant(variant) {
			name, detail = "Nixpkgs", i18n.T("Only for you, next to your system. No password needed.")
		}
	case model.ProviderNixConfig:
		name, detail = i18n.T("Your NixOS configuration"), i18n.T("Lines to add yourself. Rebuild when you choose.")
	}
	available := a.methodAvailable(variant)
	if !available {
		detail = i18n.T("Not available on this system.")
	}
	return a.choiceCard(gtx, fmt.Sprintf("method:%s:%s:%d", item.ID, a.selected, index), a.methodControl(item, index), name, detail, selected, available)
}

// choiceCard is one of several places something can come from.
func (a *App) choiceCard(gtx layout.Context, key string, click *kit.Click, name, detail string, selected, available bool) layout.Dimensions {
	if !available {
		gtx = gtx.Disabled()
	}
	if a.methodMotion == nil {
		a.methodMotion = map[string]*anim.Tween{}
	}
	tw := a.methodMotion[key]
	if tw == nil {
		tw = &anim.Tween{Ease: ease}
		a.methodMotion[key] = tw
	}
	tw.Duration = sharedTheme.Spec().Motion.Select
	target := float32(0)
	if selected {
		target = 1
	} else if available && (lit(gtx, click)) {
		target = 0.45
	}
	tw.Set(gtx, target)
	p := target
	if !a.motionReduced() {
		p = tw.Value(gtx)
	}
	on := colors.chosen
	if r := sharedTheme.R; engraved() && r.Container.A < 255 {
		// the chosen wash is a share of the accent; on a card it is that share of the way there
		accent := r.Container
		accent.A = 255
		on = blendColor(colors.surface, accent, float64(r.Container.A)/255)
	}
	bg := blendColor(colors.surface, on, float64(p))
	return layout.Inset{Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.LabelOp(name + ". " + detail).Add(gtx.Ops)
			semantic.SelectedOp(selected).Add(gtx.Ops)
			semantic.EnabledOp(available).Add(gtx.Ops)
			return a.hoverLift(gtx, key, click, func(gtx layout.Context) layout.Dimensions {
				dims := mediaSurface(gtx, bg, litEdge(gtx, click), func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(unit.Dp(13)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						words := func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(heading(a.theme, unit.Sp(14), name, chooseColor(available, colors.bright, colors.subtle)).Layout),
								layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
								layout.Rigid(label(a.theme, unit.Sp(12), detail, colors.subtle).Layout),
							)
						}
						if !selected {
							return words(gtx)
						}
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Flexed(1, words), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
							return kit.IconIn(sharedTheme, iconChosen).Layout(gtx, colors.accent)
						}))
					})
				})
				if selected && !engraved() {
					kit.StrokePart(gtx, sharedTheme, image.Rectangle{Max: dims.Size}, sharedTheme.Spec().Corner.Card, colors.accent)
				}
				return dims
			})
		})
	})
}

func preferredFallbackText(preferred model.ProviderKind, actual model.ProviderKind) string {
	if preferred == "" || preferred == actual {
		return ""
	}
	return i18n.Tf("%s is unavailable for this application. Using %s instead.", methodName(preferred), methodName(actual))
}
