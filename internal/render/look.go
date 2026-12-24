package render

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strconv"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// The look sheet: every size and color here is frozen by golden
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
	Changed int          // canvas pixels that differ from the frame compared with
	// Against is the frame that the changes tile compares with: one of the
	// base, or of the document itself when Own is set.
	Against int
	Own     bool
	// Frames are the frames of d that look different than in the base, new ones
	// included. It is nil without a base.
	Frames []int

	scale  int    // font scale of the labels, 0 without them
	labels []Tile // the text of each label, and the rect it is drawn in
}

// LookOptions are the choices of a look sheet.
type LookOptions struct {
	// Zoom is the zoom asked for the large tiles, lowered to fit
	// LookMaxSide.
	Zoom int
	// Labels names each tile above it, and numbers the frames of the
	// strip, in Spleen 5x8.
	Labels bool
	// Marks are canvas pixels to box on the grid tile, where their
	// coordinates can be counted.
	Marks []image.Point
}

// The labels are drawn at twice the font's size when the large tiles are
// wide enough for the longest label, "silhouette", at that size, and at its
// size otherwise. The band a row's labels sit in has a font pixel of air
// above and below the text.
const lookLongestLabel = "silhouette"

var lookLabelColor = CaptionText

// lookLabelScale is the font scale of the labels of a w-wide canvas whose
// large tiles are at zoom z, 0 without labels.
func lookLabelScale(w, z int, labels bool) int {
	switch {
	case !labels:
		return 0
	case w*z >= 2*TextWidth(lookLongestLabel):
		return 2
	default:
		return 1
	}
}

// lookBand is the height of a band of labels at font scale fs: none at 0.
func lookBand(fs int) int { return (GlyphH + 2) * fs }

// Look draws the preview sheet of frame of d: the large tiles dark, light,
// grid, silhouette and changes, the small ones 1x and 2x, and, with two or
// more frames, a strip of them all. base is the document to find changes
// against, nil for none; pairFrames says with which of its frames, and a frame it
// doesn't have yet is compared with the one before it in d. The large tiles are at o.Zoom, or at the largest
// lower zoom at which they fit LookMaxSide.
func Look(d *doc.Doc, frame int, base *doc.Doc, o LookOptions) Sheet {
	w, h := d.W, d.H
	z := max(o.Zoom, 1)
	for z > 1 {
		if s := lookLayout(w, h, z, 1, lookLabelScale(w, z, o.Labels)).size; s.X <= LookMaxSide && s.Y <= LookMaxSide {
			break
		}
		z--
	}
	fs := lookLabelScale(w, z, o.Labels)
	l := lookLayout(w, h, z, len(d.Frames), fs)

	img := image.NewNRGBA(image.Rect(0, 0, l.size.X, l.size.Y))
	fillRect(img, img.Rect, lookGapColor)

	cur := Composite(d, frame)
	was, wasFrame, own, label := base, frame, false, "changes"
	var different []int
	if base != nil {
		pairs := pairFrames(d, base)
		different = differentFrames(d, base, pairs)
		switch at := pairs[frame]; {
		case at >= 0:
			if wasFrame = at; at != frame {
				label = fmt.Sprintf("was frame %d", at)
			}
		case frame > 0:
			// Against nothing, all of a new frame would be a change.
			was, wasFrame, own, label = d, frame-1, true, fmt.Sprintf("vs frame %d", frame-1)
		}
	}
	changed, n := changedPixels(cur, was, wasFrame)
	sheet := Sheet{Image: img, Zoom: z, Changed: n, Against: wasFrame, Own: own, Frames: different, scale: fs}
	band := lookBand(fs)
	// tile records a tile and its label, which is cut to room pixels.
	tile := func(name, label string, at image.Point, scale, room int) image.Point {
		sheet.Tiles = append(sheet.Tiles, Tile{name, image.Rectangle{at, at.Add(image.Pt(w*scale, h*scale))}})
		sheet.label(label, image.Pt(at.X, at.Y-band), room)
		return at
	}

	drawArt(img, tile("dark", "dark", l.dark, z, w*z), cur, z, darkBG)
	drawArt(img, tile("light", "light", l.light, z, w*z), cur, z, lightBG)
	at := tile("grid", fmt.Sprintf("grid %dx", z), l.grid, z, w*z)
	drawArt(img, at, cur, z, lookMid)
	drawGridLines(img, at, w, h, z)
	drawMarks(img, at, w, h, z, o.Marks)
	drawArt(img, tile("1x", "1x", l.one, 1, l.smallW), cur, 1, lookMid)
	drawArt(img, tile("2x", "2x", l.two, 2, l.smallW), cur, 2, lookMid)
	drawSilhouette(img, tile("silhouette", "silhouette", l.silhouette, z, w*z), Art(d, frame), z)
	drawChanges(img, tile("changes", label, l.changes, z, w*z), cur, z, changed)

	if l.stripZoom > 0 {
		s, nfs := l.stripZoom, l.stripScale
		nb := lookBand(nfs)
		pitch := l.stripCell + lookPad
		sheet.label("frames", image.Pt(l.strip.X, l.strip.Y-band), l.stripCols*pitch-lookPad)
		for f := range d.Frames {
			p := l.strip.Add(image.Pt(f%l.stripCols*pitch, f/l.stripCols*(nb+h*s+lookPad)))
			if nfs > 0 {
				// A number is never cut: it may run into the gap.
				num := strconv.Itoa(f)
				c := lookLabelColor
				if slices.Contains(different, f) {
					c = color.NRGBA{lookChangeColor[0], lookChangeColor[1], lookChangeColor[2], 255}
				}
				DrawText(img, p.X, p.Y+nfs, num, c, nfs)
				r := image.Rect(p.X, p.Y+nfs, p.X+TextWidth(num)*nfs, p.Y+nfs+GlyphH*nfs)
				sheet.labels = append(sheet.labels, Tile{num, r})
			}
			drawArt(img, p.Add(image.Pt(0, nb)), Composite(d, f), s, lookMid)
		}
		rows := (len(d.Frames) + l.stripCols - 1) / l.stripCols
		first := l.strip.Add(image.Pt(0, nb))
		size := image.Pt((l.stripCols-1)*pitch+w*s, rows*(nb+h*s+lookPad)-lookPad-nb)
		sheet.Tiles = append(sheet.Tiles, Tile{"frames", image.Rectangle{first, first.Add(size)}})
	}
	return sheet
}

