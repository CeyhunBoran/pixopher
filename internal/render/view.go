package render

// Background is what shows through transparent pixels in the terminal
// viewer.
type Background int

// Backgrounds, in the order the viewer's b key cycles them.
const (
	BgChecker Background = iota
	BgDark
	BgLight
	bgCount
)

// String is the name shown in the viewer: checker, dark or light.
func (b Background) String() string {
	switch b {
	case BgDark:
		return "dark"
	case BgLight:
		return "light"
	}
	return "checker"
}

// Next is the background after b.
func (b Background) Next() Background { return (b + 1) % bgCount }

// CheckerSize is the side of a checker square in screen units: two columns
// by two half-cells, which is one terminal cell high and, in a cell that is
// about twice as tall as wide, square. The checker is fixed on the screen,
// not on the canvas. The backgrounds are all opaque.
const CheckerSize = 2

var (
	checkerA = [3]uint8{153, 153, 153}
	checkerB = [3]uint8{102, 102, 102}
	darkBG   = [3]uint8{32, 32, 32}
	lightBG  = [3]uint8{238, 238, 238}
)

// color returns the background at screen unit (ux, uy).
func (b Background) color(ux, uy int) [3]uint8 {
	switch b {
	case BgDark:
		return darkBG
	case BgLight:
		return lightBG
	}
	if (ux/CheckerSize+uy/CheckerSize)%2 == 0 {
		return checkerA
	}
	return checkerB
}

// MaxZoom is the largest zoom factor.
const MaxZoom = 64

// A View says which part of a w x h canvas is on screen. The screen is a
// grid of units: a half-cell (one column, half a row) in halfblock mode and
// one palette key in ascii mode. A canvas pixel covers Zoom x Zoom units.
// X and Y are the canvas pixel at the top left when the canvas does not
// fit; a canvas that fits is centered and X and Y are 0.
//
// AroundX and AroundY show the canvas three times across and down, as a tile
// repeats. The view then is of all the copies: X and Y count from the first.
type View struct {
	Zoom, X, Y       int
	AroundX, AroundY bool
}

// Copies is how many times the view shows the canvas across and down.
func (v View) Copies() (across, down int) {
	across, down = 1, 1
	if v.AroundX {
		across = 3
	}
	if v.AroundY {
		down = 3
	}
	return across, down
}

// Size is the size of what is shown of a w x h canvas: all its copies.
func (v View) Size(w, h int) (int, int) {
	across, down := v.Copies()
	return w * across, h * down
}

// Fit is the largest zoom, from 1 up to MaxZoom, at which a w x h canvas
// fits in uw x uh units. When even zoom 1 is too big it is 1, and the
// viewer pans.
func Fit(w, h, uw, uh int) int {
	if w < 1 || h < 1 {
		return 1
	}
	return min(max(min(uw/w, uh/h), 1), MaxZoom)
}

// FitEven is Fit for halfblock, where two units share one terminal cell: an
// odd zoom above 1 would put pixel edges in the middle of cells, and most
// terminals draw a faint seam where a cell's two halves differ. It rounds an
// odd zoom above 1 down to the even one below it.
func FitEven(w, h, uw, uh int) int {
	z := Fit(w, h, uw, uh)
	if z > 2 && z%2 == 1 {
		z--
	}
	return z
}

// span is how many whole canvas pixels fit in n units at zoom z.
func span(n, z int) int { return max(n/z, 1) }

// Clamp keeps the view legal for a w x h canvas on a uw x uh grid: Zoom
// between 1 and MaxZoom, and X and Y inside the canvas so that panning
// stops with the last row or column at the screen edge.
func (v View) Clamp(w, h, uw, uh int) View {
	w, h = v.Size(w, h)
	v.Zoom = min(max(v.Zoom, 1), MaxZoom)
	v.X = min(max(v.X, 0), max(w-span(uw, v.Zoom), 0))
	v.Y = min(max(v.Y, 0), max(h-span(uh, v.Zoom), 0))
	return v
}

// ZoomTo changes the zoom and keeps the canvas pixel at the center of the
// screen where it is.
func (v View) ZoomTo(zoom, w, h, uw, uh int) View {
	cx, cy := v.X+span(uw, v.Zoom)/2, v.Y+span(uh, v.Zoom)/2
	z := min(max(zoom, 1), MaxZoom)
	v.Zoom, v.X, v.Y = z, cx-span(uw, z)/2, cy-span(uh, z)/2
	return v.Clamp(w, h, uw, uh)
}

// Pan moves the view by (dx, dy) canvas pixels, clamped.
func (v View) Pan(dx, dy, w, h, uw, uh int) View {
	v.X += dx
	v.Y += dy
	return v.Clamp(w, h, uw, uh)
}

// Step is how far one pan key press moves the view on a grid uw x uh: an
// eighth of what is on screen, at least one pixel.
func (v View) Step(uw, uh int) (dx, dy int) {
	return max(span(uw, v.Zoom)/8, 1), max(span(uh, v.Zoom)/8, 1)
}

// Fits reports whether the whole w x h canvas is on screen at this zoom.
func (v View) Fits(w, h, uw, uh int) bool {
	w, h = v.Size(w, h)
	return w*v.Zoom <= uw && h*v.Zoom <= uh
}

// axes maps the uw x uh screen units to the pixels of a w x h canvas, or -1,
// with the canvas start on a multiple of align units down (see axisAligned).
// Every copy maps to the same pixels.
func (v View) axes(w, h, uw, uh, align int) (xs, ys []int) {
	sw, sh := v.Size(w, h)
	xs, ys = axis(sw, v.Zoom, v.X, uw), axisAligned(sh, v.Zoom, v.Y, uh, align)
	for i, x := range xs {
		if x >= 0 {
			xs[i] = x % w
		}
	}
	for i, y := range ys {
		if y >= 0 {
			ys[i] = y % h
		}
	}
	return xs, ys
}

// offset is where the canvas starts on an axis of n units when it is
// smaller than the screen: the leftover is split evenly, and the extra unit
// goes to the far side. A start is a multiple of align, so that a pixel edge
// can sit on a cell edge (align 2 for the vertical axis of halfblock).
func offset(size, z, n, align int) int {
	if size*z >= n {
		return 0
	}
	o := (n - size*z) / 2
	return o - o%align
}

// axis maps each of n screen units to a canvas pixel in [0, size), or -1
// where nothing of the canvas is.
func axis(size, z, pan, n int) []int { return axisAligned(size, z, pan, n, 1) }

// axisAligned is axis with the canvas start rounded down to a multiple of
// align units.
func axisAligned(size, z, pan, n, align int) []int {
	m := make([]int, n)
	o := offset(size, z, n, align)
	for u := range m {
		p := -1
		if u >= o {
			if q := pan + (u-o)/z; q < size {
				p = q
			}
		}
		m[u] = p
	}
	return m
}
