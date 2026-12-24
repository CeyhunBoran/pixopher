package fx

import (
	"math"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// InkName is the palette entry the effects treat as the line color.
const InkName = "ink"

// Grid is the pixels of one cel, row-major, W*H long. A nil Pix is empty.
type Grid struct {
	W, H int
	Pix  []doc.Index
	// WrapX and WrapY say that the grid repeats left to right and top to
	// bottom, so that nothing on it ends at those edges.
	WrapX, WrapY bool
}

// index is the place of (x, y) in Pix, around the edges that wrap, and false
// off the grid.
func (g Grid) index(x, y int) (int, bool) {
	if g.WrapX {
		x = (x%g.W + g.W) % g.W
	}
	if g.WrapY {
		y = (y%g.H + g.H) % g.H
	}
	return y*g.W + x, x >= 0 && y >= 0 && x < g.W && y < g.H
}

// At returns the pixel at (x, y), transparent off the grid.
func (g Grid) At(x, y int) doc.Index {
	i, ok := g.index(x, y)
	if !ok || g.Pix == nil {
		return doc.Transparent
	}
	return g.Pix[i]
}

// solid reports whether (x, y) holds a pixel.
func (g Grid) solid(x, y int) bool { return g.At(x, y) != doc.Transparent }

// Paint is one pixel an effect sets.
type Paint struct {
	X, Y int
	V    doc.Index
}

// Ink returns the line color of d: the entry named ink, or else the darkest
// entry that is not fully transparent. It reports false for a palette without
// one.
func Ink(d *doc.Doc) (doc.Index, bool) {
	if i, ok := d.Palette.ByName(InkName); ok && i != doc.Transparent {
		return i, true
	}
	best, found, low := doc.Transparent, false, 0
	for i := 1; i < d.Palette.Len(); i++ {
		c := d.Palette.Entries[i].Color
		if l := lightnessOf(c); c.A != 0 && (!found || l < low) {
			best, found, low = doc.Index(i), true, l
		}
	}
	return best, found
}

// lightness is the OKLab lightness of entry v of d (see lightnessOf).
func lightness(d *doc.Doc, v doc.Index) int { return lightnessOf(d.Palette.Entries[v].Color) }

// lightnessOf is the OKLab lightness of c in millionths. Rounding makes
// near-ties come out the same on every platform.
func lightnessOf(c doc.RGBA) int { return int(math.Round(color.ToLab(c).L * 1e6)) }

// neighbors are the eight pixels around one: the four that share an edge
// first, then the diagonals.
var neighbors = [8]doc.Point{
	{X: 0, Y: -1}, {X: -1, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1},
	{X: -1, Y: -1}, {X: 1, Y: -1}, {X: -1, Y: 1}, {X: 1, Y: 1},
}