// label draws text in the label band whose top left corner is at, cut to
// fit room pixels. It draws nothing on a sheet without labels.
func (s *Sheet) label(text string, at image.Point, room int) {
	fs := s.scale
	if fs == 0 {
		return
	}
	text = FitText(text, room/(GlyphW*fs))
	if text == "" {
		return
	}
	DrawText(s.Image, at.X, at.Y+fs, text, lookLabelColor, fs)
	r := image.Rect(at.X, at.Y+fs, at.X+TextWidth(text)*fs, at.Y+fs+GlyphH*fs)
	s.labels = append(s.labels, Tile{text, r})
}

// AddRepeat grows the sheet downward by one tile, "repeat", when d is in tile
// mode: frame of d three times in each direction it repeats, without a line
// between the copies, so that a seam shows. Its zoom is that of the large
// tiles, lowered so that the sheet stays within LookMaxSide and doesn't get
// wider, down to 1.
func (s *Sheet) AddRepeat(d *doc.Doc, frame int) {
	if d.Meta.Tile == "" {
		return
	}
	v := View{}
	v.AroundX, v.AroundY = d.Tiles()
	across, down := v.Copies()
	w, h := v.Size(d.W, d.H)
	band := lookBand(s.scale)
	size := s.Image.Rect.Size()
	z := s.Zoom
	for z > 1 && (w*z > size.X-2*lookPad || size.Y+band+h*z+lookPad > LookMaxSide) {
		z--
	}
	s.grow(image.Pt(w*z+2*lookPad, band+h*z+lookPad))
	at := image.Pt(lookPad, size.Y+band)
	art := Composite(d, frame)
	for j := range down {
		for i := range across {
			drawArt(s.Image, at.Add(image.Pt(i*d.W*z, j*d.H*z)), art, z, lookMid)
		}
	}
	s.Tiles = append(s.Tiles, Tile{"repeat", image.Rectangle{at, at.Add(image.Pt(w*z, h*z))}})
	s.label(fmt.Sprintf("repeat %dx%d", across, down), image.Pt(lookPad, size.Y), w*z)
}

// grow makes the sheet by.Y pixels taller, and at least by.X wide.
func (s *Sheet) grow(by image.Point) {
	size := s.Image.Rect.Size()
	img := image.NewNRGBA(image.Rect(0, 0, max(size.X, by.X), size.Y+by.Y))
	fillRect(img, img.Rect, lookGapColor)
	for y := range size.Y {
		copy(img.Pix[y*img.Stride:], s.Image.Pix[y*s.Image.Stride:y*s.Image.Stride+size.X*4])
	}
	s.Image = img
}

