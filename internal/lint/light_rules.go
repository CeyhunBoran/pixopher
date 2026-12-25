package lint

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// lightMinPixels is the fewest light pixels, and the fewest others, of one
// ramp in a shape before light-inconsistency judges where its light sits.
const lightMinPixels = 3

// lightGroup is what one ramp does inside one shape.
type lightGroup struct {
	n, lit     int   // its pixels, and those above the ramp's base step
	cols, rows *axis // where they are
	at         int   // the first light pixel in reading order
}

// axis is how many pixels a shape has in each column, or in each row.
type axis struct {
	n, lit  []int // every pixel, and the light ones
	lo, hi  int   // the first and the last position with pixels
	repeats bool  // the last position is beside the first
}

func newAxis(size int, repeats bool) *axis {
	return &axis{n: make([]int, size), lit: make([]int, size), lo: size, hi: -1, repeats: repeats}
}

func (a *axis) add(p int, light bool) {
	a.n[p]++
	if light {
		a.lit[p]++
	}
	a.lo, a.hi = min(a.lo, p), max(a.hi, p)
}

// reset empties a for the next shape. It is quick for a small one.
func (a *axis) reset() {
	if a.hi >= 0 {
		clear(a.n[a.lo : a.hi+1])
		clear(a.lit[a.lo : a.hi+1])
	}
	a.lo, a.hi = len(a.n), -1
}

// cuts is where to start counting positions so that the pixels are not torn
// apart: at 0 on an axis that doesn't repeat, and else after the widest empty
// stretch, or each of them when several are as wide. There is none when every
// position has pixels: then the first is no more on one side than the last.
func (a *axis) cuts() []int {
	if !a.repeats {
		return []int{0}
	}
	var out []int
	widest := 1
	last := a.hi - len(a.n) // the pixel before the first one
	for p := a.lo; p <= a.hi; p++ {
		if a.n[p] == 0 {
			continue
		}
		step := p - last
		last = p
		if step > widest {
			widest, out = step, nil
		}
		if step == widest && step > 1 {
			out = append(out, p)
		}
	}
	return out
}

// from is position p counted from cut.
func (a *axis) from(cut, p int) int {
	if p < cut {
		p += len(a.n)
	}
	return p - cut
}

// extent is the first and the last position with pixels, counted from cut.
func (a *axis) extent(cut int) (lo, hi int) {
	lo, hi = len(a.n), -1
	for p := a.lo; p <= a.hi; p++ {
		if a.n[p] > 0 {
			lo, hi = min(lo, a.from(cut, p)), max(hi, a.from(cut, p))
		}
	}
	return lo, hi
}

// lean is how far the center of the light pixels is from the center of all of
// them toward v, times lit*n, as the most over all cuts, and the extent. It is 0
// where there are no cuts.
func (a *axis) lean(cuts []int, v, lit, n int) (most, extent int) {
	for i, cut := range cuts {
		all, light := 0, 0
		for p := a.lo; p <= a.hi; p++ {
			all += a.from(cut, p) * a.n[p]
			light += a.from(cut, p) * a.lit[p]
		}
		if l := (light*n - all*lit) * v; i == 0 || l > most {
			most = l
		}
		lo, hi := a.extent(cut)
		extent = hi - lo + 1
	}
	return most, extent
}

