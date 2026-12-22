package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/Ryoku-dev/ryostore-app/internal/readme"
	"github.com/Ryoku-dev/ryostore-app/internal/stars"
)

func TestAPictureOpensOverTheWindow(t *testing.T) {
	a := treeFixture(t)
	e := wholeEntry(t, a, "glasspane")
	givePictures(a, e, image.Pt(64, 36))
	a.openDesktopEntry(e, time.Now())
	w := newStoreWindow(a, image.Pt(1280, 900))
	w.click(t, "See it large")
	w.frames()
	if !a.lightbox.open || !strings.Contains(w.labels(), "1 of ") {
		t.Fatalf("no picture over the window: %s", w.labels())
	}
	w.press(key.NameRightArrow)
	if a.galleryIndex != 1 || !a.lightbox.open {
		t.Errorf("the arrow went to picture %d, open %v", a.galleryIndex+1, a.lightbox.open)
	}
	w.press(key.NameEscape)
	if a.lightbox.open || a.desktopSelected == "" {
		t.Fatalf("Escape: open %v, page %q. It puts away the picture and nothing else", a.lightbox.open, a.desktopSelected)
	}
	w.frames()
	w.clickAt(image.Pt(520, 420)) // the picture itself opens it too
	if !a.lightbox.open {
		t.Fatal("a press on the picture does nothing")
	}
	w.frames()
	w.click(t, "Close the picture")
	if a.lightbox.open {
		t.Error("a press beside the picture leaves it open")
	}
}

func recording(t *testing.T, frames int) []byte {
	t.Helper()
	inks := color.Palette{color.Black, color.White}
	var film gif.GIF
	for i := range frames {
		frame := image.NewPaletted(image.Rect(i, 0, i+1, 20), inks)
		if i == 0 {
			frame = image.NewPaletted(image.Rect(0, 0, 40, 20), inks)
		}
		for y := range 20 {
			frame.SetColorIndex(i, y, 1)
		}
		film.Image, film.Delay, film.Disposal = append(film.Image, frame), append(film.Delay, 5), append(film.Disposal, gif.DisposalNone)
	}
	var data bytes.Buffer
	if err := gif.EncodeAll(&data, &film); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestARecordingPlaysFromTheStartAgain(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	writeImageCache("https://example.org/a.gif", recording(t, 3))
	writeImageCache("https://example.org/still.png", []byte("\x89PNG and more"))
	a := &App{}
	now := time.Now()
	white := func(f *film) int { // columns drawn so far
		n := 0
		for x := range 40 {
			if f.shown.canvas.RGBAAt(x, 5).R == 255 {
				n++
			}
		}
		return n
	}
	var seen []int
	for len(seen) < 7 {
		var ops op.Ops
		_, ok := a.playing(layout.Context{Ops: &ops, Now: now}, "https://example.org/a.gif")
		if a.film.over {
			t.Fatal("the recording ended")
		}
		if ok && (len(seen) == 0 || seen[len(seen)-1] != white(a.film)) {
			seen = append(seen, white(a.film))
		}
		now = now.Add(10 * time.Millisecond)
		time.Sleep(time.Millisecond)
	}
	if !slices.Equal(seen, []int{1, 2, 3, 1, 2, 3, 1}) {
		t.Errorf("frames seen: %v", seen)
	}
	for !a.film.over || a.film.url != "https://example.org/still.png" {
		var ops op.Ops
		if _, ok := a.playing(layout.Context{Ops: &ops, Now: now}, "https://example.org/still.png"); ok {
			t.Fatal("a still picture plays")
		}
		time.Sleep(time.Millisecond)
	}
	a.reducedMotion.Value = true
	if _, ok := a.playing(layout.Context{Now: now}, "https://example.org/a.gif"); ok || a.film != nil {
		t.Error("it plays with motion turned off")
	}
}

// A recording often comes in after the pictures it stands before.
func TestAnotherPictureComingInTurnsNothing(t *testing.T) {
	a := &App{galleryIndex: 1}
	urls := []string{"a.gif", "b.png", "c.png"}
	a.keepPlace(urls, []int{1, 2})
	a.keepPlace(urls, []int{0, 1, 2})
	if a.galleryIndex != 2 {
		t.Errorf("c.png was on show, now picture %d is", a.galleryIndex)
	}
	a.galleryIndex = 1 // the reader turns back
	a.keepPlace(urls, []int{0, 1, 2})
	if a.galleryIndex != 1 {
		t.Error("the reader cannot turn the pictures")
	}
}

func TestAToolsPageSaysHowToUseItAndItsStars(t *testing.T) {
	a, w := toolsFixture(t)
	book := filepath.Join(t.TempDir(), "stars.json")
	if err := os.WriteFile(book, []byte(`{"burntsushi/ripgrep":{"stars":52311,"pushed":"2026-01-01T00:00:00Z","at":"2999-01-01T00:00:00Z"},
"alexpasmantier/television":{"stars":6485,"at":"2999-01-01T00:00:00Z"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	a.stars = stars.Open(book, nil)
	a.navigate(viewBrowse)
	w = newStoreWindow(a, image.Pt(1280, 2400))
	a.openPick(toolPick{name: "ripgrep", pkg: "ripgrep", run: "rg", line: "Search through text.", repo: "https://github.com/BurntSushi/ripgrep"})
	waitFor(t, w, "2 other packages")
	a.mu.Lock()
	a.tools.page.text = readme.Page{Usage: []readme.Block{{Kind: readme.Code, Text: "x", Lines: []readme.Line{{Note: "Look for a word", Command: "rg word", Output: "a word"}}}}}
	a.mu.Unlock()
	waitFor(t, w, "52,311")
	said := w.labels()
	for _, want := range []string{"52k", "GitHub stars", "How to use it", "Type this in a terminal to start it", "Look for a word", "rg word", "a word"} {
		if !strings.Contains(said, want) {
			t.Errorf("the page does not say %q: %s", want, said)
		}
	}
	w.click(t, "Copy")
	if _, text, ok := w.router.WriteClipboard(); !ok || string(text) != "rg" {
		t.Errorf("copied %q", text)
	}
	if said := w.labels(); !strings.Contains(said, "television, ") {
		t.Errorf("a card lost its own words to its stars: %s", said)
	}
}
