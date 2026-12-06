package ui

import (
	"fmt"
	"image"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/Ryoku-dev/ryomarket/internal/catalog"
	"github.com/Ryoku-dev/ryomarket/internal/model"
)

func (a *App) softwareEnabled() bool {
	c := a.sourceChoices()
	return c.Apps || c.Nix || c.Flatpak
}

func (a *App) setupChoice(yes bool) {
	a.status, a.statusBad = "", false
	switch a.welcomeStep {
	case 0:
		a.setupCustom.Value = yes
		a.welcomeStep = 1
	case 1:
		a.setupDownload = yes
		a.setupApps.Value = false
		a.setupNix.Value = false
		a.setupFlatpak.Value = yes
		if !yes {
			a.finishSetup()
			return
		}
		if a.host.Distro == model.DistroNixOS || catalog.NixAvailable() {
			a.setupNix.Value = true
			a.setupApps.Value = a.host.Distro == model.DistroNixOS
			a.finishSetup()
		} else {
			a.welcomeStep = 2
		}
	case 2:
		if !yes {
			a.finishSetup()
			return
		}
		if catalog.NixAvailable() {
			a.setupNix.Value = true
			a.finishSetup()
			return
		}
		a.startNixBootstrap()
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) sourceOnboarding(gtx layout.Context) layout.Dimensions {
	titles := []string{"Make Ryoku yours.", "Find your next app.", "Unlock Nix packages."}
	descriptions := []string{"Would you like to browse subshells, themes, bars and desktop components?", "Would you like to download and manage applications from RyoMarket?", "Install the Nix package manager alongside your current distribution to access tens of thousands of Nixpkgs packages and flakes. Flatpak remains available."}
	yes := []string{"Enable customisation", "Enable applications", "Install Nix"}
	no := []string{"Not now", "Not now", "Use Flatpak only"}
	step := min(max(a.welcomeStep, 0), 2)
	return layout.UniformInset(32).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.brand(gtx, false) }),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(1060))
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					form := func(gtx layout.Context) layout.Dimensions {
						return layout.UniformInset(30).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(label(a.theme, 12, fmt.Sprintf("GET STARTED    %02d", step+1), colors.accent).Layout),
								layout.Rigid(layout.Spacer{Height: 22}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									icon := navigationIcons[[]string{desktopPrefix + "subshells", "software:apps", "software:nix"}[step]]
									gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(48), gtx.Dp(48)))
									return icon.Layout(gtx, colors.accent)
								}),
								layout.Rigid(layout.Spacer{Height: 18}.Layout),
								layout.Rigid(heading(a.theme, 34, titles[step], colors.bright).Layout),
								layout.Rigid(layout.Spacer{Height: 12}.Layout),
								layout.Rigid(label(a.theme, 16, descriptions[step], colors.subtle).Layout),
								layout.Rigid(layout.Spacer{Height: 24}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if a.bootstrapBusy {
										return label(a.theme, 14, "Installing Nix. The installer may require administrator authentication.", colors.accent).Layout(gtx)
									}
									if a.setupYes.Clicked(gtx) {
										a.setupChoice(true)
									} else if a.setupNo.Clicked(gtx) {
										a.setupChoice(false)
									}
									return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(button(a.theme, &a.setupYes, yes[step], true).Layout),
										layout.Rigid(layout.Spacer{Width: 12}.Layout),
										layout.Rigid(button(a.theme, &a.setupNo, no[step], false).Layout))
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !a.statusBad {
										return layout.Dimensions{}
									}
									return layout.Inset{Top: 14}.Layout(gtx, label(a.theme, 13, a.status, colors.bad).Layout)
								}),
							)
						})
					}
					if gtx.Constraints.Max.X < gtx.Dp(800) {
						return cutPanel(gtx, colors.surface2, colors.line, 8, form)
					}
					return cutPanel(gtx, colors.surface2, colors.line, 8, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(0.54, form),
							layout.Flexed(0.46, func(gtx layout.Context) layout.Dimensions {
								size := image.Pt(gtx.Constraints.Max.X, min(gtx.Dp(370), gtx.Constraints.Max.Y))
								gtx.Constraints = layout.Exact(size)
								defer artClip(gtx, size).Push(gtx.Ops).Pop()
								item := promotion{}
								if step == 0 {
									for _, e := range a.desktopEntries {
										if e.Release.ID == "arcane" && e.Part == "" {
											item = promotion{id: "desktop:arcane", desktop: &e}
											break
										}
									}
								} else if step == 1 && a.catalog != nil {
									if app, ok := a.catalog.App("ryoku:ryotunes"); ok {
										item = promotion{id: app.ID, app: &app}
									}
								}
								a.promotionArt(gtx, item)
								gradient(gtx, f32.Pt(0, 0), f32.Pt(float32(size.X)*0.7, 0), colors.surface2, withAlpha(colors.surface2, 0))
								if step == 2 {
									return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(110), gtx.Dp(110)))
										return navigationIcons["software:nix"].Layout(gtx, colors.accent)
									})
								}
								return layout.Dimensions{Size: size}
							}),
						)
					})
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if step == 0 || a.bootstrapBusy {
							return layout.Dimensions{}
						}
						if a.welcomeBack.Clicked(gtx) {
							a.welcomeStep--
							gtx.Execute(op.InvalidateCmd{})
						}
						return button(a.theme, &a.welcomeBack, "Back", false).Layout(gtx)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Min} }),
					layout.Rigid(label(a.theme, unit.Sp(12), "Change these choices anytime in Preferences", colors.subtle).Layout))
			}),
		)
	})
}

func (a *App) startNixBootstrap() {
	if a.bootstrapBusy {
		return
	}
	if a.win == nil {
		return
	}
	a.bootstrapBusy = true
	go func() {
		err := installNix()
		a.bootstrapResult <- err
		a.win.Invalidate()
	}()
}
