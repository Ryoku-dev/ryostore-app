package kit

import (
	"bytes"
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/design"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/theme"
)

var noticeStyles = []design.Style{design.Lithic, design.Material, design.Adwaita, design.Fluent}

const failureSentence = "The update to ubuntu-24.10 failed halfway through, and everything written so far was rolled back"

// placardFrame lays one exact-window frame of a stack and reports whether a
// thing with this semantic label was drawn; it returns the frame's bytes.
func placardFrame(p *Placard, th *theme.Theme, at time.Time, label string) (drawn bool, encoded []byte) {
	var ops op.Ops
	router := new(input.Router)
	p.Layout(layout.Context{Ops: &ops, Now: at, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(800, 600))}, th)
	router.Frame(&ops)
	var walk func(nodes []input.SemanticNode)
	walk = func(nodes []input.SemanticNode) {
		for _, node := range nodes {
			drawn = drawn || node.Desc.Label == label
			walk(node.Children)
		}
	}
	walk(router.AppendSemantics(nil))
	return drawn, opBytes(&ops)
}

// semanticRect finds the drawn bounds of one labelled thing after a frame.
func semanticRect(p *Placard, th *theme.Theme, at time.Time, label string) (image.Rectangle, bool) {
	var ops op.Ops
	router := new(input.Router)
	p.Layout(layout.Context{Ops: &ops, Now: at, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(800, 600))}, th)
	router.Frame(&ops)
	var found image.Rectangle
	var walk func(nodes []input.SemanticNode) bool
	walk = func(nodes []input.SemanticNode) bool {
		for _, node := range nodes {
			if node.Desc.Label == label && node.Desc.Bounds.Dx() > 0 {
				found = node.Desc.Bounds
				return true
			}
			if walk(node.Children) {
				return true
			}
		}
		return false
	}
	return found, walk(router.AppendSemantics(nil))
}

func TestPlacardFailureStandsTenSecondsInEveryStyle(t *testing.T) {
	for _, style := range noticeStyles {
		t.Run(fmt.Sprint(style), func(t *testing.T) { failureStandsTen(t, designTheme(style)) })
	}
}

func failureStandsTen(t *testing.T, th *theme.Theme) {
	start := time.Unix(1000, 0)
	p := &Placard{}
	p.PushFailure(start, "The update failed halfway through", "See why")
	placardFrame(p, th, start, "See why") // the first frame only starts the swell
	if drawn, _ := placardFrame(p, th, start.Add(9900*time.Millisecond), "See why"); !drawn {
		t.Fatal("a failure notice was gone before its ten seconds")
	}
	placardFrame(p, th, start.Add(10*time.Second), "See why") // the frame its way out begins in
	if len(p.entries) != 0 || len(p.leaving) != 1 {
		t.Fatalf("the expired failure did not leave the way a dismissal does: %d live, %d leaving", len(p.entries), len(p.leaving))
	}
	placardFrame(p, th, start.Add(13*time.Second), "See why")
	if len(p.leaving) != 0 {
		t.Fatal("the failure notice outlived its way out")
	}
	if drawn, _ := placardFrame(p, th, start.Add(14*time.Second), "See why"); drawn {
		t.Fatal("a left failure notice came back")
	}

	life := th.Spec().Motion.PlacardLife // Material's is ten seconds, the others' five
	plain := &Placard{}
	plain.Push(start, "Wallpaper changed", "Undo")
	placardFrame(plain, th, start, "Undo")
	if drawn, _ := placardFrame(plain, th, start.Add(life-100*time.Millisecond), "Undo"); !drawn {
		t.Fatal("a plain notice no longer stands its style's time")
	}
	placardFrame(plain, th, start.Add(life), "Undo")
	if len(plain.entries) != 0 || len(plain.leaving) != 1 {
		t.Fatal("a plain notice outlived its style's time")
	}
}

func TestPlacardFailureStandsStillWhileHeld(t *testing.T) {
	th := partsTh()
	start := time.Unix(1000, 0)
	p := &Placard{}
	p.PushFailure(start, "The update failed halfway through", "See why")
	var ops op.Ops
	router := new(input.Router)
	frame := func(at time.Duration, at2 f32.Point) {
		ops.Reset()
		router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at2})
		p.Layout(layout.Context{Ops: &ops, Now: start.Add(at), Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(800, 600))}, th)
		router.Frame(&ops)
	}
	frame(0, f32.Pt(400, 552)) // the lone placard spans x 120 to 680, y 528 to 576
	for i := 1; i <= 20; i++ {
		frame(time.Duration(i)*time.Second, f32.Pt(400, 552))
	}
	if len(p.entries) != 1 {
		t.Fatal("a held failure notice ran out under the pointer")
	}
	frame(21*time.Second, f32.Pt(10, 10))
	frame(22*time.Second, f32.Pt(10, 10))
	if len(p.entries) != 1 {
		t.Fatal("the held notice closed the moment the pointer left")
	}
	for i := 23; i <= 29; i++ {
		frame(time.Duration(i)*time.Second, f32.Pt(10, 10))
	}
	if len(p.entries) != 1 {
		t.Fatal("the held notice lost its life: it should resume at nine seconds")
	}
	frame(30*time.Second, f32.Pt(10, 10))
	if len(p.entries) != 0 {
		t.Fatal("the failure notice outlived its resumed life after the pointer left")
	}
}

