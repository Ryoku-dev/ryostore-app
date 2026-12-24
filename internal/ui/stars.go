package ui

import (
	"cmp"
	"image"
	"strings"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/readme"
	"github.com/Ryoku-dev/ryostore-app/internal/stars"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
)

var iconStar = kit.Icon(symbols.StarFill)

// project is what GitHub says about the one behind a home page. A list that
// scrolls by asks nothing: only what stays on the screen is looked up.
func (a *App) project(gtx layout.Context, home string) (stars.Project, bool) {
	repo, ok := readme.ParseRepo(home)
	if !ok || repo.Host != "github.com" || a.stars == nil || !a.lingers(gtx, "stars:"+repo.URL()) {
		return stars.Project{}, false
	}
	return a.stars.Of(repo.Owner, repo.Name)
}

// starMark is a star and how many people gave the project one, or nothing.
func (a *App) starMark(gtx layout.Context, home string, size unit.Sp) layout.Dimensions {
	p, ok := a.project(gtx, home)
	if !ok || p.Stars == 0 {
		return layout.Dimensions{}
	}
	gtx.Constraints.Min = image.Point{}
	record := op.Record(gtx.Ops)
	d := layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			side := gtx.Sp(size + 2)
			gtx.Constraints = layout.Exact(image.Pt(side, side))
			return kit.IconIn(sharedTheme, iconStar).Layout(gtx, colors.accent)
		}),
		layout.Rigid(layout.Spacer{Width: 4}.Layout),
		layout.Rigid(monoLabel(a.theme, size, stars.Short(p.Stars), colors.bright).Layout),
	)
	call := record.Stop()
	defer clip.Rect{Max: d.Size}.Push(gtx.Ops).Pop() // its words are its own, not the card's
	semantic.DescriptionOp(plural(p.Stars, "star")).Add(gtx.Ops)
	call.Add(gtx.Ops)
	return d
}

// besides is a name on one line with marks after it, which a long name makes
// room for.
func besides(gtx layout.Context, name layout.Widget, marks ...layout.Widget) layout.Dimensions {
	shown := make([]layout.FlexChild, len(marks))
	for i, mark := range marks {
		shown[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			record := op.Record(gtx.Ops)
			d := mark(gtx)
			call := record.Stop()
			if d.Size.X == 0 {
				return layout.Dimensions{}
			}
			defer op.Offset(image.Pt(gtx.Dp(8), 0)).Push(gtx.Ops).Pop()
			call.Add(gtx.Ops)
			d.Size.X += gtx.Dp(8)
			return d
		})
	}
	room := gtx
	room.Constraints.Min = image.Point{}
	record := op.Record(gtx.Ops)
	d := layout.Flex{Alignment: layout.Middle}.Layout(room, shown...)
	call := record.Stop()
	gtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-d.Size.X)
	gtx.Constraints.Min = image.Point{}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(name), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		call.Add(gtx.Ops)
		return d
	}))
}

// appHome is where an app's project lives: its repository when that is known,
// else its website.
func (a *App) appHome(item model.Application) string {
	data, _ := a.metadataFor(item.ID)
	tracker := data.Links["bugtracker"]
	if repo, ok := readme.ParseRepo(tracker); !ok || strings.EqualFold(repo.Owner, "flathub") {
		tracker = "" // the packaging's own, not the project's
	} else {
		tracker = repo.URL()
	}
	for _, link := range []string{item.Homepage, data.Links["vcs_browser"], data.Links["homepage"], tracker} {
		if _, ok := readme.ParseRepo(link); ok {
			return link
		}
	}
	return cmp.Or(item.Homepage, data.Links["homepage"])
}

// starFacts are the rows about a project on its page.
func (a *App) starFacts(gtx layout.Context, home string) []kit.Fact {
	p, ok := a.project(gtx, home)
	if !ok {
		return nil
	}
	facts := []kit.Fact{{Label: i18n.T("GitHub stars"), Value: thousands(p.Stars), Mono: engraved()}}
	switch {
	case p.Archived:
		facts = append(facts, kit.Fact{Label: i18n.T("Project"), Value: i18n.T("Finished, its owner archived it")})
	case !p.Pushed.IsZero():
		facts = append(facts, kit.Fact{Label: i18n.T("Last change"), Value: ago(gtx.Now.Sub(p.Pushed))})
	}
	return facts
}

func ago(d time.Duration) string {
	switch days := int(d.Hours() / 24); {
	case days < 1:
		return i18n.T("Today")
	case days < 60:
		return count(days, i18n.T("1 day ago"), i18n.T("%d days ago"))
	case days < 730:
		return count(days/30, i18n.T("1 month ago"), i18n.T("%d months ago"))
	default:
		return count(days/365, i18n.T("1 year ago"), i18n.T("%d years ago"))
	}
}
