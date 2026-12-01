package render

import "testing"

func TestFit(t *testing.T) {
	for _, c := range []struct {
		name         string
		w, h, uw, uh int
		want         int
	}{
		{"small canvas grows", 16, 16, 80, 48, 3},
		{"height limits", 16, 16, 200, 32, 2},
		{"width limits", 64, 8, 130, 100, 2},
		{"exact fit", 32, 24, 64, 48, 2},
		{"too big falls back to 1", 1024, 1024, 80, 48, 1},
		{"one unit short", 33, 10, 32, 100, 1},
		{"tiny screen", 8, 8, 0, 0, 1},
		{"capped", 1, 1, 1000, 1000, MaxZoom},
		{"empty canvas", 0, 0, 80, 48, 1},
	} {
		if got := Fit(c.w, c.h, c.uw, c.uh); got != c.want {
			t.Errorf("%s: Fit(%d,%d,%d,%d) = %d, want %d", c.name, c.w, c.h, c.uw, c.uh, got, c.want)
		}
	}
}

func TestClampStopsPanningAtTheEdges(t *testing.T) {
	// A 100x100 canvas on a 20x10 unit screen at zoom 2 shows 10x5 pixels.
	v := View{Zoom: 2}
	if got := v.Pan(500, 500, 100, 100, 20, 10); got != (View{Zoom: 2, X: 90, Y: 95}) {
		t.Errorf("pan past the end = %+v", got)
	}
	if got := v.Pan(-5, -5, 100, 100, 20, 10); got != (View{Zoom: 2}) {
		t.Errorf("pan past the start = %+v", got)
	}
	// A canvas that fits cannot be panned.
	if got := (View{Zoom: 2}).Pan(3, 3, 8, 4, 20, 10); got != (View{Zoom: 2}) {
		t.Errorf("pan of a canvas that fits = %+v", got)
	}
	// Zoom is kept between 1 and MaxZoom.
	if got := (View{Zoom: 0}).Clamp(10, 10, 20, 20); got.Zoom != 1 {
		t.Errorf("zoom 0 clamps to %d", got.Zoom)
	}
	if got := (View{Zoom: 999}).Clamp(10, 10, 20, 20); got.Zoom != MaxZoom {
		t.Errorf("zoom 999 clamps to %d", got.Zoom)
	}
}

func TestZoomKeepsTheCenter(t *testing.T) {
	// 100x100 canvas, 40x40 unit screen, zoom 1: pixels 30..69 are shown,
	// the center is 50. Zoom 2 shows 20 pixels, 40..59.
	v := View{Zoom: 1, X: 30, Y: 30}
	if got := v.ZoomTo(2, 100, 100, 40, 40); got != (View{Zoom: 2, X: 40, Y: 40}) {
		t.Errorf("zoom in = %+v", got)
	}
	if got := (View{Zoom: 2, X: 40, Y: 40}).ZoomTo(1, 100, 100, 40, 40); got != v {
		t.Errorf("zoom out = %+v", got)
	}
	// Zooming out from the corner stays clamped.
	if got := (View{Zoom: 4}).ZoomTo(1, 100, 100, 40, 40); got != (View{Zoom: 1}) {
		t.Errorf("zoom out at the corner = %+v", got)
	}
}

func TestStepAndFits(t *testing.T) {
	if dx, dy := (View{Zoom: 1}).Step(160, 80); dx != 20 || dy != 10 {
		t.Errorf("step = %d,%d", dx, dy)
	}
	if dx, dy := (View{Zoom: 8}).Step(16, 8); dx != 1 || dy != 1 {
		t.Errorf("small step = %d,%d", dx, dy)
	}
	if !(View{Zoom: 2}).Fits(10, 5, 20, 10) || (View{Zoom: 2}).Fits(11, 5, 20, 10) {
		t.Error("Fits is wrong at the boundary")
	}
}

func TestAxis(t *testing.T) {
	// A 3-pixel axis at zoom 2 on 10 units is centered: 2 blank, 6 drawn, 2 blank.
	got := axis(3, 2, 0, 10)
	want := []int{-1, -1, 0, 0, 1, 1, 2, 2, -1, -1}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("axis = %v, want %v", got, want)
		}
	}
	// Panned: pixels 4.. fill the screen, and the last one is cut off at 6.
	got = axis(6, 3, 4, 8)
	want = []int{4, 4, 4, 5, 5, 5, -1, -1}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("panned axis = %v, want %v", got, want)
		}
	}
}

func TestBackgroundNext(t *testing.T) {
	b := BgChecker
	var names []string
	for range 4 {
		names = append(names, b.String())
		b = b.Next()
	}
	if got := names[0] + " " + names[1] + " " + names[2] + " " + names[3]; got != "checker dark light checker" {
		t.Errorf("cycle = %s", got)
	}
}

// With an even zoom and an aligned start, the two units of every cell map to
// the same canvas pixel (or to none), so no cell has a pixel edge inside it.
func TestAxisAlignedKeepsEdgesOnCellEdges(t *testing.T) {
	for _, c := range []struct{ size, z, n int }{{16, 2, 41}, {16, 4, 79}, {7, 6, 51}, {5, 2, 12}} {
		ys := axisAligned(c.size, c.z, 0, c.n, 2)
		for r := 0; r+1 < c.n; r += 2 {
			if ys[r] != ys[r+1] {
				t.Errorf("size %d zoom %d n %d: cell %d spans pixels %d and %d", c.size, c.z, c.n, r/2, ys[r], ys[r+1])
			}
		}
	}
}

func TestFitEvenRoundsOddZoomsDown(t *testing.T) {
	for _, c := range []struct{ uw, uh, want int }{{48, 48, 2}, {80, 80, 4}, {16, 16, 1}, {32, 32, 2}, {112, 112, 6}} {
		if got := FitEven(16, 16, c.uw, c.uh); got != c.want {
			t.Errorf("FitEven(16,16,%d,%d) = %d, want %d", c.uw, c.uh, got, c.want)
		}
	}
}
