package raster

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

var everywhere = doc.Rect{X: -100, Y: -100, W: 200, H: 200}

func collect(draw func(visit func(x, y int))) []doc.Point {
	set := map[doc.Point]bool{}
	draw(func(x, y int) { set[doc.Point{X: x, Y: y}] = true })
	var out []doc.Point
	for p := range set {
		out = append(out, p)
	}
	return sorted(out)
}

// picture draws pts in their bounding box, one row per line.
func picture(pts []doc.Point) string {
	if len(pts) == 0 {
		return ""
	}
	x0, y0, x1, y1 := pts[0].X, pts[0].Y, pts[0].X, pts[0].Y
	for _, p := range pts {
		x0, y0, x1, y1 = min(x0, p.X), min(y0, p.Y), max(x1, p.X), max(y1, p.Y)
	}
	var b strings.Builder
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if slices.Contains(pts, doc.Point{X: x, Y: y}) {
				b.WriteByte('o')
			} else {
				b.WriteByte('.')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func connected8(pts []doc.Point) bool {
	if len(pts) == 0 {
		return true
	}
	set := map[doc.Point]bool{}
	for _, p := range pts {
		set[p] = true
	}
	seen := map[doc.Point]bool{pts[0]: true}
	stack := []doc.Point{pts[0]}
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				q := doc.Point{X: p.X + dx, Y: p.Y + dy}
				if set[q] && !seen[q] {
					seen[q] = true
					stack = append(stack, q)
				}
			}
		}
	}
	return len(seen) == len(pts)
}

func TestEllipseShapes(t *testing.T) {
	tests := []struct {
		e       Ellipse
		outline bool
		want    string
	}{
		// A 3-px circle is a plus, as the midpoint algorithm draws it.
		{Ellipse{CX2: 1, CY2: 1, RX: 1, RY: 1}, false, ".o.\nooo\n.o.\n"},
		{Ellipse{RX: 1, RY: 1}, false, "oo\noo\n"},
		{Ellipse{CX2: 1, CY2: 1, RX: 2, RY: 2}, false, ".ooo.\nooooo\nooooo\nooooo\n.ooo.\n"},
		{Ellipse{RX: 4, RY: 4}, true, "" +
			"..oooo..\n" +
			".o....o.\n" +
			"o......o\n" +
			"o......o\n" +
			"o......o\n" +
			"o......o\n" +
			".o....o.\n" +
			"..oooo..\n"},
		{Ellipse{CX2: 1, CY2: 1, RX: 5, RY: 2}, true, "" +
			"..ooooooo..\n" +
			".o.......o.\n" +
			"o.........o\n" +
			".o.......o.\n" +
			"..ooooooo..\n"},
		// A thin ellipse reaches the ends of its bounds.
		{Ellipse{RX: 1, RY: 4}, false, "oo\noo\noo\noo\noo\noo\noo\noo\n"},
		{Ellipse{CX2: 1, RX: 1, RY: 6}, false, ".o.\nooo\nooo\nooo\nooo\nooo\nooo\nooo\nooo\nooo\nooo\n.o.\n"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%+v/%t", tt.e, tt.outline), func(t *testing.T) {
			got := picture(collect(func(v func(x, y int)) { tt.e.Draw(tt.outline, everywhere, v) }))
			if got != tt.want {
				t.Fatalf("got\n%swant\n%s", got, tt.want)
			}
		})
	}
}

