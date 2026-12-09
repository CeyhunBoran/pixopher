package lint

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// Thresholds of banding and pillow-shading (D114). They are tuned on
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

// distanceSquared returns, for every pixel, the squared distance to the
// nearest empty pixel on the canvas (an exact Euclidean distance transform),
// or nil when nothing is empty. The canvas edge is not an edge of the
// silhouette, so a shape cut by it is measured from its real edges only.
func distanceSquared(v lineView) []int {
	const inf = 1 << 30
	w, h := v.w, v.h
	col := make([]int, h)
	g := make([]int, w*h)
	found := false
	for x := range w {
		best := inf
		for y := range h {
			switch {
			case v.empty(x, y):
				best, found = 0, true
			case best < inf:
				best++
			}
			col[y] = best
		}
		best = inf
		for y := h - 1; y >= 0; y-- {
			switch {
			case v.empty(x, y):
				best = 0
			case best < inf:
				best++
			}
			col[y] = min(col[y], best)
		}
		for y := range h {
			if col[y] >= inf {
				g[y*w+x] = inf
			} else {
				g[y*w+x] = col[y] * col[y]
			}
		}
	}
	if !found {
		return nil
	}
	out := make([]int, w*h)
	vs := make([]int, w)
	zs := make([]float64, w+1)
	for y := range h {
		row := g[y*w : (y+1)*w]
		// The lower envelope of the parabolas of the finite columns.
		k := -1
		for q := range w {
			if row[q] >= inf {
				continue
			}
			if k < 0 {
				k = 0
				vs[0], zs[0], zs[1] = q, math.Inf(-1), math.Inf(1)
				continue
			}
			for {
				p := vs[k]
				s := float64((row[q]+q*q)-(row[p]+p*p)) / float64(2*q-2*p)
				if s > zs[k] {
					k++
					vs[k], zs[k], zs[k+1] = q, s, math.Inf(1)
					break
				}
				k-- // zs[0] is -Inf, so k never drops below 0
			}
		}
		k = 0
		for x := range w {
			for float64(x) > zs[k+1] {
				k++
			}
			dx := x - vs[k]
			out[y*w+x] = dx*dx + row[vs[k]]
		}
	}
	return out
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
func shadeChains(in *Input) []shadeChain {
	d := in.Doc
	v := lineView{w: d.W, h: d.H, pix: in.Pix}
	d2 := distanceSquared(v)
	if d2 == nil {
		return nil
	}
	seen := make([]bool, d.W*d.H)
	var out []shadeChain
	for i := range in.Pix {
		if seen[i] || in.Pix[i] == doc.Transparent {
			continue
		}
		// Flood the shape from its first pixel in reading order.
		shape := []int{i}
		seen[i] = true
		for k := 0; k < len(shape); k++ {
			x, y := shape[k]%d.W, shape[k]/d.W
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if v.occupied(x+dx, y+dy) && !seen[(y+dy)*d.W+x+dx] {
						seen[(y+dy)*d.W+x+dx] = true
						shape = append(shape, (y+dy)*d.W+x+dx)
					}
				}
			}
		}
		if len(shape) < shadeMinArea {
			continue
		}
		slices.Sort(shape) // reading order, so "first" is the same on every run
		if c, ok := chainOf(d, in.Pix, d2, shape); ok {
			out = append(out, c)
		}
	}
	return out
}

// chainOf finds the longest run of layers in one shape (see shadeChains).
func chainOf(d *doc.Doc, pix []doc.Index, d2 []int, shape []int) (shadeChain, bool) {
	sx0, sy0, sx1, sy1 := d.W, d.H, -1, -1
	for _, i := range shape {
		sx0, sy0, sx1, sy1 = min(sx0, i%d.W), min(sy0, i/d.W), max(sx1, i%d.W), max(sy1, i/d.W)
	}
	cx2, cy2 := sx0+sx1, sy0+sy1 // the shape's center, doubled
	stats := map[doc.Index]*layerStat{}
	touch := map[[2]doc.Index]bool{} // two colors that are 4-neighbors somewhere in the shape
	for _, i := range shape {
		x, y := i%d.W, i/d.W
		for _, j := range [2]int{i + 1, i + d.W} {
			if j == i+1 && x+1 >= d.W || j >= len(pix) || pix[j] == doc.Transparent || pix[i] == Blended || pix[j] == Blended || pix[j] == pix[i] {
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
		if x2, y2 := 2*x, 2*y; x2 != cx2 && y2 != cy2 {
			q := 0
			if x2 > cx2 {
				q++
			}
			if y2 > cy2 {
				q += 2
			}
			s.quad[q]++
		}
	}
	var layers []*layerStat
	for _, s := range stats {
		if s.n < bandMinPixels || s.hi-s.lo > bandThick {
			continue
		}
		s.mean = s.sum / float64(s.n)
		s.lightness = color.ToLab(d.Palette.Entries[s.color].Color).L
		s.wraps = true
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
