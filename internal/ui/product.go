package ui

import (
	"fmt"
	"image"
	"image/color"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// product is what one page of the store shows, the same for an app and for a
// desktop item.
type product struct {
	id, name, summary, about string
	icon, maker              layout.Widget
	// pictures is how many there are, and picture one of them once it is here.
	pictures int
	picture  func(i int, small bool) (paint.ImageOp, bool)
	// film is where picture i was fetched from, for one that may be a recording
	film  func(i int) string
	buy   layout.Widget
	facts []kit.Fact
	// choose is what the reader picks before pressing the button.
	choose layout.Widget
	// body is longer text the page lays out itself, such as a README.
	body []layout.Widget
	// credits name the work an item is built on; an app's source says it.
	credits layout.Widget
	// thanks asks for support for the people an item comes from.
	thanks layout.Widget
	more   []discoverSection
	back   *kit.Plaque
	list   *layout.List
	start  time.Time
}

const (
	// productWidth keeps a page readable on a wide screen, and its pictures
	// smaller than the screenshots they come from.
	productWidth = 1320
	buyWidth     = 340
)

func (a *App) productPage(gtx layout.Context, p product) layout.Dimensions {
	wide := gtx.Constraints.Max.X >= gtx.Dp(880)
	gap := func(h unit.Dp) layout.Widget { return layout.Spacer{Height: h}.Layout }
	left := []layout.Widget{}
	if p.pictures > 0 {
		left = append(left, func(gtx layout.Context) layout.Dimensions { return a.gallery(gtx, p) })
	}
	if p.choose != nil {
		left = append(left, p.choose)
	}
	if about := strings.TrimSpace(p.about); about != "" && about != strings.TrimSpace(p.summary) {
		left = append(left, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.ruledSectionHead(gtx, i18n.T("About"), "") }),
				layout.Rigid(gap(10)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(760))
					return label(a.theme, 14, about, colors.bright).Layout(gtx)
				}),
			)
		})
	}
	left = append(left, p.body...)
	column := func(parts []layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, 2*len(parts))
			for i, part := range parts {
				if i > 0 {
					children = append(children, layout.Rigid(gap(24)))
				}
				children = append(children, layout.Rigid(part))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}
	}
	buy := func(gtx layout.Context) layout.Dimensions {
		return panel(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(p.buy),
				layout.Rigid(gap(16)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, max(1, gtx.Dp(1)))
					paint.FillShape(gtx.Ops, colors.line, clip.Rect{Max: gtx.Constraints.Min}.Op())
					return layout.Dimensions{Size: gtx.Constraints.Min}
				}),
				layout.Rigid(gap(6)),
				layout.Rigid(kit.Facts(sharedTheme, p.facts)),
			)
		})
	}
	side := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(buy)}
		for _, card := range []layout.Widget{p.thanks, p.credits} {
			if card != nil {
				children = append(children, layout.Rigid(gap(16)), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return panel(gtx, card) }))
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	rows := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return a.productHead(gtx, p) },
		func(gtx layout.Context) layout.Dimensions {
			if !wide {
				if p.pictures > 0 {
					return column(slices.Insert(slices.Clone(left), 1, layout.Widget(side)))(gtx)
				}
				return column(append([]layout.Widget{side}, left...))(gtx)
			}
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, column(left)),
				layout.Rigid(layout.Spacer{Width: 24}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(buyWidth), gtx.Dp(buyWidth)
					return side(gtx)
				}),
			)
		},
	}
	for _, s := range p.more {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions { return a.section(gtx, s, 0, 0) })
	}
	return a.scrollList(gtx, p.list, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		full := gtx.Constraints.Max.X
		width := min(full, gtx.Dp(productWidth))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
		defer op.Offset(image.Pt((full-width)/2, 0)).Push(gtx.Ops).Pop()
		dims := layout.Inset{Bottom: 26}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return a.staggerReveal(gtx, p.start, i, 0, 14, 280*time.Millisecond, 45*time.Millisecond, rows[i])
		})
		dims.Size.X = full
		return dims
	})
}

