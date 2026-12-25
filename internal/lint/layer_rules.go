package lint

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/raster"
)

// Thresholds of banding and pillow-shading. They are tuned on
// fixtures, and the document can switch the rules off with [lint] disable.
const (
	shadeMinArea   = 30   // fewest pixels in a shape worth judging
	bandMinPixels  = 6    // fewest pixels of a color to count as a layer
	bandThick      = 2.5  // most the distance to the edge may vary within one layer's pixels
	bandMinStep    = 0.75 // how much deeper the next layer's pixels must be on average ...
	bandMaxStep    = 3.0  // ... and at most this much deeper, or the layers don't touch
	chainMin       = 3    // layers in a row that make a pattern
	wrapPercent    = 10   // a layer wraps the shape when each of the four quadrants around the shape's center has this share of its pixels
	shadeNameLimit = 4    // names listed in a message
)

// layerStat is what one color does inside one shape.
type layerStat struct {
	color       doc.Index
	n           int
	sum, lo, hi float64 // distance to the edge: its sum, smallest and largest
	mean        float64
	quad        [4]int // its pixels in each quadrant around the shape's center
	first       int    // its first pixel in reading order
	lightness   float64
	wraps       bool
}

// shadeChain is a run of layers that follow the silhouette inward, found
// in one shape.
type shadeChain struct {
	colors []doc.Index // outermost first
	wraps  bool        // every layer goes all the way around the shape
	at     int         // the first pixel, in reading order, of the outermost layer
}

// shadeChains finds, in every shape of the pixels being linted, the longest
// run of layers that follow the silhouette inward. A shape is an
// 8-connected area of solid pixels with at least shadeMinArea pixels. A
// layer is a color with at least bandMinPixels pixels there that all lie at
// about the same distance from the edge (within bandThick): a ring or a band
// along an edge. Layers are ordered by their average depth, and a run is
// layers one after another, each touching the last and deeper than it by
// bandMinStep to bandMaxStep, with the lightness changing the same way every
// step (dark outside to light inside, or the reverse). That is the shape's
// ramp laid along its edge. Layers that sit at the same depth, like a shadow
// on one side and a highlight on the other, are no run. A run wraps when
// each of its layers has at least a tenth of its pixels in each of the four
// quadrants around the shape's center, which only a ring does.
//
// In tile mode shapes go on across the edges, and distances are measured there
// too. A shape that has pixels in every column has no center from left to right,
// only halves above and below, so its layers must be in both of those; the same
// for the rows. One that has both goes on in all directions: its layers never wrap.
func shadeChains(in *Input) []shadeChain {
	d := in.Doc
	v := tiledView(d, in.Pix)
	d2 := v.edgeDistance()
	if d2 == nil {
		return nil
	}
	seen := make([]bool, d.W*d.H)
	cols, rows := newAxis(d.W, v.wrapX), newAxis(d.H, v.wrapY)
	var out []shadeChain
	for i := range in.Pix {
		if seen[i] || in.Pix[i] == doc.Transparent {
			continue
		}
		shape := v.shape(seen, i)
		if len(shape) < shadeMinArea {
			continue
		}
		slices.Sort(shape) // reading order, so "first" is the same on every run
		if c, ok := chainOf(d, v, d2, shape, cols, rows); ok {
			out = append(out, c)
		}
	}
	return out
}

// edgeDistance is the squared distance of each pixel to the nearest empty one,
// or nil when there is none.
func (v lineView) edgeDistance() []int {
	// On an axis that repeats, the nearest one is at most half a canvas away.
	mx, my := 0, 0
	if v.wrapX {
		mx = v.w/2 + 1
	}
	if v.wrapY {
		my = v.h/2 + 1
	}
	pw := v.w + 2*mx
	all := raster.DistanceSquared(pw, v.h+2*my, func(x, y int) bool { return v.empty(x-mx, y-my) })
	if all == nil || mx == 0 && my == 0 {
		return all
	}
	out := make([]int, v.w*v.h)
	for i := range out {
		out[i] = all[(i/v.w+my)*pw+i%v.w+mx]
	}
	return out
}

