package lint

import (
	"fmt"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// lightMinPixels is the fewest light pixels, and the fewest others, of one
// ramp in a shape before light-inconsistency judges where its light sits.
const lightMinPixels = 3

// lightGroup is what one ramp does inside one shape. Positions are sums, so
// that the centers stay in integers.
type lightGroup struct {
	n, sx, sy   int // every pixel of the ramp
	lit, lx, ly int // those above the ramp's base step
	x0, y0, x1  int
	y1, at      int // at is the first light pixel in reading order
}

// lightInconsistency: the document says where its light comes from, and in
// some shape the pixels lighter than their ramp's base step sit on the side
// facing away from it.
//
// Each ramp is judged on its own in each 8-connected shape, so a light
// material low on a sprite is no highlight. The center of its light pixels
// must lie behind the center of all its pixels, seen from the light, by at
// least a tenth of the ramp's extent there and at least one pixel.
func lightInconsistency(in *Input) []Finding {
	d := in.Doc
	if d.Meta.Light == "" {
		return nil
	}
	vx, vy := doc.LightVector(d.Meta.Light)
	pos := d.RampPositions()
	seen := make([]bool, d.W*d.H)
	var out []Finding
	for i := range in.Pix {
		if seen[i] || in.Pix[i] == doc.Transparent {
			continue
		}
		seen[i] = true
		shape := []int{i}
		groups := map[string]*lightGroup{}
		for k := 0; k < len(shape); k++ {
			x, y := shape[k]%d.W, shape[k]/d.W
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := x+dx, y+dy
					if nx >= 0 && ny >= 0 && nx < d.W && ny < d.H && in.Pix[ny*d.W+nx] != doc.Transparent && !seen[ny*d.W+nx] {
						seen[ny*d.W+nx] = true
						shape = append(shape, ny*d.W+nx)
					}
				}
			}
			at, ok := pos[in.Pix[shape[k]]]
			if !ok {
				continue
			}
			g := groups[at.Name]
			if g == nil {
				g = &lightGroup{x0: x, y0: y, x1: x, y1: y}
				groups[at.Name] = g
			}
			g.n, g.sx, g.sy = g.n+1, g.sx+x, g.sy+y
			g.x0, g.y0, g.x1, g.y1 = min(g.x0, x), min(g.y0, y), max(g.x1, x), max(g.y1, y)
			if at.Step > at.Ramp.Base {
				if g.lit == 0 || shape[k] < g.at {
					g.at = shape[k]
				}
				g.lit, g.lx, g.ly = g.lit+1, g.lx+x, g.ly+y
			}
		}
		for _, name := range doc.SortedKeys(groups) {
			g := groups[name]
			if g.lit < lightMinPixels || g.n-g.lit < lightMinPixels {
				continue
			}
			// How far the light pixels' center is toward the light from the
			// center of all of them, times 1024 * lit * n.
			toward := (g.lx*g.n-g.sx*g.lit)*vx + (g.ly*g.n-g.sy*g.lit)*vy
			far := max(1024, max(g.x1-g.x0+1, g.y1-g.y0+1)*1024/10)
			x, y := g.at%d.W, g.at/d.W
			if toward > -far*g.lit*g.n || !in.Inside(x, y) {
				continue
			}
			out = append(out, Finding{
				At:      &[2]int{x, y},
				Message: fmt.Sprintf("the light pixels of ramp %s sit on the side away from the document's light (%s)", name, d.Meta.Light),
				Hint:    "move the lighter pixels toward the light, or light the document from this side (shade --light)",
			})
		}
	}
	return out
}
