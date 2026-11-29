package raster

import "github.com/CeyhunBoran/pixopher/internal/doc"

// MaxRadius is the largest ellipse radius. It keeps the midpoint test's
// products within int64.
const MaxRadius = 1 << 14

// Ellipse is an ellipse that fills a box of whole pixels. Coordinates name
// pixel edges: pixel x spans x..x+1 and its center is at x+.5 (D66). The
// center is given doubled (CX2 = 2*cx) so it may be whole or .5. A whole
// center gives an even width of 2*RX pixels, a .5 center (the center of a
// pixel) an odd width of 2*RX+1; the same goes for the height.
type Ellipse struct {
	CX2, CY2 int // doubled center
	RX, RY   int // radii, 1..MaxRadius
}

// Bounds returns the box of pixels the ellipse covers. It touches all four
// sides.
func (e Ellipse) Bounds() doc.Rect {
	dw, dh := 2*e.RX+e.CX2&1, 2*e.RY+e.CY2&1
	return doc.Rect{X: (e.CX2 - dw) / 2, Y: (e.CY2 - dh) / 2, W: dw, H: dh}
}

// quadrant is one quarter of an ellipse, in steps from the center: column
// i is the i-th pixel right of the center (the center pixel itself is
// column 0 for an odd width), and row j likewise. The other quarters are
// its mirror images.
type quadrant struct {
	half    []int           // half[j]: the last column of row j inside the shape
	outline map[[2]int]bool // {i, j} on the border
}

// quarter computes the quadrant with the midpoint rule, in doubled units
// so that odd and even sizes share one rule. The curve passes through the
// centers of the outermost pixels: its doubled semi-axes are a = width-1
// and b = height-1, and a pixel center's doubled offset X runs over
// xmin, xmin+2, ..., a (xmin is 0 for an odd width, 1 for an even one).
// In the flat part of the quadrant (slope at most 1) each column takes the
// row nearest the curve: the largest Y whose midpoint with the row below,
// Y-1, is inside, (Y-1)²a² + X²b² < a²b², or the center row when no row
// is. The steep part does the same per row. For a circle around a pixel
// this is the classic midpoint circle, before pixelPerfect removes its
// L-corners. The fill is every pixel between the borders of its row.
func (e Ellipse) quarter() quadrant {
	b := e.Bounds()
	a2, b2 := int64(b.W-1), int64(b.H-1)
	xmin, ymin := a2&1, b2&1
	aa, bb := a2*a2, b2*b2
	q := quadrant{half: make([]int, (b2-ymin)/2+1), outline: map[[2]int]bool{}}
	for i := range q.half {
		q.half[i] = -1
	}
	addIJ := func(i, j int) {
		q.outline[[2]int{i, j}] = true
		q.half[j] = max(q.half[j], i)
	}
	add := func(x, y int64) { addIJ(int((x-xmin)/2), int((y-ymin)/2)) }
	// The flat part walks columns out from the top while the slope is at
	// most 1 (b²X <= a²Y), moving down at most one row per column. The
	// steep part is the same rule with the axes swapped: rows up from the
	// center row while the slope is at least 1, moving in at most one
	// column per row. For a circle the two parts are each other's mirror
	// image across the diagonal, as the octants of the midpoint circle
	// are. Where a thin ellipse leaves a gap between them, a line joins
	// their ends, so the border is always 8-connected.
	var ends [2][2]int64
	x, y := xmin, b2
	for ; x <= a2; x += 2 {
		if x > xmin && y > ymin && (y-1)*(y-1)*aa+x*x*bb >= aa*bb {
			y -= 2
		}
		if bb*x > aa*y {
			break
		}
		add(x, y)
		ends[0] = [2]int64{x, y}
	}
	flat := x > xmin
	x, y = a2, ymin
	for ; y <= b2; y += 2 {
		if y > ymin && x > xmin && (x-1)*(x-1)*bb+y*y*aa >= aa*bb {
			x -= 2
		}
		if aa*y > bb*x {
			break
		}
		add(x, y)
		ends[1] = [2]int64{x, y}
	}
	steep := y > ymin
	if flat && steep {
		ij := func(p [2]int64) doc.Point { return doc.Point{X: int((p[0] - xmin) / 2), Y: int((p[1] - ymin) / 2)} }
		Line(ij(ends[0]), ij(ends[1]), addIJ)
	}
	q.pixelPerfect(b.W%2 == 1, b.H%2 == 1)
	return q
}

// pixelPerfect removes the L-corners of the outline that can go without
// breaking it (D69): a pixel with a horizontal and a vertical neighbor on
// the outline, when none of its 4-neighbors is such a pixel too. Its two
// neighbors touch diagonally, so the outline stays 8-connected. The test
// looks across the axes into the mirrored quarters, so a double that
// symmetry forces (the 2x2 cap of an even-height ellipse, whose pixels are
// each other's mirror images) stays, and every removal is mirrored, so
// the shape stays symmetric. The fill then ends at the outline in every
// row, so a filled shape never pokes out past its own outline.
func (q *quadrant) pixelPerfect(oddW, oddH bool) {
	fold := func(i int, odd bool) int {
		switch {
		case i >= 0:
			return i
		case odd:
			return -i // the center pixel's other side is its mirror
		}
		return -i - 1
	}
	in := func(i, j int) bool { return q.outline[[2]int{fold(i, oddW), fold(j, oddH)}] }
	isL := func(i, j int) bool {
		return in(i, j) && (in(i-1, j) || in(i+1, j)) && (in(i, j-1) || in(i, j+1))
	}
	var drop [][2]int
	for k := range q.outline {
		i, j := k[0], k[1]
		if isL(i, j) && !isL(i-1, j) && !isL(i+1, j) && !isL(i, j-1) && !isL(i, j+1) {
			drop = append(drop, k)
		}
	}
	for _, k := range drop {
		delete(q.outline, k)
	}
	for j := range q.half {
		q.half[j] = -1
	}
	for k := range q.outline {
		q.half[k[1]] = max(q.half[k[1]], k[0])
	}
}

// Draw calls visit for every pixel of the ellipse inside clip, row by row:
// the filled shape, or with outline only its border. Both are symmetric in
// both axes by construction.
func (e Ellipse) Draw(outline bool, clip doc.Rect, visit func(x, y int)) {
	q := e.quarter()
	b := e.Bounds()
	x0, y0 := max(b.X, clip.X), max(b.Y, clip.Y)
	x1, y1 := min(b.X+b.W, clip.X+clip.W), min(b.Y+b.H, clip.Y+clip.H)
	for y := y0; y < y1; y++ {
		j := (abs(2*y+1-e.CY2) - (b.H-1)&1) / 2
		for x := x0; x < x1; x++ {
			i := (abs(2*x+1-e.CX2) - (b.W-1)&1) / 2
			if outline && q.outline[[2]int{i, j}] || !outline && i <= q.half[j] {
				visit(x, y)
			}
		}
	}
}
