package raster

import (
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// Polygon calls visit for every pixel inside clip whose center is inside
// the polygon by the even-odd rule, or on one of its edges. The vertices
// are doubled (2*x, 2*y) so they may be whole or .5; coordinates name
// pixel edges, so pixel x's center is at x+.5 (D66). Counting centers on
// an edge as inside keeps the result mirror-symmetric, and whole-number
// vertices never put a center on an axis-aligned edge, so
// Polygon(0,0 4,0 4,4 0,4) covers the same pixels as rect 0,0,4,4. All
// math is in integers. Each row is visited left to right, top to bottom.
func Polygon(v []doc.Point, clip doc.Rect, visit func(x, y int)) {
	if len(v) == 0 {
		return
	}
	n := len(v)
	var xs []int64
	on := map[int]bool{}
	for y := clip.Y; y < clip.Y+clip.H; y++ {
		yc := int64(2*y + 1)
		xs = xs[:0]
		clear(on)
		for i := range n {
			a, b := v[i], v[(i+1)%n]
			ay, by := int64(a.Y), int64(b.Y)
			if ay == by {
				if ay == yc {
					// A horizontal edge on the row's centers.
					lo, hi := int64(min(a.X, b.X)), int64(max(a.X, b.X))
					first := max(ceilDiv(lo-1, 2), int64(clip.X))
					last := min(floorDiv(hi-1, 2), int64(clip.X+clip.W-1))
					for x := first; x <= last; x++ {
						on[int(x)] = true
					}
				}
				continue
			}
			if ay > by {
				a, b = b, a
				ay, by = by, ay
			}
			if yc < ay || yc > by {
				continue
			}
			// The edge meets the row at X = num/den (doubled units).
			ax, bx := int64(a.X), int64(b.X)
			den := by - ay
			num := ax*den + (yc-ay)*(bx-ax)
			if num%den == 0 && (num/den)%2 != 0 {
				on[int((num/den-1)/2)] = true
			}
			if yc < by {
				// Half-open in y, so a vertex on the row counts once.
				// xs holds the first pixel whose center is at or right of X.
				xs = append(xs, ceilDiv(num-den, 2*den))
			}
		}
		slices.Sort(xs)
		lo, hi := int64(clip.X), int64(clip.X+clip.W)
		for x := lo; x < hi; x++ {
			// x is inside when an odd number of crossings lie right of
			// its center.
			k, _ := slices.BinarySearch(xs, x+1)
			if (len(xs)-k)%2 == 1 || on[int(x)] {
				visit(int(x), y)
			}
		}
	}
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

func ceilDiv(a, b int64) int64 { return -floorDiv(-a, b) }
