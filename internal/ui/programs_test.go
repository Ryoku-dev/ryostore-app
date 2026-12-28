package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/Ryoku-dev/ryostore-app/internal/gpk"
	"github.com/Ryoku-dev/ryostore-app/internal/metadata"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

// An Arch computer with Firefox and Element's namesake in its managers. Firefox
// is installed when the file is there.
const programsFakeGpk = `#!/bin/sh
dir=$(dirname "$0")
[ -f "$dir/installed" ] && here=true || here=false
fox='{"name":"firefox","version":"140-1","source":"pacman","description":"Fast, Private & Safe Web Browser","installed":'$here'}'
case "$1" in
managers)
  echo '{"schema":1,"data":[{"name":"pacman","available":true},{"name":"aur","available":true},{"name":"npm","available":true},{"name":"flatpak","available":true},{"name":"nix","available":true}]}' ;;
search)
  [ -f "$dir/slow" ] && sleep 1.6
  case "$*" in
  *npm*) echo '{"schema":1,"data":[{"name":"firefox","source":"npm","description":"a parser"},{"name":"left-web-browser-pad","source":"npm","description":"web browser pad"}]}' ;;
  *) echo '{"schema":1,"data":['"$fox"',{"name":"firefox-tool-bin","source":"aur","description":"profiles for the web browser"},{"name":"element","source":"pacman","description":"Periodic table on the command line"}]}' ;;
  esac ;;
list)
  if $here; then echo '{"schema":1,"data":[{"name":"firefox","source":"pacman","version":"140-1"}]}'; else echo '{"schema":1,"data":[]}'; fi ;;
info)
  [ "$2" = firefox ] && [ "$5" = pacman ] || exit 1
  echo '{"schema":1,"data":'"$fox"'}' ;;
install) touch "$dir/installed"; echo '{"event":"done","ok":true}' ;;
remove) rm -f "$dir/installed"; echo '{"event":"done","ok":true}' ;;
esac
`

func programsFixture(t *testing.T, files ...string) (*App, *storeWindow) {
	t.Helper()
	a := treeFixture(t)
	a.selected, a.host.Distro = model.DistroArch, model.DistroArch
	a.catalog.Merge([]model.Application{{ID: "flathub:im.riot.Riot", Name: "Element", Summary: "Create, share, communicate, chat and call securely",
		Variants: map[model.Distro][]model.Variant{model.DistroArch: {{Kind: model.ProviderFlatpak, Package: "im.riot.Riot"}}}}})
	a.state.Data.Sources = &state.SourceChoices{Apps: true, Nix: true, Flatpak: true, Tools: true, ToolsKnown: true}
	// nothing asks the real Flatpak or the network
	a.checking = map[string]bool{"firefox": true, "nixpkgs:quaxly": true}
	a.metadata = map[string]metadata.FlathubApp{"firefox": {}, "nixpkgs:quaxly": {}}
	// Nix is not here, whatever computer runs the tests
	a.settings.nixFound, a.settings.nixCheckedAt = false, time.Now().Add(time.Hour)
	dir := t.TempDir()
	for name, text := range map[string]string{"gpk": programsFakeGpk} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fakePacman(t, dir)
	a.tools.client = &gpk.Client{Bin: filepath.Join(dir, "gpk")}
	w := newStoreWindow(a, image.Pt(1280, 2600))
	a.navigate(viewBrowse)
	w.frames()
	return a, w
}

