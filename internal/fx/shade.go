package fx

import "github.com/CeyhunBoran/pixopher/internal/doc"

// Shade styles.
const (
	ShadeHard = "hard" // one shadow and one light, with clean borders
	ShadeSoft = "soft" // two of each, with dithered borders
	ShadeRim  = "rim"  // only the edges: lit one lighter, far one darker
)

// StrengthScale is the number of ShadeOptions.Strength units in 1.
const StrengthScale = 10000

// The brightness (form.brightness) at which each style changes level. A flat
// top is 707, which lies between a style's shadow and light.
const (
	hardShadow = 450 // darker below this: -1
	hardLight  = 900 // lighter from here on: +1

	softDeep   = 100 // -2 below this
	softShadow = 480 // -1 below this
	softLight  = 860 // +1 from here on
	softPeak   = 975 // +2 from here on
)

// RegionLight lights the pixels of a rect from its own direction.
type RegionLight struct {
	Rect  doc.Rect
	Light string // canonical (doc.ParseLight)
}

// Lights says where the light of each pixel comes from.
type Lights struct {
	Light string // canonical (doc.ParseLight)
	// Regions override Light inside their rects. The first that holds a
	// pixel wins.
	Regions []RegionLight
}

// at returns the light of the pixel (x, y).
func (l Lights) at(x, y int) string {
	for _, r := range l.Regions {
		if x >= r.Rect.X && y >= r.Rect.Y && x < r.Rect.X+r.Rect.W && y < r.Rect.Y+r.Rect.H {
			return r.Light
		}
	}
	return l.Light
}

// ShadeOptions says how Shade lights a cel.
type ShadeOptions struct {
	Lights
	Style    string // ShadeHard, ShadeSoft or ShadeRim
	Strength int    // how many ramp steps a level is, in 1/StrengthScale
	// Occluder marks the pixels that cast a shadow, W*H long, or is nil. A
	// pixel outside it that has one within ShadowLen pixels toward the light
	// gets one level darker.
	Occluder  []bool
	ShadowLen int
}

// Shade returns the pixels of g that change when the form of its silhouette
// is lit: each moves along its own ramp by the level of the surface there.
// Pixels whose color is in no ramp, the entry named ink and outline pixels
// are left alone.
func Shade(d *doc.Doc, g Grid, o ShadeOptions) []Paint {
	f := newForm(d, g)
	pos := d.RampPositions()
	ink, hasInk := d.Palette.ByName(InkName)

	n := g.W * g.H
	level := make([]int, n)
	for i := range n {
		if !f.in[i] {
			continue
		}
		x, y := i%g.W, i/g.W
		lx, ly := doc.LightVector(o.at(x, y))
		if o.Style == ShadeRim {
			if c, ok := f.facing(x, y, lx, ly); ok {
				level[i] = sign(c)
			}
			continue
		}
		level[i] = o.levelOf(f.brightness(x, y, lx, ly))
	}
	if o.Style != ShadeRim {
		level = tidy(f, level)
	}
	if o.Style == ShadeSoft {
		level = dither(f, level)
	}

	var out []Paint
	for i := range n {
		if !f.in[i] {
			continue
		}
		x, y := i%g.W, i/g.W
		v := g.Pix[i]
		at, ok := pos[v]
		if !ok || hasInk && v == ink {
			continue
		}
		l := level[i]
		if o.shadowed(g, x, y) {
			l--
		}
		step := at.Step + sign(l)*((abs(l)*o.Strength+StrengthScale/2)/StrengthScale)
		step = min(max(step, 0), len(at.Ramp.Steps)-1)
		if w := at.Ramp.Steps[step]; w != v {
			out = append(out, Paint{X: x, Y: y, V: w})
		}
	}
	return out
}

func (o ShadeOptions) levelOf(b int) int {
	if o.Style == ShadeSoft {
		switch {
		case b < softDeep:
			return -2
		case b < softShadow:
			return -1
		case b >= softPeak:
			return 2
		case b >= softLight:
			return 1
		}
		return 0
	}
	switch {
	case b < hardShadow:
		return -1
	case b >= hardLight:
		return 1
	}
	return 0
}

