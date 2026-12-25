package ops

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// Ctx is what an op works on: the document and the target cel. It records
// every pixel write so the engine can log the change and undo it later. One
// Ctx covers one history step, which may hold several calls.
type Ctx struct {
	Doc          *doc.Doc
	Layer, Frame int // target cel

	header *doc.Doc // header snapshot taken by NewCtx
	pixels []doc.PixelDelta
	links  []doc.LinkDelta
	shift  doc.Shift        // slots the step's restacks moved cels in
	index  map[pixKey]int32 // position of a pixel's delta in pixels
	mark   *mark            // set by Mark
	writes []doc.Point      // pixels Set wrote during a call, while Run tracks them
	notes  []string         // see Warn
	ramp   *PaletteRamp     // see Ramp
	ramps  []string         // see Ramps
	fixed  []RuleCount      // see Fixed
	left   []LeftCheck      // see Left
	mask   []bool           // W*H, row-major: the pixels --mask lets the call change; nil for no mask
	drawn  []bool           // W*H, row-major: the pixels a call in tile mode wrote; nil outside of one
}

// Warn adds a warning to the result of the command: something the op did that
// the person asking may not expect. An op calls it last, once it can't fail.
func (c *Ctx) Warn(format string, a ...any) { c.notes = append(c.notes, fmt.Sprintf(format, a...)) }

// Warnings are what the ops run on c warned about.
func (c *Ctx) Warnings() []string { return c.notes }

// Ramp is the ramp that the last ramp gen run on c made, or nil.
func (c *Ctx) Ramp() *PaletteRamp { return c.ramp }

// Ramps are the names of the ramps that ramp gen made on c.
func (c *Ctx) Ramps() []string { return c.ramps }

// Fixed is what lint fix changed on c, by rule: nil when it didn't run, and
// empty when it found nothing to fix.
func (c *Ctx) Fixed() []RuleCount { return c.fixed }

// Left is where lint fix looked on c, for LeftWarnings.
func (c *Ctx) Left() []LeftCheck { return c.left }

// mark is the state Rollback returns to: the deltas recorded before it, the
// header, and the After values that writes since the mark replaced.
type mark struct {
	n      int
	nLinks int
	shift  doc.Shift
	header *doc.Doc
	afters map[int]doc.Index // delta index (< n) to its After at the mark
}

// pixKey names a pixel in a map. A step can touch every pixel of an animation, so
// it is half the size that it would be with int.
type pixKey struct{ layer, frame, x, y int32 }

func pixelKey(layer, frame, x, y int) pixKey {
	return pixKey{int32(layer), int32(frame), int32(x), int32(y)}
}

// Target returns the cel that commands act on when no --layer or --frame
// is given: drawing ops write it and show, get and stats read it.
// It is the active layer and the active frame.
func Target(d *doc.Doc) (layer, frame int) { return d.ActiveLayer(), d.ActiveFrame() }

// NewCtx starts a step on d, targeting the cel (layer, frame).
func NewCtx(d *doc.Doc, layer, frame int) *Ctx {
	return &Ctx{Doc: d, Layer: layer, Frame: frame, header: d.Header(), index: map[pixKey]int32{}}
}

// In reports whether (x, y) is on the canvas.
func (c *Ctx) In(x, y int) bool { return x >= 0 && y >= 0 && x < c.Doc.W && y < c.Doc.H }

// Open reports whether a call may change (x, y): it is on the canvas and
// inside the call's --mask, when it has one. In tile mode a point past an edge
// that repeats stands for the pixel it wraps onto, and is open only while the
// call hasn't drawn that pixel: where a shape overlaps itself, the part on the
// canvas wins, and then what was drawn first.
func (c *Ctx) Open(x, y int) bool {
	fx, fy := c.Fold(x, y)
	if !c.In(fx, fy) {
		return false
	}
	i := fy*c.Doc.W + fx
	if (fx != x || fy != y) && c.drawn != nil && c.drawn[i] {
		return false
	}
	return c.mask == nil || c.mask[i]
}

// Pixel returns the index at (x, y) of the target cel, or transparent off the
// canvas. In tile mode it wraps like Open.
func (c *Ctx) Pixel(x, y int) doc.Index {
	x, y = c.Fold(x, y)
	if !c.In(x, y) {
		return doc.Transparent
	}
	return c.Doc.Pixel(c.Layer, c.Frame, x, y)
}

