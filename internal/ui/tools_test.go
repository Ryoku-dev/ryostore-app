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
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

// A gpk stand-in: one manager, one result, and an install that flips it to installed.
const toolsFakeGpk = `#!/bin/sh
dir=$(dirname "$0")
case "$1" in
managers)
  echo '{"gpk_version":"v0.7.0","schema":1,"data":[{"name":"pacman","available":true,"count":10},{"name":"pip","available":true,"count":5}]}' ;;
search)
  if [ -f "$dir/installed" ]; then inst=true; else inst=false; fi
  echo '{"gpk_version":"v0.7.0","schema":1,"data":[{"name":"ripgrep","version":"16.0.0-1","source":"pacman","description":"fast grep","installed":'$inst'}]}' ;;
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

func toolsFixture(t *testing.T) (*App, *storeWindow) {
	t.Helper()
	a := storefrontFixture(t)
	a.state.Data.Sources = &state.SourceChoices{Tools: true}
	bin := filepath.Join(t.TempDir(), "gpk")
	if err := os.WriteFile(bin, []byte(toolsFakeGpk), 0o755); err != nil {
		t.Fatal(err)
	}
	a.tools.client = &gpk.Client{Bin: bin}
	w := newStoreWindow(a, image.Pt(1280, 820))
	return a, w
}

func TestToolsPageSearchesAndInstallsThroughGpk(t *testing.T) {
	a, w := toolsFixture(t)
	a.navigate(viewTools)
	w.frames()
	if _, ok := w.find("Tools"); !ok {
		t.Fatal("the rail has no Tools folder")
	}
	// the manager chips arrive from their own goroutine
	time.Sleep(120 * time.Millisecond)
	w.frames()
	if said := w.labels(); !strings.Contains(said, "pacman") || !strings.Contains(said, "pip") {
		t.Fatalf("every detected manager belongs here, said: %s", said)
	}

	a.tools.search.SetText("ripgrep")
	w.frames()
	time.Sleep(320 * time.Millisecond)
	w.frames()
	if said := w.labels(); !strings.Contains(said, "ripgrep") || !strings.Contains(said, "16.0.0-1") {
		t.Fatalf("the result never rendered, said: %s", said)
	}
	w.frames()

	w.frames()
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
	time.Sleep(320 * time.Millisecond)
	w.frames()
	if _, ok := w.find("Remove"); !ok {
		t.Fatalf("after install the row offers Remove, said: %s", w.labels())
	}

	w.click(t, "Remove")
	if !a.asking.Dialog.Open {
		t.Fatal("remove must ask first")
	}
	w.click(t, "Remove package")
	a.settle(t, a.jobs[len(a.jobs)-1])
	w.frames()
	time.Sleep(320 * time.Millisecond)
	w.frames()
	if _, ok := w.find("Get"); !ok {
		t.Fatalf("after remove the row offers Get again, said: %s", w.labels())
	}
}

func TestToolsPageWithoutGpkSaysSo(t *testing.T) {
	a, w := toolsFixture(t)
	a.tools.client = &gpk.Client{Bin: filepath.Join(t.TempDir(), "absent")}
	a.navigate(viewTools)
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
	if a.view != viewTools {
		t.Fatalf("View on a tools job opens Tools, got %s", a.view)
	}
}

func TestToolsActivityNamesTheStage(t *testing.T) {
	cases := map[string]string{
		"(1/1) downloading ripgrep":            "Downloading",
		"(1/1) installing ripgrep":             "Installing",
		"==> Making package: foo 1.0":          "Building",
		":: Proceed with installation? [Y/n]":  "",
		"checking keyring":                     "Checking",
		"removing ripgrep":                     "Removing",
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
