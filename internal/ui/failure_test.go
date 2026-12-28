package ui

import (
	"context"
	"errors"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/i18n"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

func gpkJob(name string, err error, output string) *job {
	return &job{key: "gpk:pacman/" + name, name: name, verb: "install", lane: laneSystem, state: jobFailed, err: err, output: output}
}

// The logs are the real output, so every row is read the way a computer wrote it.

// aurNoConnection is gpk's own words for a lookup that never opened a socket.
const aurNoConnection = `couldn't reach aur: Get "https://aur.archlinux.org/rpc/v5/search/foo?by=name-desc": dial tcp: lookup aur.archlinux.org: Temporary failure in name resolution (check your connection)`

// lostPackage is what the same words say about a package that is simply not there.
const lostPackage = "couldn't reach pacman: exit status 1 (check your connection)"

// jp2aLog asks one server and is stopped by a file already on this computer.
const jp2aLog = `:: Retrieving packages...
 jp2a-1.3.3-1-x86_64 downloading...
error: failed retrieving file 'jp2a-1.3.3-1-x86_64.pkg.tar.zst' from geo.mirror.pkgbuild.com : The requested URL returned error: 404
checking keyring...
checking package integrity...
loading package files...
checking for file conflicts...
error: failed to commit transaction (conflicting files)
jp2a: /usr/bin/jp2a exists in filesystem
Errors occurred, no packages were upgraded.
`

// staleGamesLog is the list on this computer being old: every server says 404.
const staleGamesLog = `error: failed retrieving file 'bsd-games-3.3-3-x86_64.pkg.tar.zst' from geo.mirror.pkgbuild.com : The requested URL returned error: 404
error: failed retrieving file 'bsd-games-3.3-3-x86_64.pkg.tar.zst' from geo.mirror.pkgbuild.com : The requested URL returned error: 404
warning: failed to retrieve some files
error: failed to commit transaction (failed to retrieve some files)
Errors occurred, no packages were upgraded.
`

// noConnectionLog is a server whose name nothing could resolve.
const noConnectionLog = `error: failed retrieving file 'bsd-games-3.3-3-x86_64.pkg.tar.zst' from nowhere.invalid : Could not resolve host: nowhere.invalid
warning: fatal error from nowhere.invalid, skipping for the remainder of this transaction
warning: failed to retrieve some files
error: failed to commit transaction (invalid url for server)
Errors occurred, no packages were upgraded.
`

// halfLostLog is one server that dropped the file and one that could not be reached.
const halfLostLog = `error: failed retrieving file 'bsd-games-3.3-3-x86_64.pkg.tar.zst' from geo.mirror.pkgbuild.com : The requested URL returned error: 404
error: failed retrieving file 'bsd-games-3.3-3-x86_64.pkg.tar.zst' from nowhere.invalid : Could not resolve host: nowhere.invalid
warning: failed to retrieve some files
error: failed to commit transaction (failed to retrieve some files)
Errors occurred, no packages were upgraded.
`

// noSpaceLog is a 404 that proved nothing, then a disk that ran out.
const noSpaceLog = `error: failed retrieving file 'jp2a-1.3.3-1-x86_64.pkg.tar.zst' from geo.mirror.pkgbuild.com : The requested URL returned error: 404
error: failed to commit transaction (not enough free disk space)
Errors occurred, no packages were upgraded.
`

// dismissedBuildLog is a password window closed to mark a part as a dependency, and
// the build went on after it.
const dismissedBuildLog = `(1/1) installing pipes.sh
Error executing command as another user: Request dismissed
==> Making package: bash-pipes 1.3.0-9
==> Starting build()...
==> ERROR: A failure occurred in build().
`

const (
	downloadLost = "The download failed. Check your internet connection, then try again."
	listStale    = "This computer's package list is out of date. Update your computer first, then try again."
	stoppedRow   = "The package manager stopped with an error. Its last line was:\n"
)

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
		{"row 2 dismissed in the middle of an update",
			&job{key: "gpk:dnf/firefox", name: "firefox", verb: "update", lane: laneSystem, state: jobFailed,
				err: errors.New("Request dismissed"), output: "(1/3) upgrading firefox-146.0.1-1.fc43.x86_64\n"},
			"You closed the password window, so firefox was not updated. Parts it needs may already be on this computer.", true, true},
		{"row 3 not accepted in the middle of an update",
			&job{key: "gpk:dnf/firefox", name: "firefox", verb: "update", lane: laneSystem, state: jobFailed,
				err: errors.New("Not authorized"), output: "(1/3) upgrading firefox-146.0.1-1.fc43.x86_64\nError executing command as another user: Not authorized\n"},
			"The password was not accepted or the window was closed, so firefox was not updated. Parts it needs may already be on this computer.", false, true},
		{"row 4 locked db",
			gpkJob("htop", errors.New("(pacman): exit status 6"), "error: failed to init transaction (unable to lock database)\nerror: could not lock database: File exists\n  if you're sure a package manager is not already\n  running, you can stop it and remove /var/lib/pacman/db.lck before trying again.\n"),
			"Another install or update is running. Let it finish, then try again.", false, true},
		{"row 1 aur without a connection",
			gpkJob("foo", errors.New(aurNoConnection), ""), downloadLost, false, true},
		{"aur that cannot reach pacman stays as it is",
			gpkJob("foo", errors.New(lostPackage), ""), stoppedRow + lostPackage, false, true},
		{"row 5 stale list", gpkJob("bsd-games", errors.New("(pacman): exit status 1"), staleGamesLog), listStale, false, true},
		{"row 6 no connection", gpkJob("bsd-games", errors.New("(pacman): exit status 1"), noConnectionLog), downloadLost, false, true},
		{"row 6 half the servers lost", gpkJob("bsd-games", errors.New("(pacman): exit status 1"), halfLostLog), downloadLost, false, true},
		{"row 10 a 404 alone proves nothing",
			gpkJob("htop", errors.New("(pacman): exit status 1"), "error: failed retrieving file 'core.db' from mirror.example : The requested URL returned error: 404\n"),
			stoppedRow + "error: failed retrieving file 'core.db' from mirror.example : The requested URL returned error: 404", false, true},
		{"row 10 a disk that ran out", gpkJob("jp2a", errors.New("(pacman): exit status 1"), noSpaceLog),
			stoppedRow + "error: failed to commit transaction (not enough free disk space)", false, true},
		{"row 10 the build went on after the host failed",
			gpkJob("bash-pipes", errors.New("(pacman): exit status 1"), "error: failed retrieving file 'x' from nowhere.invalid : Could not resolve host: nowhere.invalid\n==> Starting build()...\n==> ERROR: A failure occurred in build().\n"),
			stoppedRow + "==> ERROR: A failure occurred in build().", false, true},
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
			"lib32 brings a file that is already on this computer, so it was not installed.\nlib32: /usr/lib/lib32.so exists in filesystem", false, true},
		{"row 7 file exists, pacman's own log", gpkJob("jp2a", errors.New("(pacman): exit status 1"), jp2aLog),
			"jp2a brings a file that is already on this computer, so it was not installed.\njp2a: /usr/bin/jp2a exists in filesystem", false, true},
		{"row 7 update says updated",
			&job{key: "gpk:pacman/lib32", name: "lib32", verb: "update", lane: laneSystem, state: jobFailed, err: errors.New("(pacman): exit status 1"), output: "error: failed to commit transaction (conflicting files)\nlib32: /usr/lib/lib32.so exists in filesystem\nErrors occurred, no packages were upgraded.\n"},
			"lib32 brings a file that is already on this computer, so it was not updated.\nlib32: /usr/lib/lib32.so exists in filesystem", false, true},
		{"row 7 with a part installed first",
			gpkJob("jp2a", errors.New("(pacman): exit status 1"), "resolving dependencies...\n(1/2) installing libjpeg-turbo (3.1.1-1)\nerror: failed to commit transaction (conflicting files)\njp2a: /usr/bin/jp2a exists in filesystem\nErrors occurred, no packages were upgraded.\n"),
			"jp2a brings a file that is already on this computer, so it was not installed. Parts it needs may already be on this computer.\njp2a: /usr/bin/jp2a exists in filesystem", false, true},
		{"row 8 conflict",
			gpkJob("nvm", errors.New("(pacman): exit status 1"), "error: failed to prepare transaction (conflicting dependencies)\n:: nvm and nodejs are in conflict\n"),
			"nvm cannot be installed beside another package you have.\n:: nvm and nodejs are in conflict", false, true},
		{"row 9 remove",
			&job{key: "gpk:pacman/firefox", name: "firefox", verb: "remove", lane: laneSystem, state: jobFailed, err: errors.New("(pacman): exit status 1"), output: "error: failed to prepare transaction (could not satisfy dependencies)\n:: removing firefox breaks dependency 'firefox' required by firefox-i18n\n"},
			"Other programs need firefox, so it was not removed.\n:: removing firefox breaks dependency 'firefox' required by firefox-i18n", false, true},
		{"breaks dependency on install is row 8",
			gpkJob("foo", errors.New("(pacman): exit status 1"), "error: failed to prepare transaction (could not satisfy dependencies)\ninstalling foo (2.0-1) breaks dependency 'foo=1.0' required by bar\n"),
			"foo cannot be installed beside another package you have.\ninstalling foo (2.0-1) breaks dependency 'foo=1.0' required by bar", false, true},
		{"row 2 a window that did not stop the job",
			gpkJob("bash-pipes", errors.New("yay: exit status 1"), dismissedBuildLog),
			stoppedRow + "==> ERROR: A failure occurred in build().", false, true},
		{"row 2 a window named only in the error text",
			gpkJob("bash-pipes", errors.New("Error executing command as another user: Request dismissed"), "==> Making package: bash-pipes 1.3.0-9\n==> Starting build()...\n"),
			"You closed the password window. Nothing was changed.", true, true},
		{"row 2 makepkg's dependency error after the window",
			gpkJob("bash-pipes", errors.New("Request dismissed"), "==> Making package: bash-pipes 1.3.0-9\n==> Installing missing dependencies...\nError executing command as another user: Request dismissed\n==> ERROR: 'pacman' failed to install missing dependencies.\n"),
			"You closed the password window. Nothing was changed.", true, true},
		{"row 2 the install failed after the window",
			gpkJob("bash-pipes", errors.New("Request dismissed"), "==> Making package: bash-pipes 1.3.0-9\n(1/1) installing bash-pipes 1.3.0-9\nError executing command as another user: Request dismissed\n -> error installing: [/tmp/bash-pipes-1.3.0-9-any.pkg.tar.zst] - exit status 126\n"),
			"You closed the password window, so bash-pipes was not installed. Parts it needs may already be on this computer.", true, true},
		{"row 2 a part went in between two windows",
			gpkJob("bash-pipes", errors.New("Request dismissed"), "Error executing command as another user: Request dismissed\n(1/2) installing fakeroot (1.33-1)\nError executing command as another user: Request dismissed\n"),
			"You closed the password window, so bash-pipes was not installed. Parts it needs may already be on this computer.", true, true},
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
		{"a refused removal stands alone",
			&job{key: "gpk:dnf/gnupg2", name: "gnupg2", verb: "remove", lane: laneSystem, state: jobFailed, err: provider.NeedsOthers([]string{"dnf5-plugins"})},
			"", false, false},
		{"a refused removal stands alone beside its log",
			&job{key: "gpk:dnf/dnf", name: "dnf", verb: "remove", lane: laneSystem, state: jobFailed, err: provider.NeedsOthers([]string{"a", "b", "c", "d"}), output: "Needed by: a, b, c, d\n"},
			"", false, false},
		{"a refused check stands alone",
			&job{key: "gpk:dnf/dnf", name: "dnf", verb: "remove", lane: laneSystem, state: jobFailed, err: provider.UncheckedRemovalError{}},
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
		if shown && !strings.Contains(r.want, "exit ") {
			// a row that keeps the manager's words on purpose names them in want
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

// The check passed and gpk broke partway, so something did change: none of the
// STO-28 sentences belong here, nor any promise that nothing was touched.
func TestRemovalThatBrokeHalfwayPromisesNothing(t *testing.T) {
	j := &job{key: "gpk:dnf/gnupg2", name: "gnupg2", verb: "remove", lane: laneSystem, state: jobFailed,
		err:    errors.New("(gpk): exit status 1"),
		output: "Removing gnupg2-2.4.9-5.fc44.x86_64\nerror: cannot write the rpm database\n"}
	sentence, quiet, shown := jobFailure(j)
	if !shown || quiet {
		t.Fatalf("shown=%v quiet=%v sentence=%q", shown, quiet, sentence)
	}
	for _, claim := range []string{"nothing was removed", "was not removed", "could not check", "Nothing was changed"} {
		if strings.Contains(sentence, claim) {
			t.Fatalf("the page claims %q: %q", claim, sentence)
		}
	}
	want := "The package manager stopped with an error. Its last line was:\nerror: cannot write the rpm database"
	if sentence != want {
		t.Fatalf("got %q, want %q", sentence, want)
	}
}

// The refusal is what the Downloads page says, with every name when there are many.
func TestRefusalReadsWholeInDownloads(t *testing.T) {
	one := transactionError(provider.NeedsOthers([]string{"dnf5-plugins"}), "")
	if one != "Other programs need this one (dnf5-plugins), so it was not removed." {
		t.Fatalf("got %q", one)
	}
	four := transactionError(provider.NeedsOthers([]string{"a", "b", "c", "d"}), "Needed by: a, b, c, d\n")
	if !strings.HasPrefix(four, "Other programs need this one, so it was not removed.") || !strings.HasSuffix(four, "Needed by: a, b, c, d") {
		t.Fatalf("got %q", four)
	}
}

// The same refusal from an app's page, where the service asked dnf and got its answer
// before any step ran. The row shows the refusal: there is no manager line to quote.
func TestAPageRefusalShowsTheRefusal(t *testing.T) {
	plan := provider.Plan{
		AppID:     "store:gnupg2",
		AppName:   "GnuPG",
		Variant:   model.Variant{Kind: model.ProviderDNF, Package: "gnupg2"},
		Operation: provider.Remove,
	}
	names := []string{"dnf5-plugins", "koji", "python3-gpg", "python3-dnf"}
	j := &job{key: plan.AppID, name: "GnuPG", verb: "remove", lane: laneOf(plan), plan: &plan, state: jobFailed,
		err: provider.NeedsOthers(names), output: "Needed by: dnf5-plugins, koji, python3-gpg, python3-dnf\n"}
	if _, _, shown := jobFailure(j); shown {
		t.Fatal("a refusal written before any step ran must not be read as the manager's own stop")
	}
	detail := transactionError(j.err, j.output)
	if !strings.HasPrefix(detail, "Other programs need this one, so it was not removed.") || !strings.Contains(detail, "Needed by: dnf5-plugins, koji, python3-gpg, python3-dnf") {
		t.Fatalf("got %q", detail)
	}
	if strings.Contains(detail, "The package manager stopped") {
		t.Fatalf("got %q", detail)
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

// waitedOn holds a job until the Store's own limit runs out.
func waitedOn(output string) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		<-ctx.Done()
		return output, ctx.Err()
	}
}

func TestTheStoresOwnLimitHasItsWords(t *testing.T) {
	old := jobLimit
	jobLimit = 20 * time.Millisecond
	defer func() { jobLimit = old }()
	stopped := "This took longer than 30 minutes, so the Store stopped waiting."
	for _, r := range []struct{ what, verb, output string }{
		{"install with output", "install", ":: Retrieving packages...\n jp2a-1.3.3-1-x86_64 downloading...\n"},
		{"install without output", "install", ""},
		{"remove with output", "remove", "(1/1) removing jp2a [####################] 100%\n"},
		{"remove without output", "remove", ""},
		{"a closed window in the log does not win", "install", "Error executing command as another user: Request dismissed\n"},
		{"a file in the way in the log does not win", "install", jp2aLog},
	} {
		a := treeFixture(t)
		j := &job{key: "gpk:pacman/jp2a", name: "jp2a", verb: r.verb, lane: laneSystem, run: waitedOn(r.output)}
		a.addJob(j)
		a.settle(t, j)
		if !errors.Is(j.err, errJobLimit) {
			t.Fatalf("%s: the error is %v, not the Store's own limit", r.what, j.err)
		}
		want := stopped
		if r.verb != "remove" {
			want += " Parts of it may already be on this computer."
		}
		if got, quiet, shown := jobFailure(j); got != want || shown != true || quiet != false {
			t.Errorf("%s:\n got %q quiet=%v shown=%v\nwant %q", r.what, got, quiet, shown, want)
		}
	}
}

// A limit inside a package manager is its own trouble, not the one the Store set.
func TestADeadlineFromDeeperDownIsNotTheStoresLimit(t *testing.T) {
	a := treeFixture(t)
	j := &job{key: "gpk:pacman/jp2a", name: "jp2a", verb: "install", lane: laneSystem,
		run: func(context.Context) (string, error) { return "", context.DeadlineExceeded }}
	a.addJob(j)
	a.settle(t, j)
	if errors.Is(j.err, errJobLimit) {
		t.Fatal("startJobs marked a deeper deadline as its own limit")
	}
	if got, _, shown := jobFailure(j); shown || strings.Contains(got, "30 minutes") {
		t.Errorf("got %q shown=%v, want this job to keep its own words", got, shown)
	}
}

// A desktop item is not a change the Store asked of a package manager, so its own
// words stand even when the Store stopped waiting for it.
func TestADesktopItemOverTheLimitKeepsItsWords(t *testing.T) {
	old := jobLimit
	jobLimit = 20 * time.Millisecond
	defer func() { jobLimit = old }()
	a := treeFixture(t)
	j := &job{key: "desktop:glasspane:install", name: "glasspane", verb: "install", lane: laneDesktop,
		entry: &desktopcatalog.Entry{Name: "glasspane"}, run: waitedOn("half a script ran")}
	a.addJob(j)
	a.settle(t, j)
	if errors.Is(j.err, errJobLimit) {
		t.Fatalf("startJobs marked a desktop item with its own limit: %v", j.err)
	}
	if !errors.Is(j.err, context.DeadlineExceeded) {
		t.Fatalf("the error is %v, want the deadline the run waited on", j.err)
	}
	if got, _, shown := jobFailure(j); shown || strings.Contains(got, "30 minutes") {
		t.Errorf("a desktop item was rewritten: %q shown=%v", got, shown)
	}
}

// A person reads the sentence, never the manager's words, on each of the three pages
// that show a failed change.
func TestFailureSentencesOnThePages(t *testing.T) {
	failed := func() *job {
		return &job{key: "gpk:pacman/jp2a", name: "jp2a", verb: "install", lane: laneSystem, state: jobFailed,
			err: errors.New("(pacman): exit status 1"), output: halfLostLog}
	}
	says := func(t *testing.T, name string, a *App) {
		t.Helper()
		w := newStoreWindow(a, image.Pt(1280, 2600))
		w.frames()
		said := w.labels()
		if !strings.Contains(said, downloadLost) {
			t.Errorf("%s: the page does not say the sentence, it said: %s", name, said)
		}
		for _, raw := range []string{"exit 1", "exit status 1", "failed retrieving file"} {
			if strings.Contains(said, raw) {
				t.Errorf("%s: the page shows the manager's words %q: %s", name, raw, said)
			}
		}
	}
	t.Run("Downloads", func(t *testing.T) {
		a := treeFixture(t)
		a.jobs = []*job{failed()}
		a.navigate(viewDownloads)
		says(t, "Downloads", a)
	})
	t.Run("app page", func(t *testing.T) {
		a := treeFixture(t)
		a.checking = map[string]bool{}
		a.state.Data.Sources = &state.SourceChoices{Apps: true, Flatpak: true}
		item, _ := a.catalog.App("blender")
		j := failed()
		j.key, j.name, j.app = item.ID, item.Name, &item
		j.plan = &provider.Plan{AppID: item.ID, Operation: provider.Install}
		a.jobs = []*job{j}
		a.navigate(viewBrowse)
		a.openDetail(item)
		says(t, "app page", a)
	})
	t.Run("tool page", func(t *testing.T) {
		a, w := toolsFixture(t)
		j := &job{key: "gpk:pacman/ripgrep", name: "ripgrep", verb: "install", lane: laneSystem,
			run: func(context.Context) (string, error) {
				return halfLostLog, errors.New("(pacman): exit status 1")
			}}
		a.addJob(j)
		a.settle(t, j)
		a.navigate(viewBrowse)
		a.openTool(&toolPage{name: "ripgrep", names: []string{"ripgrep"}})
		waitFor(t, w, downloadLost)
		for _, raw := range []string{"exit 1", "exit status 1", "failed retrieving file"} {
			if said := w.labels(); strings.Contains(said, raw) {
				t.Errorf("the tool page shows the manager's words %q: %s", raw, said)
			}
		}
	})
}