// lightInconsistency: the document says where its light comes from, and in
// some shape the pixels lighter than their ramp's base step sit on the side
// facing away from it.
//
// Each ramp is judged on its own in each 8-connected shape, so a light
// material low on a sprite is no highlight. The center of its light pixels
// must lie behind the center of all its pixels, seen from the light, by at
// least a tenth of the ramp's extent there and at least one pixel.
//
// Where regions have lights of their own (shade --region-light), a shape's
// pixels are judged in one group per light, each against the light it had.
// Pixels where two lights meet are left out: shade blends its levels there.
//
// In tile mode shapes go on across the edges, and are measured whole. In a
// shape with pixels in every column, such as the ground, the ramp's own pixels
// say where to measure from; when they are in every column too, they have no
// left or right side, and only up and down counts. The same for the rows.
func lightInconsistency(in *Input) []Finding {
	d := in.Doc
	if d.Meta.Light == "" && len(d.Meta.RegionLights) == 0 {
		return nil
	}
	type groupKey struct{ ramp, light string }
	pos := d.RampPositions()
	v := tiledView(d, in.Pix)
	seen := make([]bool, d.W*d.H)
	cols, rows := newAxis(d.W, v.wrapX), newAxis(d.H, v.wrapY)
	var spare []*lightGroup // of earlier shapes, to use again
	var out []Finding
	for i := range in.Pix {
		if seen[i] || in.Pix[i] == doc.Transparent {
			continue
		}
		shape := v.shape(seen, i)
		if len(shape) < 2*lightMinPixels {
			continue
		}
		groups := map[groupKey]*lightGroup{}
		cols.reset()
		rows.reset()
		for _, j := range shape {
			x, y := j%d.W, j/d.W
			cols.add(x, false)
			rows.add(y, false)
			at, ok := pos[in.Pix[j]]
			if !ok {
				continue
			}
			from, _ := d.LightAt(x, y)
			if from == "" || lightBorder(d, v, x, y, from) {
				continue
			}
			key := groupKey{at.Name, from}
			g := groups[key]
			if g == nil {
				if k := len(spare) - 1; k >= 0 {
					g, spare = spare[k], spare[:k]
				} else {
					g = &lightGroup{cols: newAxis(d.W, v.wrapX), rows: newAxis(d.H, v.wrapY)}
				}
				groups[key] = g
			}
			light := at.Step > at.Ramp.Base
			g.n++
			g.cols.add(x, light)
			g.rows.add(y, light)
			if light {
				if g.lit == 0 || j < g.at {
					g.at = j
				}
				g.lit++
			}
		}
		keys := slices.SortedFunc(maps.Keys(groups), func(a, b groupKey) int {
			return cmp.Or(cmp.Compare(a.ramp, b.ramp), cmp.Compare(a.light, b.light))
		})
		// A shape that ends somewhere is measured from there, and else each group
		// is from where it ends itself.
		cuts := func(shape, group *axis) []int {
			if c := shape.cuts(); len(c) > 0 {
				return c
			}
			return group.cuts()
		}
		for _, key := range keys {
			g := groups[key]
			vx, vy := doc.LightVector(key.light)
			if g.lit < lightMinPixels || g.n-g.lit < lightMinPixels {
				continue
			}
			// How far the light pixels' center is toward the light from the
			// center of all of them, times 1024 * lit * n.
			tx, w := g.cols.lean(cuts(cols, g.cols), vx, g.lit, g.n)
			ty, h := g.rows.lean(cuts(rows, g.rows), vy, g.lit, g.n)
			toward, far := tx+ty, max(1024, max(w, h)*1024/10)
			x, y := g.at%d.W, g.at/d.W
			if toward > -far*g.lit*g.n || !in.Inside(x, y) {
				continue
			}
			whose, relight := "the document's light", "light the document from this side (shade --light)"
			if _, region := d.LightAt(x, y); region != "" {
				whose, relight = "the light of region "+region, "light the region from this side (shade --region-light)"
			}
			out = append(out, Finding{
				At:      &[2]int{x, y},
				Message: fmt.Sprintf("the light pixels of ramp %s sit on the side away from %s (%s)", key.ramp, whose, key.light),
				Hint:    "move the lighter pixels toward the light, or " + relight,
			})
		}
		for _, g := range groups {
			g.n, g.lit = 0, 0
			g.cols.reset()
			g.rows.reset()
			spare = append(spare, g)
		}
	}
	return out
}

// lightBorder reports whether a drawn neighbor of (x, y), which has light,
// has another one.
func lightBorder(d *doc.Doc, v lineView, x, y int, light string) bool {
	if len(d.Meta.RegionLights) == 0 {
		return false
	}
	for ny := y - 1; ny <= y+1; ny++ {
		for nx := x - 1; nx <= x+1; nx++ {
			i, ok := v.index(nx, ny)
			if !ok || v.pix[i] == doc.Transparent {
				continue
			}
			if l, _ := d.LightAt(i%d.W, i/d.W); l != light {
				return true
			}
		}
	}
	return false
}