// productHead is the way back, the name, who made it and what it is.
func (a *App) productHead(gtx layout.Context, p product) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			where := label(a.theme, 12, a.currentSheetMeta().where, colors.subtle)
			where.MaxLines = 1
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(small(p.back, i18n.T("← Back"), false)),
				layout.Rigid(layout.Spacer{Width: 14}.Layout),
				layout.Flexed(1, where.Layout),
			)
		}),
		layout.Rigid(layout.Spacer{Height: 18}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if p.icon == nil {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: 18}.Layout(gtx, p.icon)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					name := heading(a.theme, 34, p.name, colors.bright)
					name.MaxLines = 2
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(name.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if strings.TrimSpace(p.summary) == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Top: 6}.Layout(gtx, label(a.theme, 15, p.summary, colors.subtle).Layout)
						}),
						layout.Rigid(layout.Spacer{Height: 10}.Layout),
						layout.Rigid(p.maker),
					)
				}),
			)
		}),
	)
}

// gallery is a picture on its plate and a strip of the others.
func (a *App) gallery(gtx layout.Context, p product) layout.Dimensions {
	a.galleryCount = p.pictures
	a.galleryIndex = max(0, min(a.galleryIndex, p.pictures-1))
	if a.galleryPrevious.Clicked(gtx) {
		a.setGalleryIndex(a.galleryIndex-1, p.pictures, gtx.Now)
	}
	if a.galleryNext.Clicked(gtx) {
		a.setGalleryIndex(a.galleryIndex+1, p.pictures, gtx.Now)
	}
	l := &a.lightbox
	l.of = p
	if open := l.plate.Clicked(gtx); l.enlarge.Clicked(gtx) || open {
		l.open = true
		gtx.Execute(op.InvalidateCmd{})
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.X*9/16)
	draw := func(i int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			if art, ok := a.shownPicture(gtx, p, max(0, min(i, p.pictures-1))); ok {
				containPicture(gtx, size, art, enlargedOnPage)
			}
			return layout.Dimensions{Size: size}
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(size)
			return mediaSurface(gtx, colors.surface, cardEdge(), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(size)
				fill(gtx, colors.surface2)
				l.plate.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					semantic.DescriptionOp(i18n.Tf("Picture %d of %d of %s", a.galleryIndex+1, p.pictures, p.name)).Add(gtx.Ops)
					pointer.CursorPointer.Add(gtx.Ops)
					a.gallerySlide(gtx, draw(a.galleryFrom), draw(a.galleryIndex))
					return layout.Dimensions{Size: size}
				})
				a.plateButton(gtx, image.Pt(size.X-gtx.Dp(52), gtx.Dp(12)), &l.enlarge, kit.IconIn(sharedTheme, iconEnlarge), i18n.T("See it large"))
				if p.pictures > 1 {
					a.galleryArrow(gtx, size, &a.galleryPrevious, "collapse", i18n.T("Previous picture"), false)
					a.galleryArrow(gtx, size, &a.galleryNext, "expand", i18n.T("Next picture"), true)
				}
				return layout.Dimensions{Size: size}
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if p.pictures < 2 {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.galleryStrip(gtx, p) })
		}),
	)
}

func (a *App) galleryArrow(gtx layout.Context, size image.Point, click *kit.Click, icon, name string, right bool) {
	side, x := gtx.Dp(40), gtx.Dp(12)
	if right {
		x = size.X - side - x
	}
	a.plateButton(gtx, image.Pt(x, (size.Y-side)/2), click, iconFor(icon, false), name)
}

func (a *App) galleryStrip(gtx layout.Context, p product) layout.Dimensions {
	tile := image.Pt(gtx.Dp(120), gtx.Dp(68))
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.Y = tile.Y
	return a.galleryList.Layout(gtx, p.pictures, func(gtx layout.Context, i int) layout.Dimensions {
		click := a.galleryThumbButton(p.id, i)
		if click.Clicked(gtx) {
			a.setGalleryIndex(i, p.pictures, gtx.Now)
			gtx.Execute(op.InvalidateCmd{})
		}
		return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.LabelOp(i18n.Tf("Show picture %d of %d", i+1, p.pictures)).Add(gtx.Ops)
				semantic.SelectedOp(i == a.galleryIndex).Add(gtx.Ops)
				corner := sharedTheme.Spec().Corner.Tile
				dims := surface(gtx, colors.surface2, color.NRGBA{}, corner, func(gtx layout.Context) layout.Dimensions {
					if art, ok := p.picture(i, true); ok {
						return fitPicture(gtx, tile, art)
					}
					return layout.Dimensions{Size: tile}
				})
				edge := choose(i == a.galleryIndex, colors.accent, choose(lit(gtx, click), colors.bright, colors.line))
				bounds := image.Rectangle{Max: dims.Size}
				kit.StrokePart(gtx, sharedTheme, bounds, corner, edge)
				if i == a.galleryIndex {
					kit.StrokePart(gtx, sharedTheme, bounds.Inset(max(1, gtx.Dp(1))), corner, edge)
				}
				return dims
			})
		})
	})
}

