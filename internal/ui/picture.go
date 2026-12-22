package ui

import (
	"bytes"
	"image"
	"image/gif"
	"io"
	"strings"
	"sync"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"golang.org/x/image/draw"

	"github.com/Ryoku-dev/ryostore-app/internal/desktopcatalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

// A gallery's id with smallPicture after it holds the same pictures at the size
// of a card. Whole screenshots are ten times as large, and a list shows many.
const (
	smallPicture = "#small"
	smallWidth   = 1024
	// smallKept is how many stay in memory, about 140 MB of them
	smallKept = 60
)

func pictureWidth(id string) int {
	if strings.HasSuffix(id, smallPicture) {
		return smallWidth
	}
	return 0
}

// decodePicture reads a picture and shrinks one wider than width; 0 keeps it.
func decodePicture(data []byte, width int) (paint.ImageOp, bool) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 32_000_000/cfg.Height {
		return paint.ImageOp{}, false
	}
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return paint.ImageOp{}, false
	}
	if format == "gif" {
		img = gifStill(data, img)
	}
	if width > 0 && cfg.Width > width {
		small := image.NewRGBA(image.Rect(0, 0, width, max(1, cfg.Height*width/cfg.Width)))
		draw.CatmullRom.Scale(small, small.Bounds(), img, img.Bounds(), draw.Src, nil)
		img = small
	}
	return paint.NewImageOp(img), true
}

// gifPixels bounds what a recording may take in memory while one frame of it is
// drawn, a byte a pixel.
const gifPixels = 80 << 20

var oneGif sync.Mutex

// gifStill is a frame from the middle of a recording. The first one is mostly an
// empty terminal. What is not a whole recording gives first back.
func gifStill(data []byte, first image.Image) image.Image {
	head, frames := gifFrames(data)
	n := len(frames) / 2
	if n == 0 {
		return first
	}
	total := 0
	for i := range n {
		if total += frames[i].area; total > gifPixels {
			n = i
			break
		}
	}
	if n == 0 {
		return first
	}
	oneGif.Lock()
	defer oneGif.Unlock()
	// the recording up to that frame is itself a whole one once it is closed
	all, err := gif.DecodeAll(io.MultiReader(bytes.NewReader(data[:frames[n-1].end]), strings.NewReader(";")))
	if err != nil {
		return first
	}
	canvas := image.NewRGBA(image.Rectangle{Max: head})
	for i, frame := range all.Image {
		draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
		if all.Disposal[i] == gif.DisposalBackground && i < len(all.Image)-1 {
			draw.Draw(canvas, frame.Bounds(), image.Transparent, image.Point{}, draw.Src)
		}
	}
	return canvas
}

type gifFrame struct{ area, end int }

// gifFrames walks a recording's blocks without unpacking them: the size of its
// screen, and how large each frame is and where it ends.
func gifFrames(data []byte) (size image.Point, frames []gifFrame) {
	if len(data) < 13 {
		return
	}
	word := func(at int) int { return int(data[at]) | int(data[at+1])<<8 }
	table := func(flags byte) int {
		if flags&0x80 == 0 {
			return 0
		}
		return 3 << (flags&7 + 1)
	}
	size = image.Pt(word(6), word(8))
	at := 13 + table(data[10])
	for at < len(data) {
		area := -1
		switch data[at] {
		case '!':
			at += 2
		case ',':
			if at+10 >= len(data) {
				return
			}
			area = word(at+5) * word(at+7)
			at += 11 + table(data[at+9])
		default:
			return
		}
		for at < len(data) && data[at] != 0 {
			at += int(data[at]) + 1
		}
		if at++; at > len(data) {
			return
		}
		if area >= 0 {
			frames = append(frames, gifFrame{area, at})
		}
	}
	return
}

// keepSmall notes that a small picture arrived and lets the oldest go. One that
// is scrolled back to is read again from the disk.
func (a *App) keepSmall(id string) {
	if pictureWidth(id) == 0 {
		return
	}
	a.smallOrder = append(a.smallOrder, id)
	if len(a.smallOrder) > smallKept {
		delete(a.screenshots, a.smallOrder[0])
		a.smallOrder = a.smallOrder[1:]
	}
}

