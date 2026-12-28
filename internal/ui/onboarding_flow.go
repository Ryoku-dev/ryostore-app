package ui

import (
	"image"
	"io"
	"os"
	"strings"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"gioui.org/io/clipboard"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

func (a *App) softwareEnabled() bool {
	c := a.sourceChoices()
	return c.Apps || c.Nix || c.Flatpak
}

// repositoryHasApps says Ryoku's own package repository has something for this
// computer, which needs no Nix: such people keep the application source on even
// when the machine has no Nix, and the settings they leave are all they need.
func (a *App) repositoryHasApps() bool {
	for _, item := range catalog.RyokuApplications() {
		for _, variant := range item.Variants[a.host.Distro] {
			if variant.Official && variant.Channel == "ryoku" {
				return true
			}
		}
	}
	return false
}

func (a *App) setupChoice(yes bool) {
	a.status, a.statusBad = "", false
	switch a.welcomeStep {
	case 0:
		a.setupCustom.Value = yes
		a.welcomeStep = 1
	case 1:
		a.setupDownload = yes
		a.setupApps.Value = yes && a.repositoryHasApps()
		a.setupNix.Value = false
		a.setupFlatpak.Value = yes
		if !yes {
			a.finishSetup()
			return
		}
		if a.host.Distro == model.DistroNixOS || catalog.NixAvailable() {
			a.setupNix.Value = true
			a.setupApps.Value = true
			a.finishSetup()
		} else {
			a.welcomeStep = 2
		}
	case 2:
		if !yes {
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
	titles := []string{i18n.T("Ricing?"), i18n.T("Scared of the Terminal?"), i18n.T("Unlock Nix packages.")}
	descriptions := []string{i18n.T("Would you like to browse and install subshells, bars, themes, preset rices, fastfetches and more?"), i18n.T("Would you like to install third party applications from verified + trusted repositories?"), i18n.T("Install the Nix package manager alongside your current distribution to access tens of thousands of Nixpkgs packages and flakes. Flatpak remains available.")}
	yes := []string{i18n.T("Enable customisation"), i18n.T("Enable applications"), i18n.T("Check installation")}
	no := []string{i18n.T("Not now"), i18n.T("Not now"), i18n.T("Use Flatpak only")}
	step := min(max(a.welcomeStep, 0), 2)
	if step == 2 && !a.bootstrapBusy && a.win != nil {
		if !gtx.Now.Before(a.nixCheckAt) {
			a.nixCheckAt = gtx.Now.Add(5 * time.Second)
			if os.Getenv("RYOSTORE_APP_PREVIEW") != "1" && catalog.DiscoverNix() {
				a.startNixBootstrap()
			}
		}
		gtx.Execute(op.InvalidateCmd{At: a.nixCheckAt})
	}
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
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									icon := []string{desktopPrefix + "subshells", "software:apps", "software:nix"}[step]
									draw := func(id string) layout.Widget {
										return func(gtx layout.Context) layout.Dimensions {
											gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(48), gtx.Dp(48)))
											return navIcon(gtx, id, colors.accent)
										}
									}
									if step != 2 {
										return draw(icon)(gtx)
									}
									return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(draw(icon)), layout.Rigid(layout.Spacer{Width: 16}.Layout), layout.Rigid(draw("software:flatpak")))
								}),
								layout.Rigid(layout.Spacer{Height: 18}.Layout),
								layout.Rigid(heading(a.theme, 34, titles[step], colors.bright).Layout),
								layout.Rigid(layout.Spacer{Height: 12}.Layout),
								layout.Rigid(label(a.theme, 16, descriptions[step], colors.subtle).Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if step != 2 {
										return layout.Dimensions{}
									}
									return layout.Inset{Top: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
											layout.Rigid(label(a.theme, 13, i18n.T("Run this in your terminal as your normal user. Approve sudo when asked."), colors.subtle).Layout),
											layout.Rigid(layout.Spacer{Height: 8}.Layout),
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return codeBox(gtx, 10, label(a.theme, 13, hostNixInstallCommand(), colors.bright).Layout)
											}),
											layout.Rigid(layout.Spacer{Height: 10}.Layout),
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												if a.nixCopy.Clicked(gtx) {
													gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(hostNixInstallCommand()))})
												}
												return button(&a.nixCopy, i18n.T("Copy command"), false).Layout(gtx)
											}),
										)
									})
								}),
								layout.Rigid(layout.Spacer{Height: 24}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if a.bootstrapBusy {
										return label(a.theme, 14, i18n.T("Checking the Nix installation…"), colors.accent).Layout(gtx)
									}
									if a.setupYes.Clicked(gtx) {
										a.setupChoice(true)
									} else if a.setupNo.Clicked(gtx) {
										a.setupChoice(false)
									}
									return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(button(&a.setupYes, yes[step], true).Layout),
										layout.Rigid(layout.Spacer{Width: 12}.Layout),
										layout.Rigid(button(&a.setupNo, no[step], false).Layout))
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
						return mediaSurface(gtx, colors.surface, cardEdge(), form)
					}
					return mediaSurface(gtx, colors.surface, cardEdge(), func(gtx layout.Context) layout.Dimensions {
						width := gtx.Constraints.Max.X
						gtx.Constraints.Min.Y = min(gtx.Dp(370), gtx.Constraints.Max.Y)
						return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							size := gtx.Constraints.Min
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
							offset := size.X * 25 / 100
							off := op.Offset(image.Pt(offset, 0)).Push(gtx.Ops)
							artGTX := gtx
							artGTX.Constraints = layout.Exact(image.Pt(size.X-offset, size.Y))
							if step == 2 {
								// Allow the mark to extend behind the scrim, like the screenshots.
								edge := min(size.Y*94/100, (size.X-offset)*78/100)
								x := size.X - offset - edge - gtx.Dp(20)
								logo := op.Offset(image.Pt(max(0, x), (size.Y-edge)/2)).Push(gtx.Ops)
								artGTX.Constraints = layout.Exact(image.Pt(edge, edge))
								navIcon(artGTX, "software:nix", colors.accent)
								logo.Pop()
							} else {
								a.promotionArt(artGTX, item)
							}
							off.Pop()
							featherScrim(gtx, size, colors.surface2, 0.38, 1.0, false)
							return layout.Dimensions{Size: size}
						}, func(gtx layout.Context) layout.Dimensions {
							return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X = width * 54 / 100
								gtx.Constraints.Max.X = gtx.Constraints.Min.X
								return form(gtx)
							})
						})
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
						return button(&a.welcomeBack, i18n.T("Back"), false).Layout(gtx)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Min} }),
					layout.Rigid(label(a.theme, unit.Sp(12), i18n.T("Change these choices anytime in Settings"), colors.subtle).Layout))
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

func (a *App) onboarding(gtx layout.Context) layout.Dimensions {
	return a.sourceOnboarding(gtx)
}

func (a *App) skipOnboarding() {
	if a.bootstrapBusy {
		return
	}
	a.loadSetupChoices()
	if a.host.Distro != model.DistroNixOS && !a.setupNix.Value && !a.repositoryHasApps() {
		a.setupApps.Value = false
	}
	a.finishSetup()
}

func (a *App) advanceOnboarding() {
	if !a.bootstrapBusy {
		a.setupChoice(true)
	}
}