// wideButton is a button across its whole card.
func (a *App) wideButton(gtx layout.Context, plaque *kit.Plaque, text string, primary, enabled bool) layout.Dimensions {
	if !enabled {
		gtx = gtx.Disabled()
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return button(plaque, text, primary).Layout(gtx)
}

// jobNote is the place of the buttons while the page's item is being changed.
// One still waiting can be taken out of the queue here.
func (a *App) jobNote(gtx layout.Context, j *job) layout.Dimensions {
	children := []layout.FlexChild{
		layout.Rigid(heading(a.theme, 16, choose(j.state == jobWaiting, i18n.T("In the queue"), jobWord(j.verb)), colors.bright).Layout),
		layout.Rigid(layout.Spacer{Height: 4}.Layout),
		layout.Rigid(label(a.theme, 13, choose(a.jobText(j) == jobWord(j.verb), i18n.T("This can take a moment."), a.jobText(j)), colors.subtle).Layout),
		layout.Rigid(layout.Spacer{Height: 12}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.jobBar(gtx, j) }),
	}
	if j.state == jobWaiting {
		cancel := a.desktopPlaque("job-note:" + j.key)
		if cancel.Clicked(gtx) {
			a.dropJob(j)
			gtx.Execute(op.InvalidateCmd{})
		}
		children = append(children, layout.Rigid(layout.Spacer{Height: 12}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.wideButton(gtx, cancel, i18n.T("Cancel"), false, true)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// desktopBuy is what can be done with a desktop item.
func (a *App) desktopBuy(gtx layout.Context, e desktopcatalog.Entry) layout.Dimensions {
	if j := a.activeJob(e.ID()); j != nil {
		return a.jobNote(gtx, j)
	}
	state := a.desktopAction(e)
	if e.Category == "bundle" {
		state = a.bundleAction(e, state)
	}
	if state.enabled && a.desktopInstallButton.Clicked(gtx) {
		if state.verb == "apply" {
			a.applyDesktop(e)
		} else {
			a.getDesktop(e)
		}
	}
	if state.removeEnabled && a.desktopRemoveButton.Clicked(gtx) {
		a.removeDesktop(e)
	}
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return a.wideButton(gtx, &a.desktopInstallButton, state.action, true, state.enabled)
	})}
	if state.showRemove {
		children = append(children, layout.Rigid(layout.Spacer{Height: 8}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.wideButton(gtx, &a.desktopRemoveButton, i18n.T("Remove"), false, state.removeEnabled)
		}))
	}
	if j := a.jobFor(e.ID()); j != nil && j.state == jobFailed {
		children = append(children, layout.Rigid(layout.Spacer{Height: 12}.Layout), layout.Rigid(label(a.theme, 13, a.jobText(j)+". "+errorText(j.err), colors.bad).Layout))
	}
	children = append(children, layout.Rigid(layout.Spacer{Height: 12}.Layout), layout.Rigid(label(a.theme, 13, state.message, colors.subtle).Layout))
	if !a.teamItem(e) {
		children = append(children, layout.Rigid(layout.Spacer{Height: 12}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.outsideNote(gtx, i18n.T("Community submission"))
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (a *App) outsideNote(gtx layout.Context, text string) layout.Dimensions {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(18), gtx.Dp(18)))
			return kit.IconIn(sharedTheme, iconOutside).Layout(gtx, colors.gold)
		}),
		layout.Rigid(layout.Spacer{Width: 8}.Layout),
		layout.Flexed(1, label(a.theme, 13, text, colors.bright).Layout),
	)
}

