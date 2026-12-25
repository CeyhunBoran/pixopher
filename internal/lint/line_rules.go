package lint

import (
	"fmt"
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// lineView is the pixels being linted with bounds-checked reads, for the
// rules that look at thin lines.
type lineView struct {
	w, h int
	pix  []doc.Index
	// wrapX and wrapY say that a line goes on across the edges, for a tile.
	wrapX, wrapY bool
}

// tiledView is the pixels of a document that go on across the edges it
// repeats over.
func tiledView(d *doc.Doc, pix []doc.Index) lineView {
	tx, ty := d.Tiles()
	return lineView{w: d.W, h: d.H, pix: pix, wrapX: tx, wrapY: ty}
}

// fold is the pixel of the canvas that x,y repeats, or x,y itself.
func (v lineView) fold(x, y int) (int, int) {
	if v.wrapX && (x < 0 || x >= v.w) {
		x = (x%v.w + v.w) % v.w
	}
	if v.wrapY && (y < 0 || y >= v.h) {
		y = (y%v.h + v.h) % v.h
	}
	return x, y
}

// index is where pix has the pixel at x,y, and false when that is off the canvas.
func (v lineView) index(x, y int) (int, bool) {
	x, y = v.fold(x, y)
	return y*v.w + x, x >= 0 && y >= 0 && x < v.w && y < v.h
}

// shape collects the 8-connected area of solid pixels around pixel i, as
// indexes into pix, and marks it seen. It goes on across the edges that repeat.
func (v lineView) shape(seen []bool, i int) []int {
	out := []int{i}
	seen[i] = true
	for k := 0; k < len(out); k++ {
		x, y := out[k]%v.w, out[k]/v.w
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if j, ok := v.index(x+dx, y+dy); ok && v.pix[j] != doc.Transparent && !seen[j] {
					seen[j] = true
					out = append(out, j)
				}
			}
		}
	}
	return out
}

// at returns the color at x,y, or Transparent off the canvas.
func (v lineView) at(x, y int) doc.Index {
	x, y = v.fold(x, y)
	if x < 0 || y < 0 || x >= v.w || y >= v.h {
		return doc.Transparent
	}
	return v.pix[y*v.w+x]
}

// ink reports whether x,y holds a color a line can be made of: opaque and
// comparable.
func (v lineView) ink(x, y int) bool {
	p := v.at(x, y)
	return p != doc.Transparent && p != Blended
}

// near reports whether a pixel of color c is a neighbor of x,y or two
// pixels away along an axis, the cells doubledLine looks at.
func (v lineView) near(x, y int, c doc.Index) bool {
	for _, s := range [8][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-2, 0}, {2, 0}, {0, -2}, {0, 2}} {
		if v.at(x+s[0], y+s[1]) == c {
			return true
		}
	}
	return false
}

// same reports whether x,y holds color c.
func (v lineView) same(x, y int, c doc.Index) bool { return v.ink(x, y) && v.at(x, y) == c }

