package fx

import (
	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// OutlineOptions says how Outline draws.
type OutlineOptions struct {
	// Inner recolors the content's border pixels instead of adding a line
	// around the content.
	Inner bool
	// Corners counts diagonal neighbors too (an 8-connected outline).
	Corners bool
	// Selective takes each outline pixel's color from the ramp of the pixel
	// it borders: the darkest step, or one step lighter on the side facing
	// Light while that stays darker than the pixel.
	Selective bool
	// Plain is the outline color, and with Selective the color next to a
	// pixel whose color is in no ramp. The caller paints it, as it may not be
	// in the palette yet.
	Plain doc.RGBA
	// Lights is where the light comes from, for Selective. A pixel of the
	// outline takes the light of the pixel it borders, because an outer one
	// can lie just outside the region that fits the part.
	Lights
}

// OutlinePaint is one outline pixel. Plain means it takes
// OutlineOptions.Plain, and V is not set.
type OutlinePaint struct {
	Paint
	Plain bool
}

// Outline returns the pixels of the outline of g, in row-major order. Outer
// outline pixels are transparent pixels next to content. Inner outline pixels
// are content next to a transparent pixel or to the edge of the canvas.
func Outline(d *doc.Doc, g Grid, o OutlineOptions) []OutlinePaint {
	around := neighbors[:4]
	if o.Corners {
		around = neighbors[:]
	}
	var pos map[doc.Index]doc.RampPos
	if o.Selective {
		pos = d.RampPositions()
	}
	var out []OutlinePaint
	for y := range g.H {
		for x := range g.W {
			if g.solid(x, y) != o.Inner {
				continue
			}
			var bordered []doc.Point // the content pixels this one outlines
			for _, n := range around {
				switch {
				case !o.Inner && g.solid(x+n.X, y+n.Y):
					i, _ := g.index(x+n.X, y+n.Y)
					bordered = append(bordered, doc.Point{X: i % g.W, Y: i / g.W})
				case o.Inner && !g.solid(x+n.X, y+n.Y):
					bordered = []doc.Point{{X: x, Y: y}} // an inner pixel borders itself
				}
				if o.Inner && bordered != nil {
					break
				}
			}
			if bordered == nil {
				continue
			}
			p := OutlinePaint{X: x, Y: y, Plain: true}
			if o.Selective {
				nx, ny := outward(g, x, y, o.Inner)
				p.V, p.Plain = selective(d, g, pos, bordered, func(b doc.Point) bool {
					lx, ly := doc.LightVector(o.at(b.X, b.Y))
					return nx*lx+ny*ly > 0
				}, o.Plain)
			}
			out = append(out, p)
		}
	}
	return out
}

// outward is the direction that the outline pixel at (x, y) faces: away from
// the content for an outer pixel, and toward the empty cells for an inner one,
// where off the canvas counts as empty. The pixel is on the lit side when that
// points toward the light.
func outward(g Grid, x, y int, inner bool) (nx, ny int) {
	for _, n := range neighbors {
		switch solid := g.solid(x+n.X, y+n.Y); {
		case !inner && solid:
			nx, ny = nx-n.X, ny-n.Y
		case inner && !solid:
			nx, ny = nx+n.X, ny+n.Y
		}
	}
	return nx, ny
}

// selective returns the color of an outline pixel next to the pixels
// bordered: the darkest of the colors each of them asks for, where lit says
// whether the outline is on the lit side by the light of one. It reports true
// when that is the plain color. Ties go to the entry that comes first in the
// palette.
func selective(d *doc.Doc, g Grid, pos map[doc.Index]doc.RampPos, bordered []doc.Point, lit func(doc.Point) bool, plain doc.RGBA) (doc.Index, bool) {
	best, isPlain, low := doc.Transparent, false, 0
	for i, b := range bordered {
		v := g.At(b.X, b.Y)
		c, p, l := doc.Transparent, true, lightnessOf(plain)
		if at, ok := pos[v]; ok {
			step := 0
			if at.Step >= 2 && lit(b) {
				step = 1
			}
			c, p = at.Ramp.Steps[step], false
			l = lightness(d, c)
		}
		if i == 0 || l < low || l == low && c < best {
			best, isPlain, low = c, p, l
		}
	}
	return best, isPlain
}
