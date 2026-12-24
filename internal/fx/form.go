package fx

import (
	"math"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/raster"
)

// Heights and slopes are in 1/256 pixel.
const (
	unit = 256
	// smoothing is how often the height field is blurred, which hides the
	// ridges a distance transform has along its medial axis.
	smoothing = 2
)

// form is the volume that shade and highlight read from a cel's silhouette:
// every shape is inflated into a dome, round at its edges and flat on top, so
// a circle becomes a sphere.
//
// The form is the cel's pixels without its line pixels (an outline), which
// the effects leave alone.
type form struct {
	g      Grid
	in     []bool // part of the form
	height []int
	shape  []int // the shape each form pixel belongs to, from 0
	shapes int
}

// newForm reads the form of g.
func newForm(d *doc.Doc, g Grid) *form {
	f := &form{g: g, in: make([]bool, g.W*g.H), height: make([]int, g.W*g.H), shape: make([]int, g.W*g.H)}
	line := lines(d, g)
	for y := range g.H {
		for x := range g.W {
			f.in[y*g.W+x] = g.solid(x, y) && !line[y*g.W+x]
		}
	}
	f.inflate()
	return f
}

// lines marks the outline pixels of g. A line pixel touches the outside by an
// edge, touches a lighter pixel that does not, and has a line's color: the
// ink, the darkest step of a ramp, or a darker step of that pixel's own ramp.
// So a flat shape has no line pixels, whatever its color.
func lines(d *doc.Doc, g Grid) []bool {
	edge := make([]bool, g.W*g.H)
	for y := range g.H {
		for x := range g.W {
			for _, n := range neighbors[:4] {
				if g.solid(x, y) && !g.solid(x+n.X, y+n.Y) {
					edge[y*g.W+x] = true
				}
			}
		}
	}
	pos := d.RampPositions()
	ink, hasInk := Ink(d)
	out := make([]bool, g.W*g.H)
	for y := range g.H {
		for x := range g.W {
			if !edge[y*g.W+x] {
				continue
			}
			v := g.At(x, y)
			at, ramped := pos[v]
			for _, n := range neighbors {
				m := g.At(x+n.X, y+n.Y)
				i, _ := g.index(x+n.X, y+n.Y)
				if m == doc.Transparent || edge[i] || lightness(d, m) <= lightness(d, v) {
					continue
				}
				inner, ok := pos[m]
				if hasInk && v == ink || ramped && (at.Step == 0 || ok && inner.Name == at.Name && at.Step < inner.Step) {
					out[y*g.W+x] = true
					break
				}
			}
		}
	}
	return out
}

// has reports whether (x, y) is part of the form.
func (f *form) has(x, y int) bool {
	i, ok := f.g.index(x, y)
	return ok && f.in[i]
}

// label numbers the 8-connected shapes of the form.
func (f *form) label() {
	seen := make([]bool, len(f.in))
	var stack []int
	for i := range f.in {
		if seen[i] || !f.in[i] {
			continue
		}
		seen[i] = true
		stack = append(stack[:0], i)
		for len(stack) > 0 {
			j := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			f.shape[j] = f.shapes
			x, y := j%f.g.W, j/f.g.W
			for _, n := range neighbors {
				if k, ok := f.g.index(x+n.X, y+n.Y); ok && f.in[k] && !seen[k] {
					seen[k] = true
					stack = append(stack, k)
				}
			}
		}
		f.shapes++
	}
}