// TestEllipseProperties checks ellipses of radii 1..12 with whole and .5
// centers: the fill covers exactly its bounds, both shapes are symmetric
// in both axes (and circles across the diagonal), and the outline is
// part of the fill, the fill's edge is on the outline, and the outline is
// 8-connected with no L-corner that could be removed (D69). Doubles that
// symmetry forces, such as the 2x2 cap of an even-height ellipse, stay.
func TestEllipseProperties(t *testing.T) {
	for rx := 1; rx <= 12; rx++ {
		for ry := 1; ry <= 12; ry++ {
			for _, c := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}, {7, -4}} {
				e := Ellipse{CX2: c[0], CY2: c[1], RX: rx, RY: ry}
				fill := collect(func(v func(x, y int)) { e.Draw(false, everywhere, v) })
				line := collect(func(v func(x, y int)) { e.Draw(true, everywhere, v) })
				b := e.Bounds()
				if b.W != 2*rx+c[0]&1 || b.H != 2*ry+c[1]&1 {
					t.Fatalf("%+v: bounds %+v", e, b)
				}
				x0, y0, x1, y1 := b.X+b.W, b.Y+b.H, b.X-1, b.Y-1
				for _, p := range fill {
					x0, y0, x1, y1 = min(x0, p.X), min(y0, p.Y), max(x1, p.X), max(y1, p.Y)
				}
				if x0 != b.X || y0 != b.Y || x1 != b.X+b.W-1 || y1 != b.Y+b.H-1 {
					t.Errorf("%+v: fill spans %d,%d..%d,%d, bounds %+v", e, x0, y0, x1, y1, b)
				}
				for _, set := range [][]doc.Point{fill, line} {
					for _, p := range set {
						// Mirror pixel x across the center: 2x+1 -> CX2-(2x+1-CX2).
						mx, my := e.CX2-1-p.X, e.CY2-1-p.Y
						if !slices.Contains(set, doc.Point{X: mx, Y: p.Y}) || !slices.Contains(set, doc.Point{X: p.X, Y: my}) {
							t.Fatalf("%+v: %v has no mirror", e, p)
						}
						if rx == ry && c[0] == c[1] && !slices.Contains(set, doc.Point{X: p.Y, Y: p.X}) {
							t.Fatalf("%+v: %v has no transpose", e, p)
						}
					}
				}
				for _, p := range line {
					if !slices.Contains(fill, p) {
						t.Fatalf("%+v: outline pixel %v is not in the fill", e, p)
					}
				}
				// Every fill pixel at the edge of the fill is on the
				// outline, so a filled shape never pokes out past it.
				for _, p := range fill {
					for _, n := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
						if !slices.Contains(fill, doc.Point{X: p.X + n[0], Y: p.Y + n[1]}) && !slices.Contains(line, p) {
							t.Fatalf("%+v: fill edge pixel %v is not on the outline\n%s", e, p, picture(line))
						}
					}
				}
				if !connected8(line) {
					t.Errorf("%+v: outline is not 8-connected\n%s", e, picture(line))
				}
				if l := removableL(line); len(l) > 0 {
					t.Errorf("%+v: removable L-corners %v in\n%s", e, l, picture(line))
				}
			}
		}
	}
}

// midpointCircle is the classic midpoint circle around pixel (0, 0).
func midpointCircle(r int) []doc.Point {
	set := map[doc.Point]bool{}
	x, y, d := 0, r, 1-r
	for x <= y {
		for _, p := range [][2]int{{x, y}, {y, x}, {-x, y}, {-y, x}, {x, -y}, {y, -x}, {-x, -y}, {-y, -x}} {
			set[doc.Point{X: p[0], Y: p[1]}] = true
		}
		if d < 0 {
			d += 2*x + 3
		} else {
			d += 2*(x-y) + 5
			y--
		}
		x++
	}
	var out []doc.Point
	for p := range set {
		out = append(out, p)
	}
	return sorted(out)
}

// removableL returns the L-corners of pts (a horizontal and a vertical
// neighbor in the set) none of whose 4-neighbors is an L-corner too:
// the doubles a pixel-perfect outline leaves out (D69).
func removableL(pts []doc.Point) []doc.Point {
	ls := lCorners(pts)
	isL := func(p doc.Point) bool { return slices.Contains(ls, p) }
	var out []doc.Point
	for _, p := range ls {
		if !isL(doc.Point{X: p.X - 1, Y: p.Y}) && !isL(doc.Point{X: p.X + 1, Y: p.Y}) &&
			!isL(doc.Point{X: p.X, Y: p.Y - 1}) && !isL(doc.Point{X: p.X, Y: p.Y + 1}) {
			out = append(out, p)
		}
	}
	return out
}