func waitUntil(t *testing.T, w *storeWindow, what string, done func() bool) {
	t.Helper()
	for range 200 {
		w.frames()
		if done() {
			w.frames() // it may have come after the last drawing
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("never happened: %s. The page said: %s", what, w.labels())
}

func toolNames(groups []toolGroup) string {
	var out []string
	for _, g := range groups {
		out = append(out, g.name)
	}
	return strings.Join(out, " ")
}

func TestASearchNamesEachProgramOnce(t *testing.T) {
	a, w := programsFixture(t)
	a.tools.search.SetText("web browser")
	waitUntil(t, w, "an answer", func() bool { return !a.waiting("web browser") })
	found := a.programs("web browser")
	apps, tools := a.narrowed(found, kindAny)
	n := 0
	for _, item := range apps {
		if item.ID == "firefox" {
			n++
		}
	}
	if n != 1 || len(found.from["firefox"]) != 1 {
		t.Errorf("Firefox is listed %d times, with %v behind it", n, found.from["firefox"])
	}
	// npm's firefox is another program, and its parts are only for who names them
	if got := toolNames(tools); strings.Contains(got, "pad") || !strings.Contains(got, "firefox-tool") {
		t.Errorf("tools: %s", got)
	}
	a.source = "npm"
	if _, tools := a.narrowed(found, kindAny); !strings.Contains(toolNames(tools), "left-web-browser-pad") {
		t.Errorf("npm was asked for, and shows %s", toolNames(tools))
	}
	a.source = sourceAll

	a.tools.search.SetText("element")
	waitUntil(t, w, "an answer", func() bool { return !a.waiting("element") })
	found = a.programs("element")
	if len(found.apps) == 0 || found.apps[0].ID != "flathub:im.riot.Riot" || !strings.Contains(toolNames(found.tools), "element") {
		t.Errorf("Element the chat and element the table are taken for one: %d apps, tools %s", len(found.apps), toolNames(found.tools))
	}
}

func TestTheFiltersNarrowASearch(t *testing.T) {
	a, w := programsFixture(t)
	a.tools.search.SetText("firefox")
	waitUntil(t, w, "an answer", func() bool { return !a.waiting("firefox") })
	found := a.programs("firefox")
	for _, tc := range []struct {
		kind, category, source string
		app, tool              bool
	}{
		{kindAny, "All", sourceAll, true, true},
		{kindApps, "All", sourceAll, true, false},
		{kindTools, "All", sourceAll, false, true},
		{kindRyoku, "All", sourceAll, false, false},
		{kindAny, "Internet", sourceAll, true, false},
		{kindAny, "Gaming", sourceAll, false, false},
		{kindAny, "All", "flatpak", true, false},
		{kindAny, "All", "pacman", true, true}, // element: the stand-in answers every search alike
		{kindAny, "All", "aur", false, true},
	} {
		a.setBrowse(tc.kind, tc.category, tc.source)
		w.frames()
		apps, tools := a.narrowed(found, tc.kind)
		app := false
		for _, item := range apps {
			app = app || item.ID == "firefox"
		}
		if app != tc.app || len(tools) > 0 != tc.tool {
			t.Errorf("%+v: Firefox %v, tools %s", tc, app, toolNames(tools))
		}
	}
	a.setBrowse(kindAny, "Gaming", "aur")
	w.frames()
	w.click(t, "Show everything")
	if a.browseKind != kindAny || a.category != "All" || a.source != sourceAll {
		t.Error("the way out of the filters leaves some on")
	}
}

func TestALateAnswerDoesNotMoveThePage(t *testing.T) {
	a, w := programsFixture(t, "slow")
	a.tools.search.SetText("firefox")
	waitUntil(t, w, "an answer", func() bool { return !a.waiting("firefox") })
	if found := a.programs("firefox"); found.toolScore != 0 || len(found.tools) == 0 {
		t.Errorf("score %d for %d tools that came late", found.toolScore, len(found.tools))
	}
}

func TestReturnWaitsForTheManagers(t *testing.T) {
	a, w := programsFixture(t)
	a.tools.search.SetText("firefox-tool")
	a.tools.search.Focus(layout.Context{Source: w.router.Source()})
	w.frames()
	w.press(key.NameReturn)
	if a.selectedID != "" {
		t.Fatalf("Return opened %q before the managers answered", a.selectedID)
	}
	waitUntil(t, w, "the tool's page", func() bool { return a.selectedID == toolPrefix+"firefox-tool" })
}

func TestAnAppOfTheSystemIsInstalledAndOpensOnItsPackage(t *testing.T) {
	a, w := programsFixture(t, "installed")
	firefox, _ := a.catalog.App("firefox")
	waitUntil(t, w, "Firefox is known to be here", func() bool { return a.appHere(firefox) })
	a.openDetail(firefox)
	waitFor(t, w, "installed · Part of your system")
	if pack, ok := a.chosenPack(firefox, 0); !ok || pack.Source != "pacman" {
		t.Fatalf("the page is about %+v", pack)
	}
	w.click(t, "Remove")
	w.click(t, "Remove package")
	a.settle(t, a.jobs[0])
	waitUntil(t, w, "Firefox is gone", func() bool { return !a.appHere(firefox) })
}

func TestAnAppCanComeFromTheSystem(t *testing.T) {
	a, w := programsFixture(t)
	firefox, _ := a.catalog.App("firefox")
	a.openDetail(firefox)
	waitFor(t, w, "Your system (pacman)")
	said := w.labels()
	if !strings.Contains(said, "Flathub") || strings.Contains(said, "Nixpkgs") {
		t.Errorf("the places to get it: %s", said)
	}
	a.choosePack(firefox, "pacman/firefox")
	w.frames()
	w.click(t, "Install")
	if !strings.Contains(w.labels(), "With pacman") {
		t.Fatalf("the question names another source: %s", w.labels())
	}
	a.asked.yes()
	a.settle(t, a.jobs[0])
	waitUntil(t, w, "Firefox is here", func() bool { return a.appHere(firefox) })
}

func TestWhatNeedsNixIsNotOfferedWithoutIt(t *testing.T) {
	a, w := programsFixture(t)
	a.catalog.Merge([]model.Application{{ID: "nixpkgs:quaxly", Name: "quaxly", Summary: "A duck in your terminal",
		Variants: map[model.Distro][]model.Variant{model.DistroArch: {{Kind: model.ProviderNixProfile, Package: "quaxly"}}}}})
	a.catalogEpoch++
	a.tools.search.SetText("quaxly")
	waitFor(t, w, "Nixpkgs has 1 more, but Nix is not installed.")
	if found := a.programs("quaxly"); len(found.apps) != 0 || strings.Contains(toolNames(found.tools), "quaxly") {
		t.Error("a package that cannot be installed is in the list")
	}
	a.settings.nixFound = true
	w.frames()
	found := a.programs("quaxly")
	if len(found.tools) == 0 || found.tools[0].name != "quaxly" {
		t.Fatalf("with Nix: %s", toolNames(found.tools))
	}
	a.openGroup(found.tools[0])
	if a.selectedID != "nixpkgs:quaxly" {
		t.Errorf("it opened %q", a.selectedID)
	}
}

func TestSearchHelpsWithNamesFromElsewhere(t *testing.T) {
	a, w := programsFixture(t)
	a.tools.search.SetText("Adobe Photoshop")
	waitFor(t, w, "In place of Adobe Photoshop")
	if others := a.inPlaceOf("photoshop"); len(others) == 0 || others[0].ID != "gimp" {
		t.Errorf("in place of Photoshop: %+v", others)
	}
	a.tools.search.SetText("inksacpe")
	waitFor(t, w, "Did you mean Inkscape?")
	if said := w.labels(); strings.Contains(said, "Nothing found") {
		t.Errorf("the page offers Inkscape and says there is nothing: %s", said)
	}
	w.click(t, "Search for Inkscape")
	if got := a.tools.search.Text(); got != "Inkscape" {
		t.Errorf("the search is now %q", got)
	}
}

func TestTheSidebarSearchLeadsToThePage(t *testing.T) {
	a, w := programsFixture(t)
	a.navigate(viewDiscover)
	a.query.SetText("firefox")
	waitUntil(t, w, "tools in the sidebar's search", func() bool { return strings.Contains(w.labels(), "firefox-tool") })
	a.openPrograms(kindTools, "All", "firefox")
	w.frames()
	if a.view != viewBrowse || a.searching() || a.tools.search.Text() != "firefox" || !strings.Contains(w.labels(), "firefox-tool") {
		t.Errorf("on %s with %q: %s", a.view, a.tools.search.Text(), w.labels())
	}
	a.navigate(viewBrowse)
	if a.tools.search.Text() != "" || a.browseKind != kindAny {
		t.Error("the sidebar's row does not start afresh")
	}
}

// Every place a package can come from is offered before a search too: someone
// who has cargo looks for it there.
func TestEveryManagerIsOffered(t *testing.T) {
	a, w := programsFixture(t)
	waitUntil(t, w, "the managers are known", func() bool { return len(a.tools.sources) > 0 })
	for kind, want := range map[string]string{
		kindAny:   "all flatpak pacman aur npm",
		kindApps:  "all flatpak pacman aur",
		kindTools: "all pacman aur npm",
		kindRyoku: "all",
	} {
		if ids, _ := a.browseSources(kind); strings.Join(ids, " ") != want {
			t.Errorf("%q can come from %v, want %s", kind, ids, want)
		}
	}
	a.setBrowse(kindTools, "All", "npm")
	w.frames()
	if a.source != "npm" || !strings.Contains(w.labels(), "Search npm") {
		t.Fatalf("npm was chosen, the page is about %q: %s", a.source, w.labels())
	}
	a.tools.search.SetText("firefox")
	waitUntil(t, w, "an answer", func() bool { return !a.waiting("firefox") })
	if said := w.labels(); !strings.Contains(said, "left-web-browser-pad") {
		t.Errorf("npm's packages are not there: %s", said)
	}
	a.setBrowse(kindTools, "All", sourceAll)
	w.frames()
	if strings.Contains(w.labels(), "left-web-browser-pad") {
		t.Fatal("a part for programmers is among the tools")
	}
	w.click(t, "Show them too")
	w.frames()
	if !strings.Contains(w.labels(), "left-web-browser-pad") {
		t.Error("they were asked for and are not shown")
	}
}

// keptFreshFakeGpk is a gpk whose kept scan and fresh scan disagree: firefox was
// removed in a terminal and notmuch installed there, and the kept list has missed
// both. A file named fresh-fails makes the fresh scan give up.
const keptFreshFakeGpk = `#!/bin/sh
dir=$(dirname "$0")
printf '%s\n' "$*" >> "$dir/calls"
case "$1" in
managers)
  echo '{"schema":1,"data":[{"name":"pacman","available":true}]}' ;;
list)
  case "$*" in
  *-no-cache*)
    [ -f "$dir/fresh-fails" ] && exit 1
    echo '{"schema":1,"data":[{"name":"notmuch","source":"pacman","version":"0.38.3"}]}' ;;
  *)
    echo '{"schema":1,"data":[{"name":"firefox","source":"pacman","version":"140-1"}]}' ;;
  esac ;;
esac
exit 0
`

func keptFreshFixture(t *testing.T, marks ...string) (*App, string) {
	t.Helper()
	a := storefrontFixture(t)
	a.state.Data.Sources = &state.SourceChoices{Tools: true}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gpk"), []byte(keptFreshFakeGpk), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range marks {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fakePacman(t, dir)
	a.tools.client = &gpk.Client{Bin: filepath.Join(dir, "gpk")}
	return a, dir
}

// installedAfter runs the page's scan and waits for it to land.
func installedAfter(t *testing.T, a *App) map[string]bool {
	t.Helper()
	a.loadInstalled()
	for range 200 {
		a.mu.Lock()
		landed := !a.tools.listing && a.tools.installed != nil
		a.mu.Unlock()
		if landed {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.tools.installed
}

func TestInstalledMarksWhatOnlyTheFreshScanFound(t *testing.T) {
	a, _ := keptFreshFixture(t)
	if !installedAfter(t, a)["notmuch"] {
		t.Error("notmuch is installed in the managers and the page does not say so")
	}
}

func TestInstalledDropsWhatOnlyTheKeptScanNamed(t *testing.T) {
	a, _ := keptFreshFixture(t)
	if installedAfter(t, a)["firefox"] {
		t.Error("firefox is gone and the page still keeps the kept list's answer")
	}
}

func TestAFailedFreshScanKeepsTheKeptAnswer(t *testing.T) {
	a, dir := keptFreshFixture(t, "fresh-fails")
	here := installedAfter(t, a)
	calls, err := os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(calls), "-no-cache") {
		t.Fatal("the page never asked for a fresh scan")
	}
	if !here["firefox"] {
		t.Errorf("the fresh scan failed and the kept answer was dropped: %v", here)
	}
}

// The fresh scan fails late and an install ends meanwhile: its mark stays.
func TestAnInstallDuringAFailedScanStays(t *testing.T) {
	a, dir := keptFreshFixture(t, "fresh-fails")
	bin := filepath.Join(dir, "gpk")
	slow := strings.Replace(keptFreshFakeGpk, "&& exit 1", "&& sleep 1 && exit 1", 1)
	if err := os.WriteFile(bin, []byte(slow), 0o755); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(500*time.Millisecond, func() {
		a.toolChanged(gpk.Result{Name: "figlet", Source: "pacman"}, true)
	})
	if !installedAfter(t, a)["figlet"] {
		t.Error("figlet came in during the scan and the page says it did not")
	}
}

// gpk marks its answers from the kept list too, and the answer can be on the
// page before the fresh list is: both rows must still end up right.
func TestTheFreshScanCorrectsWhatThePageShows(t *testing.T) {
	a, _ := keptFreshFixture(t)
	gone, came := gpk.Result{Name: "firefox", Source: "pacman", Installed: true}, gpk.Result{Name: "notmuch", Source: "pacman"}
	// cairo came in with another package: pacman marks it and gpk never lists it
	dep := gpk.Result{Name: "cairo", Source: "pacman", Installed: true}
	a.tools.answer = toolsAnswer{query: "f", found: gpk.Found{Results: []gpk.Result{gone, came, dep}}, n: 1}
	a.tools.page = &toolPage{found: []gpk.Result{gone, came, dep}}
	installedAfter(t, a)
	late := []gpk.Result{gone, came, dep} // an answer that was on its way
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tools.settle(late)
	nix := []gpk.Result{{Name: "firefox", Source: nixSource, Installed: true}}
	if a.tools.settle(nix); !nix[0].Installed {
		t.Error("gpk's list took back what the Store installed from Nixpkgs")
	}
	for where, rows := range map[string][]gpk.Result{"search": a.tools.answer.found.Results, "page": a.tools.page.found, "late": late} {
		if rows[0].Installed || !rows[1].Installed {
			t.Errorf("%s: firefox %v, notmuch %v, want false and true", where, rows[0].Installed, rows[1].Installed)
		}
		if !rows[2].Installed {
			t.Errorf("%s: cairo came in as a dependency and lost its mark", where)
		}
	}
	if a.tools.answer.n == 1 {
		t.Error("the rows are kept as they were drawn")
	}
}
