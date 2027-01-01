package color

import (
	"math"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// Adjustment changes the light that a whole palette is seen in.
type Adjustment struct {
	Hue    float64  // degrees to turn the hue: red, yellow, green, blue, and round again
	Tint   doc.RGBA // the color to mix in; its alpha is ignored
	Amount float64  // how much of Tint, 0 to 1
	Darken float64  // how much black to mix in after that, 0 to 1
}

// Apply returns c adjusted, with its own alpha. Everything is mixed in OKLab.
func (a Adjustment) Apply(c doc.RGBA) doc.RGBA {
	if a.Hue != 0 {
		x := ToLab(c)
		chroma := math.Sqrt(float64(x.A*x.A) + float64(x.B*x.B))
		c = fromLCH(x.L, chroma, math.Atan2(x.B, x.A)*180/math.Pi+a.Hue, c.A)
	}
	if a.Amount == 0 && a.Darken == 0 {
		return c
	}
	x, t := ToLab(c), ToLab(a.Tint)
	// The explicit conversions are for the same reason as in ToLab.
	mix := func(v, to float64) float64 {
		return float64((float64(v*(1-a.Amount)) + float64(to*a.Amount)) * (1 - a.Darken))
	}
	v := linearRGB(Lab{L: mix(x.L, t.L), A: mix(x.A, t.A), B: mix(x.B, t.B)})
	return doc.RGBA{R: encode(v[0]), G: encode(v[1]), B: encode(v[2]), A: c.A}
}
