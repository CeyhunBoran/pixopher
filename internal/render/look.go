package render

import (
	"image"
	"image/color"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// The look sheet (D116): every size and color here is frozen by golden
// files. All pictures are of the canvas composite.
const (
	// LookZoom is the zoom of the large tiles when none is asked for.
	LookZoom = 8
	// LookMaxSide is the width and height the large tiles are fitted into,
	// by lowering the zoom, so the sheet stays cheap to put into a model's
	// context.
	LookMaxSide = 1024

	lookPad       = 8 // around the sheet and between tiles
	lookGridZoom  = 4 // grid lines are drawn from this zoom up
	lookGridMajor = 8 // every how many canvas pixels the grid line is white
	lookRingZoom  = 3 // below this, a changed pixel is filled, not ringed
)

var (
	lookGapColor    = [3]uint8{90, 96, 112}
	lookMid         = [3]uint8{128, 128, 128} // neutral: dark and light art both show
	lookChangeColor = [3]uint8{255, 0, 255}
	lookMarkColor   = [3]uint8{255, 0, 0}     // the box around a marked pixel
	lookMarkEdge    = [3]uint8{255, 255, 255} // around the box, to show it on red art
)

// Tile is one picture on a look sheet.
type Tile struct {
	Name string
	Rect image.Rectangle
}

// Sheet is a rendered look sheet.
type Sheet struct {
	Image   *image.NRGBA // opaque
	Tiles   []Tile       // in the order of docs/agent-workflow.md
	Zoom    int          // zoom of the large tiles
	Changed int          // canvas pixels that differ from the base
}

// Look draws the preview sheet of frame of d: the large tiles dark, light,
// grid, silhouette and changes, the small ones 1x and 2x, and, with two or
// more frames, a strip of them all. base is the document to find changes
// against, nil for none. The large tiles are at zoom, or at the largest
// lower zoom at which they fit LookMaxSide. marks are canvas pixels to box
// on the grid tile, where their coordinates can be counted.
func Look(d *doc.Doc, frame int, base *doc.Doc, zoom int, marks ...image.Point) Sheet {
	w, h := d.W, d.H
	z := max(zoom, 1)
	for z > 1 {
		if s := lookLayout(w, h, z, 1).size; s.X <= LookMaxSide && s.Y <= LookMaxSide {
			break
		}
		z--
	}
	l := lookLayout(w, h, z, len(d.Frames))

	img := image.NewNRGBA(image.Rect(0, 0, l.size.X, l.size.Y))
	for i := 0; i < len(img.Pix); i += 4 {
		copy(img.Pix[i:], []byte{lookGapColor[0], lookGapColor[1], lookGapColor[2], 255})
	}

	cur := Composite(d, frame)
	changed, n := changedPixels(cur, base, frame)
	sheet := Sheet{Image: img, Zoom: z, Changed: n}
	tile := func(name string, at image.Point, scale int) image.Point {
		sheet.Tiles = append(sheet.Tiles, Tile{name, image.Rectangle{at, at.Add(image.Pt(w*scale, h*scale))}})
		return at
	}

	drawArt(img, tile("dark", l.dark, z), cur, z, darkBG)
	drawArt(img, tile("light", l.light, z), cur, z, lightBG)
	at := tile("grid", l.grid, z)
	drawArt(img, at, cur, z, lookMid)
	drawGridLines(img, at, w, h, z)
	drawMarks(img, at, w, h, z, marks)
	drawArt(img, tile("1x", l.one, 1), cur, 1, lookMid)
	drawArt(img, tile("2x", l.two, 2), cur, 2, lookMid)
	drawSilhouette(img, tile("silhouette", l.silhouette, z), cur, z)
	drawChanges(img, tile("changes", l.changes, z), cur, z, changed)

	if l.stripZoom > 0 {
		s := l.stripZoom
		for f := range d.Frames {
			p := l.strip.Add(image.Pt(f%l.stripCols*(w*s+lookPad), f/l.stripCols*(h*s+lookPad)))
			drawArt(img, p, Composite(d, f), s, lookMid)
		}
		rows := (len(d.Frames) + l.stripCols - 1) / l.stripCols
		size := image.Pt(l.stripCols*(w*s+lookPad)-lookPad, rows*(h*s+lookPad)-lookPad)
		sheet.Tiles = append(sheet.Tiles, Tile{"frames", image.Rectangle{l.strip, l.strip.Add(size)}})
	}
	return sheet
}

// AddVariants grows the sheet downward by one tile per variant, in the
// order of names: frame of d in that variant's colors, as many to a row as
// fit the width. The tiles are named "variant:<name>". Their zoom is that of
// the large tiles, lowered like the frames strip's so that the sheet stays
// within LookMaxSide, down to 1, which grows it as far as it needs.
func (s *Sheet) AddVariants(d *doc.Doc, frame int, names []string) {
	if len(names) == 0 {
		return
	}
	w, h := d.W, d.H
	size := s.Image.Rect.Size()
	avail := size.X - 2*lookPad
	cols := func(z int) int { return min(max((avail+lookPad)/(w*z+lookPad), 1), len(names)) }
	rows := func(z int) int { return (len(names) + cols(z) - 1) / cols(z) }
	z := s.Zoom
	for z > 1 && (w*z > avail || size.Y+rows(z)*(h*z+lookPad) > LookMaxSide) {
		z--
	}

	// The sheet already ends in a gap, so each row brings its own.
	img := image.NewNRGBA(image.Rect(0, 0, max(size.X, cols(z)*(w*z+lookPad)+lookPad), size.Y+rows(z)*(h*z+lookPad)))
	fillRect(img, img.Rect, lookGapColor)
	for y := range size.Y {
		copy(img.Pix[y*img.Stride:], s.Image.Pix[y*s.Image.Stride:y*s.Image.Stride+size.X*4])
	}
	for i, name := range names {
		at := image.Pt(lookPad+i%cols(z)*(w*z+lookPad), size.Y+i/cols(z)*(h*z+lookPad))
		drawArt(img, at, Composite(d.WithVariant(d.Variants[name]), frame), z, lookMid)
		s.Tiles = append(s.Tiles, Tile{"variant:" + name, image.Rectangle{at, at.Add(image.Pt(w*z, h*z))}})
	}
	s.Image = img
}

// layout is where the tiles of a look sheet go.
type layout struct {
	size                        image.Point
	dark, light, grid, one, two image.Point
	silhouette, changes, strip  image.Point
	stripZoom, stripCols        int // zero without a strip
}

// lookLayout places the tiles of a w x h canvas at zoom z with that many
// frames. The top row is dark, light, grid and a column with 1x over 2x;
// the bottom row is silhouette, changes and the frames strip, which has the
// width left under the grid and the small column.
func lookLayout(w, h, z, frames int) layout {
	const p = lookPad
	bw, bh := w*z, h*z
	col := func(i int) int { return p + i*(bw+p) }
	row1 := max(bh, 3*h+p)
	y2 := p + row1 + p
	l := layout{
		dark: image.Pt(col(0), p), light: image.Pt(col(1), p), grid: image.Pt(col(2), p),
		one: image.Pt(col(3), p), two: image.Pt(col(3), p+h+p),
		silhouette: image.Pt(col(0), y2), changes: image.Pt(col(1), y2), strip: image.Pt(col(2), y2),
	}
	width, row2 := col(3)+2*w+p, bh
	if frames >= 2 {
		avail := width - p - col(2)
		cols := func(s int) int { return min(max((avail+p)/(w*s+p), 1), frames) }
		height := func(s int) int {
			rows := (frames + cols(s) - 1) / cols(s)
			return rows*(h*s+p) - p
		}
		// The largest zoom, up to the large tiles', at which the frames
		// fit under the grid and no lower than the row. 2x says much more
		// than 1x, so it may grow the sheet up to LookMaxSide; 1x grows
		// it as far as it needs.
		s := z
		for ; s > 1; s-- {
			limit := bh
			if s == 2 {
				limit = max(bh, LookMaxSide-y2-p)
			}
			if w*s <= avail && height(s) <= limit {
				break
			}
		}
		l.stripZoom, l.stripCols = s, cols(s)
		row2 = max(row2, height(s))
		width = max(width, col(2)+l.stripCols*(w*s+p))
	}
	l.size = image.Pt(width, y2+row2+p)
	return l
}

// changedPixels marks the pixels of cur that differ from the composite of
// frame in base, and counts them. Colors are compared, as diff does (D115):
// a frame the base doesn't have and a pixel outside its canvas are
// transparent. A nil base has no changes.
func changedPixels(cur *image.NRGBA, base *doc.Doc, frame int) ([]bool, int) {
	w, h := cur.Rect.Dx(), cur.Rect.Dy()
	changed := make([]bool, w*h)
	if base == nil {
		return changed, 0
	}
	var old *image.NRGBA
	if frame < len(base.Frames) {
		old = Composite(base, frame)
	}
	n := 0
	for y := range h {
		for x := range w {
			var was color.NRGBA
			if old != nil {
				was = old.NRGBAAt(x, y) // zero outside its bounds
			}
			if cur.NRGBAAt(x, y) != was {
				changed[y*w+x] = true
				n++
			}
		}
	}
	return changed, n
}

// fillRect fills the part of img at r with c.
func fillRect(img *image.NRGBA, r image.Rectangle, c [3]uint8) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetNRGBA(x, y, color.NRGBA{c[0], c[1], c[2], 255})
		}
	}
}