// inflate gives every form pixel its height: the surface of a ball over its
// distance to the edge, with the shape's largest distance as the radius.
func (f *form) inflate() {
	f.label()
	w, h := f.g.W, f.g.H
	d2 := f.edgeDistance()
	dist := make([]int, w*h) // from the pixel's center to the edge of the form
	radius := make([]int, f.shapes)
	for i := range f.in {
		if !f.in[i] {
			continue
		}
		dist[i] = isqrt(d2[i]*unit*unit) - unit/2
		radius[f.shape[i]] = max(radius[f.shape[i]], dist[i])
	}
	for i := range f.in {
		if f.in[i] {
			f.height[i] = isqrt(dist[i] * (2*radius[f.shape[i]] - dist[i]))
		}
	}
	blur := make([]int, w*h)
	for range smoothing {
		for i := range f.in {
			if !f.in[i] {
				continue
			}
			x, y := i%w, i/w
			sum := 4 * f.height[i]
			for k, n := range neighbors {
				if f.has(x+n.X, y+n.Y) {
					weight := 2
					if k >= 4 {
						weight = 1
					}
					sum += weight * f.at(x+n.X, y+n.Y)
				}
			}
			blur[i] = sum / 16
		}
		copy(f.height, blur)
	}
}

// edgeDistance is the squared distance of each pixel to the nearest one that is
// not part of the form. The edge of the canvas is an edge of the form, so a
// sprite that fills its canvas is round there too, but not where the grid
// wraps: there the form goes on. A form without any edge is flat, at distance 1.
func (f *form) edgeDistance() []int {
	w, h := f.g.W, f.g.H
	// On an axis that wraps, the nearest edge is at most half a canvas away.
	mx, my := 1, 1
	if f.g.WrapX {
		mx = w/2 + 1
	}
	if f.g.WrapY {
		my = h/2 + 1
	}
	pw := w + 2*mx
	all := raster.DistanceSquared(pw, h+2*my, func(x, y int) bool { return !f.has(x-mx, y-my) })
	out := make([]int, w*h)
	for i := range out {
		if out[i] = 1; all != nil {
			out[i] = all[(i/w+my)*pw+i%w+mx]
		}
	}
	return out
}

// at returns the height of the form at (x, y), 0 outside it.
func (f *form) at(x, y int) int {
	i, ok := f.g.index(x, y)
	if !ok || !f.in[i] {
		return 0
	}
	return f.height[i]
}

// brightness is how directly the surface at (x, y) faces a light from (lx,
// ly), a doc.LightVector, that stands 45 degrees over the canvas: 1000 is
// straight at it, and a flat top, which faces the viewer, is 707.
func (f *form) brightness(x, y, lx, ly int) int {
	gx := (f.at(x+1, y-1) + 2*f.at(x+1, y) + f.at(x+1, y+1) - f.at(x-1, y-1) - 2*f.at(x-1, y) - f.at(x-1, y+1)) / 8
	gy := (f.at(x-1, y+1) + 2*f.at(x, y+1) + f.at(x+1, y+1) - f.at(x-1, y-1) - 2*f.at(x, y-1) - f.at(x+1, y-1)) / 8
	dot := unit*1024 - gx*lx - gy*ly
	// 1448 is the length of the light vector (lx, ly, 1024).
	return dot * 1000 / (isqrt(gx*gx+gy*gy+unit*unit) * 1448)
}

// facing is how much the silhouette at the edge pixel (x, y) faces the light
// (lx, ly): the cosine of the angle between its outward direction and the
// light, times 1000. It reports false for a pixel inside the form, and for
// one whose outward directions cancel out, as in a line one pixel wide.
func (f *form) facing(x, y, lx, ly int) (int, bool) {
	edge := false
	nx, ny := 0, 0
	for k, n := range neighbors {
		if !f.has(x+n.X, y+n.Y) {
			edge = edge || k < 4
			nx, ny = nx+n.X, ny+n.Y
		}
	}
	if !edge || nx == 0 && ny == 0 {
		return 0, false
	}
	return (nx*lx + ny*ly) * 1000 / (isqrt((nx*nx+ny*ny)*unit*unit) * 1024 / unit), true
}

// isqrt is the square root of n rounded down. math.Sqrt is correctly rounded
// everywhere, so it is the same on every platform.
func isqrt(n int) int { return int(math.Sqrt(float64(n))) }