// doubledLine: a corner pixel that makes a 1-px line two pixels thick,
// like the middle pixel of `o. / oo / .o`. It is the L-corner test the
// ellipse outlines use, run on the pixels instead of on a quadrant:
//
//   - the pixel has a horizontal and a vertical neighbor of its own color
//     (an L-corner), and nothing else of its color around it, so removing it
//     can't disconnect a T-junction or cut into a filled area;
//   - none of its four neighbors is an L-corner too, so the 2x2 doubles that
//     symmetry forces, a staircase of paired corners and any filled area are
//     left alone;
//   - the corner is not a deliberate right angle, where both arms run on
//     straight for at least two more pixels, like the corner of a box
//     outline (shapes keep those too).
//
// With the pixel gone, its two neighbors touch diagonally and the line is
// still connected.
func doubledLine(in *Input) []Finding {
	d := in.Doc
	v := tiledView(d, in.Pix)
	// isL is the loose L-corner test: any pixel with a horizontal and a vertical neighbor of its color.
	isL := make([]bool, d.W*d.H)
	for y := range d.H {
		for x := range d.W {
			if !v.ink(x, y) {
				continue
			}
			c := v.at(x, y)
			isL[y*d.W+x] = (v.same(x-1, y, c) || v.same(x+1, y, c)) && (v.same(x, y-1, c) || v.same(x, y+1, c))
		}
	}
	l := func(x, y int) bool {
		x, y = v.fold(x, y)
		return x >= 0 && y >= 0 && x < d.W && y < d.H && isL[y*d.W+x]
	}
	var out []Finding
	for y := range d.H {
		for x := range d.W {
			if !isL[y*d.W+x] || l(x-1, y) || l(x+1, y) || l(x, y-1) || l(x, y+1) {
				continue
			}
			c := v.at(x, y)
			if v.near(x, y, Blended) {
				continue // a color we can't compare could hide a straight arm or a neighbor
			}
			ax, ay := 0, 0 // the horizontal and the vertical arm
			n := 0
			for _, s := range [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				if v.same(x+s[0], y+s[1], c) {
					n++
					if s[0] != 0 {
						ax = s[0]
					} else {
						ay = s[1]
					}
				}
			}
			if n != 2 || ax == 0 || ay == 0 {
				continue
			}
			if v.same(x+2*ax, y, c) && v.same(x, y+2*ay, c) {
				continue // a deliberate right angle
			}
			out = append(out, Finding{
				At:      &[2]int{x, y},
				Message: fmt.Sprintf("corner pixel of %q makes the line two pixels thick here", d.Palette.Entries[c].Name),
				Hint:    cornerHint(v, x, y),
			})
		}
	}
	return out
}

// cornerHint says how to repair the doubled corner at x,y.
func cornerHint(v lineView, x, y int) string {
	if v.openCorner(x, y) {
		return "clear it (or `lint fix`): its two neighbors already touch diagonally, so the line stays connected"
	}
	return "paint it like one of the other colors around it, or leave it if it is shading; `lint fix` leaves it, because clearing it could make a hole"
}

// OpenCorner reports whether x,y, a corner that doubled-line found in pix,
// has nothing on the outside of its bend, so that clearing it thins the line
// and can't make a hole in a shape.
func OpenCorner(d *doc.Doc, pix []doc.Index, x, y int) bool {
	return tiledView(d, pix).openCorner(x, y)
}

func (v lineView) openCorner(x, y int) bool {
	// The outside of the bend is away from both arms.
	c, ox, oy := v.at(x, y), 1, 1
	if v.same(x+1, y, c) {
		ox = -1
	}
	if v.same(x, y+1, c) {
		oy = -1
	}
	return v.at(x+ox, y) == doc.Transparent && v.at(x, y+oy) == doc.Transparent && v.at(x+ox, y+oy) == doc.Transparent
}

// A line is walked as a list of moves, each one pixel to an 8-neighbor.
type move struct{ dx, dy int }

func (m move) diagonal() bool { return m.dx != 0 && m.dy != 0 }

// run is count equal moves in a row starting at pixel index start.
type run struct {
	m            move
	count, start int
}

// pixels is how many pixels of its row (or column) a straight run covers:
// the moves, and the pixel they start from. A step of one pixel has no
// moves.
func (r run) pixels() int { return r.count + 1 }

