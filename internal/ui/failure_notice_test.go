package ui

import (
	"errors"
	"image"
	"image/draw"
	"os"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

// brokenJobFinish fails an install whose result says it broke, raising the notice.
func brokenJobFinish(t *testing.T) (*App, *storeWindow) {
	t.Helper()
	a := treeFixture(t)
	j, _ := heldJob("firefox", laneDesktop)
	a.jobs = []*job{j}
	a.finishJob(jobResult{j, "what it printed", errors.New("exit status 1")}, time.Now())
	return a, newStoreWindow(a, pageSize)
}

// A failed install's notice stands eight seconds on and See why still opens
// Downloads there, which today's five-second notice never reached.
func TestFailureNoticeStandsWhileYouReadIt(t *testing.T) {
	a, w := brokenJobFinish(t)
	said := w.labels()
	if !strings.Contains(said, "firefox could not be installed.") || !strings.Contains(said, "See why") {
		t.Fatalf("the failure notice is not up after three seconds: %s", said)
	}
	w.step = 5 * time.Second / 3 // three frames to eight seconds
	w.frames()
	if said := w.labels(); !strings.Contains(said, "See why") {
		t.Fatalf("the failure notice was gone before eight seconds: %s", said)
	}
	w.click(t, "See why")
	if a.view != viewDownloads {
		t.Fatalf("See why pressed at eight seconds went to %q, want Downloads", a.view)
	}
}

func TestFailureNoticeLeavesAfterItsTenSeconds(t *testing.T) {
	_, w := brokenJobFinish(t)
	w.step = 4 * time.Second // three frames to fifteen seconds
	w.frames()
	if said := w.labels(); strings.Contains(said, "See why") {
		t.Fatalf("the failure notice outlived its ten seconds: %s", said)
	}
}

// A long Spanish failure sentence, before and after, on a dark page, in the
// four styles. SHOTS names the folder the pictures go to.
func TestFailureNoticePics(t *testing.T) {
	if os.Getenv("SHOTS") == "" {
		t.Skip("no SHOTS folder named")
	}
	const sentence = "La actualización a ubuntu-24.10 falló a mitad de camino y se deshizo todo lo escrito hasta ahora"
	for _, name := range []string{"lithic", "material", "adwaita", "fluent"} {
		rowfitWear(t, name)
		for _, pair := range []struct {
			fail bool
			word string
		}{{false, "before"}, {true, "after"}} {
			var p kit.Placard
			now := time.Now()
			if pair.fail {
				p.PushFailure(now, sentence, "Ver el motivo")
			} else {
				p.Push(now, sentence, "Ver el motivo")
			}
			// the first frame starts its way in, the second finds it standing
			var img image.Image
			for _, later := range []time.Duration{0, time.Second} {
				img, _ = drawn(t, image.Pt(960, 300), func(gtx layout.Context) layout.Dimensions {
					gtx.Now = now.Add(later)
					return p.Layout(gtx, sharedTheme)
				})
			}
			page := image.NewRGBA(image.Rect(0, 0, 960, 300))
			draw.Draw(page, page.Bounds(), &image.Uniform{colors.bg}, image.Point{}, draw.Src)
			draw.Draw(page, page.Bounds(), img, image.Point{}, draw.Over)
			shot(t, "placard-"+pair.word+"-"+name, page)
		}
	}
}

// A finished job's notice keeps today's five seconds.
func TestPlainNoticeStillLeavesInFiveSeconds(t *testing.T) {
	a := treeFixture(t)
	j, _ := heldJob("firefox", laneDesktop)
	j.verb = "update"
	a.jobs = []*job{j}
	a.finishJob(jobResult{j, "", nil}, time.Now())
	w := newStoreWindow(a, pageSize)
	if said := w.labels(); !strings.Contains(said, "firefox is up to date.") {
		t.Fatalf("the finished job raised no notice: %s", said)
	}
	w.frames() // six seconds gone
	if said := w.labels(); strings.Contains(said, "firefox is up to date.") {
		t.Fatalf("a plain notice stood past its five seconds: %s", said)
	}
}