// AddVariants grows the sheet downward by one tile per variant, in the
// order of names: frame of d in that variant's colors, as many to a row as
// fit the width, each labelled with its name when the sheet has labels.
// The tiles are named "variant:<name>". Their zoom is that of the large
// tiles, lowered like the frames strip's so that the sheet stays within
// LookMaxSide, down to 1, which grows it as far as it needs.
func (s *Sheet) AddVariants(d *doc.Doc, frame int, names []string) {
	if len(names) == 0 {
		return
	}
	w, h := d.W, d.H
	band := lookBand(s.scale)
	size := s.Image.Rect.Size()
	avail := size.X - 2*lookPad
	cols := func(z int) int { return min(max((avail+lookPad)/(w*z+lookPad), 1), len(names)) }
	rows := func(z int) int { return (len(names) + cols(z) - 1) / cols(z) }
	pitch := func(z int) int { return band + h*z + lookPad }
	z := s.Zoom
	for z > 1 && (w*z > avail || size.Y+rows(z)*pitch(z) > LookMaxSide) {
		z--
	}

	// The sheet already ends in a gap, so each row brings its own.
	s.grow(image.Pt(cols(z)*(w*z+lookPad)+lookPad, rows(z)*pitch(z)))
	for i, name := range names {
		top := image.Pt(lookPad+i%cols(z)*(w*z+lookPad), size.Y+i/cols(z)*pitch(z))
		at := top.Add(image.Pt(0, band))
		drawArt(s.Image, at, Composite(d.WithVariant(d.Variants[name]), frame), z, lookMid)
		s.Tiles = append(s.Tiles, Tile{"variant:" + name, image.Rectangle{at, at.Add(image.Pt(w*z, h*z))}})
		s.label(name, top, w*z)
	}
}

// layout is where the art of the tiles of a look sheet goes. Each label
// band is above the point it belongs to.
type layout struct {
	size                        image.Point
	dark, light, grid, one, two image.Point
	silhouette, changes         image.Point
	strip                       image.Point // the strip's first number band
	smallW                      int         // the width of the 1x and 2x column
	stripZoom, stripCols        int         // zero without a strip
	stripScale                  int         // font scale of the frame numbers
	stripCell                   int         // the width of a frame and its number
}

// lookLayout places the tiles of a w x h canvas at zoom z with that many
// frames and labels at font scale fs (0 for none). The top row is dark,
// light, grid and a column with 1x over 2x; the bottom row is silhouette,
// changes and the frames strip, which has the width left under the grid
// and the small column. A band for the labels is above each row, and above
// 2x; in the strip, a band for the numbers is above each row of frames.
func lookLayout(w, h, z, frames, fs int) layout {
	const p = lookPad
	bw, bh := w*z, h*z
	band := lookBand(fs)
	col := func(i int) int { return p + i*(bw+p) }
	// The small column is as wide as its labels need.
	smallW := max(2*w, TextWidth("2x")*fs)
	row1 := max(band+bh, band+h+p+band+2*h)
	y2 := p + row1 + p
	top := p + band
	l := layout{
		dark: image.Pt(col(0), top), light: image.Pt(col(1), top), grid: image.Pt(col(2), top),
		one: image.Pt(col(3), top), two: image.Pt(col(3), top+h+p+band),
		silhouette: image.Pt(col(0), y2+band), changes: image.Pt(col(1), y2+band), strip: image.Pt(col(2), y2+band),
		smallW: smallW,
	}
	width, row2 := col(3)+smallW+p, band+bh
	if frames >= 2 {
		avail := width - p - col(2)
		// The numbers are as large as the labels when the widest fits
		// a frame, and at the font's size otherwise. A frame's cell is as
		// wide as the widest number, so that no two numbers run together.
		widest := TextWidth(strconv.Itoa(frames - 1))
		nfs := func(s int) int {
			if fs > 1 && widest*fs > w*s {
				return 1
			}
			return fs
		}
		cell := func(s int) int { return max(w*s, widest*nfs(s)) }
		cols := func(s int) int { return min(max((avail+p)/(cell(s)+p), 1), frames) }
		height := func(s int) int {
			rows := (frames + cols(s) - 1) / cols(s)
			return rows*(lookBand(nfs(s))+h*s+p) - p
		}
		// The largest zoom, up to the large tiles', at which the frames
		// fit under the grid. Above 2x, their art is no taller than the
		// row's, so the number bands alone may make the row a little
		// taller; 2x says much more than 1x, so it may grow the sheet as
		// far as the art goes; neither grows it past LookMaxSide. 1x grows
		// it as far as it needs.
		room := max(bh, LookMaxSide-y2-band-p)
		s := z
		for ; s > 1; s-- {
			rows := (frames + cols(s) - 1) / cols(s)
			art := height(s) - rows*lookBand(nfs(s))
			if cell(s) <= avail && height(s) <= room && (s == 2 || art <= bh) {
				break
			}
		}
		l.stripZoom, l.stripCols, l.stripScale, l.stripCell = s, cols(s), nfs(s), cell(s)
		row2 = max(row2, band+height(s))
		width = max(width, col(2)+l.stripCols*(l.stripCell+p))
	}
	l.size = image.Pt(width, y2+row2+p)
	return l
}

