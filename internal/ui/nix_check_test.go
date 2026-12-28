package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

// unasked is the page's line about a Nix it could not ask.
const unasked = "could not check whether you already have this from Nix"

// nixStops writes a Nix that stops answering the store's question: "fail" ends it in
// error, "hang" never ends and the page's own wait closes it. m.stand(t, true) is the
// one that answers.
func (m *ryokuMachine) nixStops(t *testing.T, how string) {
	t.Helper()
	body := map[string]string{
		"fail": "#!/bin/sh\ncase \"$*\" in\n*\"profile list\"*) exit 1 ;;\nesac\nexit 0\n",
		"hang": "#!/bin/sh\ncase \"$*\" in\n*\"profile list\"*)\n" +
			" i=0\n while [ $i -lt 100000000 ]; do i=$((i+1)); done ;;\nesac\nexit 0\n",
	}[how]
	if body == "" {
		t.Fatalf("no such way to stop Nix: %s", how)
	}
	if err := os.WriteFile(filepath.Join(m.dir, "nix"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

// A Nix that does not answer is not a Nix without the app. The page still offers its
// Install, and says beside it that the store could not check.
func TestThePageSaysWhenNixDidNotAnswer(t *testing.T) {
	was := checkWait
	checkWait = 200 * time.Millisecond
	t.Cleanup(func() { checkWait = was })
	cases := []struct {
		name   string
		nix    bool
		holds  string // the profile lists this app
		breaks string // and the store cannot ask it
		line   bool   // so the page has to say so
		here   bool   // the app is known to be here, so nothing is installed twice
	}{
		{"its question failed", true, "", "fail", true, false},
		{"it never answered", true, "", "hang", true, false},
		{"it answered that the profile is empty", true, "", "", false, false},
		{"it answered that the app is there", true, "ryotunes", "", false, true},
		{"there is no Nix", false, "", "", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := ryokuHost(t, model.DistroArch, tc.nix)
			if tc.holds != "" {
				m.put(m.own, tc.holds)
			}
			if tc.breaks != "" {
				m.nixStops(t, tc.breaks)
			}
			_, w := m.page(t, "ryoku:ryotunes")
			if got := strings.Contains(w.labels(), unasked); got != tc.line {
				t.Errorf("the line was shown: %v; the page said: %s", got, w.labels())
			}
			if tc.here {
				if !w.live("Remove") || w.live("Install") {
					t.Fatalf("the page wants a second copy of what is here: %s", w.labels())
				}
				return
			}
			if !w.live("Install") {
				t.Fatalf("Install was blocked: %s", w.labels())
			}
		})
	}
}

// Opening the page again asks Nix again. When it answers this time, the line is gone and
// the app reads as the copy that is already there.
func TestThePageAsksNixAgainOnOpening(t *testing.T) {
	m := ryokuHost(t, model.DistroArch, true)
	m.nixStops(t, "fail")
	_, first := m.page(t, "ryoku:ryotunes")
	if !strings.Contains(first.labels(), unasked) || !first.live("Install") {
		t.Fatalf("with no answer the page hid its Install: %s", first.labels())
	}
	m.stand(t, true)
	m.put(m.own, "ryotunes")
	_, again := m.page(t, "ryoku:ryotunes")
	if strings.Contains(again.labels(), unasked) {
		t.Errorf("the line stayed after an answer: %s", again.labels())
	}
	if again.live("Install") || !again.live("Remove") {
		t.Fatalf("the page wants a second copy of what Nix holds: %s", again.labels())
	}
}

// An answer the store once got is not undone by a question that failed afterwards: it
// still says Remove for what Nix holds, so there is nothing to warn about.
func TestAFailedQuestionKeepsWhatWasKnown(t *testing.T) {
	m := ryokuHost(t, model.DistroArch, true)
	m.put(m.own, "ryotunes")
	_, good := m.page(t, "ryoku:ryotunes")
	if !good.live("Remove") || good.live("Install") {
		t.Fatalf("the answered question did not hold: %s", good.labels())
	}
	m.nixStops(t, "fail")
	_, blind := m.page(t, "ryoku:ryotunes")
	if blind.live("Install") || !blind.live("Remove") {
		t.Fatalf("a failed question undid what was known: %s", blind.labels())
	}
}

// getGoesToThePage presses Get on the app's card: with Nix silent the card must not ask to
// install, because only the page says that the store could not check.
func getGoesToThePage(t *testing.T, m *ryokuMachine, id string) {
	t.Helper()
	w := cardOf(t, m)
	w.pressLive(t, "Get")
	w.frames()
	if m.a.asking.Dialog.Open || len(m.a.jobs) != 0 || m.a.selectedID != id {
		t.Fatalf("the card asks to install beside a Nix that did not answer: %s", w.labels())
	}
}

func TestTheCardGoesToThePageWhenNixFailedInTheScan(t *testing.T) {
	m, item := nixHeld(t)
	m.nixStops(t, "fail")
	m.scan(t)
	getGoesToThePage(t, m, item.ID)
}

// A Nix that hangs uses up the scan's time, so most apps were never asked about.
func TestTheCardGoesToThePageWhenTheScanRanOut(t *testing.T) {
	m, item := nixHeld(t)
	m.nixStops(t, "hang")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	m.a.installed = m.a.service.ScanInstalled(ctx, m.a.host.Distro)
	m.a.refreshVisibleInstalledIDs()
	getGoesToThePage(t, m, item.ID)
}

// What was removed through the store is gone, also when Nix does not answer afterwards.
func TestARemovedAppIsGoneWhenNixIsSilentAfterwards(t *testing.T) {
	for _, held := range []string{"nix", "pacman"} {
		t.Run(held, func(t *testing.T) {
			m, item := nixHeld(t)
			if held == "pacman" {
				m.take(m.own, "ryotunes")
				m.put(m.holds, "ryotunes")
			}
			_, w := m.page(t, item.ID)
			m.nixStops(t, "fail")
			m.agree(t, w, "Remove")
			m.rest(t, item.ID)
			w.frames()
			if w.live("Remove") || w.live("Open") || !w.live("Install") || !strings.Contains(w.labels(), unasked) {
				t.Errorf("removed a moment ago, and the page says: %s", w.labels())
			}
		})
	}
}

// The line is about a second copy, so it has no place where Nix itself is chosen.
func TestTheLineStaysOffTheNixSource(t *testing.T) {
	m := ryokuHost(t, model.DistroArch, true)
	m.nixStops(t, "fail")
	item, w := m.pageAt(t, "ryoku:ryotunes", 3000)
	w.pressLive(t, "Nixpkgs")
	w.frames()
	if m.shown(t, item) != m.at(t, item, model.ProviderNixProfile) || strings.Contains(w.labels(), unasked) {
		t.Errorf("with Nix chosen the page says: %s", w.labels())
	}
}
