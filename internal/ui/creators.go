package ui

import (
	"embed"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"sort"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/Ryoku-dev/ryomarket/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryomarket/internal/model"
)

const viewCreators = "creators"

type creatorProfile struct {
	name       string
	desktop    []desktopcatalog.Entry
	components []desktopcatalog.Entry
	apps       []model.Application
}

type submissionCredit struct {
	Login       string
	Repo        string
	PR          int
	SubmittedBy string
}

//go:embed submissions.json
var submissionJSON []byte

var submissionCredits = func() map[string]submissionCredit {
	var credits map[string]submissionCredit
	if err := json.Unmarshal(submissionJSON, &credits); err != nil {
		panic(err)
	}
	return credits
}()

//go:embed assets/creators/*.png
var creatorAvatarFiles embed.FS

var creatorAvatars = func() map[string]paint.ImageOp {
	avatars := make(map[string]paint.ImageOp)
	files, _ := creatorAvatarFiles.ReadDir("assets/creators")
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".png") {
			continue
		}
		f, err := creatorAvatarFiles.Open("assets/creators/" + file.Name())
		if err != nil {
			continue
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err == nil {
			avatars[creatorKey(strings.TrimSuffix(file.Name(), ".png"))] = paint.NewImageOp(img)
		}
	}
	return avatars
}()

func (a *App) creatorAvatar(gtx layout.Context, name string, side unit.Dp) layout.Dimensions {
	size := min(gtx.Dp(side), min(gtx.Constraints.Max.X, gtx.Constraints.Max.Y))
	if size <= 0 {
		return layout.Dimensions{}
	}
	gtx.Constraints = layout.Exact(image.Pt(size, size))
	return cutPanel(gtx, colors.surface2, withAlpha(colors.line, 120), min(side/8, 8), func(gtx layout.Context) layout.Dimensions {
		if avatar, ok := creatorAvatars[creatorKey(name)]; ok {
			return widget.Image{Src: avatar, Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
		}
		creatorMicrographics(gtx, gtx.Constraints.Max, name, colors.subtle)
		return layout.Center.Layout(gtx, monoMediumLabel(a.theme, 14, initials(name), colors.accent).Layout)
	})
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func creatorKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

func submissionFor(id string) (submissionCredit, bool) {
	if strings.HasPrefix(id, "desktop:") || strings.HasPrefix(id, "fastfetch:") {
		parts := strings.SplitN(id, ":", 3)
		id = strings.Join(parts[:2], ":")
	}
	credit, ok := submissionCredits[id]
	return credit, ok
}

func creatorCategoryVisible(category string) bool {
	switch category {
	case "colorscheme", "launcher", "desktopWidgets", "dock", "notification", "preset", "lockscreen", "wallpaperPicker", "sidebar", "osd", "clipboard", "overview":
		return false
	default:
		return true
	}
}

func creatorDirectory(entries []desktopcatalog.Entry, apps []model.Application) []creatorProfile {
	profiles := map[string]*creatorProfile{}
	get := func(name string) *creatorProfile {
		key := creatorKey(name)
		if profiles[key] == nil {
			profiles[key] = &creatorProfile{name: name}
		}
		return profiles[key]
	}
	for _, e := range entries {
		if !creatorCategoryVisible(e.Category) {
			continue
		}
		if credit, ok := submissionFor(e.CreditID()); ok {
			p := get(credit.Login)
			if e.Part != "" {
				p.components = append(p.components, e)
			} else {
				p.desktop = append(p.desktop, e)
			}
		}
	}
	for _, app := range apps {
		if credit, ok := submissionFor(app.ID); ok {
			p := get(credit.Login)
			p.apps = append(p.apps, app)
		}
	}
	out := make([]creatorProfile, 0, len(profiles))
	for _, p := range profiles {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		an, bn := len(a.desktop)+len(a.apps), len(b.desktop)+len(b.apps)
		if an != bn {
			return an > bn
		}
		return creatorKey(a.name) < creatorKey(b.name)
	})
	return out
}

func (a *App) creatorProfiles() []creatorProfile {
	var entries []desktopcatalog.Entry
	var apps []model.Application
	if a.sourceChoices().Customisations {
		entries = a.desktopEntries
	}
	if a.catalog != nil {
		apps = a.officialShowcaseApps()
	}
	return creatorDirectory(entries, apps)
}

func (a *App) openCreator(name string) {
	a.navigate(viewCreators)
	a.creatorSelected = creatorKey(name)
	a.creatorName = name
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) creatorLink(gtx layout.Context, id, name string, ink color.NRGBA) layout.Dimensions {
	click := a.desktopClickable("creator-link:" + id + ":" + creatorKey(name))
	if click.Clicked(gtx) {
		a.openCreator(name)
		gtx.Execute(op.InvalidateCmd{})
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp("View submissions by " + name).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		fg := ink
		if click.Hovered() || gtx.Focused(click) {
			fg = colors.accent
		}
		l := monoLabel(a.theme, 12, name, fg)
		l.MaxLines = 1
		d := l.Layout(gtx)
		if d.Size.X > 0 && d.Size.Y > 1 {
			paint.FillShape(gtx.Ops, withAlpha(fg, 180), clip.Rect(image.Rect(0, d.Size.Y-1, d.Size.X, d.Size.Y)).Op())
		}
		return d
	})
}

