package ui

import (
	"bytes"
	_ "embed"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"image"
	"image/color"
	"image/png"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

var navigationIcons = func() map[string]*widget.Icon {
	out := map[string]*widget.Icon{}
	for name, data := range map[string][]byte{
		viewDiscover: icons.ActionExplore, viewBrowse: icons.ActionViewModule, viewCreators: icons.SocialPeople,
		"tree-folder": icons.FileFolder, "tree-folder-open": icons.FileFolderOpen, "tree-down": icons.NavigationExpandMore,
		"promo-play": icons.AVPlayArrow, "promo-pause": icons.AVPause,
		"group:custom": icons.FileFolderOpen, "group:software": icons.FileFolderOpen, "group:library": icons.FileFolderOpen,
		desktopPrefix + "subshells": icons.HardwareDesktopWindows, desktopPrefix + "bar": icons.ActionViewDay, desktopPrefix + "colorscheme": icons.ImagePalette, desktopPrefix + "launcher": icons.NavigationApps, desktopPrefix + "desktopWidgets": icons.ActionDashboard, desktopPrefix + "dock": icons.HardwareDock, "software:apps": icons.ActionExtension, "software:flatpak": icons.FileCloudDownload, "more-components": icons.NavigationExpandMore,
		desktopPrefix + "fastfetch":       icons.HardwareComputer,
		desktopPrefix + "all":             icons.ActionViewModule,
		desktopPrefix + "settings":        icons.ActionSettings,
		desktopPrefix + "notification":    icons.SocialNotifications,
		desktopPrefix + "preset":          icons.ActionBookmark,
		desktopPrefix + "lockscreen":      icons.ActionLock,
		desktopPrefix + "wallpaperPicker": icons.ImagePhoto,
		desktopPrefix + "sidebar":         icons.ActionViewColumn,
		desktopPrefix + "osd":             icons.ImageTune,
		desktopPrefix + "powerMenu":       icons.ActionPowerSettingsNew,
		desktopPrefix + "clipboard":       icons.ContentContentPaste,
		desktopPrefix + "recording":       icons.AVFiberManualRecord,
		desktopPrefix + "overview":        icons.ActionViewQuilt,
		desktopPrefix + "polkit":          icons.ActionVerifiedUser,
		desktopPrefix + "cheatsheet":      icons.HardwareKeyboard,
		desktopPrefix + "installed":       icons.ActionExtension,
		viewInstalled:                     icons.FileFolder, viewUpdates: icons.NavigationRefresh, viewPreferences: icons.ActionSettings,
		"search": icons.ActionSearch, "collapse": icons.NavigationChevronLeft, "expand": icons.NavigationChevronRight, "collapse-all": icons.NavigationUnfoldLess,
	} {
		icon, err := widget.NewIcon(data)
		if err == nil {
			out[name] = icon
		}
	}
	return out
}()

//go:embed assets/nix-snowflake.png
var nixSnowflakeData []byte

//go:embed assets/flatpak-mark.png
var flatpakMarkData []byte

func decodeMark(data []byte) image.Image {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		panic(err)
	}
	return img
}

var brandedMarks = map[string]image.Image{
	"software:nix":     decodeMark(nixSnowflakeData),
	"software:flatpak": decodeMark(flatpakMarkData),
}

type markKey struct {
	id  string
	ink color.NRGBA
}

var markCache = map[markKey]paint.ImageOp{}

func navIcon(gtx layout.Context, id string, ink color.NRGBA) layout.Dimensions {
	mark, ok := brandedMarks[id]
	if !ok {
		glyph := navigationIcons[id]
		if glyph == nil {
			glyph = navigationIcons[viewBrowse]
		}
		return glyph.Layout(gtx, ink)
	}
	key := markKey{id, ink}
	texture, ok := markCache[key]
	if !ok {
		bounds := mark.Bounds()
		img := image.NewNRGBA(bounds)
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				_, _, _, alpha := mark.At(x, y).RGBA()
				c := ink
				c.A = uint8(uint32(ink.A) * alpha / 65535)
				img.SetNRGBA(x, y, c)
			}
		}
		if len(markCache) >= 16 {
			clear(markCache)
		}
		texture = paint.NewImageOp(img)
		markCache[key] = texture
	}
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	return widget.Image{Src: texture, Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
}

