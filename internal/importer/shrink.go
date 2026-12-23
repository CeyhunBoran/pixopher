package importer

import (
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// Split cuts an image into the frames of a sprite sheet, cols x rows cells in
// reading order. Clear cells at the end are left out: a grid is often not
// full.
func (im *Image) Split(cols, rows int) error {
	if im.W%cols != 0 || im.H%rows != 0 {
		return errs.New(errs.Usage, "an image of %dx%d can't be cut into %dx%d equal cells", im.W, im.H, cols, rows).
			WithHint("the sheet is columns x rows; both must divide the image's size")
	}
	src := im.Frames[0].Pix
	w, h := im.W/cols, im.H/rows
	frames := make([]Picture, 0, cols*rows)
	last := 0
	for i := range cols * rows {
		pix := make([]doc.RGBA, 0, w*h)
		x, y := i%cols*w, i/cols*h
		for r := y; r < y+h; r++ {
			pix = append(pix, src[r*im.W+x:r*im.W+x+w]...)
		}
		if slices.ContainsFunc(pix, func(c doc.RGBA) bool { return c.A != 0 }) {
			last = i
		}
		frames = append(frames, Picture{Pix: pix})
	}
	im.W, im.H, im.Frames = w, h, frames[:last+1]
	return nil
}

// How FindScale reads an image that was blurred a little by saving it, such as
// a JPEG: a step between neighbor pixels counts as an edge from edgeStep on,
// and edgeShare of the edges must be where the blocks meet. JPEG stores color in
// blocks of 2x2, so finding those takes evenShare. And flatShare of the pixels
// must be about as bright as their block, within flatStep, or it is art of real
// size with tiles or bricks, or a photo. A low quality wipes such detail out, so
// the scale stays a guess.
const (
	edgeStep  = 48
	edgeShare = 0.8
	evenShare = 0.98
	flatStep  = 8
	flatShare = 0.75
)

// FindScale returns how many times pixel art was enlarged: the side of the
// largest square blocks that the whole image is made of, or 1.
func (im *Image) FindScale() int {
	if n := im.findScale(1); n > 1 || !im.lossy {
		return n
	}
	if n := im.findScale(edgeStep); n > 1 && im.flat(n) {
		return n
	}
	return 1
}

// ExactScale is FindScale for an image that was not blurred at all.
func (im *Image) ExactScale() int { return im.findScale(1) }

// Blocks says where the blocks of enlarged pixel art are: N pixels a side, with
// the first whole one at X,Y, both less than N.
type Blocks struct{ N, X, Y int }

// FindBlocks finds the largest blocks that the whole image is made of when
// they don't start at its corner, as in a screenshot with a margin. Blocks
// that the image's sides cut are allowed. N is 1 when there are none. An image
// that was blurred by saving it has none: its edges fit too many places.
func (im *Image) FindBlocks() Blocks {
	none := Blocks{N: 1}
	if im.lossy {
		return none
	}
	cols, rows := im.edges(1)
	x, stepX, manyX := lattice(cols)
	y, stepY, manyY := lattice(rows)
	// Two edges are only the sides of a shape, and any shape has those.
	if !manyX || !manyY {
		return none
	}
	n := gcd(stepX, stepY)
	if n < 2 {
		return none
	}
	return Blocks{N: n, X: x % n, Y: y % n}
}

// lattice returns the first line with an edge and the largest step that leads
// from it to all others, and whether there are more than two.
func lattice(lines []int) (first, step int, many bool) {
	n := 0
	for i, v := range lines {
		if v == 0 {
			continue
		}
		if n == 0 {
			first = i
		}
		step = gcd(step, i-first)
		n++
	}
	return first, step, n > 2
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// ShrinkBlocks makes one pixel of each block. A block that a side of the image
// cuts becomes one too, unless that whole side has one color: then it is the
// rest of a margin, and goes.
func (im *Image) ShrinkBlocks(b Blocks) {
	xs, ys := starts(im.W, b.N, b.X), starts(im.H, b.N, b.Y)
	// Each strip is judged on the whole image, before any is cut.
	x0, x1, y0, y1 := 0, len(xs), 0, len(ys)
	if b.X > 0 && im.plain(0, 0, b.X, im.H) {
		x0++
	}
	if from := xs[len(xs)-1]; im.W-from < b.N && im.plain(from, 0, im.W, im.H) {
		x1--
	}
	if b.Y > 0 && im.plain(0, 0, im.W, b.Y) {
		y0++
	}
	if from := ys[len(ys)-1]; im.H-from < b.N && im.plain(0, from, im.W, im.H) {
		y1--
	}
	xs, ys = xs[x0:x1], ys[y0:y1]
	for f, p := range im.Frames {
		out := make([]doc.RGBA, 0, len(xs)*len(ys))
		for _, y := range ys {
			for _, x := range xs {
				out = append(out, p.Pix[y*im.W+x])
			}
		}
		im.Frames[f].Pix = out
	}
	im.W, im.H = len(xs), len(ys)
}

// starts lists where the blocks along a side of the given length start, with
// a cut one at 0 when the first whole one is further in.
func starts(side, n, first int) []int {
	var out []int
	if first > 0 {
		out = append(out, 0)
	}
	for v := first; v < side; v += n {
		out = append(out, v)
	}
	return out
}

// plain reports whether the pixels from x0,y0 up to x1,y1 have one color, the
// same in every frame.
func (im *Image) plain(x0, y0, x1, y1 int) bool {
	c := im.Frames[0].Pix[y0*im.W+x0]
	for _, p := range im.Frames {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if p.Pix[y*im.W+x] != c {
					return false
				}
			}
		}
	}
	return true
}

