package ui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
	"github.com/Ryoku-dev/ryostore-app/internal/service"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

func (a *App) management(gtx layout.Context, updatesOnly bool) layout.Dimensions {
	items := a.installed
	if updatesOnly {
		items = nil
		for _, update := range a.updates {
			items = append(items, update.Installed)
		}
	}
	items = a.visibleInstalled(items)
	var facts pageFacts
	var tiles []desktopcatalog.Entry
	if updatesOnly {
		tiles = a.desktopUpdates()
	} else {
		facts.controls = a.installedSwitch()
	}
	if a.softwareEnabled() {
		facts.controls = append(facts.controls, a.checkButton)
	}
	if len(items)+len(tiles) == 0 {
		if a.scanBusy {
			return a.headedEmpty(gtx, facts, i18n.T("Checking applications"), i18n.T("Reading installed sources without changing your packages."))
		}
		return a.headedEmpty(gtx, facts, choose(updatesOnly, i18n.T("Everything is up to date"), i18n.T("No apps installed from here")), choose(updatesOnly, i18n.T("New versions of what you installed appear here."), i18n.T("Apps you install from Ryostore appear here.")))
	}
	var unique []service.Installed
	seen := map[string]bool{}
	for _, entry := range items {
		if !seen[entry.App.ID] {
			seen[entry.App.ID] = true
			unique = append(unique, entry)
		}
	}
	if updatesOnly && len(unique)+len(tiles) > 1 {
		facts.controls = append([]layout.Widget{func(gtx layout.Context) layout.Dimensions { return a.updateAllButton(gtx, unique, tiles) }}, facts.controls...)
	}
	facts.count = plural(len(unique)+len(tiles), choose(updatesOnly, "update", "app"))
	cols := tileColumns(gtx)
	rows := (len(tiles) + cols - 1) / cols
	return a.headed(gtx, &a.list, facts, rows+len(unique), func(gtx layout.Context, index int) layout.Dimensions {
		if index < rows {
			return a.tileRow(gtx, tiles, cols, index*cols)
		}
		index -= rows
		return a.staggerReveal(gtx, a.motionStart, index, 0, 14, 260*time.Millisecond, 32*time.Millisecond, func(gtx layout.Context) layout.Dimensions {
			return a.managementRow(gtx, unique[index])
		})
	})
}

// updateAllButton lines up every update. Apps ask once, all together; what is
// edited by hand in a Nix configuration stays in the list.
func (a *App) updateAllButton(gtx layout.Context, apps []service.Installed, items []desktopcatalog.Entry) layout.Dimensions {
	plaque := a.managementControl("updates", "all")
	if plaque.Clicked(gtx) {
		var plans []provider.Plan
		var from []service.Installed
		for _, entry := range apps {
			if plan, err := a.service.Plan(entry.App, a.selected, entry.VariantIndex, provider.Update); err == nil && plan.Variant.Kind != model.ProviderNixConfig {
				plans, from = append(plans, plan), append(from, entry)
			}
		}
		all := func() {
			for _, e := range items {
				// an unstable release is updated on its own, after its warning,
				// and one whose downloads are paused would only fail
				if !e.Release.Unstable && !e.Release.DownloadPaused {
					a.installDesktop(e)
				}
			}
			for i, plan := range plans {
				a.execute(from[i].App, plan)
			}
		}
		if len(plans) == 0 {
			all()
		} else {
			names := make([]string, len(from))
			for i, entry := range from {
				names[i] = entry.App.Name
			}
			a.ask(question{title: i18n.T("Update everything?"), body: fmt.Sprintf(choose(len(items) > 0, i18n.T("This also updates %s. An app that is open may need to be opened again."), i18n.T("This updates %s. An app that is open may need to be opened again.")), strings.Join(names, ", ")), action: i18n.T("Update all"), yes: all})
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	return button(plaque, i18n.T("Update all"), true).Layout(gtx)
}

func (a *App) checkButton(gtx layout.Context) layout.Dimensions {
	if a.managementRefresh.Clicked(gtx) && !a.scanBusy {
		a.startScan(true)
	}
	return button(&a.managementRefresh, choose(a.scanBusy, i18n.T("Checking…"), i18n.T("Check for updates")), false).Layout(gtx)
}

func (a *App) managementControl(id, action string) *kit.Plaque {
	if a.managementButtons == nil {
		a.managementButtons = map[string]*kit.Plaque{}
	}
	key := id + ":" + action
	click := a.managementButtons[key]
	if click == nil {
		click = new(kit.Plaque)
		a.managementButtons[key] = click
	}
	return click
}

func (a *App) managementRow(gtx layout.Context, entry service.Installed) layout.Dimensions {
	item, index := entry.App, entry.VariantIndex
	variants := item.Variants[a.selected]
	if index < 0 || index >= len(variants) {
		return layout.Dimensions{}
	}
	variant := variants[index]
	manage := a.managementControl(item.ID, "manage")
	remove := a.managementControl(item.ID, "remove")
	open := a.managementControl(item.ID, "open")
	update := a.managementControl(item.ID, "update")
	if manage.Clicked(gtx) {
		a.openDetail(item)
	}
	if remove.Clicked(gtx) {
		a.manageApp(entry, provider.Remove)
	}
	var pendingUpdate *service.Installed
	for _, u := range a.updates {
		if u.App.ID == item.ID && a.installedSourceEnabled(u.Installed) {
			copy := u.Installed
			pendingUpdate = &copy
			break
		}
	}
	if update.Clicked(gtx) && pendingUpdate != nil {
		a.manageApp(*pendingUpdate, provider.Update)
	}
	command, canOpen := launchCommand(item, variant)
	if open.Clicked(gtx) && canOpen {
		a.launchApplication(item.Name, command)
	}
	return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return roundedBackground(gtx, colors.surface2, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				identity := func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.applicationIcon(gtx, item, 48) }), layout.Rigid(layout.Spacer{Width: unit.Dp(14)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(heading(a.theme, unit.Sp(16), item.Name, colors.bright).Layout),
								layout.Rigid(label(a.theme, unit.Sp(12), variantName(variant)+" · "+choose(pendingUpdate != nil, i18n.T("Update available"), i18n.T("Installed")), colors.subtle).Layout),
							)
						}),
					)
				}
				controls := func(gtx layout.Context) layout.Dimensions {
					if j := a.activeJob(item.ID); j != nil {
						return a.jobMark(gtx, j, 180)
					}
					children := []layout.FlexChild{}
					if canOpen {
						children = append(children, layout.Rigid(small(open, i18n.T("Open"), false)), layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout))
					}
					if pendingUpdate != nil {
						children = append(children, layout.Rigid(small(update, i18n.T("Update"), engraved())), layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout))
					}
					children = append(children, layout.Rigid(small(manage, i18n.T("Manage"), false)))
					if variant.Kind != model.ProviderNixConfig {
						children = append(children, layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout), layout.Rigid(small(remove, i18n.T("Remove"), false)))
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
				}
				if gtx.Constraints.Max.X < gtx.Dp(unit.Dp(800)) {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(identity), layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout), layout.Rigid(controls))
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, layout.Flexed(1, identity), layout.Rigid(controls))
			})
		})
	})
}

