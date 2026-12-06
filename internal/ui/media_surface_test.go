package ui

import "testing"

func TestFeatherHasSmoothEndpoints(t *testing.T) {
	const start, end = 0.2, 1.0
	if featherOpacity(0, start, end) != 1 || featherOpacity(end, start, end) != 0 {
		t.Fatal("feather endpoints do not match the surrounding surface")
	}
	previous := 1.0
	for i := 0; i <= 1024; i++ {
		next := featherOpacity(float64(i)/1024, start, end)
		if next > previous || next < 0 {
			t.Fatal("non-monotonic opacity")
		}
		previous = next
	}
	if 1-featherOpacity(start+0.001, start, end) > 0.00001 || featherOpacity(end-0.001, start, end) > 0.00001 {
		t.Fatal("abrupt slope at feather endpoint")
	}
}