func (a *App) desktopDetail(gtx layout.Context, e desktopcatalog.Entry) layout.Dimensions {
	if a.desktopBack.Clicked(gtx) {
		a.desktopSelected = ""
		gtx.Execute(op.InvalidateCmd{})
		return layout.Dimensions{}
	}
	shown := a.pictured(e)
	p := product{
		id: desktopArtworkID(shown), name: e.Name, summary: e.Release.Summary, about: e.Release.Description,
		maker:    func(gtx layout.Context) layout.Dimensions { return a.productMaker(gtx, e) },
		pictures: len(shown.Artwork()),
		picture:  func(i int, small bool) (paint.ImageOp, bool) { return a.entryPicture(shown, i, small) },
		buy:      func(gtx layout.Context) layout.Dimensions { return a.desktopBuy(gtx, e) },
		facts:    a.desktopFacts(e),
		credits:  func(gtx layout.Context) layout.Dimensions { return a.desktopCredits(gtx, e) },
		thanks:   a.thanksCard(e),
		more:     a.desktopMore(gtx, e),
		back:     &a.desktopBack, list: &a.desktopDetailList, start: a.detailMotionStart,
	}
	if e.Category == "bundle" {
		p.choose = func(gtx layout.Context) layout.Dimensions { return a.bundleSection(gtx, e) }
		p.facts = append(p.facts, kit.Fact{Label: i18n.T("Set up by"), Value: "mise"})
	}
	return a.productPage(gtx, p)
}