func (a *App) manageApp(entry service.Installed, op provider.Operation) {
	variants := entry.App.Variants[a.selected]
	if entry.VariantIndex < 0 || entry.VariantIndex >= len(variants) {
		return
	}
	if variants[entry.VariantIndex].Kind == model.ProviderNixConfig {
		a.openDetail(entry.App)
		a.variantSelection[entry.App.ID] = entry.VariantIndex
		a.showConfig = true
		return
	}
	a.changeApp(entry.App, entry.VariantIndex, op)
}

// xdgDataDirs are the system data folders of the desktop standard, for the sessions that leave
// XDG_DATA_DIRS unset, such as a compositor started without a display manager.
var xdgDataDirs = "/usr/local/share:/usr/share"

func launchCommand(item model.Application, variant model.Variant) ([]string, bool) {
	if variant.Blocked != "" {
		return nil, false
	}
	if variant.Kind == model.ProviderFlatpak {
		if path, err := exec.LookPath("flatpak"); err == nil && variant.Package != "" {
			return []string{path, "run", variant.Package}, true
		}
		return nil, false
	}
	gio, err := exec.LookPath("gio")
	if err != nil {
		return nil, false
	}
	home, _ := os.UserHomeDir()
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	// a session that names no system folders means the standard's, or an installed app has no Open
	dirs := os.Getenv("XDG_DATA_DIRS")
	if dirs == "" {
		dirs = xdgDataDirs
	}
	roots := []string{dataHome, filepath.Join(home, ".nix-profile", "share")}
	roots = append(roots, filepath.SplitList(dirs)...)
	ids := []string{item.ID, flatpakID(item), variant.Package, "ryostore-app-" + item.ID}
	if item.ID == "ryoku:ryoni" {
		ids = append(ids, "ryoku-ryoni")
	}
	if variant.Kind == model.ProviderNixFlake {
		ids = append([]string{"dev.ryoku.ryostore-app." + strings.TrimPrefix(item.ID, "ryoku:")}, ids...)
	}
	for _, root := range roots {
		if root == "" {
			continue
		}
		for _, id := range ids {
			if !safeDesktopID(id) {
				continue
			}
			path := filepath.Join(root, "applications", id+".desktop")
			if desktopApplication(path) {
				return []string{gio, "launch", path}, true
			}
		}
	}
	return nil, false
}

func safeDesktopID(value string) bool {
	if value == "" || strings.Contains(value, "..") {
		return false
	}
	for _, r := range value {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func desktopApplication(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() > 256<<10 {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	entry := false
	application, hasExec := false, false
	for _, line := range strings.Split(string(data), `
`) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			entry = line == "[Desktop Entry]"
			continue
		}
		if !entry {
			continue
		}
		if line == "Hidden=true" {
			return false
		}
		if line == "Type=Application" {
			application = true
		}
		if strings.HasPrefix(line, "Exec=") && strings.TrimSpace(strings.TrimPrefix(line, "Exec=")) != "" {
			hasExec = true
		}
	}
	return application && hasExec
}

func applicationCommand(args []string) *exec.Cmd {
	command := exec.Command(args[0], args[1:]...)
	// Ryostore's graphics libraries can conflict with the launched app's glibc.
	command.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		return strings.HasPrefix(entry, "LD_LIBRARY_PATH=")
	})
	return command
}

func (a *App) launchApplication(name string, args []string) {
	if len(args) == 0 {
		return
	}
	command := applicationCommand(args)
	if err := command.Start(); err != nil {
		a.status, a.statusBad = i18n.Tf("Could not open %s. Try your desktop launcher.", name), true
		return
	}
	a.status, a.statusBad = i18n.Tf("Launch requested for %s.", name), false
	go func() {
		if err := command.Wait(); err != nil {
			select {
			case a.launchErrors <- errors.New(i18n.Tf("Could not open %s. Try your desktop launcher.", name)):
			default:
			}
			if a.win != nil {
				a.win.Invalidate()
			}
		}
	}()
}
