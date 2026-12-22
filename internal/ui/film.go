package ui

import (
	"bytes"
	"context"
	"image"
	"image/gif"
	"io"
	"os"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"golang.org/x/image/draw"
)

// film plays a recording that is a picture of a page. One frame at a time is
// unpacked, ahead of its turn and off the window's goroutine: a whole recording
// can take gigabytes.
type film struct {
	url  string
	stop context.CancelFunc
	// frames are the ones to come. It is closed when url is no recording.
	frames chan filmFrame
	// free takes back the picture of a frame that was replaced
	free chan *image.RGBA

	shown, next filmFrame
	until       time.Time // when the next one is due
	over        bool
}

type filmFrame struct {
	canvas *image.RGBA
	art    paint.ImageOp
	lasts  time.Duration
}

// playing is the frame of a recording to draw now, false for a still picture
// and while the first frame is not here.
func (a *App) playing(gtx layout.Context, url string) (paint.ImageOp, bool) {
	if url == "" || a.motionReduced() {
		a.stopFilm()
		return paint.ImageOp{}, false
	}
	if a.film == nil || a.film.url != url {
		a.stopFilm()
		a.film = startFilm(url)
	}
	return a.film.frame(gtx)
}

func (a *App) stopFilm() {
	if a.film != nil {
		a.film.stop()
		a.film = nil
	}
}

func startFilm(url string) *film {
	ctx, stop := context.WithCancel(context.Background())
	f := &film{url: url, stop: stop, frames: make(chan filmFrame, 1), free: make(chan *image.RGBA, 8)}
	go func() {
		defer close(f.frames)
		file, err := os.Open(imageCachePath(url))
		if err != nil {
			return
		}
		defer file.Close()
		mark := make([]byte, 4)
		if _, err := io.ReadFull(file, mark); err != nil || string(mark) != "GIF8" {
			return
		}
		rest, err := io.ReadAll(file)
		if err != nil {
			return
		}
		f.play(ctx, append(mark, rest...))
	}()
	return f
}

// play sends the frames of a recording, over and over.
func (f *film) play(ctx context.Context, data []byte) {
	size, parts := gifFrames(data)
	if len(parts) < 2 || size.X <= 0 || size.Y <= 0 || size.X > 32_000_000/size.Y {
		return
	}
	head := 13
	if data[10]&0x80 != 0 {
		head += 3 << (data[10]&7 + 1)
	}
	canvas := image.NewRGBA(image.Rectangle{Max: size})
	for {
		clear(canvas.Pix)
		at := head
		for _, part := range parts {
			// the head and one frame of a recording are a whole one once it is closed
			one, err := gif.DecodeAll(io.MultiReader(bytes.NewReader(data[:head]), bytes.NewReader(data[at:part.end]), strings.NewReader(";")))
			at = part.end
			if err != nil || len(one.Image) != 1 {
				return
			}
			img, before := one.Image[0], (*image.RGBA)(nil)
			bounds := img.Bounds()
			if one.Disposal[0] == gif.DisposalPrevious {
				before = image.NewRGBA(bounds)
				draw.Draw(before, bounds, canvas, bounds.Min, draw.Src)
			}
			draw.Draw(canvas, bounds, img, bounds.Min, draw.Over)

			var out *image.RGBA
			select {
			case out = <-f.free:
			default:
				out = image.NewRGBA(canvas.Rect)
			}
			copy(out.Pix, canvas.Pix)
			lasts := time.Duration(one.Delay[0]) * 10 * time.Millisecond
			if lasts < 20*time.Millisecond {
				lasts = 100 * time.Millisecond // what browsers make of no time at all
			}
			select {
			case f.frames <- filmFrame{canvas: out, art: paint.NewImageOp(out), lasts: lasts}:
			case <-ctx.Done():
				return
			}

			switch {
			case before != nil:
				draw.Draw(canvas, bounds, before, bounds.Min, draw.Src)
			case one.Disposal[0] == gif.DisposalBackground:
				draw.Draw(canvas, bounds, image.Transparent, image.Point{}, draw.Src)
			}
		}
	}
}

// frame turns to the next frame when it is due, and asks for the one after it.
func (f *film) frame(gtx layout.Context) (paint.ImageOp, bool) {
	for !f.over {
		if f.next.canvas == nil {
			select {
			case next, ok := <-f.frames:
				f.next, f.over = next, !ok
			default:
			}
		}
		if f.next.canvas == nil || gtx.Now.Before(f.until) {
			break
		}
		if f.shown.canvas != nil {
			select {
			case f.free <- f.shown.canvas:
			default:
			}
		}
		f.shown, f.next = f.next, filmFrame{}
		// after a pause, such as a hidden window, it goes on from here
		if f.until = f.until.Add(f.shown.lasts); f.until.Before(gtx.Now) {
			f.until = gtx.Now.Add(f.shown.lasts)
		}
	}
	if !f.over {
		at := f.until
		if !at.After(gtx.Now) {
			at = gtx.Now.Add(10 * time.Millisecond) // it is still being unpacked
		}
		gtx.Execute(op.InvalidateCmd{At: at})
	}
	return f.shown.art, f.shown.canvas != nil
}