// edges counts the steps in color, of at least step, before each column and
// row, over all frames.
func (im *Image) edges(step int) (cols, rows []int) {
	cols, rows = make([]int, im.W), make([]int, im.H)
	for _, p := range im.Frames {
		for y := range im.H {
			for x := range im.W {
				c := p.Pix[y*im.W+x]
				if x > 0 && differ(c, p.Pix[y*im.W+x-1]) >= step {
					cols[x]++
				}
				if y > 0 && differ(c, p.Pix[(y-1)*im.W+x]) >= step {
					rows[y]++
				}
			}
		}
	}
	return cols, rows
}

func (im *Image) findScale(step int) int {
	cols, rows := im.edges(step)
	total := 0
	for _, n := range append(slices.Clone(cols), rows...) {
		total += n
	}
	if total == 0 {
		return 1
	}
	if step > 1 && (used(cols) < 2 || used(rows) < 2) {
		return 1 // a horizon, say, fits blocks of many sizes
	}
	for n := min(im.W, im.H); n > 1; n-- {
		if im.W%n != 0 || im.H%n != 0 {
			continue
		}
		on := 0
		for x := 0; x < im.W; x += n {
			on += cols[x]
		}
		for y := 0; y < im.H; y += n {
			on += rows[y]
		}
		share := edgeShare
		if n == 2 {
			share = evenShare
		}
		if on == total || step > 1 && float64(on) >= share*float64(total) {
			return n
		}
	}
	return 1
}

// flat reports whether blocks of n x n pixels have one color each, about.
func (im *Image) flat(n int) bool {
	small := Image{W: im.W, H: im.H, Frames: slices.Clone(im.Frames)}
	small.Shrink(im.W/n, im.H/n)
	near, all := 0, 0
	for f, p := range im.Frames {
		for i, c := range p.Pix {
			d := luma(c) - luma(small.Frames[f].Pix[i/im.W/n*small.W+i%im.W/n])
			if max(d, -d) <= flatStep {
				near++
			}
		}
		all += len(p.Pix)
	}
	return float64(near) >= flatShare*float64(all)
}

// luma is how bright a color is, 0 to 255.
func luma(c doc.RGBA) int { return (299*int(c.R) + 587*int(c.G) + 114*int(c.B)) / 1000 }

// used counts the lines that have an edge.
func used(lines []int) int {
	n := 0
	for _, v := range lines {
		if v > 0 {
			n++
		}
	}
	return n
}

// differ is the largest difference of a channel.
func differ(a, b doc.RGBA) int {
	d := func(x, y uint8) int { return int(max(x, y) - min(x, y)) }
	return max(d(a.R, b.R), d(a.G, b.G), d(a.B, b.B), d(a.A, b.A))
}

// Fit makes the image as large as fits in w x h with its proportions. An image
// that fits already is left alone: it is never enlarged.
func (im *Image) Fit(w, h int) {
	if im.W <= w && im.H <= h {
		return
	}
	// Compare w/im.W with h/im.H, and round the other side to the nearest.
	if w*im.H <= h*im.W {
		h = max((2*w*im.H+im.W)/(2*im.W), 1)
	} else {
		w = max((2*h*im.W+im.H)/(2*im.H), 1)
	}
	im.Shrink(w, h)
}

// Shrink makes the image w x h, no larger than it is. Each new pixel stands
// for a block of old ones and takes the median of each channel, or rather the
// block's pixel nearest to that, so that it never has a color the image
// doesn't. It is clear when more than half of the block is.
func (im *Image) Shrink(w, h int) {
	var (
		block []doc.RGBA
		ch    [4][]uint8
	)
	for f, p := range im.Frames {
		out := make([]doc.RGBA, w*h)
		for y := range h {
			for x := range w {
				block = block[:0]
				size := 0
				for sy := y * im.H / h; sy < (y+1)*im.H/h; sy++ {
					row := p.Pix[sy*im.W+x*im.W/w : sy*im.W+(x+1)*im.W/w]
					size += len(row)
					for _, c := range row {
						if c.A != 0 {
							block = append(block, c)
						}
					}
				}
				if 2*len(block) < size {
					continue
				}
				out[y*w+x] = middle(block, &ch)
			}
		}
		im.Frames[f].Pix = out
	}
	im.W, im.H = w, h
}

// middle is the pixel of block nearest to the median of its channels. ch is
// room to work in.
func middle(block []doc.RGBA, ch *[4][]uint8) doc.RGBA {
	for i := range ch {
		ch[i] = ch[i][:0]
	}
	for _, c := range block {
		ch[0], ch[1] = append(ch[0], c.R), append(ch[1], c.G)
		ch[2], ch[3] = append(ch[2], c.B), append(ch[3], c.A)
	}
	var m [4]int
	for i := range ch {
		slices.Sort(ch[i])
		m[i] = int(ch[i][(len(block)-1)/2])
	}
	best, at := -1, 0
	for i, c := range block {
		r, g, b, a := int(c.R)-m[0], int(c.G)-m[1], int(c.B)-m[2], int(c.A)-m[3]
		if d := r*r + g*g + b*b + a*a; best < 0 || d < best {
			best, at = d, i
		}
	}
	return block[at]
}
