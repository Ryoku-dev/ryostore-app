package ui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/i18n"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
)

func gpkJob(name string, err error, output string) *job {
	return &job{key: "gpk:pacman/" + name, name: name, verb: "install", lane: laneSystem, state: jobFailed, err: err, output: output}
}

func TestFailureSentences(t *testing.T) {
	rows := []struct {
		what  string
		job   *job
		want  string
		quiet bool
		shown bool
	}{
		{"row 1 auth agent",
			gpkJob("htop", errors.New("Error creating textual authentication agent: Authentication agent for this session is not running"), ""),
			"Ryoku's password window is not running, so nobody could be asked. Log out and in again, then try once more.", false, true},
		{"row 2 dismissed",
			gpkJob("htop", errors.New("org.freedesktop.PolicyKit.Error.Failed: peer-vanished: Request dismissed"), ""),
			"You closed the password window. Nothing was changed.", true, true},
		{"row 2 after build dep installed",
			gpkJob("yay", errors.New("Request dismissed"), "==> Downloading yay PKGBUILD\ninstalling fakeroot (1.33-1)\n"),
			"You closed the password window, so yay was not installed. Parts it needs may already be on this computer.", true, true},
		{"row 2 makepkg lines changed nothing",
			gpkJob("yay", errors.New("Request dismissed"), "==> Making package: yay 12.4.2-1\n==> Installing missing dependencies...\n==> Removing existing $srcdir/ directory...\n"),
			"You closed the password window. Nothing was changed.", true, true},
		{"row 3 not authorized",
			gpkJob("htop", errors.New("Error executing command as another user: Not authorized\n\nThis incident has been reported."), ""),
			"The password was not accepted or the window was closed. Nothing was changed. Try again when you are ready.", false, true},
		{"row 3 after steps",
			gpkJob("yay", errors.New("Not authorized"), "(2/6) installing diffutils (3.10-1)\nError executing command as another user: Not authorized\n"),
			"The password was not accepted or the window was closed, so yay was not installed. Parts it needs may already be on this computer.", false, true},
		{"row 4 locked db",
			gpkJob("htop", errors.New("(pacman): exit status 6"), "error: failed to init transaction (unable to lock database)\nerror: could not lock database: File exists\n  if you're sure a package manager is not already\n  running, you can stop it and remove /var/lib/pacman/db.lck before trying again.\n"),
			"Another install or update is running. Let it finish, then try again.", false, true},
		{"row 5 stale list",
			gpkJob("htop", errors.New("(pacman): exit status 1"), "error: failed retrieving file 'core.db' from mirror.example : The requested URL returned error: 404\n"),
			"This computer's package list is out of date. Update your computer first, then try again.", false, true},
		{"404 KiB offline is row 6",
			gpkJob("htop", errors.New("(pacman): exit status 1"), "error: failed retrieving file 'core.db' from archlinux.org : Could not resolve host\n 404.00 KiB  0:00:00 ETA\nerror: failed to synchronize all databases (download library error)\n"),
			"The download failed. Check your internet connection, then try again.", false, true},
		{"row 5 beats row 6",
			gpkJob("htop", errors.New("(pacman): exit status 1"), ":: downloading core.db...\nerror: failed retrieving file 'core.db' from mirror.example : The requested URL returned error: 404\nerror: failed to synchronize all databases (download library error)\n"),
			"This computer's package list is out of date. Update your computer first, then try again.", false, true},
		{"row 6 offline",
			gpkJob("htop", errors.New("(curl): exit status 6"), "  % Total    % Received\nCould not resolve host: mirror.example\n"),
			"The download failed. Check your internet connection, then try again.", false, true},
		{"row 7 file exists",
			gpkJob("lib32", errors.New("(pacman): exit status 1"), "resolving dependencies...\nerror: failed to commit transaction (conflicting files)\nlib32: /usr/lib/lib32.so exists in filesystem\nErrors occurred, no packages were upgraded.\n"),
			"lib32 brings a file that is already on this computer, so nothing was installed.\nlib32: /usr/lib/lib32.so exists in filesystem", false, true},
		{"row 8 conflict",
			gpkJob("nvm", errors.New("(pacman): exit status 1"), "error: failed to prepare transaction (conflicting dependencies)\n:: nvm and nodejs are in conflict\n"),
			"nvm cannot be installed beside another package you have.\n:: nvm and nodejs are in conflict", false, true},
		{"row 9 remove",
			&job{key: "gpk:pacman/firefox", name: "firefox", verb: "remove", lane: laneSystem, state: jobFailed, err: errors.New("(pacman): exit status 1"), output: "error: failed to prepare transaction (could not satisfy dependencies)\n:: removing firefox breaks dependency 'firefox' required by firefox-i18n\n"},
			"Other programs need firefox, so it was not removed.\n:: removing firefox breaks dependency 'firefox' required by firefox-i18n", false, true},
		{"breaks dependency on install is row 8",
			gpkJob("foo", errors.New("(pacman): exit status 1"), "error: failed to prepare transaction (could not satisfy dependencies)\ninstalling foo (2.0-1) breaks dependency 'foo=1.0' required by bar\n"),
			"foo cannot be installed beside another package you have.\ninstalling foo (2.0-1) breaks dependency 'foo=1.0' required by bar", false, true},
		{"row 10 error line not Errors occurred",
			gpkJob("htop", errors.New("(pacman): exit status 1"), "resolving dependencies...\nerror: failed to prepare transaction\nErrors occurred, no packages were upgraded.\n"),
			"The package manager stopped with an error. Its last line was:\nerror: failed to prepare transaction", false, true},
		{"row 10 last line",
			gpkJob("htop", errors.New("(pacman): exit status 1"), "one thing\ntwo three\nThis incident has been reported.\n"),
			"The package manager stopped with an error. Its last line was:\ntwo three", false, true},
		{"row 10 error line first",
			gpkJob("nano", errors.New("exit status 14"), "[*] Downloading packages\nERROR: nano-7.2.1: failed to install\n[*] Cleaning up\n"),
			"The package manager stopped with an error. Its last line was:\nERROR: nano-7.2.1: failed to install", false, true},
		{"row 10 no output",
			gpkJob("htop", errors.New("(pacman): exit status 7"), ""),
			"The package manager stopped with an error. Its last line was:\n(pacman)", false, true},
		{"gpk not installed stays",
			gpkJob("htop", errors.New("GlazePKG (gpk) is not installed. Install it to manage tools from your package managers."), ""),
			"", false, false},
		{"canceled stays",
			gpkJob("htop", context.Canceled, ""), "", false, false},
		{"not-there sentence stays",
			gpkJob("htop", provider.NotInstalled("htop"), "(1/1) installing htop (1.0-1)\n"),
			"", false, false},
		{"desktop item keeps its own",
			&job{key: "desk:foo", name: "foo", verb: "install", entry: &desktopcatalog.Entry{Name: "foo"}, state: jobFailed, err: errors.New("(pacman): exit status 7")},
			"", false, false},
	}
	for _, r := range rows {
		got, quiet, shown := jobFailure(r.job)
		if got != r.want || quiet != r.quiet || shown != r.shown {
			t.Errorf("%s:\n got %q quiet=%v shown=%v\nwant %q quiet=%v shown=%v", r.what, got, quiet, shown, r.want, r.quiet, r.shown)
		}
		if shown {
			for _, bad := range []string{"exit status", "exit 127", "(pacman): exit", "db.lck", "incident has been reported"} {
				if strings.Contains(got, bad) {
					t.Errorf("%s: shown text holds %q: %q", r.what, bad, got)
				}
			}
		}
	}
}