// dropGalleries lets go of the whole screenshots of a page that was left. Of
// the banner's only the first stays, which is the one it shows.
func (a *App) dropGalleries() {
	banner := map[string]bool{}
	for _, p := range a.promotions() {
		if p.desktop != nil {
			banner[desktopArtworkID(*p.desktop)] = true
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for id, shots := range a.screenshots {
		switch {
		case pictureWidth(id) > 0, strings.HasPrefix(id, "ryoku:"), strings.HasPrefix(id, "community:"), strings.HasPrefix(id, "spot:"):
		case banner[id]:
			for i := range shots {
				if i > 0 {
					delete(shots, i)
				}
			}
		default:
			delete(a.screenshots, id)
		}
	}
}

// entryPicture is one picture of a desktop item, small for a card, or nothing
// while it loads.
func (a *App) entryPicture(e desktopcatalog.Entry, index int, small bool) (paint.ImageOp, bool) {
	urls := e.Artwork()
	if index >= len(urls) {
		return paint.ImageOp{}, false
	}
	id := desktopArtworkID(e) + choose(small, smallPicture, "")
	if art, ok := a.screenshot(id, index); ok {
		return art, true
	}
	if a.win != nil {
		a.loadDesktopArtwork(id, index, urls[index], e)
	}
	return paint.ImageOp{}, false
}

// fitPicture lays a picture into a frame. One of about the frame's own shape
// fills it. Any other is shown whole, and never larger than it is, so nothing
// is stretched, cropped away or blurred.
func fitPicture(gtx layout.Context, size image.Point, art paint.ImageOp) layout.Dimensions {
	gtx.Constraints = layout.Exact(size)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	px := art.Size()
	if px.X <= 0 || px.Y <= 0 || size.Y <= 0 {
		return layout.Dimensions{Size: size}
	}
	shape := float32(px.X) / float32(px.Y) / (float32(size.X) / float32(size.Y))
	if fits := shape > 0.9 && shape < 1.11; fits && px.X*5 >= size.X*4 {
		return widget.Image{Src: art, Fit: widget.Cover, Position: layout.Center}.Layout(gtx)
	}
	return wholePicture(gtx, size, art)
}

// wholePicture shows all of a picture, never larger than it is.
func wholePicture(gtx layout.Context, size image.Point, art paint.ImageOp) layout.Dimensions {
	gtx.Constraints = layout.Exact(size)
	layout.Center.Layout(gtx, widget.Image{Src: art, Fit: widget.ScaleDown, Position: layout.Center, Scale: 1 / max(gtx.Metric.PxPerDp, 0.01)}.Layout)
	return layout.Dimensions{Size: size}
}

// cardPicture is a desktop item's picture in a card or a row.
func (a *App) cardPicture(gtx layout.Context, e desktopcatalog.Entry, size image.Point) layout.Dimensions {
	gtx.Constraints = layout.Exact(size)
	if size.X <= 0 || size.Y <= 0 {
		return layout.Dimensions{}
	}
	fill(gtx, colors.surface2)
	if art, ok := a.entryPicture(a.pictured(e), 0, true); ok {
		return fitPicture(gtx, size, art)
	}
	layout.Center.Layout(gtx, heading(a.theme, 15, e.Release.Name, colors.subtle).Layout)
	return layout.Dimensions{Size: size}
}

// appPicture is an app's first screenshot at the size of a card.
func (a *App) appPicture(gtx layout.Context, item model.Application) (paint.ImageOp, bool) {
	a.loadLocalPreview(item.ID)
	id := item.ID + smallPicture
	if art, ok := a.screenshot(id, 0); ok {
		return art, true
	}
	if art, ok := a.screenshot(item.ID, 0); ok {
		return art, true
	}
	if a.win == nil || !a.lingers(gtx, item.ID) {
		return paint.ImageOp{}, false
	}
	a.fetchMetadata(item)
	if data, ok := a.metadataFor(item.ID); ok && len(data.Screenshots) > 0 {
		a.loadImageAsset(id, "screenshot", 0, cardURLs(data.Screenshots[0].URLs))
	} else if len(item.Screenshots) > 0 {
		a.loadImageAsset(id, "screenshot", 0, item.Screenshots[:1])
	}
	return paint.ImageOp{}, false
}
