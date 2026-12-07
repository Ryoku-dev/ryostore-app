package ui

import (
	"testing"
	"time"
)

func TestRailSelectionRetargetAndSnap(t *testing.T) {
	var s railSelection
	now := time.Unix(100, 0)
	s.target(now, 10, 40, false)
	s.target(now, 90, 120, false)
	a, b, moving := s.sample(now.Add(100 * time.Millisecond))
	if !moving || b-a <= 30 {
		t.Fatal("selection did not stretch")
	}
	s.target(now.Add(100*time.Millisecond), 50, 80, false)
	x, y, _ := s.sample(now.Add(100 * time.Millisecond))
	if x != a || y != b {
		t.Fatal("retarget jumped")
	}
	x, y, moving = s.sample(now.Add(time.Second))
	if x != 50 || y != 80 || moving {
		t.Fatal("selection did not settle")
	}
	s.target(now, 5, 35, true)
	x, y, moving = s.sample(now)
	if x != 5 || y != 35 || moving {
		t.Fatal("reduced motion did not snap")
	}
}

func TestTabSelectionHorizontalGlide(t *testing.T) {
	var s tabSelection
	now := time.Unix(100, 0)
	s.target(now, 0, 56, false)
	s.target(now, 62, 148, false)
	l, r, moving := s.sample(now.Add(120 * time.Millisecond))
	if !moving || l <= 0 || r <= 56 || r >= 148 {
		t.Fatalf("expected horizontal glide between tabs, got [%v, %v] moving=%v", l, r, moving)
	}
	l, r, moving = s.sample(now.Add(time.Second))
	if moving || l != 62 || r != 148 {
		t.Fatalf("expected settled tab bounds [62, 148], got [%v, %v] moving=%v", l, r, moving)
	}
}