// cell is the part of a tile at at that shows canvas pixel (x, y).
func cell(at image.Point, x, y, z int) image.Rectangle {
	return image.Rect(x*z, y*z, (x+1)*z, (y+1)*z).Add(at)
}

// overBG is the opaque color of c over the background bg.
func overBG(c color.NRGBA, bg [3]uint8) [3]uint8 {
	a := uint32(c.A)
	mix := func(v, b uint8) uint8 { return uint8((uint32(v)*a + uint32(b)*(255-a) + 127) / 255) }
	return [3]uint8{mix(c.R, bg[0]), mix(c.G, bg[1]), mix(c.B, bg[2])}
}

// drawArt draws the composite art at zoom z over bg, with its top left
// corner at at.
func drawArt(img *image.NRGBA, at image.Point, art *image.NRGBA, z int, bg [3]uint8) {
	for y := range art.Rect.Dy() {
		for x := range art.Rect.Dx() {
			fillRect(img, cell(at, x, y, z), overBG(art.NRGBAAt(x, y), bg))
		}
	}
}

// drawSilhouette draws every pixel that has any color in black on light.
func drawSilhouette(img *image.NRGBA, at image.Point, art *image.NRGBA, z int) {
	for y := range art.Rect.Dy() {
		for x := range art.Rect.Dx() {
			c := lightBG
			if art.NRGBAAt(x, y).A != 0 {
				c = [3]uint8{}
			}
			fillRect(img, cell(at, x, y, z), c)
		}
	}
}