func TestPlacardFailureBladeDrainsAcrossItsWholeLife(t *testing.T) {
	th := partsTh()
	start := time.Unix(1000, 0)
	p := &Placard{}
	words := func(fail bool, left time.Duration) []byte {
		entry := &placardEntry{text: "Sync failed", action: "Retry", fail: fail, left: left, last: start}
		var ops op.Ops
		router := new(input.Router)
		gtx := shapeContext(&ops, 1)
		gtx.Source = router.Source()
		gtx.Constraints = layout.Exact(image.Pt(560, 600))
		p.layoutWords(gtx, th, entry, image.Rect(0, 0, 560, 48))
		return opBytes(&ops)
	}
	five, ten := 5*time.Second, 10*time.Second
	if !bytes.Equal(words(true, five), words(false, five/2)) {
		t.Fatal("a failure's blade at half its ten seconds is not the half-life blade a plain notice draws")
	}
	if bytes.Equal(words(true, five), words(true, ten)) {
		t.Fatal("the failure's blade stood full at five seconds")
	}
	if bytes.Equal(words(true, ten), words(true, 0)) {
		t.Fatal("the failure's blade stood full at its end")
	}
}

func TestFailureWordsMayTakeTwoLines(t *testing.T) {
	wall := strings.Repeat(failureSentence+" and it tried a third time, ", 6)
	for _, style := range noticeStyles {
		th := designTheme(style)
		p := &Placard{}
		var ops op.Ops
		router := new(input.Router)
		gtx := shapeContext(&ops, 1)
		gtx.Source = router.Source()
		gtx.Constraints = layout.Exact(image.Pt(560, 600))
		lay := func(entry *placardEntry) (int, int) {
			if th.Spec().Look.Layer {
				return p.layoutSoft(gtx, th, entry, 1).Size.Y, entry.lines
			}
			return p.layoutEntry(gtx, th, entry, 1, false).Size.Y, entry.lines
		}
		base := dp(gtx, th.Spec().Size.PlacardHeight)
		tall := base + gtx.Sp(th.T.Body.Line)
		if got, lines := lay(&placardEntry{text: failureSentence, action: "Retry", fail: true}); got != tall || lines != 2 {
			t.Errorf("%v: long failure words are %d high in %d lines, want %d in two", style, got, lines, tall)
		}
		if got, lines := lay(&placardEntry{text: wall, action: "Retry", fail: true}); got != tall || lines != 2 {
			t.Errorf("%v: a wall of failure words is %d high in %d lines, want %d in two", style, got, lines, tall)
		}
		if got, lines := lay(&placardEntry{text: "Sync failed", action: "Retry", fail: true}); got != base || lines != 1 {
			t.Errorf("%v: a one-line failure is %d high in %d lines, want %d in one", style, got, lines, base)
		}
		if got, lines := lay(&placardEntry{text: failureSentence, action: "Retry"}); got != base || lines != 0 {
			t.Errorf("%v: a plain notice was measured into %d lines of %d high, want %d", style, lines, got, base)
		}
	}
}

func TestStackedFailuresKeepTheirGap(t *testing.T) {
	for _, style := range noticeStyles {
		th := designTheme(style)
		start := time.Unix(1000, 0)
		p := &Placard{}
		p.PushFailure(start, failureSentence, "Retry")
		p.Push(start, "Wallpaper changed", "Undo")
		placardFrame(p, th, start, "Retry") // start the swell so later frames are settled
		top, ok := semanticRect(p, th, start.Add(time.Second), "Retry")
		if !ok {
			t.Fatalf("%v: the stacked failure is not on screen", style)
		}
		bottom, ok := semanticRect(p, th, start.Add(time.Second), "Undo")
		if !ok {
			t.Fatalf("%v: the stacked notice is not on screen", style)
		}
		if gap := bottom.Min.Y - top.Max.Y; gap < dp(shapeContext(new(op.Ops), 1), th.Spec().Size.PlacardStackGap) {
			t.Errorf("%v: stacked notices share space: %v above %v", style, top, bottom)
		}
	}
}

func TestShortFailureLooksLikeAPlainNotice(t *testing.T) {
	for _, style := range noticeStyles {
		th := designTheme(style)
		start := time.Unix(1000, 0)
		plain := &Placard{}
		plain.Push(start, "Wallpaper changed", "Undo")
		failure := &Placard{}
		failure.PushFailure(start, "Wallpaper changed", "Undo")
		placardFrame(plain, th, start, "Undo")
		placardFrame(failure, th, start, "Undo")
		said, saidBytes := placardFrame(plain, th, start.Add(th.Spec().Motion.PlacardLife/5), "Undo") // four fifths left
		stands, standsBytes := placardFrame(failure, th, start.Add(2*time.Second), "Undo")            // and here
		if !said || !stands {
			t.Fatalf("%v: a notice was not on screen where the two were compared", style)
		}
		if !bytes.Equal(saidBytes, standsBytes) {
			t.Errorf("%v: a short failure does not draw as today's notice does at the same share of its life", style)
		}
	}
}

// Good news must not take a failure away: when the stack is full, a plain notice makes room first.
func TestAFailureIsNotPushedOutByPlainNotices(t *testing.T) {
	now := time.Unix(100, 0)
	stack := func(p *Placard) (out []string) {
		for _, entry := range p.entries {
			out = append(out, entry.text)
		}
		return out
	}
	var p Placard
	p.PushFailure(now, "failed", "See why")
	for _, text := range []string{"one", "two", "three", "four"} {
		p.Push(now, text, "")
	}
	if got := stack(&p); !slices.Equal(got, []string{"failed", "three", "four"}) {
		t.Errorf("a failure and four plain notices left %q", got)
	}
	p = Placard{}
	for _, text := range []string{"a", "b", "c", "d"} {
		p.PushFailure(now, text, "See why")
	}
	if got := stack(&p); !slices.Equal(got, []string{"b", "c", "d"}) {
		t.Errorf("four failures left %q, want the newest three", got)
	}
}