// TestCircleIsMidpoint checks that the outline of a circle around a pixel
// (a .5 center) is the classic midpoint circle with its removable
// L-corners left out, for radii 1..60 (D69).
func TestCircleIsMidpoint(t *testing.T) {
	for r := 1; r <= 60; r++ {
		e := Ellipse{CX2: 1, CY2: 1, RX: r, RY: r}
		got := collect(func(v func(x, y int)) { e.Draw(true, everywhere, v) })
		mid := midpointCircle(r)
		drop := removableL(mid)
		want := slices.DeleteFunc(slices.Clone(mid), func(p doc.Point) bool { return slices.Contains(drop, p) })
		if !slices.Equal(got, want) {
			t.Errorf("r=%d: got\n%swant\n%s", r, picture(got), picture(want))
		}
	}
	// The 9-px circle loses the doubles at its 45° steps.
	got := collect(func(v func(x, y int)) { Ellipse{CX2: 1, CY2: 1, RX: 4, RY: 4}.Draw(true, everywhere, v) })
	if want := "...ooo...\n..o...o..\n.o.....o.\no.......o\no.......o\no.......o\n.o.....o.\n..o...o..\n...ooo...\n"; picture(got) != want {
		t.Fatalf("r=4: got\n%s", picture(got))
	}
}

func TestEllipseClipped(t *testing.T) {
	e := Ellipse{CX2: 0, CY2: 0, RX: 3, RY: 3}
	clip := doc.Rect{W: 10, H: 10}
	got := collect(func(v func(x, y int)) { e.Draw(true, clip, v) })
	// Only the quarter on the canvas (a 6-px circle's corner), with no
	// border along the clip edge.
	if want := "..o\n.o.\no..\n"; picture(got) != want {
		t.Fatalf("got\n%s", picture(got))
	}
}

func dbl(pts ...int) []doc.Point {
	var out []doc.Point
	for i := 0; i < len(pts); i += 2 {
		out = append(out, doc.Point{X: pts[i], Y: pts[i+1]})
	}
	return out
}

func TestPolygon(t *testing.T) {
	tests := []struct {
		name string
		v    []doc.Point // doubled
		want string
	}{
		{"square like rect", dbl(0, 0, 8, 0, 8, 8, 0, 8), "oooo\noooo\noooo\noooo\n"},
		// Vertices at pixel centers include the pixels on the edges.
		{"centers", dbl(1, 1, 7, 1, 7, 7, 1, 7), "oooo\noooo\noooo\noooo\n"},
		{"triangle", dbl(1, 1, 13, 1, 7, 7), "ooooooo\n.ooooo.\n..ooo..\n...o...\n"},
		// Even-odd: the bowtie's two triangles, and the hole of a square
		// drawn twice in one path.
		{"bowtie", dbl(0, 0, 12, 0, 0, 12, 12, 12), "oooooo\n.oooo.\n..oo..\n..oo..\n.oooo.\noooooo\n"},
		{"hole", dbl(0, 0, 12, 0, 12, 12, 0, 12, 0, 0, 4, 4, 8, 4, 8, 8, 4, 8, 4, 4), "oooooo\noooooo\noo..oo\noo..oo\noooooo\noooooo\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := collect(func(v func(x, y int)) { Polygon(tt.v, everywhere, v) })
			if picture(got) != tt.want {
				t.Fatalf("got\n%swant\n%s", picture(got), tt.want)
			}
			rev := slices.Clone(tt.v)
			slices.Reverse(rev)
			if back := collect(func(v func(x, y int)) { Polygon(rev, everywhere, v) }); !slices.Equal(back, got) {
				t.Fatalf("reversed vertices give\n%s", picture(back))
			}
		})
	}
}

// TestPolygonProperties checks that a polygon with whole-number corners of
// any rect covers that rect's pixels, and that a triangle's mirror image
// covers the mirrored pixels.
func TestPolygonProperties(t *testing.T) {
	for x := -2; x <= 2; x++ {
		for w := 1; w <= 5; w++ {
			for h := 1; h <= 5; h++ {
				r := doc.Rect{X: x, Y: -x, W: w, H: h}
				got := collect(func(v func(x, y int)) {
					Polygon(dbl(2*r.X, 2*r.Y, 2*(r.X+w), 2*r.Y, 2*(r.X+w), 2*(r.Y+h), 2*r.X, 2*(r.Y+h)), everywhere, v)
				})
				if len(got) != w*h || got[0] != (doc.Point{X: r.X, Y: r.Y}) || got[len(got)-1] != (doc.Point{X: r.X + w - 1, Y: r.Y + h - 1}) {
					t.Fatalf("rect %+v: got\n%s", r, picture(got))
				}
			}
		}
	}
	for ax := -6; ax <= 6; ax++ {
		for by := -6; by <= 6; by++ {
			tri := dbl(0, 0, ax, by, 5, 9)
			mir := dbl(0, 0, -ax, by, -5, 9) // mirrored across x = 0
			a := collect(func(v func(x, y int)) { Polygon(tri, everywhere, v) })
			b := collect(func(v func(x, y int)) { Polygon(mir, everywhere, v) })
			if len(a) != len(b) {
				t.Fatalf("%v: %d pixels, mirror %d", tri, len(a), len(b))
			}
			for _, p := range a {
				if !slices.Contains(b, doc.Point{X: -1 - p.X, Y: p.Y}) {
					t.Fatalf("%v: %v has no mirror", tri, p)
				}
			}
		}
	}
}

