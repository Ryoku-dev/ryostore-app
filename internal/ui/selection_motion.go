package ui

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
)

type railSelection struct {
	start               time.Time
	fromTop, fromBottom float32
	top, bottom         float32
	ready               bool
}

func (s *railSelection) sample(now time.Time) (float32, float32, bool) {
	if s.start.IsZero() {
		return s.top, s.bottom, false
	}
	t := float32(now.Sub(s.start)) / float32(360*time.Millisecond)
	if t >= 1 {
		return s.top, s.bottom, false
	}
	lead := anim.EaseChisel(max(0, min(1, t/0.72)))
	tail := anim.EaseChisel(max(0, min(1, (t-0.16)/0.84)))
	if s.top < s.fromTop {
		lead, tail = tail, lead
	}
	return s.fromTop + (s.top-s.fromTop)*tail, s.fromBottom + (s.bottom-s.fromBottom)*lead, true
}

func (s *railSelection) target(now time.Time, top, bottom float32, reduce bool) {
	if !s.ready || reduce {
		s.ready = true
		s.top, s.bottom = top, bottom
		s.start = time.Time{}
		return
	}
	if s.top == top && s.bottom == bottom {
		return
	}
	s.fromTop, s.fromBottom, _ = s.sample(now)
	s.top, s.bottom = top, bottom
	s.start = now
}

func (s *railSelection) draw(gtx layout.Context, top, bottom float32, offset int, reduce bool) {
	s.target(gtx.Now, top, bottom, reduce)
	a, b, moving := s.sample(gtx.Now)
	a -= float32(offset)
	b -= float32(offset)
	w := float32(gtx.Constraints.Min.X)
	cut := float32(gtx.Dp(8))
	ink := blendColor(colors.rail, colors.accent, 0.15)
	if !moving || sharedTheme.Design.Profile().Round {
		kit.Fill(gtx, sharedTheme, image.Rect(0, int(a), int(w), int(b)), int(cut), ink)
	} else {
		bow := min(cut*0.65, max(0, b-a-(bottom-top))*0.08)
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(f32.Pt(cut, a))
		p.LineTo(f32.Pt(w-cut, a))
		p.QuadTo(f32.Pt(w, a), f32.Pt(w-bow, a+cut))
		p.QuadTo(f32.Pt(w+bow, (a+b)/2), f32.Pt(w-bow, b-cut))
		p.QuadTo(f32.Pt(w, b), f32.Pt(w-cut, b))
		p.LineTo(f32.Pt(cut, b))
		p.QuadTo(f32.Pt(0, b), f32.Pt(bow, b-cut))
		p.QuadTo(f32.Pt(-bow, (a+b)/2), f32.Pt(bow, a+cut))
		p.QuadTo(f32.Pt(0, a), f32.Pt(cut, a))
		p.Close()
		paint.FillShape(gtx.Ops, ink, clip.Outline{Path: p.End()}.Op())
	}
	if moving {
		gtx.Execute(op.InvalidateCmd{})
	}
}
