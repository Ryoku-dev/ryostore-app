package ui

import (
	"context"
	"image"
	"strings"
	"sync"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
	"github.com/Ryoku-dev/ryostore-app/internal/team"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
)

var iconTeam, iconOutside = kit.Icon(symbols.VerifiedUser), kit.Icon(symbols.Warning)

// loadTeam starts from the saved names and asks GitHub again once a day.
func (a *App) loadTeam() {
	saved, fresh := team.Saved()
	a.team = saved
	if fresh {
		return
	}
	go func() {
		if members, err := team.Fetch(context.Background()); err == nil {
			a.mu.Lock()
			a.team = members
			a.mu.Unlock()
			a.redraw()
		}
	}()
}

var bundledTeam = team.Bundled()

func (a *App) onTeam(login string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.team == nil {
		return bundledTeam.Has(login)
	}
	return a.team.Has(login)
}

// The verified submission record and the official catalogue establish who maintains
// a release. A creator name on the internet cannot dismiss the install warning.
var bundledReleases = sync.OnceValue(func() map[string]desktopcatalog.Release {
	releases := map[string]desktopcatalog.Release{}
	entries, _ := desktopcatalog.Load()
	for _, e := range entries {
		if e.Whole() {
			releases[e.CreditID()] = e.Release
		}
	}
	return releases
})

func (a *App) teamItem(e desktopcatalog.Entry) bool {
	r := e.Release
	if r.StoreBase != "" && !storeorigin.IsOfficialURL(r.StoreBase) {
		// A mirror may reuse a known id for different content.
		local, ok := bundledReleases()[e.CreditID()]
		if !ok || local.ManifestSHA != r.ManifestSHA {
			return false
		}
		r = local
	}
	if (e.ProductCategory() == "subshells" || e.Category == "bundle") && r.Official {
		return true
	}
	if login := makerLogin(e); login != "" {
		return a.onTeam(login)
	}
	author := bundledReleases()[e.CreditID()].Author
	return author == "Ryoku Team" || a.onTeam(author)
}

func (a *App) teamApp(item model.Application) bool {
	return item.Ecosystem != nil && (!item.Ecosystem.Independent || a.onTeam(item.Developer))
}

// teamBadge marks what the Ryoku team made; short leaves the sign without its
// words, for a card.
func (a *App) teamBadge(gtx layout.Context, short bool) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	mark := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(15), gtx.Dp(15)))
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		semantic.LabelOp(i18n.T("Made by the Ryoku team")).Add(gtx.Ops)
		return kit.IconIn(sharedTheme, iconTeam).Layout(gtx, colors.accent)
	}
	if short {
		return mark(gtx)
	}
	return surface(gtx, blendColor(colors.surface, colors.accent, 0.14), withAlpha(colors.accent, 70), sharedTheme.Spec().Corner.Badge, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 3, Bottom: 3, Left: 6, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(mark), layout.Rigid(layout.Spacer{Width: 5}.Layout), layout.Rigid(label(a.theme, 12, i18n.T("Ryoku team"), colors.bright).Layout))
		})
	})
}

// question is a change that waits for a yes.
type question struct {
	title, body, action string
	danger              bool
	yes                 func()
}

func (a *App) ask(q question) {
	a.asked = q
	a.asking.Danger = q.danger
	a.asking.CancelText = i18n.T("Cancel")
	if translated() {
		a.asking.Dialog.Width = 560 // the title has two lines and no more
	}
	a.asking.Dialog.Open = true
	a.redraw()
}

func (a *App) questionLayer(gtx layout.Context) {
	if a.asking.Layout(gtx, sharedTheme, a.asked.title, a.asked.body, a.asked.action, "") && a.asked.yes != nil {
		yes := a.asked.yes
		a.asked.yes = nil
		yes()
	}
}