func (a *App) heroAttribution(gtx layout.Context, id, author, version string, ink color.NRGBA) layout.Dimensions {
	credit, ok := submissionFor(id)
	if !ok {
		text := author
		if strings.HasPrefix(id, "desktop:") || strings.HasPrefix(id, "fastfetch:") || strings.HasPrefix(id, "ryoku:") {
			text = "Imported catalogue"
		}
		if version != "" {
			if text != "" {
				text += "  ·  "
			}
			text += version
		}
		l := monoLabel(a.theme, 12, text, ink)
		l.MaxLines = 1
		return l.Layout(gtx)
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.creatorLink(gtx, id, credit.Login, ink)
		}),
		layout.Rigid(monoLabel(a.theme, 12, strings.TrimSpace("  ·  "+version), ink).Layout),
	)
}

// creatorCard is one contributor in the directory: a plate with the avatar
// filling its face, the name and tally beneath, and one deep cut on the foot
// corner. Cuts only; the design style turns them into its own corners.
func (a *App) creatorCard(gtx layout.Context, p creatorProfile) layout.Dimensions {
	key := creatorKey(p.name)
	click := a.desktopClickable("creator-directory:" + key)
	open := a.desktopClickable("creator-open:" + key)
	if click.Clicked(gtx) || open.Clicked(gtx) {
		a.openCreator(p.name)
		gtx.Execute(op.InvalidateCmd{})
	}
	hot := click.Hovered() || open.Hovered() || gtx.Focused(click) || gtx.Focused(open)
	border := withAlpha(colors.line, 160)
	if hot {
		border = colors.accent
	}
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.LabelOp("View submissions by " + p.name).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		return a.hoverLift(gtx, "creator:"+key, click, func(gtx layout.Context) layout.Dimensions {
			return cardSurface(gtx, colors.surface, border, 8, 8, 24, 8, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					face := gtx.Constraints.Max.X
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(face, face))
							return a.creatorAvatar(gtx, p.name, unit.Dp(float32(face)/max(gtx.Metric.PxPerDp, 1)))
						}),
						layout.Rigid(layout.Spacer{Height: 12}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := heading(a.theme, 15, p.name, colors.bright)
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
						layout.Rigid(layout.Spacer{Height: 4}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := monoLabel(a.theme, 11, fmt.Sprintf("%02d submissions", len(p.desktop)+len(p.apps)), colors.subtle)
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
						layout.Rigid(layout.Spacer{Height: 2}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := monoLabel(a.theme, 11, fmt.Sprintf("%s  ·  %d add-ons", plural(len(p.apps), "app"), len(p.desktop)), colors.dim)
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
						layout.Rigid(layout.Spacer{Height: 14}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.creatorActions(gtx, p, open)
						}),
					)
				})
			})
		})
	})
}

// creatorActions is the card's foot: the profile action and a small GitHub
// mark that opens the creator's page in the browser.
func (a *App) creatorActions(gtx layout.Context, p creatorProfile, open *widget.Clickable) layout.Dimensions {
	gh := a.desktopClickable("creator-github:" + creatorKey(p.name))
	if gh.Clicked(gtx) {
		openLink(creatorGitHubURL(p.name))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, button(a.theme, open, "View submissions", true).Layout),
		layout.Rigid(layout.Spacer{Width: 8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			side := gtx.Dp(38)
			gtx.Constraints = layout.Exact(image.Pt(side, side))
			return gh.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.LabelOp("Open " + p.name + " on GitHub").Add(gtx.Ops)
				pointer.CursorPointer.Add(gtx.Ops)
				ink, edge := colors.subtle, withAlpha(colors.line, 160)
				if gh.Hovered() || gtx.Focused(gh) {
					ink, edge = colors.accent, colors.accent
				}
				return cardSurface(gtx, color.NRGBA{}, edge, 8, 8, 8, 8, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(side, side))
					return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return navIcon(gtx, "github", ink)
					})
				})
			})
		}),
	)
}