func TestFailureNotThereStaysInAnyLanguage(t *testing.T) {
	key := "%s is not installed. The package manager finished without an error, but the package is not there."
	i18n.Table()[key] = "%s n'est pas installé."
	defer delete(i18n.Table(), key)
	j := gpkJob("htop", provider.NotInstalled("htop"), "(1/1) installing htop (1.0-1)\n")
	if !strings.Contains(j.err.Error(), "n'est pas installé") {
		t.Fatal("the catalog fake did not take, this proves nothing")
	}
	if _, _, shown := jobFailure(j); shown {
		t.Fatal("the plain not-there sentence was rewritten in another language")
	}
}

func TestDismissalIsNotAFailure(t *testing.T) {
	a := treeFixture(t)
	j := gpkJob("htop", nil, "")
	a.jobs = []*job{j}
	before := len(a.settings.actions)
	a.finishJob(jobResult{j, "", errors.New("org.freedesktop.PolicyKit.Error.Failed: peer-vanished: Request dismissed")}, time.Now())
	if j.state != jobFailed {
		t.Fatalf("state %v, want failed so Install can be pressed again", j.state)
	}
	if a.activeJob(j.key) != nil {
		t.Fatal("the closed job still holds its place")
	}
	if len(a.settings.actions) != before {
		t.Fatal("a dismissal raised a notice that says it failed, with a See why button")
	}
	if _, quiet, shown := jobFailure(j); !shown || !quiet {
		t.Fatalf("the row must show the quiet sentence, got shown=%v quiet=%v", shown, quiet)
	}
}