// jaggyLine: a 1-px line with an uneven step. A shallow line is rows of
// pixels joined by single diagonal moves, `ooo / ..ooo / ....oo`: each row
// is a step, and a straight-looking line has steps of the same length or of
// two neighboring lengths (3, 3, 2, 3, 3). A curve has steps that grow or
// shrink (1, 2, 3, 5). A step is jaggy when it is shorter or longer than
// both its neighbors by more than [lint] jaggy_tolerance pixels (3, 1, 3).
//
// Only lines the rule can follow are checked: a same-colored 8-connected
// shape in which every pixel has at most two neighbors of its color that
// are not themselves touching, so a thick area, a junction and a line
// with a doubled corner (doubled-line's job) are skipped. The steps at the
// ends of a line, and where its direction changes, are cut short by
// the end or the bend, so they count as at least their length: they can
// make a neighbor too short, never too long.
//
// In tile mode a line goes on across the edges. One that meets itself in the
// next copy has no ends.
func jaggyLine(in *Input) []Finding {
	d := in.Doc
	tol := orDefault(d.Lint.JaggyTolerance, DefaultJaggyTolerance)
	v := tiledView(d, in.Pix)
	seen := make([]bool, d.W*d.H)
	var out []Finding
	for y := range d.H {
		for x := range d.W {
			if seen[y*d.W+x] || !v.ink(x, y) {
				continue
			}
			path, closed := thinPath(v, seen, x, y)
			if path == nil {
				continue
			}
			out = append(out, jaggySteps(d, v, path, closed, tol)...)
		}
	}
	return out
}