// drawGridLines darkens the top and left edge of every canvas pixel of a
// w x h tile, and lightens the edge every lookGridMajor pixels, to count
// coordinates by. Small zooms have no lines.
func drawGridLines(img *image.NRGBA, at image.Point, w, h, z int) {
	if z < lookGridZoom {
		return
	}
	for y := range h * z {
		for x := range w * z {
			onX, onY := x%z == 0, y%z == 0
			if !onX && !onY {
				continue
			}
			line := color.NRGBA{A: 96}
			if onX && x > 0 && x/z%lookGridMajor == 0 || onY && y > 0 && y/z%lookGridMajor == 0 {
				line = color.NRGBA{R: 255, G: 255, B: 255, A: 160}
			}
			p := at.Add(image.Pt(x, y))
			under := img.NRGBAAt(p.X, p.Y)
			c := overBG(line, [3]uint8{under.R, under.G, under.B})
			img.SetNRGBA(p.X, p.Y, color.NRGBA{c[0], c[1], c[2], 255})
		}
	}
}

// drawChanges draws the art faded into the background, the changed pixels
// in full color, and a ring around each group of them: the sides of a
// changed pixel that border an unchanged one.
func drawChanges(img *image.NRGBA, at image.Point, art *image.NRGBA, z int, changed []bool) {
	w, h := art.Rect.Dx(), art.Rect.Dy()
	has := func(x, y int) bool { return x >= 0 && y >= 0 && x < w && y < h && changed[y*w+x] }
	t := max(z/4, 1)
	for y := range h {
		for x := range w {
			r := cell(at, x, y, z)
			c := overBG(art.NRGBAAt(x, y), lookMid)
			if !has(x, y) {
				for i := range c {
					c[i] = uint8((int(c[i]) + 2*int(lookMid[i])) / 3)
				}
				fillRect(img, r, c)
				continue
			}
			if z < lookRingZoom {
				fillRect(img, r, lookChangeColor)
				continue
			}
			fillRect(img, r, c)
			for _, side := range []struct {
				dx, dy int
				r      image.Rectangle
			}{
				{0, -1, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+t)},
				{0, 1, image.Rect(r.Min.X, r.Max.Y-t, r.Max.X, r.Max.Y)},
				{-1, 0, image.Rect(r.Min.X, r.Min.Y, r.Min.X+t, r.Max.Y)},
				{1, 0, image.Rect(r.Max.X-t, r.Min.Y, r.Max.X, r.Max.Y)},
			} {
				if !has(x+side.dx, y+side.dy) {
					fillRect(img, side.r, lookChangeColor)
				}
			}
		}
	}
}

// drawMarks boxes the marked pixels of a w x h tile. A box is drawn around
// its pixel and never over a marked one, so what is marked keeps its color
// and marks that touch share an outline. Boxes are cut off at the edge of
// the tile, and a mark off the canvas is ignored.
func drawMarks(img *image.NRGBA, at image.Point, w, h, z int, marks []image.Point) {
	canvas := image.Rect(0, 0, w, h)
	marked := make([]bool, w*h)
	for _, m := range marks {
		if m.In(canvas) {
			marked[m.Y*w+m.X] = true
		}
	}
	tile := image.Rectangle{at, at.Add(image.Pt(w*z, h*z))}
	t := max(z/4, 1)
	// The edges go first, so that no edge crosses another mark's box.
	for _, ring := range []struct {
		grow  int
		color [3]uint8
	}{{t + 1, lookMarkEdge}, {t, lookMarkColor}} {
		for i, is := range marked {
			if !is {
				continue
			}
			r := cell(at, i%w, i/w, z).Inset(-ring.grow).Intersect(tile)
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					if !marked[(y-at.Y)/z*w+(x-at.X)/z] {
						img.SetNRGBA(x, y, color.NRGBA{ring.color[0], ring.color[1], ring.color[2], 255})
					}
				}
			}
		}
	}
}
