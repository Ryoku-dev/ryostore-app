package ui

import (
	"image"
	"math"
	"os"
	"sync/atomic"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/io/semantic"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// The store reads its catalogue before it has a page to show. Meanwhile a small
// window says what is opening: the mark and the line under it come up through a
// halftone, and the dots at the foot move until the store is there.

var storeSlogan = i18n.T("Make Ryoku yours.")

const (
	// splashAppID is not the store's own: Ryoku opens that one maximised.
	splashAppID = WindowAppID + ".splash"
	splashIn    = 760 * time.Millisecond
)

type splash struct {
	win   *app.Window
	theme *material.Theme
	still bool
	up    chan struct{} // closed once the window is there, or never will be
	began time.Time
	done  atomic.Bool
}

func openSplash(still bool) *splash {
	s := &splash{win: new(app.Window), theme: newTheme(), still: still, up: make(chan struct{})}
	// the store's window lays out its first page beside this one, and a shaper
	// serves one at a time
	s.theme.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(shippedFonts))
	size := app.Size(420, 300)
	s.win.Option(app.Title("Ryostore"), app.Decorated(false), size, app.MinSize(420, 300), app.MaxSize(420, 300))
	app.ID = splashAppID
	go s.loop()
	return s
}

func (s *splash) loop() {
	var ops op.Ops
	for first := true; ; first = false {
		e := s.win.Event()
		if first {
			s.began = time.Now()
			close(s.up)
		}
		switch e := e.(type) {
		case app.DestroyEvent:
			if e.Err == nil && !s.done.Load() {
				os.Exit(0) // closed by hand before the store was there
			}
			return
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			at := gtx.Now.Sub(s.began)
			if s.still {
				at = -1
			} else {
				gtx.Execute(op.InvalidateCmd{})
			}
			drawSplash(gtx, s.theme, at)
			e.Frame(gtx.Ops)
		}
	}
}

// played waits until the mark is whole: a window gone in a blink is worse than
// none.
func (s *splash) played() {
	<-s.up
	if !s.still {
		time.Sleep(time.Until(s.began.Add(splashIn)))
	}
}

func (s *splash) close() {
	if s != nil && !s.done.Swap(true) {
		go s.win.Perform(system.ActionClose)
	}
}

// drawSplash is the window at a moment since it opened; before the start is the
// finished picture, for those who want nothing to move.
func drawSplash(gtx layout.Context, th *material.Theme, at time.Duration) {
	size := gtx.Constraints.Max
	fill(gtx, colors.bg)
	seconds := float32(at.Seconds())
	in := func(from, to float32) float32 {
		if at < 0 {
			return 1
		}
		return max(0, min(1, (seconds-from)/(to-from)))
	}
	splashField(gtx, size, seconds, in(0, 0.7), at < 0)

	semantic.LabelOp(i18n.Tf("Ryostore is opening. %s", storeSlogan)).Add(gtx.Ops)
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		line := label(th, 15, storeSlogan, colors.subtle)
		line.Alignment = text.Middle
		return layout.Inset{Bottom: 34}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return throughDots(gtx, 6, in(0.04, 0.6), func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(92), gtx.Dp(92)))
						return widget.Image{Src: storeMark, Fit: widget.Contain}.Layout(gtx)
					})
				}),
				layout.Rigid(layout.Spacer{Height: 16}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return throughDots(gtx, 5, in(0.16, 0.68), heading(th, 24, "Ryostore", colors.bright).Layout)
				}),
				layout.Rigid(layout.Spacer{Height: 4}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return throughDots(gtx, 4, in(0.28, 0.76), line.Layout)
				}),
			)
		})
	})
}

var storeMark = func() paint.ImageOp {
	data, err := officialIcons.ReadFile("assets/ryostore.png")
	if err != nil {
		panic(err)
	}
	return paint.NewImageOp(decodeMark(data))
}()

// throughDots shows content through dots that grow from the left until they
// meet, as a halftone fills in.
func throughDots(gtx layout.Context, cell unit.Dp, shown float32, content layout.Widget) layout.Dimensions {
	if shown >= 1 {
		return content(gtx)
	}
	record := op.Record(gtx.Ops)
	dims := content(gtx)
	call := record.Stop()
	step := float32(gtx.Dp(cell))
	var dots clip.Path
	dots.Begin(gtx.Ops)
	eachDot(dims.Size, step, func(at f32.Point) {
		late := at.X / float32(max(1, dims.Size.X)) * 0.55
		if grown := max(0, min(1, (shown-late)/0.45)); grown > 0 {
			addDot(&dots, at, step*0.75*grown)
		}
	})
	defer clip.Outline{Path: dots.End()}.Op().Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return dims
}

// splashField are the dots at the foot, larger the lower they are, with a slow
// swell going through them.
func splashField(gtx layout.Context, size image.Point, seconds, shown float32, still bool) {
	step := float32(gtx.Dp(9))
	var dots clip.Path
	dots.Begin(gtx.Ops)
	w, h := float32(max(1, size.X)), float32(max(1, size.Y))
	eachDot(size, step, func(at f32.Point) {
		low := (at.Y/h - 0.7) / 0.3
		if low <= 0 {
			return
		}
		swell := float32(0.86)
		if !still {
			swell = 0.78 + 0.22*float32(math.Sin(float64(at.X/w*7-at.Y/h*3-seconds*3.4)))
		}
		if r := step * 0.52 * low * swell * shown; r > 0.35 {
			addDot(&dots, at, r)
		}
	})
	paint.FillShape(gtx.Ops, blendColor(colors.bg, colors.accent, 0.42), clip.Outline{Path: dots.End()}.Op())
}

// eachDot walks a halftone's screen: rows a half step apart, every other one
// moved aside.
func eachDot(size image.Point, step float32, do func(f32.Point)) {
	if step < 1 {
		return
	}
	for row := 0; float32(row)*step/2 <= float32(size.Y)+step; row++ {
		for x := float32(row%2) * step / 2; x <= float32(size.X)+step; x += step {
			do(f32.Pt(x, float32(row)*step/2))
		}
	}
}

func addDot(p *clip.Path, at f32.Point, r float32) {
	const sides = 8
	// each side is one curve, with its handle where the two tangents meet
	out := r / float32(math.Cos(math.Pi/sides))
	on := func(turn, r float32) f32.Point {
		sin, cos := math.Sincos(float64(turn) * 2 * math.Pi / sides)
		return at.Add(f32.Pt(r*float32(cos), r*float32(sin)))
	}
	p.MoveTo(on(0, r))
	for i := range sides {
		p.QuadTo(on(float32(i)+0.5, out), on(float32(i)+1, r))
	}
	p.Close()
}
