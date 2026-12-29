package fx

import (
	"math"
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// Unsoftened is a step that AA left alone because no color fits between the
// two that meet there.
type Unsoftened struct {
	X, Y int
	// Dark and Light are the two colors, by OKLab lightness.
	Dark, Light doc.Index
}

// AA softens the steps of slanted and curved edges between two colors of g: in
// the notch of each step, one pixel takes a color between the two. Paints and
// misses are in row-major order, with at most one of either per pixel.
//
// A notch is a pixel that has the other color on two sides that meet. It is
// softened where the edge moves over by one pixel after running straight for
// three or more. So a 45 degree line, which is even already, and a square corner
// stay as they are, and so does the edge next to transparent pixels. Steps of
// two would dissolve small dots and turn thin lines into ropes.
//
// The lighter color gives up the pixel, so a dark outline keeps its weight,
// unless the lighter one is a line itself. A line never loses a pixel.
func AA(d *doc.Doc, g Grid) (paints []Paint, missed []Unsoftened) {
	mids := middles{d: d, pos: d.RampPositions(), found: map[[2]doc.Index]middle{}}
	for y := range g.H {
		for x := range g.W {
			v := g.At(x, y)
			if v == doc.Transparent || g.thin(x, y) {
				continue
			}
			// A pixel can be the notch of two edges. The one with the most
			// contrast wins, whichever way the drawing is turned.
			to, most := doc.Transparent, -1
			for _, s := range neighbors[4:] {
				a := g.At(x+s.X, y)
				if a == doc.Transparent || a == v || g.At(x, y+s.Y) != a || !g.notch(x, y, s.X, s.Y) {
					continue
				}
				darker := lightness(d, v) < lightness(d, a) || lightness(d, v) == lightness(d, a) && v < a
				line := g.thin(x+s.X, y) && g.thin(x, y+s.Y)
				if darker && !line {
					continue
				}
				if c := abs(lightness(d, v) - lightness(d, a)); c > most || c == most && a < to {
					to, most = a, c
				}
			}
			if most < 0 {
				continue
			}
			mid, wanted := mids.between(v, to)
			switch {
			case mid != doc.Transparent:
				paints = append(paints, Paint{X: x, Y: y, V: mid})
			case wanted:
				u := Unsoftened{X: x, Y: y, Dark: v, Light: to}
				if lightness(d, v) > lightness(d, to) {
					u.Dark, u.Light = to, v
				}
				missed = append(missed, u)
			}
		}
	}
	return paints, missed
}

// thin reports whether (x, y) is part of a line: it is in no 2x2 block of its
// own color.
func (g Grid) thin(x, y int) bool {
	v := g.At(x, y)
	for _, s := range neighbors[4:] {
		if g.At(x+s.X, y) == v && g.At(x, y+s.Y) == v && g.At(x+s.X, y+s.Y) == v {
			return false
		}
	}
	return true
}

// notch reports whether the pixel (x, y), which has another color at
// (x+sx, y) and (x, y+sy), is where an edge moves over by one pixel.
func (g Grid) notch(x, y, sx, sy int) bool {
	b, a := g.At(x, y), g.At(x+sx, y)
	cornered := g.At(x+sx, y+sy) == a
	// step is for an edge that runs along u, away from the notch, and moves
	// over by one pixel in the direction w: at reads the pixel that is u and w
	// away.
	step := func(at func(u, w int) doc.Index) bool {
		runs := at(1, 0) == b && at(1, -1) == a && at(2, 0) == b && at(2, -1) == a // and at(0, -1) == a
		opens := at(0, 1) == b && at(-1, 1) == b
		// Where the corner is filled in, the edge must go on past it. Else it
		// is the end of a line that another one meets, like the bar of a T.
		return runs && opens && (!cornered || at(-2, 0) == a)
	}
	return step(func(u, w int) doc.Index { return g.At(x-sx*u, y-sy*w) }) ||
		step(func(u, w int) doc.Index { return g.At(x-sx*w, y-sy*u) })
}

// middles finds the colors between two others, and remembers them.
type middles struct {
	d     *doc.Doc
	pos   map[doc.Index]doc.RampPos
	found map[[2]doc.Index]middle
}

// middle is what between returns.
type middle struct {
	mid    doc.Index
	wanted bool
}

// maxOffMiddle is how far a palette color may be from the exact middle of two
// colors to stand in for it, as a share of the distance between them. A larger
// share puts blue-gray between a dark ink and yellow.
const maxOffMiddle = 0.125

// maxOffStep is the same for a darker step from a ramp. It is larger, because
// the hue fits one side already, but still keeps orange out from between
// yellow and blue.
const maxOffStep = 0.25

// between is the color to put between a and b, or transparent when there is
// none. A ramp that holds both gives its middle step, the lighter of two. Else
// it is a darker step from the ramp of the lighter color, such as red between
// ink and coral, and else the palette color closest to the middle of the two.
// Either must be close enough to the middle. It reports false when a and b need none, as neighbors in a ramp.
func (m *middles) between(a, b doc.Index) (doc.Index, bool) {
	if a > b {
		a, b = b, a
	}
	key := [2]doc.Index{a, b}
	if v, ok := m.found[key]; ok {
		return v.mid, v.wanted
	}
	v := m.find(a, b)
	m.found[key] = v
	return v.mid, v.wanted
}

func (m *middles) find(a, b doc.Index) middle {
	mid := doc.Transparent
	for _, name := range doc.SortedKeys(m.d.Ramps) {
		steps := m.d.Ramps[name].Steps
		i, j := slices.Index(steps, a), slices.Index(steps, b)
		if i < 0 || j < 0 {
			continue
		}
		if abs(i-j) < 2 {
			return middle{mid: doc.Transparent}
		}
		if v := steps[(i+j+1)/2]; mid == doc.Transparent && v != a && v != b {
			mid = v
		}
	}
	if mid == doc.Transparent {
		mid = m.darkerStep(a, b)
	}
	if mid == doc.Transparent {
		mid = nearMiddle(m.d, a, b)
	}
	return middle{mid: mid, wanted: true}
}

// darkerStep is the step below the lighter of a and b in its own ramp whose
// lightness is closest to halfway between the two, or transparent when none is
// in the middle half of the way.
func (m *middles) darkerStep(a, b doc.Index) doc.Index {
	if lightness(m.d, a) > lightness(m.d, b) {
		a, b = b, a
	}
	ca, cb := m.d.Palette.Entries[a].Color, m.d.Palette.Entries[b].Color
	mid := color.ToLab(color.Mix(ca, cb))
	at, ok := m.pos[b]
	if !ok || ca.A != cb.A {
		return doc.Transparent
	}
	dark, light := lightness(m.d, a), lightness(m.d, b)
	best, low := doc.Transparent, (light-dark)/4+1
	for _, v := range at.Ramp.Steps[:at.Step] {
		c := m.d.Palette.Entries[v].Color
		if color.MatchDistance(color.ToLab(c), mid, c.A, cb.A) > maxOffStep*color.DeltaE(ca, cb) {
			continue
		}
		if off := abs(lightness(m.d, v) - (dark+light)/2); off < low {
			best, low = v, off
		}
	}
	return best
}

// nearMiddle is the palette entry closest to the middle of a and b, or
// transparent when none is close enough. Ties go to the entry that comes first.
func nearMiddle(d *doc.Doc, a, b doc.Index) doc.Index {
	ca, cb := d.Palette.Entries[a].Color, d.Palette.Entries[b].Color
	if ca.A != cb.A {
		return doc.Transparent
	}
	mid := color.ToLab(color.Mix(ca, cb))
	best, low := doc.Transparent, int(maxOffMiddle*1e6*color.DeltaE(ca, cb))
	for i := 1; i < d.Palette.Len(); i++ {
		v, c := doc.Index(i), d.Palette.Entries[i].Color
		if v == a || v == b || c.A != ca.A {
			continue
		}
		// Rounding makes near-ties come out the same on every platform.
		if dist := int(math.Round(1e6 * color.MatchDistance(color.ToLab(c), mid, c.A, ca.A))); dist < low {
			best, low = v, dist
		}
	}
	return best
}
