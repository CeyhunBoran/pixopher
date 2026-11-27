package raster

import "github.com/CeyhunBoran/pixopher/internal/doc"

// Polyline calls visit for every pixel of the lines joining pts in order,
// and back to the first point when closed. Each segment is a Line, and a
// point shared by two segments is visited once. Unless raw, a joint whose
// pixel makes an L-corner (its neighbors on the path are a horizontal and
// a vertical step away, so they touch diagonally) is left out, which keeps
// the path 1 px thick. A joint between two segments that are both
// horizontal or vertical keeps its corner, so a square path has square
// corners (D67). A point given twice in a row is dropped. Pixels are
// visited in path order; a path that crosses itself may visit a pixel
// twice.
func Polyline(pts []doc.Point, closed, raw bool, clip doc.Rect, visit func(x, y int)) {
	var vs []doc.Point
	for _, p := range pts {
		if len(vs) == 0 || p != vs[len(vs)-1] {
			vs = append(vs, p)
		}
	}
	if closed && len(vs) > 1 && vs[0] == vs[len(vs)-1] {
		vs = vs[:len(vs)-1]
	}
	if len(vs) == 1 {
		visit(vs[0].X, vs[0].Y)
		return
	}
	segs := len(vs) - 1
	if closed {
		segs = len(vs)
	}
	// Only pixels within 2 of clip are kept, so a path that reaches far off
	// the canvas costs no memory there (D48). A joint that can be painted
	// is on clip, and its neighbors on the path are kept with it.
	near := func(p doc.Point) bool {
		return p.X >= clip.X-2 && p.X < clip.X+clip.W+2 && p.Y >= clip.Y-2 && p.Y < clip.Y+clip.H+2
	}
	// path holds the kept pixels in order; joint[i] is set when path[i] is
	// a point where two segments meet, with square set when both are
	// horizontal or vertical.
	var (
		path   []doc.Point
		joint  []bool
		square []bool
	)
	straight := func(a, b doc.Point) bool { return a.X == b.X || a.Y == b.Y }
	for s := range segs {
		a, b := vs[s], vs[(s+1)%len(vs)]
		seg := segment(a, b, near)
		if s > 0 && near(a) {
			seg = seg[1:] // the shared point is already on the path
		}
		if closed && s == segs-1 && near(b) {
			seg = seg[:len(seg)-1] // the first point closes the path
		}
		path = append(path, seg...)
		for range seg {
			joint = append(joint, false)
			square = append(square, false)
		}
		if s < segs-1 && near(b) {
			// b joins this segment to the next.
			c := vs[(s+2)%len(vs)]
			joint[len(path)-1], square[len(path)-1] = true, straight(a, b) && straight(b, c)
		}
	}
	start := closed && near(vs[0]) // path[0] is the closing joint
	if start {
		joint[0], square[0] = true, straight(vs[len(vs)-1], vs[0]) && straight(vs[0], vs[1])
	}
	drop := make([]bool, len(path))
	if !raw {
		var last *doc.Point // the last pixel kept
		for i, p := range path {
			if joint[i] && !square[i] && i > 0 && i+1 < len(path) && lCorner(*last, p, path[i+1]) {
				drop[i] = true
				continue
			}
			last = &path[i]
		}
		if start && !square[0] && len(path) > 2 {
			prev := len(path) - 1
			for drop[prev] {
				prev--
			}
			if lCorner(path[prev], path[0], path[1]) {
				drop[0] = true
			}
		}
	}
	for i, p := range path {
		if !drop[i] {
			visit(p.X, p.Y)
		}
	}
}

// segment returns the pixels of Line(a, b) that keep reports true for,
// in order from a to b.
func segment(a, b doc.Point, keep func(doc.Point) bool) []doc.Point {
	var out []doc.Point
	Line(a, b, func(x, y int) {
		if p := (doc.Point{X: x, Y: y}); keep(p) {
			out = append(out, p)
		}
	})
	if b.X < a.X || b.X == a.X && b.Y < a.Y {
		// Line went from b to a (D45).
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out
}

// lCorner reports whether p is the corner of an L: prev and next are each
// one 4-step from p, one horizontal and one vertical, so they touch
// diagonally without p.
func lCorner(prev, p, next doc.Point) bool {
	d1, d2 := dist4(prev, p), dist4(p, next)
	return d1 == 1 && d2 == 1 && prev.X != next.X && prev.Y != next.Y
}

func dist4(a, b doc.Point) int { return abs(a.X-b.X) + abs(a.Y-b.Y) }
