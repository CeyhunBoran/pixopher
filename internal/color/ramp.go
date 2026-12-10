package color

import (
	"math"
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// How a generated ramp is built (docs/palettes.md#ramp-generation, D120).
// Lightness and chroma are OKLab values, hues OKLCH degrees.
const (
	rampSpread  = 0.11  // lightness between steps, when there is room
	rampDark    = 0.18  // the darkest and lightest step stay inside these,
	rampLight   = 0.95  // unless the base color is outside them itself
	rampMargin  = 0.005 // added to the least step, for rounding to 8 bits
	rampFade    = 0.1   // share of the base chroma lost per step away from it
	rampMinFade = 0.4   // chroma never drops below this share
	rampGray    = 0.02  // a base with less chroma has no hue to shift
	coolHue     = 285.0 // darker steps turn toward blue-purple
	warmHue     = 95.0  // lighter steps toward yellow
)

// Ramp builds a pixel art ramp of n >= 2 colors, darkest first, around base,
// which is one of them unchanged; at is its position, the middle unless the
// base is too dark or light for that. Lightness steps are even, and each
// step away from the base turns hueShift degrees toward cool (darker) or
// warm (lighter), never past it, and loses some chroma. Neighbors differ by
// at least minDE (DeltaE). ok is false when n such steps don't fit between
// black and white.
func Ramp(base doc.RGBA, n int, hueShift, minDE float64) (colors []doc.RGBA, at int, ok bool) {
	lab := ToLab(base)
	lo, hi := min(rampDark, lab.L), max(rampLight, lab.L)
	least := minDE/100 + rampMargin

	// The base takes the position that allows the widest steps, and of
	// those the one nearest the middle.
	middle := doc.DefaultBase(n)
	step := 0.0
	for i := range n {
		s := max(rampSpread, least)
		if i > 0 {
			s = min(s, (lab.L-lo)/float64(i))
		}
		if i < n-1 {
			s = min(s, (hi-lab.L)/float64(n-1-i))
		}
		if s > step || s == step && abs(i-middle) < abs(at-middle) {
			step, at = s, i
		}
	}
	if step < least {
		return nil, 0, false
	}

	chroma := math.Sqrt(float64(lab.A*lab.A) + float64(lab.B*lab.B))
	hue := math.Atan2(lab.B, lab.A) * 180 / math.Pi
	colors = make([]doc.RGBA, n)
	for i := range colors {
		k := i - at
		if k == 0 {
			colors[i] = base
			continue
		}
		away := float64(abs(k))
		c := chroma * max(rampMinFade, 1-float64(rampFade*away))
		h := hue
		if chroma >= rampGray {
			target := coolHue
			if k > 0 {
				target = warmHue
			}
			turn := math.Remainder(target-hue, 360) // the shorter way round
			h += math.Copysign(min(math.Abs(turn), float64(hueShift*away)), turn)
		}
		colors[i] = fromLCH(lab.L+float64(float64(k)*step), c, h, base.A)
	}
	for i := 1; i < n; i++ {
		if DeltaE(colors[i-1], colors[i]) < minDE {
			return nil, 0, false
		}
	}
	return colors, at, true
}

func abs(v int) int { return max(v, -v) }

// fromLCH converts an OKLCH color to sRGB. A color sRGB can't show loses
// chroma until it can, which keeps its lightness and hue.
func fromLCH(l, c, h float64, alpha uint8) doc.RGBA {
	sin, cos := math.Sincos(h * math.Pi / 180)
	rgb := func(chroma float64) (v [3]float64, inside bool) {
		v = linearRGB(Lab{L: l, A: float64(chroma * cos), B: float64(chroma * sin)})
		const slack = 1e-4
		for _, x := range v {
			if x < -slack || x > 1+slack {
				return v, false
			}
		}
		return v, true
	}
	v, inside := rgb(c)
	if !inside {
		lo, hi := 0.0, c
		for range 24 {
			mid := (lo + hi) / 2
			if _, ok := rgb(mid); ok {
				lo = mid
			} else {
				hi = mid
			}
		}
		v, _ = rgb(lo)
	}
	return doc.RGBA{R: encode(v[0]), G: encode(v[1]), B: encode(v[2]), A: alpha}
}

// linearRGB is the inverse of ToLab, before the sRGB transfer curve.
func linearRGB(c Lab) [3]float64 {
	// The explicit conversions are for the same reason as in ToLab.
	l := c.L + float64(0.3963377774*c.A) + float64(0.2158037573*c.B)
	m := c.L - float64(0.1055613458*c.A) - float64(0.0638541728*c.B)
	s := c.L - float64(0.0894841775*c.A) - float64(1.2914855480*c.B)
	l, m, s = float64(l*l*l), float64(m*m*m), float64(s*s*s)
	return [3]float64{
		float64(4.0767416621*l) - float64(3.3077115913*m) + float64(0.2309699292*s),
		float64(-1.2684380046*l) + float64(2.6097574011*m) - float64(0.3413193965*s),
		float64(-0.0041960863*l) - float64(0.7034186147*m) + float64(1.7076147010*s),
	}
}

// encode is the 8-bit sRGB channel whose linear value is closest to v. It
// reads ToLab's table, so a color converted there and back is unchanged.
func encode(v float64) uint8 {
	i, _ := slices.BinarySearch(linear[:], v)
	switch {
	case i == 0:
		return 0
	case i == len(linear):
		return 255
	case v-linear[i-1] <= linear[i]-v:
		return uint8(i - 1)
	}
	return uint8(i)
}
