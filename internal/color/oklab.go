package color

import (
	"math"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// Lab is a color in OKLab: L is lightness (0 black, 1 white), a runs from
// green (negative) to red, and b from blue (negative) to yellow. Equal
// distances in OKLab look about equally different, which RGB distances do
// not, so lint compares colors here.
type Lab struct{ L, A, B float64 }

// linear holds the sRGB-to-linear value of every 8-bit channel.
var linear = func() (t [256]float64) {
	for i := range t {
		c := float64(i) / 255
		if c <= 0.04045 {
			t[i] = c / 12.92
		} else {
			t[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return t
}()

// ToLab converts the color of c to OKLab. Alpha is ignored; callers decide
// what a partly transparent color means.
func ToLab(c doc.RGBA) Lab {
	r, g, b := linear[c.R], linear[c.G], linear[c.B]
	// The explicit float64 conversions stop the compiler from fusing a
	// multiply and an add on some CPUs, so every platform rounds the same.
	l := math.Cbrt(float64(0.4122214708*r) + float64(0.5363325363*g) + float64(0.0514459929*b))
	m := math.Cbrt(float64(0.2119034982*r) + float64(0.6806995451*g) + float64(0.1073969566*b))
	s := math.Cbrt(float64(0.0883024619*r) + float64(0.2817188376*g) + float64(0.6299787005*b))
	return Lab{
		L: float64(0.2104542553*l) + float64(0.7936177850*m) - float64(0.0040720468*s),
		A: float64(1.9779984951*l) - float64(2.4285922050*m) + float64(0.4505937099*s),
		B: float64(0.0259040371*l) + float64(0.7827717662*m) - float64(0.8086757660*s),
	}
}

// DeltaE is the distance between two colors in OKLab, scaled by 100 so
// black to white is 100. About 2 is the least difference the eye can tell
// apart side by side.
func DeltaE(a, b doc.RGBA) float64 {
	x, y := ToLab(a), ToLab(b)
	dl, da, db := x.L-y.L, x.A-y.A, x.B-y.B
	return 100 * math.Sqrt(float64(dl*dl)+float64(da*da)+float64(db*db)) // converted as in ToLab
}

// MatchDistance is how far a color is from standing in for another when a
// drawing or an image moves to a palette; aa and ab are the alphas of a and b.
// It is DeltaE with lightness counting half, so that a blue becomes a lighter
// blue sooner than a mauve of the same lightness. A difference in alpha counts
// in full, so that a solid color doesn't become a see-through one.
func MatchDistance(a, b Lab, aa, ab uint8) float64 {
	dl, da, db := (a.L-b.L)/2, a.A-b.A, a.B-b.B
	return 100*math.Sqrt(float64(dl*dl)+float64(da*da)+float64(db*db)) + 100*float64(max(aa, ab)-min(aa, ab))/255
}

// Mix is the color halfway between a and b in OKLab, with the alpha of a.
func Mix(a, b doc.RGBA) doc.RGBA {
	x, y := ToLab(a), ToLab(b)
	c := linearRGB(Lab{L: (x.L + y.L) / 2, A: (x.A + y.A) / 2, B: (x.B + y.B) / 2})
	return doc.RGBA{R: encode(c[0]), G: encode(c[1]), B: encode(c[2]), A: a.A}
}
