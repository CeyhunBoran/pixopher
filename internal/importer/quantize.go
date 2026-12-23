package importer

import (
	"cmp"
	"math"
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// Harden makes every pixel solid or clear, clear below half alpha, except
// those with a color that keep reports true for. It returns how many pixels it
// changed.
func (im *Image) Harden(keep func(doc.RGBA) bool) int {
	n := 0
	for _, p := range im.Frames {
		for i, c := range p.Pix {
			switch {
			case c.A == 0 || c.A == 255 || keep(c):
				continue
			case c.A < 128:
				p.Pix[i] = doc.RGBA{}
			default:
				p.Pix[i].A = 255
			}
			n++
		}
	}
	return n
}

// Colors returns the visible colors of the image, from dark to light.
func (im *Image) Colors() []doc.RGBA {
	hist := im.histogram()
	out := make([]doc.RGBA, len(hist))
	for i, h := range hist {
		out[i] = h.c
	}
	SortColors(out)
	return out
}

// SortColors orders colors from dark to light.
func SortColors(list []doc.RGBA) {
	light := make(map[doc.RGBA]float64, len(list))
	for _, c := range list {
		light[c] = color.ToLab(c).L
	}
	slices.SortFunc(list, func(a, b doc.RGBA) int {
		return cmp.Or(cmp.Compare(light[a], light[b]), cmp.Compare(pack(a), pack(b)))
	})
}

func pack(c doc.RGBA) uint32 {
	return uint32(c.R)<<24 | uint32(c.G)<<16 | uint32(c.B)<<8 | uint32(c.A)
}

type counted struct {
	c doc.RGBA
	n int
}

// histogram counts the visible colors, sorted by value, so that what is built
// from it doesn't depend on the order of a map.
func (im *Image) histogram() []counted {
	count := map[doc.RGBA]int{}
	for _, p := range im.Frames {
		for _, c := range p.Pix {
			if c.A != 0 {
				count[c]++
			}
		}
	}
	out := make([]counted, 0, len(count))
	for c, n := range count {
		out = append(out, counted{c, n})
	}
	slices.SortFunc(out, func(a, b counted) int { return cmp.Compare(pack(a.c), pack(b.c)) })
	return out
}

// Map replaces every visible color by what to gives for it, asking once per
// color.
func (im *Image) Map(to func(doc.RGBA) doc.RGBA) {
	known := map[doc.RGBA]doc.RGBA{{}: {}}
	for _, p := range im.Frames {
		for i, c := range p.Pix {
			v, ok := known[c]
			if !ok {
				v = to(c)
				known[c] = v
			}
			p.Pix[i] = v
		}
	}
}

// spot is a point in OKLab with a weight: a color, by how many pixels have it,
// or several close colors together.
type spot struct {
	v [3]float64
	n float64
}

func toSpot(c doc.RGBA) [3]float64 {
	l := color.ToLab(c)
	return [3]float64{l.L, l.A, l.B}
}

func apart(a, b [3]float64) float64 {
	x, y, z := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return float64(x*x) + float64(y*y) + float64(z*z)
}

// How Quantize works: rounds of k-means, and above how many colors close ones
// are put together first.
const (
	kmeansRounds = 12
	manyColors   = 1 << 14
)

// Quantize reduces a solid or clear image (Harden) to at most n of its own
// colors. Splitting them in OKLab gives n groups, k-means refines those, and the
// color nearest to the middle of each group stands for it.
func (im *Image) Quantize(n int) {
	hist := im.histogram()
	if len(hist) <= n {
		return
	}
	spots := make([]spot, len(hist))
	for i, h := range hist {
		// The square root, or a large plain area gets several shades of itself
		// while a small bright detail gets none.
		spots[i] = spot{toSpot(h.c), math.Sqrt(float64(h.n))}
	}
	centers := kmeans(gather(hist, spots), n)

	// The real color nearest to each center.
	var pal []doc.RGBA
	for _, c := range centers {
		best, at := math.Inf(1), 0
		for i, s := range spots {
			if d := apart(c, s.v); d < best {
				best, at = d, i
			}
		}
		if !slices.Contains(pal, hist[at].c) {
			pal = append(pal, hist[at].c)
		}
	}
	SortColors(pal)
	labs := make([][3]float64, len(pal))
	for i, c := range pal {
		labs[i] = toSpot(c)
	}
	im.Map(func(c doc.RGBA) doc.RGBA { return pal[nearest(toSpot(c), labs)] })
}

func nearest(v [3]float64, list [][3]float64) int {
	best, at := math.Inf(1), 0
	for i, c := range list {
		if d := apart(v, c); d < best {
			best, at = d, i
		}
	}
	return at
}

// gather puts colors together that share the first five bits of each channel,
// when there are so many that grouping them one by one would be slow.
func gather(hist []counted, spots []spot) []spot {
	if len(hist) <= manyColors {
		return spots
	}
	cells := make([]spot, 1<<15)
	for i, h := range hist {
		c := &cells[int(h.c.R>>3)<<10|int(h.c.G>>3)<<5|int(h.c.B>>3)]
		s := spots[i]
		for k := range c.v {
			c.v[k] += float64(s.v[k] * s.n)
		}
		c.n += s.n
	}
	var out []spot
	for _, c := range cells {
		if c.n > 0 {
			for k := range c.v {
				c.v[k] /= c.n
			}
			out = append(out, c)
		}
	}
	return out
}

// kmeans returns at most n centers for spots.
func kmeans(spots []spot, n int) [][3]float64 {
	centers := splitColors(spots, n)
	for range kmeansRounds {
		sum := make([]spot, len(centers))
		for _, s := range spots {
			c := &sum[nearest(s.v, centers)]
			for k := range c.v {
				c.v[k] += float64(s.v[k] * s.n)
			}
			c.n += s.n
		}
		moved := false
		for i, s := range sum {
			if s.n == 0 {
				continue
			}
			for k := range s.v {
				s.v[k] /= s.n
			}
			if s.v != centers[i] {
				centers[i], moved = s.v, true
			}
		}
		if !moved {
			break
		}
	}
	return centers
}

// splitColors splits spots into at most n boxes, each time the one whose pixels
// are the most spread out, and returns their middles.
func splitColors(spots []spot, n int) [][3]float64 {
	type box struct {
		s      []spot
		mid    [3]float64
		spread [3]float64 // of each axis, weighted
	}
	measure := func(s []spot) box {
		b := box{s: s}
		w := 0.0
		for _, p := range s {
			for k := range b.mid {
				b.mid[k] += float64(p.v[k] * p.n)
			}
			w += p.n
		}
		for k := range b.mid {
			b.mid[k] /= w
		}
		for _, p := range s {
			for k := range b.spread {
				d := p.v[k] - b.mid[k]
				b.spread[k] += float64(float64(d*d) * p.n)
			}
		}
		return b
	}
	widest := func(b box) int {
		k := 0
		for i := 1; i < 3; i++ {
			if b.spread[i] > b.spread[k] {
				k = i
			}
		}
		return k
	}
	boxes := []box{measure(slices.Clone(spots))}
	for len(boxes) < n {
		at, most := -1, 0.0
		for i, b := range boxes {
			if s := b.spread[0] + b.spread[1] + b.spread[2]; len(b.s) > 1 && s > most {
				at, most = i, s
			}
		}
		if at < 0 {
			break
		}
		b := boxes[at]
		k := widest(b)
		slices.SortStableFunc(b.s, func(x, y spot) int { return cmp.Compare(x.v[k], y.v[k]) })
		// Cut at the mean, which parts two clusters of unequal size better
		// than the middle pixel does.
		cut, _ := slices.BinarySearchFunc(b.s, b.mid[k], func(s spot, v float64) int { return cmp.Compare(s.v[k], v) })
		cut = min(max(cut, 1), len(b.s)-1)
		boxes[at] = measure(b.s[:cut:cut])
		boxes = append(boxes, measure(b.s[cut:]))
	}
	out := make([][3]float64, len(boxes))
	for i, b := range boxes {
		out[i] = b.mid
	}
	return out
}