// shadowed reports whether the occluder casts its shadow on (x, y).
func (o ShadeOptions) shadowed(g Grid, x, y int) bool {
	if o.Occluder == nil || o.Occluder[y*g.W+x] {
		return false
	}
	lx, ly := doc.LightVector(o.at(x, y))
	longest := max(abs(lx), abs(ly))
	for k := 1; k <= o.ShadowLen; k++ {
		qx, qy := x+divRound(k*lx, longest), y+divRound(k*ly, longest)
		if i, ok := g.index(qx, qy); ok && o.Occluder[i] {
			return true
		}
	}
	return false
}

// tidy removes single pixels of a level: a form pixel that none of its four
// neighbors of the same color agrees with takes the level most of them have,
// the one nearest to 0 on a tie.
func tidy(f *form, level []int) []int {
	out := make([]int, len(level))
	copy(out, level)
	w := f.g.W
	for i := range level {
		if !f.in[i] {
			continue
		}
		x, y := i%w, i/w
		var count [5]int // neighbors per level, -2..2
		agree, same := false, false
		for _, n := range neighbors[:4] {
			if !f.has(x+n.X, y+n.Y) || f.g.At(x+n.X, y+n.Y) != f.g.Pix[i] {
				continue
			}
			j, _ := f.g.index(x+n.X, y+n.Y)
			l := level[j]
			same, agree = true, agree || l == level[i]
			count[l+2]++
		}
		if agree || !same {
			continue
		}
		best, most := level[i], 0
		for _, l := range [5]int{0, -1, 1, -2, 2} {
			if count[l+2] > most {
				best, most = l, count[l+2]
			}
		}
		out[i] = best
	}
	return out
}

// dither softens the border between two levels with one band of
// checkerboard: every other pixel next to a level one lighter, of the same
// color, takes that level.
func dither(f *form, level []int) []int {
	out := make([]int, len(level))
	copy(out, level)
	w := f.g.W
	for i := range level {
		x, y := i%w, i/w
		if !f.in[i] || (x+y)%2 == 0 {
			continue
		}
		for _, n := range neighbors[:4] {
			if j, ok := f.g.index(x+n.X, y+n.Y); ok && f.in[j] && f.g.Pix[j] == f.g.Pix[i] && level[j] == level[i]+1 {
				out[i] = level[i] + 1
				break
			}
		}
	}
	return out
}

// Highlight returns the specular highlights of g: in every shape of its form,
// the edge pixels that face the light most directly take the lightest step of
// their ramp. Pixels whose color is in no ramp and the entry named ink are
// left alone.
//
// Each light is judged over the whole shape, and then lights only its own
// pixels. So a region's light changes nothing outside the region, and one whose
// brightest edge lies elsewhere puts no glint on a pixel that barely faces it.
//
// lit reports whether any pixel is a highlight, also one that has the lightest
// step already and so isn't painted.
func Highlight(d *doc.Doc, g Grid, lights Lights) (out []Paint, lit bool) {
	f := newForm(d, g)
	pos := d.RampPositions()
	ink, hasInk := d.Palette.ByName(InkName)

	glint := make([]bool, g.W*g.H)
	done := map[string]bool{}
	for _, r := range append([]RegionLight{{Light: lights.Light}}, lights.Regions...) {
		if done[r.Light] {
			continue
		}
		done[r.Light] = true
		lx, ly := doc.LightVector(r.Light)
		facing := make([]int, g.W*g.H)
		best := make([]int, f.shapes)
		for i, v := range g.Pix {
			if !f.in[i] {
				continue
			}
			if _, ok := pos[v]; !ok || hasInk && v == ink {
				continue
			}
			if c, ok := f.facing(i%g.W, i/g.W, lx, ly); ok && c > 0 {
				facing[i] = c
				best[f.shape[i]] = max(best[f.shape[i]], c)
			}
		}
		for i, c := range facing {
			// Within about 18 degrees of the best.
			if c > 0 && c >= best[f.shape[i]]-50 && lights.at(i%g.W, i/g.W) == r.Light {
				glint[i] = true
			}
		}
	}
	for i, v := range g.Pix {
		if !glint[i] {
			continue
		}
		lit = true
		at := pos[v]
		if w := at.Ramp.Steps[len(at.Ramp.Steps)-1]; w != v {
			out = append(out, Paint{X: i % g.W, Y: i / g.W, V: w})
		}
	}
	return out, lit
}

func sign(v int) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

func abs(v int) int { return max(v, -v) }

// divRound is a/b rounded to the nearest whole number, halves away from zero.
// b is positive.
func divRound(a, b int) int { return sign(a) * ((2*abs(a) + b) / (2 * b)) }