// chainOf finds the longest run of layers in one shape (see shadeChains). cols
// and rows are its to use.
func chainOf(d *doc.Doc, v lineView, d2 []int, shape []int, cols, rows *axis) (shadeChain, bool) {
	pix := v.pix
	cols.reset()
	rows.reset()
	for _, i := range shape {
		cols.add(i%d.W, false)
		rows.add(i/d.W, false)
	}
	// halves says which halves of the shape along an axis have position p: the
	// first, the second, none for the middle, or both where it has no middle.
	halves := func(a *axis) func(p int) [2]bool {
		cuts := a.cuts()
		if len(cuts) == 0 {
			return func(int) [2]bool { return [2]bool{true, true} }
		}
		lo, hi := a.extent(cuts[0])
		return func(p int) [2]bool {
			p = a.from(cuts[0], p)
			return [2]bool{2*p < lo+hi, 2*p > lo+hi}
		}
	}
	across, down := halves(cols), halves(rows)
	everywhere := len(cols.cuts()) == 0 && len(rows.cuts()) == 0
	stats := map[doc.Index]*layerStat{}
	touch := map[[2]doc.Index]bool{} // two colors that are 4-neighbors somewhere in the shape
	for _, i := range shape {
		x, y := i%d.W, i/d.W
		for _, n := range [2][2]int{{x + 1, y}, {x, y + 1}} {
			j, ok := v.index(n[0], n[1])
			if !ok || pix[j] == doc.Transparent || pix[i] == Blended || pix[j] == Blended || pix[j] == pix[i] {
				continue
			}
			touch[[2]doc.Index{pix[i], pix[j]}], touch[[2]doc.Index{pix[j], pix[i]}] = true, true
		}
		c := pix[i]
		if c == Blended {
			continue
		}
		dist := math.Sqrt(float64(d2[i]))
		s := stats[c]
		if s == nil {
			s = &layerStat{color: c, lo: dist, hi: dist, first: i}
			stats[c] = s
		}
		s.n++
		s.sum += dist
		s.lo, s.hi = min(s.lo, dist), max(s.hi, dist)
		for q := range s.quad {
			if across(x)[q%2] && down(y)[q/2] {
				s.quad[q]++
			}
		}
	}
	var layers []*layerStat
	for _, s := range stats {
		if s.n < bandMinPixels || s.hi-s.lo > bandThick {
			continue
		}
		s.mean = s.sum / float64(s.n)
		s.lightness = color.ToLab(d.Palette.Entries[s.color].Color).L
		s.wraps = !everywhere
		for _, q := range s.quad {
			s.wraps = s.wraps && q*100 >= wrapPercent*s.n
		}
		layers = append(layers, s)
	}
	if len(layers) < chainMin {
		return shadeChain{}, false
	}
	slices.SortFunc(layers, func(a, b *layerStat) int {
		switch {
		case a.mean < b.mean:
			return -1
		case a.mean > b.mean:
			return 1
		}
		return int(a.color) - int(b.color)
	})
	// The longest run for each direction of lightness, by dynamic programming:
	// run[i] is the length of the best run that ends at layer i.
	var best []*layerStat
	for _, dir := range []float64{1, -1} {
		run := make([]int, len(layers))
		prev := make([]int, len(layers))
		top := -1
		for i := range layers {
			run[i], prev[i] = 1, -1
			for j := range i {
				step := layers[i].mean - layers[j].mean
				if step >= bandMinStep && step <= bandMaxStep && touch[[2]doc.Index{layers[j].color, layers[i].color}] && (layers[i].lightness-layers[j].lightness)*dir > 0 && run[j]+1 > run[i] {
					run[i], prev[i] = run[j]+1, j
				}
			}
			if top < 0 || run[i] > run[top] {
				top = i
			}
		}
		var chain []*layerStat
		for i := top; i >= 0; i = prev[i] {
			chain = append(chain, layers[i])
		}
		slices.Reverse(chain)
		if len(chain) > len(best) {
			best = chain
		}
	}
	if len(best) < chainMin {
		return shadeChain{}, false
	}
	c := shadeChain{wraps: true, at: best[0].first}
	for _, s := range best {
		c.colors = append(c.colors, s.color)
		c.wraps = c.wraps && s.wraps
	}
	return c, true
}

// chainNames lists the first few colors of a chain.
func chainNames(d *doc.Doc, colors []doc.Index) string {
	var names []string
	for _, c := range colors {
		names = append(names, fmt.Sprintf("%q", d.Palette.Entries[c].Name))
	}
	if len(names) > shadeNameLimit {
		return strings.Join(names[:shadeNameLimit], ", ") + ", ..."
	}
	return strings.Join(names, ", ")
}

// pillowShading: the shading of a shape follows its silhouette on every
// side, ring inside ring, so the shape looks like a cushion and no light
// comes from anywhere. A run of three or more layers that each wrap the
// whole shape (see shadeChains) is that pattern. One finding per shape.
func pillowShading(in *Input) []Finding {
	var out []Finding
	for _, c := range shadeChains(in) {
		if !c.wraps || !in.Inside(c.at%in.Doc.W, c.at/in.Doc.W) {
			continue
		}
		out = append(out, Finding{
			At:      &[2]int{c.at % in.Doc.W, c.at / in.Doc.W},
			Message: fmt.Sprintf("%d shading rings follow the silhouette on every side: %s", len(c.colors), chainNames(in.Doc, c.colors)),
			Hint:    "pick a light direction: keep the lit side light and the far side dark, instead of ringing the whole shape",
		})
	}
	return out
}

// banding: three or more layers of a ramp lie along an edge, one after
// another, but they don't go around the shape (that would be
// pillow-shading). Each band repeats the stair-step of the edge, which reads
// as stripes. One finding per shape.
func banding(in *Input) []Finding {
	var out []Finding
	for _, c := range shadeChains(in) {
		if c.wraps || !in.Inside(c.at%in.Doc.W, c.at/in.Doc.W) {
			continue
		}
		out = append(out, Finding{
			At:      &[2]int{c.at % in.Doc.W, c.at / in.Doc.W},
			Message: fmt.Sprintf("%d color bands run parallel to the edge: %s", len(c.colors), chainNames(in.Doc, c.colors)),
			Hint:    "vary the band widths, let the lighter bands stop short of the edge, or dither the transition so the bands stop repeating the edge",
		})
	}
	return out
}