// pairFrames returns for each frame of d the frame of base it was, or -1 for a
// new one. With as many frames as before they are the ones of the same number.
// Otherwise frames were added or removed, and the pairs are those that keep the
// order, leave no frame of the shorter document out and differ in the fewest
// pixels; of equal ones, those with the lowest numbers in the longer one.
func pairFrames(d, base *doc.Doc) []int {
	n, m := len(d.Frames), len(base.Frames)
	pairs := make([]int, n)
	if n == m {
		for i := range pairs {
			pairs[i] = i
		}
		return pairs
	}
	composites := func(d *doc.Doc) []*image.NRGBA {
		out := make([]*image.NRGBA, len(d.Frames))
		for f := range out {
			out[f] = Composite(d, f)
		}
		return out
	}
	long, short := composites(d), composites(base)
	if n < m {
		long, short = short, long
	}
	// cost[i][s] is the least cost of pairing the frames from i on of the
	// shorter one when s frames of the longer one were passed over before i,
	// and skip[i][s] how many are by then when i has its partner.
	spare := len(long) - len(short)
	cost := make([][]int, len(short)+1)
	skip := make([][]int, len(short))
	cost[len(short)] = make([]int, spare+1)
	for i := len(short) - 1; i >= 0; i-- {
		cost[i], skip[i] = make([]int, spare+1), make([]int, spare+1)
		for s := spare; s >= 0; s-- {
			cost[i][s] = differing(long[i+s], short[i]) + cost[i+1][s]
			skip[i][s] = s
			if s < spare && cost[i][s+1] < cost[i][s] {
				cost[i][s], skip[i][s] = cost[i][s+1], skip[i][s+1]
			}
		}
	}
	for i := range pairs {
		pairs[i] = -1
	}
	s := 0
	for i := range short {
		s = skip[i][s]
		if n > m {
			pairs[i+s] = i
		} else {
			pairs[i] = i + s
		}
	}
	if pairs[0] < 0 {
		pairs[0] = 0 // no frame is before it, so its number has to do
	}
	return pairs
}

// differentFrames lists the frames of d that don't look like the one of base
// that pairs has for them, or that have none. It is not nil.
func differentFrames(d, base *doc.Doc, pairs []int) []int {
	out := []int{}
	if d == base {
		return out
	}
	for f, at := range pairs {
		if at < 0 || differing(Composite(d, f), Composite(base, at)) > 0 {
			out = append(out, f)
		}
	}
	return out
}

// differing counts the pixels in which a and b differ, as changedPixels does.
func differing(a, b *image.NRGBA) int {
	if a.Rect == b.Rect && bytes.Equal(a.Pix, b.Pix) {
		return 0
	}
	r := a.Rect.Union(b.Rect)
	n := 0
	for y := range r.Dy() {
		for x := range r.Dx() {
			if a.NRGBAAt(x, y) != b.NRGBAAt(x, y) {
				n++
			}
		}
	}
	return n
}

// changedPixels marks the pixels of cur that differ from the composite of
// frame in base, and counts them. Colors are compared, as diff does:
// a pixel outside its canvas is transparent. A nil base has no changes.
func changedPixels(cur *image.NRGBA, base *doc.Doc, frame int) ([]bool, int) {
	w, h := cur.Rect.Dx(), cur.Rect.Dy()
	changed := make([]bool, w*h)
	if base == nil {
		return changed, 0
	}
	old := Composite(base, frame)
	n := 0
	for y := range h {
		for x := range w {
			if cur.NRGBAAt(x, y) != old.NRGBAAt(x, y) { // zero outside its bounds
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
