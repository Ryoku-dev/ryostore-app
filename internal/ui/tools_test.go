package ui

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/gpk"
	"github.com/Ryoku-dev/ryostore-app/internal/readme"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

// A gpk stand-in: one manager, one result, and an install that flips it to installed.
const toolsFakeGpk = `#!/bin/sh
dir=$(dirname "$0")
case "$1" in
managers)
  echo '{"gpk_version":"v0.7.0","schema":1,"data":[{"name":"pacman","available":true,"count":10},{"name":"aur","available":true,"count":1},{"name":"pip","available":true,"count":5}]}' ;;
search)
  if [ -f "$dir/installed" ]; then inst=true; else inst=false; fi
  echo '{"gpk_version":"v0.7.0","schema":1,"data":[{"name":"ripgrep","version":"16.0.0-1","source":"pacman","description":"fast grep","installed":'$inst'},{"name":"ripgrep","version":"0.1","source":"pip","description":"a wrapper","installed":false},{"name":"ripgrep-all","version":"2","source":"pacman","description":"greps more","installed":false}],"unreachable":["aur"]}' ;;
list)
  more=; [ -f "$dir/installed" ] && more=',{"name":"ripgrep","source":"pacman","version":"16.0.0-1"}'
  echo '{"schema":1,"data":[{"name":"btop","source":"pacman","version":"1"}'"$more"']}' ;;
info)
  echo '{"schema":1,"data":{"name":"'$2'","source":"'$5'","size":"5 MiB","depends_on":["gcc-libs","pcre2"]}}' ;;
install)
  touch "$dir/installed"
  echo '{"event":"plan","action":"install","steps":[{"manager":"pacman","name":"ripgrep","version":"16.0.0-1"}]}'
  echo '{"event":"done","ok":true,"exit":0,"error":""}' ;;
remove)
  rm -f "$dir/installed"
  echo '{"event":"done","ok":true,"exit":0,"error":""}' ;;
esac
exit 0
`

func fakeGpk(t *testing.T) *gpk.Client {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "gpk")
	if err := os.WriteFile(bin, []byte(toolsFakeGpk), 0o755); err != nil {
		t.Fatal(err)
	}
	fakePacman(t, filepath.Dir(bin))
	return &gpk.Client{Bin: bin}
}