// Set writes v at (x, y) of the target cel and records the change. In tile
// mode a point past an edge that repeats wraps around (see Open). Points off
// the canvas, or outside the call's --mask, are clipped: Set ignores
// them and returns false. SetAt is never masked.
func (c *Ctx) Set(x, y int, v doc.Index) bool {
	if !c.Open(x, y) {
		return false
	}
	x, y = c.Fold(x, y)
	if c.drawn != nil {
		c.drawn[y*c.Doc.W+x] = true
	}
	if c.writes != nil {
		c.writes = append(c.writes, doc.Point{X: x, Y: y})
	}
	c.SetAt(c.Layer, c.Frame, x, y, v)
	return true
}

// SetAt writes v at (x, y) of the cel (layer, frame) and records the change.
// It is for ops that act on every cel, such as palette rm. The point must be
// on the canvas. A linked cel shares its pixels with the cel it links to, so
// the write and its record go to that cel.
func (c *Ctx) SetAt(layer, frame, x, y int, v doc.Index) {
	if f := c.Doc.LinkOf(layer, frame); f >= 0 {
		frame = f
	}
	before := c.Doc.Pixel(layer, frame, x, y)
	k := pixelKey(layer, frame, x, y)
	// A write that keeps the index is recorded too: when the step changes
	// the palette, the index may name another entry afterwards (Finish).
	if i, ok := c.index[k]; ok {
		if m := c.mark; m != nil && int(i) < m.n {
			if _, seen := m.afters[int(i)]; !seen {
				m.afters[int(i)] = c.pixels[i].After
			}
		}
		c.pixels[i].After = v
	} else {
		c.index[k] = int32(len(c.pixels))
		c.pixels = append(c.pixels, doc.PixelDelta{
			Layer: layer, Frame: frame, X: x, Y: y, Before: before, After: v,
		})
	}
	c.Doc.SetPixel(layer, frame, x, y, v)
}

// Mark sets the point that Rollback returns to and Written counts from,
// replacing an earlier mark. The engine marks before each call of a batch
// script when a failing call is skipped (--continue-on-error) or its
// writes are reported as a live event (--pace).
func (c *Ctx) Mark() {
	c.mark = &mark{n: len(c.pixels), nLinks: len(c.links), shift: c.shift, header: c.Doc.Header(), afters: map[int]doc.Index{}}
}

// Rollback undoes every pixel write and header change since Mark, so a
// failed call leaves nothing behind. It panics without a mark.
func (c *Ctx) Rollback() {
	m := c.mark
	c.Doc.Resize(m.header.W, m.header.H) // before the pixels, which are at its coordinates
	for i, v := range m.afters {
		p := &c.pixels[i]
		p.After = v
		c.Doc.SetPixel(p.Layer, p.Frame, p.X, p.Y, v)
	}
	for _, p := range c.pixels[m.n:] {
		c.Doc.SetPixel(p.Layer, p.Frame, p.X, p.Y, p.Before)
		delete(c.index, pixelKey(p.Layer, p.Frame, p.X, p.Y))
	}
	c.pixels = c.pixels[:m.n]
	for _, l := range slices.Backward(c.links[m.nLinks:]) {
		c.Doc.SetLink(l.Layer, l.Frame, l.Before)
	}
	c.links = c.links[:m.nLinks]
	c.shift = m.shift
	c.Doc.SetHeader(m.header)
	c.Mark()
}

// Written returns the pixels written since Mark, with their value before
// the step and now, sorted. A pixel written back to its value at the mark
// is included. It panics without a mark.
func (c *Ctx) Written() []doc.PixelDelta {
	m := c.mark
	out := slices.Clone(c.pixels[m.n:])
	for i := range m.afters {
		out = append(out, c.pixels[i])
	}
	slices.SortFunc(out, comparePixels)
	return out
}

// Finish returns the step's change: the pixels whose value differs from the
// start of the step, sorted, and a meta delta when the header changed. A
// pixel whose index stays but names another palette entry afterwards, such
// as one palette rm --replace moves onto the entry that slides into its
// index, counts as changed. A link to a cel the step left empty is
// taken away and recorded: the document is written without it, and undo has
// to bring it back.
func (c *Ctx) Finish() Change {
	for _, k := range c.Doc.DeadLinks() {
		c.SetLink(k.Layer, k.Frame, -1)
	}
	ch := Change{Shift: c.shift}
	if h := c.Doc.Header(); !reflect.DeepEqual(h, c.header) {
		ch.Meta = &doc.MetaDelta{Before: c.header, After: h}
	}
	before, after := paletteSpan([]Change{{Meta: ch.Meta}})
	ch.Pixels = netOnce(c.pixels, before[0], after[0])
	for _, l := range c.links {
		if l.Before != l.After {
			ch.Links = append(ch.Links, l)
		}
	}
	slices.SortFunc(ch.Links, func(a, b doc.LinkDelta) int {
		return cmp.Or(cmp.Compare(a.Layer, b.Layer), cmp.Compare(a.Frame, b.Frame))
	})
	ch.BBox = bbox(ch.Pixels)
	return ch
}

