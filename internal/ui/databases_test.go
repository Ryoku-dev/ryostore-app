package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/gpk"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

// gpk whose one manager answers from files: kept and fresh hold its lists, and
// fresh-fails makes the fresh scan give up.
func dbFixture(t *testing.T, source string) (*App, string) {
	t.Helper()
	a := storefrontFixture(t)
	a.state.Data.Sources = &state.SourceChoices{Tools: true}
	dir := t.TempDir()
	script := `#!/bin/sh
dir=$(dirname "$0")
case "$1" in
managers) echo '{"schema":1,"data":[{"name":"` + source + `","available":true}]}' ;;
list)
  case "$*" in
  *-no-cache*) [ -f "$dir/fresh-fails" ] && exit 1; cat "$dir/fresh" ;;
  *) cat "$dir/kept" ;;
  esac ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "gpk"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	fakePacman(t, dir)
	a.tools.client = &gpk.Client{Bin: filepath.Join(dir, "gpk")}
	return a, dir
}

func dbFile(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// dbFill puts the names in the database of one source alone; the other commands
// keep failing, so only that source is read whole.
func dbFill(t *testing.T, dir, source string, names ...string) {
	t.Helper()
	if len(names) == 0 {
		return
	}
	switch source {
	case "pacman":
		dbFile(t, dir, "db-native", strings.Join(names, "\n")+"\n")
	case "aur":
		dbFile(t, dir, "db-native", "filesystem\n") // -Qqn must end 0 for the AUR to count
		dbFile(t, dir, "db-foreign", strings.Join(names, "\n")+"\n")
	case "dnf":
		dbFile(t, dir, "db-rpm", strings.Join(names, "\n")+"\n")
	case "xbps":
		var lines []string
		for _, n := range names {
			lines = append(lines, "ii "+n+"-1.2_3  words")
		}
		dbFile(t, dir, "db-xbps", strings.Join(lines, "\n")+"\n")
	}
}

func dbList(t *testing.T, dir, file, source string, names ...string) {
	t.Helper()
	var items []string
	for _, n := range names {
		items = append(items, `{"name":"`+n+`","source":"`+source+`"}`)
	}
	dbFile(t, dir, file, `{"schema":1,"data":[`+strings.Join(items, ",")+`]}`)
}

// dbRow runs one scan with a search row standing on the page, and says what the
// row ended as in each place the answer is kept.
func dbRow(t *testing.T, source string, row gpk.Result, db, kept, fresh []string, freshFails bool) map[string]bool {
	t.Helper()
	a, dir := dbFixture(t, source)
	dbFill(t, dir, source, db...)
	dbList(t, dir, "kept", source, kept...)
	dbList(t, dir, "fresh", source, fresh...)
	if freshFails {
		dbFile(t, dir, "fresh-fails", "")
	}
	a.tools.answer = toolsAnswer{query: "x", found: gpk.Found{Results: []gpk.Result{row}}, n: 1}
	a.tools.page = &toolPage{found: []gpk.Result{row}}
	late := []gpk.Result{row} // an answer that was on its way
	installedAfter(t, a)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tools.settle(late)
	out := map[string]bool{}
	for where, rows := range map[string][]gpk.Result{"search": a.tools.answer.found.Results, "page": a.tools.page.found, "late": late} {
		out[where] = rows[0].Installed
	}
	return out
}

func everySource(t *testing.T, fn func(*testing.T, string)) {
	t.Helper()
	for _, source := range []string{"pacman", "aur", "dnf", "xbps"} {
		t.Run(source, func(t *testing.T) { fn(t, source) })
	}
}

// A dependency came in with a package the person asked for. gpk names only what
// was asked for by hand, so its lists never hold it and its row arrives unmarked.
func TestADependencyIsInstalled(t *testing.T) {
	everySource(t, func(t *testing.T, source string) {
		got := dbRow(t, source, gpk.Result{Name: "cairo", Source: source}, []string{"firefox", "cairo"}, nil, nil, false)
		for where, here := range got {
			if !here {
				t.Errorf("%s: cairo came in as a dependency and the %s row says it did not", source, where)
			}
		}
	})
}

// Installed in a terminal: gpk's kept list does not know it, and the fresh scan
// gives up all the same. The database is all there is to go by.
func TestInstalledOutsideTheStore(t *testing.T) {
	everySource(t, func(t *testing.T, source string) {
		got := dbRow(t, source, gpk.Result{Name: "htop", Source: source}, []string{"htop"}, nil, nil, true)
		for where, here := range got {
			if !here {
				t.Errorf("%s: htop came in outside the Store and the %s row says it did not", source, where)
			}
		}
	})
}

// Removed in a terminal while gpk's kept list still names it and its row came
// marked. The database says it is gone, and the database is believed.
func TestRemovedOutsideTheStore(t *testing.T) {
	everySource(t, func(t *testing.T, source string) {
		got := dbRow(t, source, gpk.Result{Name: "firefox", Source: source, Installed: true}, []string{"cairo"}, []string{"firefox"}, nil, true)
		for where, here := range got {
			if here {
				t.Errorf("%s: firefox is gone and the %s row still marks it", source, where)
			}
		}
	})
}

// The Store installed something and cairo came along: the row must not say Get
// until the Store is opened again. A failed install can leave its parts too.
func TestWhatCameAlongIsInstalled(t *testing.T) {
	for _, failed := range []error{nil, errors.New("exit status 1")} {
		a, dir := dbFixture(t, "pacman")
		dbFill(t, dir, "pacman", "firefox")
		dbList(t, dir, "kept", "pacman")
		dbList(t, dir, "fresh", "pacman")
		installedAfter(t, a)
		dbFill(t, dir, "pacman", "firefox", "gtk", "cairo")
		j := &job{key: "gpk:pacman/gtk", name: "gtk", verb: "install"}
		a.jobs = []*job{j}
		a.finishJob(jobResult{j, "", failed}, time.Now())
		if !installedAfter(t, a)["pacman/cairo"] {
			t.Errorf("cairo came along and is not marked, the install ended with %v", failed)
		}
	}
}

// A database that can be read no more is not believed any longer: gpk decides.
func TestAnUnreadableDatabaseIsNotBelieved(t *testing.T) {
	a, dir := dbFixture(t, "pacman")
	dbFill(t, dir, "pacman", "firefox")
	dbList(t, dir, "kept", "pacman", "firefox")
	dbList(t, dir, "fresh", "pacman", "firefox")
	installedAfter(t, a)
	if err := os.Remove(filepath.Join(dir, "db-native")); err != nil {
		t.Fatal(err)
	}
	a.tools.stale = true
	installedAfter(t, a)
	rows := []gpk.Result{{Name: "cairo", Source: "pacman", Installed: true}}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tools.settle(rows); !rows[0].Installed || !a.tools.installed["pacman/firefox"] {
		t.Errorf("cairo %v, firefox %v, want what gpk says", rows[0].Installed, a.tools.installed["pacman/firefox"])
	}
}

// npm has no database here, so gpk's kept and fresh lists still decide its rows.
func TestANpmPackageFollowsGpksOwnLists(t *testing.T) {
	if got := dbRow(t, "npm", gpk.Result{Name: "left-pad", Source: "npm"}, nil, nil, []string{"left-pad"}, false); !got["search"] || !got["page"] || !got["late"] {
		t.Errorf("installed outside: %+v", got)
	}
	if got := dbRow(t, "npm", gpk.Result{Name: "left-pad", Source: "npm", Installed: true}, nil, []string{"left-pad"}, nil, false); got["search"] || got["page"] || got["late"] {
		t.Errorf("removed outside: %+v", got)
	}
}

// The system's package of a name says nothing about the one from Nixpkgs: the
// Store's own record alone marks that row, whether the other was asked for by
// hand or came in as a dependency.
func TestASystemPackageLeavesNixpkgsMarkAlone(t *testing.T) {
	for _, here := range []bool{true, false} {
		tools := toolsState{
			installed: map[string]bool{"ffmpeg": here, "pacman/ffmpeg": here},
			whole:     map[string]bool{"pacman": true},
		}
		rows := []gpk.Result{
			{Name: "ffmpeg", Source: nixSource, Installed: true},
			{Name: "ffmpeg", Source: nixSource},
			{Name: "ffmpeg", Source: "pacman", Installed: !here},
			{Name: "ffmpeg", Source: "pip", Installed: true},
		}
		tools.settle(rows)
		if !rows[0].Installed || rows[1].Installed {
			t.Errorf("with the system's ffmpeg %v, Nixpkgs' marks became %v and %v", here, rows[0].Installed, rows[1].Installed)
		}
		if rows[2].Installed != here || rows[3].Installed {
			t.Errorf("with the system's ffmpeg %v, pacman says %v and pip %v", here, rows[2].Installed, rows[3].Installed)
		}
	}
}