func (a *App) creatorPage(gtx layout.Context) layout.Dimensions {
	a.creatorList.Axis = layout.Vertical
	profiles := a.creatorProfiles()
	query := strings.ToLower(strings.TrimSpace(a.query.Text()))
	if a.lastQuery != query {
		a.creatorList.Position = layout.Position{}
		a.lastQuery = query
	}
	var rows []layout.Widget
	if a.creatorSelected == "" {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return label(a.theme, 14, "Browse available submissions from Ryostore contributors.", colors.subtle).Layout(gtx)
		})
		cols := max(1, min(4, gtx.Constraints.Max.X/gtx.Dp(220)))
		var shown []creatorProfile
		for _, p := range profiles {
			if query == "" || strings.Contains(creatorKey(p.name), query) {
				shown = append(shown, p)
			}
		}
		for start := 0; start < len(shown); start += cols {
			batch := shown[start:min(start+cols, len(shown))]
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				children := make([]layout.FlexChild, 0, cols)
				for i := 0; i < cols; i++ {
					i := i
					children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if i >= len(batch) {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.creatorCard(gtx, batch[i]) })
					}))
				}
				return layout.Flex{Alignment: layout.Start}.Layout(gtx, children...)
			})
		}
		if len(rows) == 1 {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions { return a.empty(gtx, "No creators", "Try another name.") })
		}
	} else {
		p := creatorProfile{name: a.creatorName}
		for _, profile := range profiles {
			if creatorKey(profile.name) == a.creatorSelected {
				p = profile
				break
			}
		}
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			click := a.desktopClickable("creators:back")
			if click.Clicked(gtx) {
				a.navigate(viewCreators)
				gtx.Execute(op.InvalidateCmd{})
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(button(a.theme, click, "← All creators", false).Layout),
				layout.Rigid(layout.Spacer{Height: 14}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.creatorAvatar(gtx, p.name, 80) }),
						layout.Rigid(layout.Spacer{Width: 16}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(heading(a.theme, 30, p.name, colors.bright).Layout),
								layout.Rigid(layout.Spacer{Height: 6}.Layout),
								layout.Rigid(monoLabel(a.theme, 12, fmt.Sprintf("%d applications  ·  %d customisations", len(p.apps), len(p.desktop)), colors.subtle).Layout),
							)
						}),
					)
				}),
			)
		})
		var apps []model.Application
		for _, item := range p.apps {
			if query == "" || strings.Contains(item.SearchText(), query) {
				apps = append(apps, item)
			}
		}
		if len(apps) > 0 {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return a.ruledSectionHead(gtx, "Applications", fmt.Sprintf("%02d", len(apps)))
			})
			for _, item := range apps {
				item := item
				rows = append(rows, func(gtx layout.Context) layout.Dimensions { return a.discoveryTile(gtx, item, false) })
			}
		}

		entries := desktopcatalog.Filter(append(append([]desktopcatalog.Entry(nil), p.desktop...), p.components...), "", query)
		for _, category := range desktopcatalog.Categories {
			entries := desktopcatalog.Filter(entries, category.ID, "")
			if len(entries) > 0 {
				rows = append(rows, func(gtx layout.Context) layout.Dimensions {
					return a.ruledSectionHead(gtx, category.Label, fmt.Sprintf("%02d", len(entries)))
				})
				cols := max(1, min(3, gtx.Constraints.Max.X/gtx.Dp(270)))
				for start := 0; start < len(entries); start += cols {
					batch := entries[start:min(start+cols, len(entries))]
					rows = append(rows, func(gtx layout.Context) layout.Dimensions {
						children := make([]layout.FlexChild, 0, cols)
						for i := 0; i < cols; i++ {
							i := i
							children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								if i >= len(batch) {
									return layout.Dimensions{}
								}
								return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.desktopTile(gtx, batch[i]) })
							}))
						}
						return layout.Flex{}.Layout(gtx, children...)
					})
				}
			}
		}

		if len(entries) == 0 && len(apps) == 0 {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return a.empty(gtx, "No matching submissions", "Try a different search or enable the relevant source in Preferences.")
			})
		}
	}
	return a.creatorList.Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, rows[i])
	})
}