// getDesktop is every Get, Install and Update button. An item by someone
// outside the team is only installed after a warning; an update of one was
// already agreed to. A release only the unstable track has always asks, even
// from the team and even as an update, and keeps the community warning.
func (a *App) getDesktop(e desktopcatalog.Entry) {
	community := !a.teamItem(e) && a.cardAction(e) == cardGet
	if !community && !e.Release.Unstable {
		a.installDesktop(e)
		return
	}
	var lines []string
	if e.Release.Unstable {
		lines = append(lines, i18n.Tf("%s %s has not been marked stable yet. It is still being tested on Ryoku's unstable track and may break your desktop.", e.Name, e.Release.Version))
	}
	if community {
		by := i18n.T("This is a community submission.")
		if maker := makerName(e); maker != "" {
			by = i18n.Tf("%s is by %s.", e.Name, maker) + " " + by
		}
		lines = append(lines, by+" "+i18n.T("It will run on your desktop with the same access to your files as you have. Install it only if you trust who made it."))
	}
	title := i18n.Tf("Install %s?", e.Name)
	if e.Release.Unstable {
		title = i18n.Tf("Install an unstable version of %s?", e.Name)
	}
	a.ask(question{
		title:  title,
		body:   strings.Join(lines, "\n\n"),
		action: i18n.T("Install"),
		danger: e.Release.Unstable,
		yes:    func() { a.installDesktop(e) },
	})
}

// changeApp asks before an app is installed, updated or removed.
func (a *App) changeApp(item model.Application, variant int, op provider.Operation) {
	plan, err := a.service.Plan(item, a.selected, variant, op)
	if err != nil {
		a.noticeFailure(time.Now(), err.Error(), "", nil)
		return
	}
	a.ask(question{
		title:  operationQuestion(op, item.Name),
		body:   a.appQuestion(item, plan),
		action: operationTitle(op),
		danger: op == provider.Remove,
		yes:    func() { a.execute(item, plan) },
	})
}

func operationTitle(op provider.Operation) string {
	return map[provider.Operation]string{provider.Install: i18n.T("Install"), provider.Update: i18n.T("Update"), provider.Remove: i18n.T("Remove")}[op]
}

func operationQuestion(op provider.Operation, name string) string {
	switch op {
	case provider.Update:
		return i18n.Tf("Update %s?", name)
	case provider.Remove:
		return i18n.Tf("Remove %s?", name)
	}
	return i18n.Tf("Install %s?", name)
}

func sourceName(v model.Variant) string {
	switch {
	case catalog.CommunityVariant(v):
		return i18n.T("the project's own Nix flake")
	case v.Channel == "ryoku" || v.FlakeRef == catalog.HyperionAppsFlake:
		return i18n.T("Ryoku's own packages")
	case v.Kind == model.ProviderFlatpak:
		return "Flathub"
	case v.Kind == model.ProviderNixProfile || v.Kind == model.ProviderNixFlake:
		return "Nixpkgs"
	}
	return methodName(v.Kind)
}

func (a *App) appQuestion(item model.Application, plan provider.Plan) string {
	var lines []string
	switch plan.Operation {
	case provider.Install:
		switch {
		case !a.teamApp(item):
			lines = append(lines, i18n.Tf("The Ryoku team did not make or check %s. It comes from %s.", item.Name, sourceName(plan.Variant)))
		case item.Ecosystem.Independent:
			lines = append(lines, i18n.Tf("%s is %s's own project. %s is on the Ryoku team. It comes from %s.", item.Name, item.Developer, item.Developer, sourceName(plan.Variant)))
		default:
			lines = append(lines, i18n.Tf("%s comes from %s.", item.Name, sourceName(plan.Variant)))
		}
		if text := preferredFallbackText(a.state.Data.PreferredProvider, plan.Variant.Kind); text != "" {
			lines = append(lines, text)
		}
	case provider.Update:
		lines = append(lines, i18n.Tf("The new version comes from %s.", sourceName(plan.Variant)))
	case provider.Remove:
		lines = append(lines, i18n.T("The app goes away. Files you made with it stay."))
	}
	if !catalog.CommunityVariant(plan.Variant) {
		lines = append(lines, plan.Warnings...)
	}
	return strings.Join(lines, "\n\n")
}

// getApp installs an app from its best source, or opens its page when there is
// something to choose or read first.
func (a *App) getApp(item model.Application) {
	variants, at := item.Variants[a.selected], a.preferredVariant(item)
	// while the store still looks, or Nix did not answer, it cannot tell a second copy from a
	// first one: the card sends the person to the page, which checks again and says so
	if at < 0 || at >= len(variants) || variants[at].Kind == model.ProviderNixConfig || variants[at].Channel == "ryoku" && (a.scanBusy || a.service.NixUnknown(item.ID)) || !a.methodAvailable(variants[at]) {
		a.openDetail(item)
		return
	}
	a.changeApp(item, at, provider.Install)
}