// basedOn names the project an item was made from. Someone's own project, and
// what was made for the store itself, is not based on anything.
func basedOn(e desktopcatalog.Entry) string {
	u, err := url.Parse(e.Release.Upstream)
	if err != nil || u.Host == "" || e.Release.Origin == "ryoku-original" {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 {
		return u.Host
	}
	if owner := parts[0]; strings.EqualFold(owner, "ryoku-dev") || strings.EqualFold(owner, makerLogin(e)) {
		return ""
	}
	return i18n.Tf("%s by %s", parts[1], parts[0])
}

// thanksTo says whether an item's page thanks the project it was ported from.
func thanksTo(e desktopcatalog.Entry) bool {
	r := e.Release
	return e.Category == "subshells" && r.Origin == "upstream" && r.Upstream != "" && r.Author != ""
}

// projectName is the ported project's own name. A repository that is only
// called "shell" goes by the item's name.
func projectName(e desktopcatalog.Entry) string {
	u, err := url.Parse(e.Release.Upstream)
	if err != nil {
		return e.Release.Name
	}
	switch name := path.Base(u.Path); strings.ToLower(name) {
	case "", ".", "/", "shell", "dots", "dotfiles":
		return e.Release.Name
	default:
		return name
	}
}

// thanksCard thanks the makers a port is built on. On an original it is the
// author's own support page, if they gave one. The address is written out, and
// only a press opens it.
func (a *App) thanksCard(e desktopcatalog.Entry) layout.Widget {
	title, text, address, action, to := "", "", "", "", ""
	switch r := e.Release; {
	case thanksTo(e):
		title = i18n.T("Thank the makers")
		text = i18n.Tf("This shell is built on %s by %s. If you like it, please support and thank them.", projectName(e), r.Author)
		action, to = i18n.T("See the original  ↗"), r.Upstream
	case e.Category == "subshells" && r.Origin == "ryoku-original" && r.Support != "":
		title = i18n.Tf("Support %s", r.Author)
		text = i18n.T("If you like this shell, you can support its author. This page opens in your browser:")
		address, action, to = r.Support, i18n.T("Open their page  ↗"), r.Support
	default:
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		click := a.desktopPlaque("thanks:" + e.ID())
		if click.Clicked(gtx) {
			openLink(to)
		}
		children := []layout.FlexChild{
			layout.Rigid(heading(a.theme, 16, title, colors.bright).Layout),
			layout.Rigid(layout.Spacer{Height: 8}.Layout),
			layout.Rigid(label(a.theme, 13, text, colors.subtle).Layout),
		}
		if address != "" {
			children = append(children, layout.Rigid(layout.Spacer{Height: 8}.Layout), layout.Rigid(label(a.theme, 13, address, colors.bright).Layout))
		}
		children = append(children, layout.Rigid(layout.Spacer{Height: 12}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.wideButton(gtx, click, action, false, true)
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

// desktopCredits is who made an item, what it is based on and its licence.
func (a *App) desktopCredits(gtx layout.Context, e desktopcatalog.Entry) layout.Dimensions {
	r := e.Release
	children := []layout.FlexChild{layout.Rigid(heading(a.theme, 16, i18n.T("Credits"), colors.bright).Layout)}
	say := func(text string, ink color.NRGBA) {
		children = append(children, layout.Rigid(layout.Spacer{Height: 8}.Layout), layout.Rigid(label(a.theme, 13, text, ink).Layout))
	}
	link := func(id, text, to string) {
		click := a.desktopPlaque("credit:" + id + ":" + e.ID())
		if click.Clicked(gtx) {
			openLink(to)
		}
		children = append(children, layout.Rigid(layout.Spacer{Height: 10}.Layout), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.wideButton(gtx, click, text, false, true)
		}))
	}
	made := i18n.T("Made by %s")
	if r.Origin == "ryoku-original" {
		made = i18n.T("Made for Ryoku by %s")
	}
	if from := basedOn(e); from != "" {
		say(i18n.Tf("Based on %s", from), colors.bright)
	}
	if r.Author != "" {
		say(fmt.Sprintf(made, r.Author), colors.bright)
	}
	if r.Origin == "upstream" && a.teamItem(e) {
		say(i18n.T("Maintained by the Ryoku team"), colors.subtle)
	}
	if r.License != "" {
		say(i18n.Tf("Licence: %s", r.License), colors.subtle)
	}
	if r.Upstream != "" && !thanksTo(e) {
		link("original", choose(basedOn(e) == "", i18n.T("See the project  ↗"), i18n.T("See the original  ↗")), r.Upstream)
	}
	if to := e.LicenseURL(); to != "" {
		link("licence", i18n.T("Read the licence  ↗"), to)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (a *App) productMaker(gtx layout.Context, e desktopcatalog.Entry) layout.Dimensions {
	byline := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
		return a.makerLine(gtx, "page:"+e.ID(), e, colors.bright)
	}}
	if e.Release.Unstable {
		byline = append(byline, func(gtx layout.Context) layout.Dimensions { return a.unstableBadge(gtx, e) })
	}
	if originLabel(e) != "" {
		byline = append(byline, func(gtx layout.Context) layout.Dimensions { return a.originBadge(gtx, e) })
	}
	if e.Release.Origin != "upstream" && a.teamItem(e) {
		byline = append(byline, func(gtx layout.Context) layout.Dimensions { return a.teamBadge(gtx, false) })
	}
	return controlRow(gtx, byline)
}

// kindOf names one thing of a category: every plural among them only adds an s.
func kindOf(e desktopcatalog.Entry) string {
	switch e.Category {
	case "bundle":
		return i18n.T("Bundle")
	case "subshells":
		return i18n.T("Subshell")
	case "rice":
		return i18n.T("Rice")
	case "bar":
		return i18n.T("Bar")
	case "colorscheme":
		return i18n.T("Colour theme")
	case "launcher":
		return i18n.T("App launcher")
	case "desktopWidgets":
		return i18n.T("Widget")
	case "dock":
		return i18n.T("Dock")
	case "lockscreen":
		return i18n.T("Lock screen")
	case "settings":
		return i18n.T("Settings panel")
	case "notification":
		return i18n.T("Notification")
	case "preset":
		return i18n.T("Preset")
	case "wallpaperPicker":
		return i18n.T("Wallpaper picker")
	case "sidebar":
		return i18n.T("Sidebar")
	case "osd":
		return i18n.T("On-screen display")
	case "powerMenu":
		return i18n.T("Power menu")
	case "clipboard":
		return i18n.T("Clipboard panel")
	case "recording":
		return i18n.T("Recording panel")
	case "overview":
		return i18n.T("Overview")
	case "polkit":
		return i18n.T("Authentication")
	case "cheatsheet":
		return i18n.T("Keybind guide")
	}
	return strings.TrimSuffix(desktopViewLabel(desktopPrefix+e.Category), "s")
}

func (a *App) desktopFacts(e desktopcatalog.Entry) []kit.Fact {
	facts := []kit.Fact{{Label: i18n.T("Kind"), Value: kindOf(e)}, {Label: i18n.T("Version"), Value: e.Release.Version, Mono: engraved()}}
	if part, ok := e.Release.Parts[choose(e.Part == "", "desktop", e.Part)]; ok && part.Bytes > 0 {
		facts = append(facts, kit.Fact{Label: i18n.T("Size"), Value: megabytes(part.Bytes)})
	}
	if n := a.reportedInstalls(e); n != "" {
		facts = append(facts, kit.Fact{Label: i18n.T("Reported installs"), Value: n})
	}
	if at := acceptedAt(e.CreditID()); !at.IsZero() {
		facts = append(facts, kit.Fact{Label: i18n.T("In the store since"), Value: at.Format("2 January 2006")})
	}
	for _, r := range a.desktopReceipts {
		if r.Holds(e) {
			facts = append(facts, kit.Fact{Label: i18n.T("Installed"), Value: choose(r.Version == "", i18n.T("Yes"), r.Version), Mono: engraved() && r.Version != ""})
			break
		}
	}
	return facts
}

// partsOf are the parts of a desktop, without the one already on show.
func (a *App) partsOf(e desktopcatalog.Entry) []desktopcatalog.Entry {
	var out []desktopcatalog.Entry
	for _, part := range a.desktopEntries {
		if part.Part != "" && part.Release.ID == e.Release.ID && part.ProductCategory() == e.ProductCategory() && part.ID() != e.ID() {
			out = append(out, part)
		}
	}
	return out
}

func (a *App) desktopMore(gtx layout.Context, e desktopcatalog.Entry) []discoverSection {
	var out []discoverSection
	parts := a.partsOf(e)
	if whole, ok := a.wholeOf(e); !e.Whole() && ok {
		parts = append([]desktopcatalog.Entry{whole}, parts...)
	}
	if len(parts) > 0 {
		out = append(out, discoverSection{id: "parts", title: choose(e.Part == "", i18n.T("What is inside"), i18n.Tf("Also in %s", e.Release.Name)), build: func(gtx layout.Context) layout.Dimensions {
			cols := max(1, min(4, gtx.Constraints.Max.X/gtx.Dp(280)))
			return cellGrid(gtx, cols, len(parts), func(gtx layout.Context, i int) layout.Dimensions { return a.partTile(gtx, parts[i]) })
		}})
	}
	cols := tileColumns(gtx)
	shown := func(other desktopcatalog.Entry) bool {
		return other.Release.ID == e.Release.ID || !other.Whole() && e.Whole()
	}
	login, linked := a.maker(e)
	if linked {
		made := slices.DeleteFunc(arrange(desktopcatalog.BrowseFilter(a.desktopEntries, "", ""), login, orderNewest), func(other desktopcatalog.Entry) bool { return !other.Whole() || shown(other) })
		if len(made) > 0 {
			out = append(out, discoverSection{id: "maker", title: i18n.Tf("More by %s", login), build: a.cards(made[:min(cols, len(made))]), all: i18n.Tf("See all by %s", login), open: func() { a.openCreator(login) }})
		}
	}
	kin := slices.DeleteFunc(arrange(desktopcatalog.BrowseFilter(a.desktopEntries, e.Category, ""), "", orderNewest), func(other desktopcatalog.Entry) bool {
		return shown(other) || linked && makerName(other) == login
	})
	if len(kin) > 0 {
		title := desktopViewLabel(desktopPrefix + e.Category)
		out = append(out, discoverSection{id: "kin", title: i18n.Tf("More %s", lowerFirst(title)), build: a.cards(kin[:min(cols, len(kin))]), all: i18n.Tf("See all %s", strings.ToLower(title)), open: func() { a.navigate(desktopPrefix + e.Category) }})
	}
	return out
}

func (a *App) wholeOf(e desktopcatalog.Entry) (desktopcatalog.Entry, bool) {
	a.countEntries()
	whole, ok := a.wholeEntries[e.ProductCategory()+"/"+e.Release.ID]
	return whole, ok
}

// partTile is one part of a desktop in its page's list.
func (a *App) partTile(gtx layout.Context, part desktopcatalog.Entry) layout.Dimensions {
	click := a.desktopClickable("part:" + part.ID())
	if click.Clicked(gtx) {
		a.openDesktopEntry(part, gtx.Now)
		gtx.Execute(op.InvalidateCmd{})
	}
	kind := choose(part.Part == "", i18n.T("The whole desktop"), kindOf(part))
	if a.desktopEntryInstalled(part) {
		kind += "  ·  " + i18n.T("Installed")
	}
	if j := a.activeJob(part.ID()); j != nil {
		kind = a.jobText(j)
	}
	border := litEdge(gtx, click)
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp(part.Name + ", " + kind).Add(gtx.Ops)
		return a.hoverLift(gtx, "part:"+part.ID(), click, func(gtx layout.Context) layout.Dimensions {
			return mediaSurface(gtx, colors.surface, border, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(22), gtx.Dp(22)))
							return navIcon(gtx, desktopPrefix+part.Category, colors.accent)
						}),
						layout.Rigid(layout.Spacer{Width: 14}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							name, what := mediumLabel(a.theme, 14, part.Name, colors.bright), label(a.theme, 12, kind, colors.subtle)
							name.MaxLines, what.MaxLines = 1, 1
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(name.Layout), layout.Rigid(layout.Spacer{Height: 2}.Layout), layout.Rigid(what.Layout))
						}),
					)
				})
			})
		})
	})
}