// Change is what one step did to a document, with enough information to
// revert it (undo) or apply it again (redo).
type Change struct {
	Pixels []doc.PixelDelta // sorted by layer, frame, y, x; Before != After
	Links  []doc.LinkDelta  // cels linked or unlinked, sorted by layer and frame
	Meta   *doc.MetaDelta   // nil when only pixels changed
	BBox   doc.Rect         // bounding box of Pixels; zero when there are none
	Shift  doc.Shift        // slots whose cels moved; not a change by itself
}

// Empty reports whether the change does nothing.
func (ch Change) Empty() bool { return len(ch.Pixels) == 0 && len(ch.Links) == 0 && ch.Meta == nil }

// Revert undoes ch on d: pixels first, then the header.
func Revert(d *doc.Doc, ch Change) {
	if ch.Meta != nil {
		d.Resize(ch.Meta.Before.W, ch.Meta.Before.H) // before the pixels, which are at its coordinates
	}
	d.ApplyLinks(ch.Links, true, true)
	d.ApplyPixels(ch.Pixels, true)
	d.ApplyLinks(ch.Links, true, false)
	if ch.Meta != nil {
		d.SetHeader(ch.Meta.Before)
		d.TrimCels()
	}
}

// Reapply applies ch to d again: the header first, then pixels.
func Reapply(d *doc.Doc, ch Change) {
	if ch.Meta != nil {
		d.SetHeader(ch.Meta.After)
	}
	d.ApplyLinks(ch.Links, false, true)
	d.ApplyPixels(ch.Pixels, false)
	d.ApplyLinks(ch.Links, false, false)
	d.TrimCels()
}

// NetPixels combines the pixel deltas of consecutive changes: for each pixel
// the first Before and the last After, dropping pixels that end where they
// started. A pixel ends where it started when its index is the same and
// names the same palette entry (by key) before its first change and after
// its last; the changes' meta deltas give those palettes. The result
// is sorted.
func NetPixels(chs []Change) []doc.PixelDelta {
	before, after := paletteSpan(chs)
	if len(chs) == 1 && eachOnce(chs[0].Pixels) {
		return netOnce(chs[0].Pixels, before[0], after[0])
	}
	type net struct {
		doc.PixelDelta
		first, last int // changes the pixel's first and last delta are in
	}
	index := map[pixKey]int{}
	var all []net
	for i, ch := range chs {
		for _, p := range ch.Pixels {
			k := pixelKey(p.Layer, p.Frame, p.X, p.Y)
			if j, ok := index[k]; ok {
				all[j].After, all[j].last = p.After, i
				continue
			}
			index[k] = len(all)
			all = append(all, net{p, i, i})
		}
	}
	var out []doc.PixelDelta
	for _, n := range all {
		if n.Before != n.After || !sameKey(before[n.first], after[n.last], n.Before) {
			out = append(out, n.PixelDelta)
		}
	}
	slices.SortFunc(out, comparePixels)
	return out
}

