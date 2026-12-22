package lint

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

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
//
// Where regions have lights of their own (shade --region-light), a shape's
// pixels are judged in one group per light, each against the light it had.
// Pixels where two lights meet are left out: shade blends its levels there.
func lightInconsistency(in *Input) []Finding {
	d := in.Doc
	if d.Meta.Light == "" && len(d.Meta.RegionLights) == 0 {
		return nil
	}
	type groupKey struct{ ramp, light string }
	pos := d.RampPositions()
	seen := make([]bool, d.W*d.H)
	var out []Finding
	for i := range in.Pix {
		if seen[i] || in.Pix[i] == doc.Transparent {
			continue
		}
		seen[i] = true
		shape := []int{i}
		groups := map[groupKey]*lightGroup{}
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
			light, _ := d.LightAt(x, y)
			if light == "" || lightBorder(in, x, y, light) {
				continue
			}
			key := groupKey{at.Name, light}
			g := groups[key]
			if g == nil {
				g = &lightGroup{x0: x, y0: y, x1: x, y1: y}
				groups[key] = g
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
		keys := slices.SortedFunc(maps.Keys(groups), func(a, b groupKey) int {
			return cmp.Or(cmp.Compare(a.ramp, b.ramp), cmp.Compare(a.light, b.light))
		})
		for _, key := range keys {
			g := groups[key]
			vx, vy := doc.LightVector(key.light)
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
			whose, relight := "the document's light", "light the document from this side (shade --light)"
			if _, region := d.LightAt(x, y); region != "" {
				whose, relight = "the light of region "+region, "light the region from this side (shade --region-light)"
			}
			out = append(out, Finding{
				At:      &[2]int{x, y},
				Message: fmt.Sprintf("the light pixels of ramp %s sit on the side away from %s (%s)", key.ramp, whose, key.light),
				Hint:    "move the lighter pixels toward the light, or " + relight,
			})
		}
	}
	return out
}

// lightBorder reports whether a drawn neighbor of (x, y), which has light,
// has another one.
func lightBorder(in *Input, x, y int, light string) bool {
	d := in.Doc
	if len(d.Meta.RegionLights) == 0 {
		return false
	}
	for ny := max(y-1, 0); ny <= min(y+1, d.H-1); ny++ {
		for nx := max(x-1, 0); nx <= min(x+1, d.W-1); nx++ {
			if l, _ := d.LightAt(nx, ny); l != light && in.Pix[ny*d.W+nx] != doc.Transparent {
				return true
			}
		}
	}
	return false
}