func polyline(closed, raw bool, pts ...int) []doc.Point {
	var out []doc.Point
	Polyline(dbl(pts...), closed, raw, everywhere, func(x, y int) { out = append(out, doc.Point{X: x, Y: y}) })
	return out
}

func TestPolyline(t *testing.T) {
	tests := []struct {
		name string
		got  []doc.Point
		want string
	}{
		// Square joints keep their corners: the same as rect --outline.
		{"square", polyline(true, false, 1, 1, 4, 1, 4, 4, 1, 4), "oooo\no..o\no..o\noooo\n"},
		// A joint from a shallow to a steep segment makes an L-corner at
		// the joint, which is left out unless raw.
		{"joint", polyline(false, false, 0, 0, 4, 1, 6, 7), "ooo....\n...o...\n....o..\n.....o.\n.....o.\n.....o.\n......o\n......o\n"},
		{"joint raw", polyline(false, true, 0, 0, 4, 1, 6, 7), "ooo....\n...oo..\n....o..\n.....o.\n.....o.\n.....o.\n......o\n......o\n"},
		// Closing joints are filtered too: (0,0) is an L between the
		// steep closing segment and the shallow first one.
		{"closed", polyline(true, false, 0, 0, 6, 1, 1, 6), ".ooo...\no...ooo\no....o.\no...o..\n.o.o...\n.oo....\n.o.....\n"},
		{"one point", polyline(false, false, 3, 3, 3, 3), "o\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := picture(sorted(tt.got)); got != tt.want {
				t.Fatalf("got\n%swant\n%s", got, tt.want)
			}
			if !connected8(tt.got) {
				t.Fatalf("not 8-connected")
			}
		})
	}
	// The path is visited in order, each shared point once.
	got := polyline(false, true, 0, 0, 2, 0, 2, 2)
	want := dbl(0, 0, 1, 0, 2, 0, 2, 1, 2, 2)
	if !slices.Equal(got, want) {
		t.Fatalf("order: got %v", got)
	}
}

// TestPolylineClip checks that keeping only the pixels near the clip
// gives the same pixels inside it as drawing the whole path, for paths
// whose joints fall on, next to and far from a small clip.
func TestPolylineClip(t *testing.T) {
	clip := doc.Rect{X: 2, Y: 2, W: 5, H: 4}
	in := func(p doc.Point) bool {
		return p.X >= clip.X && p.X < clip.X+clip.W && p.Y >= clip.Y && p.Y < clip.Y+clip.H
	}
	paths := [][]int{
		{0, 0, 4, 1, 6, 7},
		{-20, 3, 3, 4, 5, 9, 30, 2},
		{2, 1, 8, 3, 1, 6},
		{-1, -1, 9, 0, 9, 9, 0, 8},
		{3, -40, 4, 3, 40, 5},
	}
	for _, pts := range paths {
		for _, closed := range []bool{false, true} {
			var want, got []doc.Point
			Polyline(dbl(pts...), closed, false, everywhere, func(x, y int) {
				if p := (doc.Point{X: x, Y: y}); in(p) {
					want = append(want, p)
				}
			})
			Polyline(dbl(pts...), closed, false, clip, func(x, y int) {
				if p := (doc.Point{X: x, Y: y}); in(p) {
					got = append(got, p)
				}
			})
			if !slices.Equal(sorted(got), sorted(want)) {
				t.Errorf("%v closed=%t: got %v, want %v", pts, closed, sorted(got), sorted(want))
			}
		}
	}
}