// netOnce is NetPixels for one change that has each pixel once, between the
// palettes before and after. It needs no map, which for a whole animation
// would be larger than the drawing.
func netOnce(pixels []doc.PixelDelta, before, after []doc.Entry) []doc.PixelDelta {
	var out []doc.PixelDelta
	for _, p := range pixels {
		if p.Before != p.After || !sameKey(before, after, p.Before) {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, comparePixels)
	return out
}

// eachOnce reports whether pixels are sorted, with no pixel twice.
func eachOnce(pixels []doc.PixelDelta) bool {
	for i := 1; i < len(pixels); i++ {
		if !pixels[i-1].Less(pixels[i]) {
			return false
		}
	}
	return true
}

func comparePixels(a, b doc.PixelDelta) int {
	switch {
	case a.Less(b):
		return -1
	case b.Less(a):
		return 1
	}
	return 0
}

// Visible counts the pixels that look different after chs, which left d, and
// returns the box around them: those whose color is another one, as diff
// compares them. Every fully transparent color looks the same. It is what a
// command reports. NetPixels says more, because undo also needs the pixels
// whose color only moved to another place in the palette, and less, because a
// new color for an entry is no pixel delta.
func Visible(chs []Change, d *doc.Doc) (int, doc.Rect) {
	end := looks(d.Palette.Entries)
	start := end
	for _, ch := range chs {
		if ch.Meta != nil {
			start = looks(ch.Meta.Before.Palette.Entries)
			break
		}
	}
	// A pixel's first Before is an index into the palette at the start, also
	// when an earlier change touched the palette: a change that moves entries
	// writes every pixel it renumbers.
	var seen []doc.PixelDelta
	net := NetPixels(chs)
	for _, p := range net {
		if start[p.Before] != end[p.After] {
			seen = append(seen, p)
		}
	}
	same := min(len(start), len(end))
	if slices.Equal(start[:same], end[:same]) {
		return len(seen), bbox(seen) // no entry has another color
	}
	recolored := func(v doc.Index) bool { return int(v) < same && start[v] != end[v] }
	written := make(map[pixKey]bool, len(net))
	for _, p := range net {
		written[pixelKey(p.Layer, p.Frame, p.X, p.Y)] = true
	}
	for _, k := range ownCels(d) {
		for i, v := range d.Cels[k].Pix {
			if x, y := i%d.W, i/d.W; recolored(v) && !written[pixelKey(k.Layer, k.Frame, x, y)] {
				seen = append(seen, doc.PixelDelta{Layer: k.Layer, Frame: k.Frame, X: x, Y: y})
			}
		}
	}
	return len(seen), bbox(seen)
}

// looks are the colors of entries, with every fully transparent one the same.
func looks(entries []doc.Entry) []doc.RGBA {
	out := make([]doc.RGBA, len(entries))
	for i, e := range entries {
		if e.Color.A != 0 {
			out[i] = e.Color
		}
	}
	return out
}

// paletteSpan returns the palette entries in effect before and after each of
// chs, as far as their meta deltas tell: nil for all of them when no change
// has a meta delta, as the palette then never changes.
func paletteSpan(chs []Change) (before, after [][]doc.Entry) {
	before, after = make([][]doc.Entry, len(chs)), make([][]doc.Entry, len(chs))
	var cur []doc.Entry
	for _, ch := range chs {
		if ch.Meta != nil {
			cur = ch.Meta.Before.Palette.Entries // the palette before the first meta delta
			break
		}
	}
	for i, ch := range chs {
		if ch.Meta != nil {
			cur = ch.Meta.Before.Palette.Entries
		}
		before[i] = cur
		if ch.Meta != nil {
			cur = ch.Meta.After.Palette.Entries
		}
		after[i] = cur
	}
	return before, after
}

// sameKey reports whether index v names entries with the same key in
// palettes a and b, a doubled key counting as the one it came from. Nil palettes stand for one unchanged palette.
func sameKey(a, b []doc.Entry, v doc.Index) bool {
	if a == nil || b == nil || v == doc.Transparent {
		return true
	}
	if int(v) >= len(a) || int(v) >= len(b) {
		return int(v) >= len(a) && int(v) >= len(b)
	}
	return doc.SameKey(a[v].Key, b[v].Key)
}

// BBox returns the bounding box of deltas, or the zero Rect when there are
// none. Deltas on different cels share one box.
func BBox(deltas []doc.PixelDelta) doc.Rect { return bbox(deltas) }

func bbox(deltas []doc.PixelDelta) doc.Rect {
	if len(deltas) == 0 {
		return doc.Rect{}
	}
	x0, y0, x1, y1 := deltas[0].X, deltas[0].Y, deltas[0].X, deltas[0].Y
	for _, p := range deltas[1:] {
		x0, y0 = min(x0, p.X), min(y0, p.Y)
		x1, y1 = max(x1, p.X), max(y1, p.Y)
	}
	return doc.Rect{X: x0, Y: y0, W: x1 - x0 + 1, H: y1 - y0 + 1}
}

// SetLink links the cel (layer, frame) to the same layer's cel in frame to,
// or with a negative to takes the link away, and records the change. A cel
// that holds pixels must be emptied first (SetAt), which the op does so the
// pixels are in the record. A link can only point at a cel that has
// pixels of its own.
func (c *Ctx) SetLink(layer, frame, to int) {
	before := c.Doc.LinkOf(layer, frame)
	for i := range c.links {
		if l := &c.links[i]; l.Layer == layer && l.Frame == frame {
			l.After = to
			c.Doc.SetLink(layer, frame, to)
			return
		}
	}
	c.links = append(c.links, doc.LinkDelta{Layer: layer, Frame: frame, Before: before, After: to})
	c.Doc.SetLink(layer, frame, to)
}