func (a *App) navigation(gtx layout.Context, compact bool) layout.Dimensions {
	fill(gtx, colors.rail)
	return layout.Inset{Top: unit.Dp(18), Bottom: unit.Dp(14), Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.brand(gtx, compact) }),
			layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !a.marketplaceEnabled() {
					return layout.Dimensions{}
				}
				if compact {
					if a.compactSearchBtn.Clicked(gtx) {
						a.collapsed = false
						a.navigationExpanded = true
						gtx.Execute(key.FocusCmd{Tag: &a.query})
					}
					return a.railAction(gtx, &a.compactSearchBtn, "search", "Search", true, false)
				}
				return a.searchBox(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return a.marketNavRows(gtx, compact) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(4), Right: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					w := gtx.Constraints.Max.X
					h := max(1, gtx.Dp(1))
					paint.FillShape(gtx.Ops, colors.line, clip.Rect(image.Rect(0, 0, w, h)).Op())
					return layout.Dimensions{Size: image.Pt(w, h)}
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.preferencesButton.Clicked(gtx) {
					a.navigate(viewPreferences)
				}
				return a.railAction(gtx, &a.preferencesButton, viewPreferences, "Preferences", compact, a.view == viewPreferences)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if a.collapseButton.Clicked(gtx) {
					a.collapsed = !compact
					a.navigationExpanded = compact
				}
				name, id := "Collapse", "collapse"
				if compact {
					name, id = "Expand", "expand"
				}
				return a.railAction(gtx, &a.collapseButton, id, name, compact, false)
			}),
		)
	})
}

func (a *App) railAction(gtx layout.Context, click *widget.Clickable, id, name string, compact, selected bool) layout.Dimensions {
	fg, bg := colors.subtle, color.NRGBA{}
	if selected {
		fg = colors.accent
		if id == viewPreferences {
			bg = blendColor(colors.rail, colors.accent, 0.12)
		}
	} else if click.Hovered() || gtx.Focused(click) {
		fg = colors.bright
		bg = colors.surface2
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(name).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		return roundedBackground(gtx, bg, unit.Dp(8), func(gtx layout.Context) layout.Dimensions {
			in := layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(12), Right: unit.Dp(10)}
			if compact {
				in = layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8)}
			}
			return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				icon := func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Pt(gtx.Dp(unit.Dp(21)), gtx.Dp(unit.Dp(21)))
					gtx.Constraints.Max = gtx.Constraints.Min
					return navIcon(gtx, id, fg)
				}
				if compact {
					return layout.Center.Layout(gtx, icon)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, layout.Rigid(icon), layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout), layout.Flexed(1, mediumLabel(a.theme, unit.Sp(14), name, fg).Layout))
			})
		})
	})
}