// thinPath collects the 8-connected component of the pixel at x,y (marking
// it seen) and returns it as a walk from one end, or around a loop, whose
// first pixel then comes again at the end. It returns nil when the component is
// not a plain 1-px line. The walk doesn't fold: past an edge that repeats it goes
// on in the next copy, so a line that meets itself there ends in another
// place than it started.
func thinPath(v lineView, seen []bool, x0, y0 int) (path [][2]int, closed bool) {
	c := v.at(x0, y0)
	neighbors := func(x, y int) [][2]int {
		var ns [][2]int
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if (dx != 0 || dy != 0) && v.same(x+dx, y+dy, c) {
					ns = append(ns, [2]int{x + dx, y + dy})
				}
			}
		}
		return ns
	}
	// Flood the component. The scan in jaggyLine is row-major, so (x0, y0)
	// is its first pixel and the lowest y, then lowest x.
	comp := [][2]int{{x0, y0}}
	seen[y0*v.w+x0] = true
	for i := 0; i < len(comp); i++ {
		for _, n := range neighbors(comp[i][0], comp[i][1]) {
			if j, _ := v.index(n[0], n[1]); !seen[j] {
				seen[j] = true
				comp = append(comp, [2]int{j % v.w, j / v.w})
			}
		}
	}
	if len(comp) < 4 {
		return nil, false
	}
	ends := 0
	for _, p := range comp {
		ns := neighbors(p[0], p[1])
		switch len(ns) {
		case 1:
			ends++
		case 2:
			if abs(ns[0][0]-ns[1][0]) <= 1 && abs(ns[0][1]-ns[1][1]) <= 1 {
				return nil, false // its neighbors touch each other: a corner or a thick spot
			}
		default:
			return nil, false
		}
	}
	if ends != 0 && ends != 2 {
		return nil, false
	}
	// Walk from the first end (or the first pixel of a loop). Neighbors
	// come in scan order, so the walk is deterministic.
	start := comp[0]
	if ends == 2 {
		for _, p := range comp {
			if len(neighbors(p[0], p[1])) == 1 {
				start = p
				break
			}
		}
	}
	closed = ends == 0
	size := len(comp)
	if closed {
		size++
	}
	path = [][2]int{start}
	prev := [2]int{-9, -9} // no neighbor of any pixel
	cur := start
	for len(path) < size {
		var next *[2]int
		for _, n := range neighbors(cur[0], cur[1]) {
			if n != prev {
				next = &n
				break
			}
		}
		if next == nil {
			return nil, false
		}
		prev, cur = cur, *next
		path = append(path, cur)
	}
	return path, closed
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// jaggySteps finds the uneven steps of one walked line.
func jaggySteps(d *doc.Doc, v lineView, path [][2]int, closed bool, tol int) []Finding {
	moves := make([]move, 0, len(path))
	for i := 0; i+1 < len(path); i++ {
		moves = append(moves, move{path[i+1][0] - path[i][0], path[i+1][1] - path[i][1]})
	}
	first := 0                // path index the moves start from
	from, to := 0, len(moves) // the moves whose steps are judged
	if closed {
		path = path[:len(path)-1]
		// Start at a bend, so no run is split in two by where the walk began.
		k := 0
		for k < len(moves) && moves[k] == moves[(k+len(moves)-1)%len(moves)] {
			k++
		}
		if k == len(moves) {
			return nil
		}
		moves = slices.Concat(moves[k:], moves[:k])
		first = k
		// Three times around, to judge the steps of the middle one: then it
		// makes no difference where the walk began.
		from, to = len(path), 2*len(path)
		moves = slices.Concat(moves, moves, moves)
	}
	var runs []run
	for i, m := range moves {
		if len(runs) > 0 && runs[len(runs)-1].m == m {
			runs[len(runs)-1].count++
		} else {
			runs = append(runs, run{m: m, count: 1, start: i})
		}
	}
	// Cut the runs into stairs: straight runs of one direction, each pair
	// joined by diagonal moves in one direction. Between two straight runs,
	// n diagonal moves in a row are n-1 steps of a single pixel.
	var out []Finding
	var group []run
	var diag move
	flush := func() {
		for _, i := range uneven(group, tol) {
			if s := group[i].start; s >= from && s < to {
				x, y := v.fold(path[(first+s)%len(path)][0], path[(first+s)%len(path)][1])
				out = append(out, unevenStep(d, v.at(x, y), x, y, group[i-1].pixels(), group[i].pixels(), group[i+1].pixels(), tol))
			}
		}
		group, diag = nil, move{}
	}
	for i := 0; i < len(runs); i++ {
		r := runs[i]
		if r.m.diagonal() {
			continue
		}
		if len(group) > 0 {
			// runs[i-1] is what lies between the last run in the group and this one.
			between := runs[i-1]
			bend := !between.m.diagonal() || r.m != group[0].m || runs[i-2].m.diagonal()
			if !bend && diag != (move{}) && between.m != diag {
				// The line turns back here, and the last run ends both stairs.
				last := group[len(group)-1]
				flush()
				group = append(group, last)
			}
			if bend {
				flush()
			} else {
				diag = between.m
				for k := 1; k < between.count; k++ {
					group = append(group, run{m: r.m, count: 0, start: between.start + k})
				}
			}
		}
		group = append(group, r)
	}
	flush()
	return out
}

// uneven returns which steps of one stair, a list of straight runs, are jaggy.
func uneven(group []run, tol int) []int {
	var out []int
	last := len(group) - 1
	for i := 1; i < last; i++ {
		l, p, n := group[i].pixels(), group[i-1].pixels(), group[i+1].pixels()
		dip := l < p-tol && l < n-tol
		// A neighbor at the end of the stair is cut short, so it proves a
		// step is too short but not too long.
		spike := l > p+tol && l > n+tol && i-1 > 0 && i+1 < last
		if dip || spike {
			out = append(out, i)
		}
	}
	return out
}

// unevenStep is the finding for the step of l pixels at x,y on a line of color
// c, between steps of p and n.
func unevenStep(d *doc.Doc, c doc.Index, x, y, p, l, n, tol int) Finding {
	want := (p + n + 1) / 2
	return Finding{
		At:      &[2]int{x, y},
		Message: fmt.Sprintf("uneven step on a line of %q: %d px between steps of %d and %d px", d.Palette.Entries[c].Name, l, p, n),
		Hint: fmt.Sprintf("make this step about %d px so the steps run %d, %d, %d; a step may differ from its neighbors by %d px, or leave it if the bump is deliberate",
			want, p, want, n, tol),
	}
}