// fakePacman stands beside a gpk stand-in and shares its marker: the Store asks
// the managers' own databases too, and must not ask this machine's. Without a
// db file each command fails, which leaves its source out of the answer.
func fakePacman(t *testing.T, dir string) {
	t.Helper()
	scripts := map[string]string{
		"pacman": `#!/bin/sh
dir=$(dirname "$0")
case "$1" in
-Qqn) [ -f "$dir/db-native" ] || exit 1; cat "$dir/db-native" ;;
-Qqm) [ -f "$dir/db-foreign" ] || exit 1; cat "$dir/db-foreign" ;;
*) [ -f "$dir/installed" ]
esac
`,
		"rpm":        "#!/bin/sh\ndir=$(dirname \"$0\")\n[ -f \"$dir/db-rpm\" ] || exit 1\ncat \"$dir/db-rpm\"\n",
		"xbps-query": "#!/bin/sh\ndir=$(dirname \"$0\")\n[ -f \"$dir/db-xbps\" ] || exit 1\ncat \"$dir/db-xbps\"\n",
	}
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

func toolsFixture(t *testing.T) (*App, *storeWindow) {
	t.Helper()
	a := storefrontFixture(t)
	a.state.Data.Sources = &state.SourceChoices{Tools: true}
	a.tools.client = fakeGpk(t)
	w := newStoreWindow(a, image.Pt(1280, 820))
	return a, w
}

func TestToolsPageSearchesAndInstallsThroughGpk(t *testing.T) {
	a, w := toolsFixture(t)
	a.navigate(viewBrowse)
	w.frames()
	if _, ok := w.find("Apps & tools"); !ok {
		t.Fatal("the rail has no page for programs")
	}
	a.tools.search.SetText("ripgrep")
	waitFor(t, w, "16.0.0-1")
	w.click(t, "Get")
	if !a.asking.Dialog.Open || len(a.jobs) != 0 {
		t.Fatalf("install must ask first: open %v, jobs %d", a.asking.Dialog.Open, len(a.jobs))
	}
	w.click(t, "Install")
	if len(a.jobs) != 1 || a.jobs[0].lane != laneSystem {
		t.Fatalf("agreeing started %d jobs", len(a.jobs))
	}
	a.settle(t, a.jobs[0])
	w.frames()
	if a.jobs[0].err != nil {
		t.Fatalf("the fake install failed: %v", a.jobs[0].err)
	}
	// the refreshed search sees the new installed state
	waitFor(t, w, "Installed")
	w.click(t, "Installed") // leads to its page, where it can go again
	waitFor(t, w, "It is on this computer")
	w.click(t, "Remove")
	if !a.asking.Dialog.Open {
		t.Fatal("remove must ask first")
	}
	w.click(t, "Remove package")
	a.settle(t, a.jobs[len(a.jobs)-1])
	waitFor(t, w, "Install")
	a.selectedID = ""
	waitFor(t, w, "Get")
}

func TestToolsPageWithoutGpkSaysSo(t *testing.T) {
	a, w := toolsFixture(t)
	a.tools.client = &gpk.Client{Bin: filepath.Join(t.TempDir(), "absent")}
	a.navigate(viewBrowse)
	w.frames()
	if said := w.labels(); !strings.Contains(said, "GlazePKG is not installed") {
		t.Fatalf("a missing gpk must be explained, said: %s", said)
	}
}

func TestToolsTurnsOnOnceForSavesThatPredateIt(t *testing.T) {
	a := sourceFixture(t)
	a.state.Data.Sources = &state.SourceChoices{Customisations: true, Flatpak: true}
	a.state.Data.SourcesExplicit = true
	if !a.sourceChoices().Tools {
		t.Fatal("a save from before Tools existed gets it turned on once")
	}
	off := state.SourceChoices{Flatpak: true, ToolsKnown: true}
	if !a.saveSourceChoices(off) {
		t.Fatal("saving the explicit choice failed")
	}
	if a.sourceChoices().Tools {
		t.Fatal("an explicit later off must stay off")
	}
}

func TestDownloadsShowsAToolsJobWithoutAnApp(t *testing.T) {
	a, w := toolsFixture(t)
	a.addJob(&job{key: "gpk:pacman/ripgrep", name: "ripgrep", verb: "install", lane: laneSystem,
		run: func(ctx context.Context) (string, error) { return "the manager said no", errors.New("nope") }})
	a.settle(t, a.jobs[0])
	a.navigate(viewDownloads)
	w.frames()
	if said := w.labels(); !strings.Contains(said, "ripgrep") || !strings.Contains(said, "Try again") {
		t.Fatalf("the failed tools job must render with a retry, said: %s", said)
	}
	w.frames()
	w.click(t, "View")
	w.frames()
	if a.view != viewBrowse || a.selectedID != toolPrefix+"ripgrep" {
		t.Fatalf("View on a package's job opens its page, got %s %q", a.view, a.selectedID)
	}
}

func TestToolsActivityNamesTheStage(t *testing.T) {
	cases := map[string]string{
		"(1/1) downloading ripgrep":           "Downloading",
		"(1/1) installing ripgrep":            "Installing",
		"==> Making package: foo 1.0":         "Building",
		":: Proceed with installation? [Y/n]": "",
		"checking keyring":                    "Checking",
		"removing ripgrep":                    "Removing",
	}
	for in, want := range cases {
		if got := toolsActivity(in); got != want {
			t.Errorf("toolsActivity(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestToolsJobShowsRealProgress(t *testing.T) {
	a := sourceFixture(t)
	j := &job{key: "gpk:pacman/ripgrep", name: "ripgrep", verb: "install", lane: laneSystem, state: jobRunning}
	j.progress = desktopcatalog.Progress{Stage: "download", Done: 5, Total: 10}
	if f := a.jobFraction(j); f < 0.4 || f > 0.6 {
		t.Fatalf("a tools install with download counts must show a real fraction, got %v", f)
	}
	j.activity = "Downloading"
	if got := a.jobText(j); !strings.Contains(got, "Downloading") {
		t.Fatalf("jobText should report progress, got %q", got)
	}
}

// wait draws until the page says something, for what arrives from a goroutine.
func waitFor(t *testing.T, w *storeWindow, text string) {
	t.Helper()
	for range 60 {
		w.frames()
		if strings.Contains(w.labels(), text) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("the page never said %q, it said: %s", text, w.labels())
}

func TestToolsResultsAreOneRowPerName(t *testing.T) {
	a, w := toolsFixture(t)
	a.navigate(viewBrowse)
	w.frames()
	a.tools.search.SetText("ripgrep")
	waitFor(t, w, "Your system (pacman) and 1 more")
	if said := w.labels(); !strings.Contains(said, "aur did not answer") {
		t.Errorf("a manager that gave no answer goes unsaid: %s", said)
	}
	groups := a.programs("ripgrep").tools
	if len(groups) != 2 {
		t.Fatalf("groups = %+v", groups)
	}
	if only := toolsShown(groups, "pip", false); len(only) != 1 || only[0].lead().Source != "pip" {
		t.Errorf("only pip = %+v", only)
	}
}

func TestAToolsPageInstallsFromTheManagerChosenThere(t *testing.T) {
	a, w := toolsFixture(t)
	a.navigate(viewBrowse)
	w.frames()
	a.openPick(toolPick{name: "ripgrep", pkg: "ripgrep", run: "rg", line: "Search through text."})
	waitFor(t, w, "2 other packages")
	said := w.labels()
	for _, want := range []string{"Search through text.", "Its maintainers look after them", "PyPI (pip)", "5 MiB"} {
		if !strings.Contains(said, want) {
			t.Errorf("the page does not say %q: %s", want, said)
		}
	}
	a.mu.Lock()
	a.tools.page.repo, a.tools.page.known = readme.ParseRepo("https://github.com/BurntSushi/ripgrep")
	a.mu.Unlock()
	w.frames()
	if !strings.Contains(w.labels(), "By BurntSushi") {
		t.Fatalf("no maker: %s", w.labels())
	}
	a.chooseTool(a.tools.page, 1)
	waitFor(t, w, "does not say where its project lives")
	if said := w.labels(); strings.Contains(said, "BurntSushi") || !strings.Contains(said, "anyone can publish") {
		t.Errorf("pip's package is passed off as the project's: %s", said)
	}
	w.click(t, "Install")
	if !a.asking.Dialog.Open || !strings.Contains(w.labels(), "With pip") {
		t.Fatalf("the question names another source: %s", w.labels())
	}
	a.asking.Dialog.Open = false
	a.chooseTool(a.tools.page, 0)
	a.toolChanged(a.tools.page.found[0], true)
	waitFor(t, w, "Start it in a terminal")
	w.click(t, "Back")
	w.frames()
	if a.selectedID != "" {
		t.Error("Back stays on the page")
	}
}

func TestToolsLandingOffersWhatIsNotHere(t *testing.T) {
	a, w := toolsFixture(t)
	a.navigate(viewBrowse)
	waitFor(t, w, "Installed") // btop is, says the list
	if !strings.Contains(w.labels(), "Something to try") {
		t.Fatalf("no pick on the page: %s", w.labels())
	}
	waitFor(t, w, "Show another")
}

func TestToolPicksAreComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, shelf := range toolShelves {
		for _, p := range shelf.picks {
			if _, known := readme.ParseRepo(p.repo); !known || p.name == "" || p.pkg == "" || p.line == "" || seen[p.pkg] {
				t.Errorf("%+v is incomplete or twice here", p)
			}
			seen[p.pkg] = true
		}
	}
}

func TestAResultIsAPickOnlyFromAManagerThatWouldHaveIt(t *testing.T) {
	if pick := pickOf([]gpk.Result{{Name: "bat", Source: "npm"}, {Name: "bat", Source: "pacman"}}); pick == nil || pick.repo != "https://github.com/sharkdp/bat" {
		t.Errorf("pacman's bat is %+v", pick)
	}
	if pick := pickOf([]gpk.Result{{Name: "bat", Source: "npm"}}); pick != nil {
		t.Errorf("npm's bat is taken for %s", pick.repo)
	}
}