func (a *App) shortcuts(gtx layout.Context) {
	for {
		e, ok := gtx.Event(key.Filter{Name: "1", Required: key.ModCtrl}, key.Filter{Name: "2", Required: key.ModCtrl}, key.Filter{Name: "3", Required: key.ModCtrl}, key.Filter{Name: "4", Required: key.ModCtrl}, key.Filter{Name: "5", Required: key.ModCtrl}, key.Filter{Name: "F", Required: key.ModCtrl}, key.Filter{Name: "F", Required: key.ModCtrl | key.ModShift}, key.Filter{Name: key.NameReturn, Required: key.ModCtrl}, key.Filter{Name: ",", Required: key.ModCtrl}, key.Filter{Name: "\\", Required: key.ModCtrl}, key.Filter{Name: key.NameEscape}, key.Filter{Name: key.NameLeftArrow, Required: key.ModAlt}, key.Filter{Name: key.NameRightArrow, Required: key.ModAlt})
		if !ok {
			break
		}
		event, ok := e.(key.Event)
		if !ok || event.State != key.Press {
			continue
		}
		if a.view == viewWelcome {
			if a.bootstrapBusy {
				continue
			}
			if event.Name == key.NameReturn {
				a.advanceOnboarding()
			}
			if event.Name == key.NameEscape && a.welcomeStep > 0 {
				a.welcomeStep--
				gtx.Execute(op.InvalidateCmd{})
			}
			continue
		}
		switch event.Name {
		case "1":
			a.navigate(viewDiscover)
		case "2":
			a.navigate(viewBrowse)
		case "3":
			a.navigate(viewInstalled)
		case "4":
			a.navigate(viewUpdates)
		case "5":
			a.navigate(viewBrowse)
		case key.NameReturn:
			if a.view == viewWelcome {
				a.advanceOnboarding()
			} else if a.view == viewBrowse {
				a.ensureDiscoverCache()
				if len(a.discoverApps) > 0 {
					a.openDetail(a.discoverApps[0])
				}
			} else if a.view == viewDiscover {
				if items := a.promotions(); len(items) > 0 {
					p := items[a.promoIndex%len(items)]
					if p.desktop != nil {
						a.openDesktopEntry(*p.desktop, gtx.Now)
					} else if p.app != nil {
						a.openDetail(*p.app)
					} else {
						a.navigate(viewBrowse)
					}
				}
			}
		case "F":
			if !a.marketplaceEnabled() {
				continue
			}
			if !a.softwareEnabled() {
				a.navigate(desktopPrefix + "all")
				a.collapsed = false
				a.navigationExpanded = true
				gtx.Execute(key.FocusCmd{Tag: &a.query})
				continue
			}
			if event.Modifiers.Contain(key.ModShift) {
				if a.view != viewBrowse || a.selectedID != "" {
					a.navigate(viewBrowse)
				}
				a.sourcesOpen = !a.sourcesOpen
			} else {
				a.collapsed = false
				a.navigationExpanded = true
				a.navigate(viewBrowse)
				gtx.Execute(key.FocusCmd{Tag: &a.query})
			}
		case ",":
			a.navigate(viewPreferences)
		case "\\":
			compact := a.collapsed || (!a.navigationExpanded && gtx.Constraints.Max.X < gtx.Dp(unit.Dp(1050)))
			a.collapsed = !compact
			a.navigationExpanded = compact
		case key.NameEscape:
			if a.view == viewWelcome {
				a.skipOnboarding()
			}
			a.sourcesOpen = false
			a.desktopSelected = ""
			if a.selectedID != "" {
				a.selectedID = ""
				a.pending = nil
			}
		case key.NameLeftArrow:
			if a.view == viewDiscover && a.selectedID == "" {
				a.selectPromo(a.promoIndex-1, len(a.promotions()), gtx.Now)
				continue
			}
			if a.selectedID != "" {
				a.galleryIndex = max(0, a.galleryIndex-1)
			} else if a.view == viewDiscover {
				a.changeFeature(-1)
			}
		case key.NameRightArrow:
			if a.view == viewDiscover && a.selectedID == "" {
				a.selectPromo(a.promoIndex+1, len(a.promotions()), gtx.Now)
				continue
			}
			if a.selectedID != "" {
				a.galleryIndex++
			} else if a.view == viewDiscover {
				a.changeFeature(1)
			}
		}
	}
}

func (a *App) navigationMotion(gtx layout.Context, content layout.Widget) layout.Dimensions {
	if a.motionReduced() || a.motionStart.IsZero() {
		return content(gtx)
	}
	elapsed := gtx.Now.Sub(a.motionStart)
	fade := float32(elapsed) / float32(240*time.Millisecond)
	slide := float32(elapsed) / float32(300*time.Millisecond)
	if fade >= 1 && slide >= 1 {
		a.motionStart = time.Time{}
		return content(gtx)
	}
	opVal := anim.EaseOutCubic(max(0, min(1, fade)))
	shift := float32(gtx.Dp(12)) * (1 - anim.EaseOutCubic(max(0, min(1, slide))))
	defer paint.PushOpacity(gtx.Ops, opVal).Pop()
	defer op.Offset(image.Pt(int(shift), 0)).Push(gtx.Ops).Pop()
	gtx.Execute(op.InvalidateCmd{})
	return content(gtx)
}
