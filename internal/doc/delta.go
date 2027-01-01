package doc

import (
	"maps"
	"slices"
)

// PixelDelta is one changed pixel: its cel, position, and the palette index
// before and after the change. Keeping both sides makes a delta reversible in
// either direction (undo and redo).
type PixelDelta struct {
	Layer, Frame  int
	X, Y          int
	Before, After Index
}

// Less orders deltas by layer, frame, y, then x. Sorted deltas give a
// deterministic history log.
func (p PixelDelta) Less(q PixelDelta) bool {
	if p.Layer != q.Layer {
		return p.Layer < q.Layer
	}
	if p.Frame != q.Frame {
		return p.Frame < q.Frame
	}
	if p.Y != q.Y {
		return p.Y < q.Y
	}
	return p.X < q.X
}

// LinkDelta is one changed link: the cel (Layer, Frame) linked to the same
// layer's cel in frame Before, now After, where -1 means "not linked". Like
// pixel deltas it holds both sides, so it reverts and re-applies.
type LinkDelta struct {
	Layer, Frame  int
	Before, After int
}

// Span is a half-open range of layer or frame slots. The zero value, like
// any with From == To, holds none.
type Span struct{ From, To int }

// Has reports whether slot i is in s.
func (s Span) Has(i int) bool { return i >= s.From && i < s.To }

// Cover widens s to hold t as well.
func (s *Span) Cover(t Span) {
	switch {
	case t.From >= t.To:
	case s.From >= s.To:
		*s = t
	default:
		*s = Span{min(s.From, t.From), max(s.To, t.To)}
	}
}

// Shift is the layer and frame slots whose cels a step moved, added or
// removed: what is at one of them afterwards is not what was there before,
// even where the pixels are equal.
type Shift struct{ Layers, Frames Span }

// Empty reports whether no slot moved.
func (s Shift) Empty() bool { return s.Layers.From >= s.Layers.To && s.Frames.From >= s.Frames.To }

// LinkOf returns the frame whose cel (layer, frame) is linked to, or -1 when
// it isn't linked.
func (d *Doc) LinkOf(layer, frame int) int {
	if c := d.Cels[CelKey{layer, frame}]; c != nil && c.Linked {
		return c.LinkFrame
	}
	return -1
}

// SetLink links the cel (layer, frame) to the same layer's cel in frame to,
// replacing what the cel held, or with a negative to takes the link away,
// which leaves the cel empty. Taking away a link that isn't there does
// nothing.
func (d *Doc) SetLink(layer, frame, to int) {
	k := CelKey{layer, frame}
	switch {
	case to >= 0:
		d.Cels[k] = &Cel{Linked: true, LinkFrame: to}
	case d.LinkOf(layer, frame) >= 0:
		delete(d.Cels, k)
	}
}

// ApplyLinks sets the links in deltas to their After state, or their Before
// state when inverse is true, for the ones whose target state is "not
// linked" (removal true) or a link (removal false). A step applies its
// removals before its pixels and its new links after them, so pixels never
// go through a link by mistake.
func (d *Doc) ApplyLinks(deltas []LinkDelta, inverse, removal bool) {
	for _, l := range deltas {
		to := l.After
		if inverse {
			to = l.Before
		}
		if (to < 0) == removal {
			d.SetLink(l.Layer, l.Frame, to)
		}
	}
}

// MetaDelta is a change to everything except pixels: size, palette, ramps,
// symmetry, layers, frames, tags, regions, anchors, variants, lint config and
// parts. Before and After are header snapshots (see Doc.Header): documents
// without cels, with Rev 0.
type MetaDelta struct {
	Before, After *Doc
}

// Pixel returns the palette index at (x, y) of (layer, frame), following a
// link. An empty cel and a point off the canvas read as transparent.
func (d *Doc) Pixel(layer, frame, x, y int) Index {
	pix := d.Pixels(layer, frame)
	if pix == nil || !d.inCanvas(Point{X: x, Y: y}) {
		return Transparent
	}
	return pix[y*d.W+x]
}

// SetPixel sets the palette index at (x, y) of (layer, frame). It creates the
// cel when it is missing and writes through a link to the cel it shares
// pixels with. A point off the canvas is ignored: a step that changes the
// canvas size has deltas there, and their value off the canvas is always
// transparent.
func (d *Doc) SetPixel(layer, frame, x, y int, v Index) {
	if !d.inCanvas(Point{X: x, Y: y}) {
		return
	}
	k := CelKey{layer, frame}
	c := d.Cels[k]
	if c != nil && c.Linked {
		k = CelKey{layer, c.LinkFrame}
		c = d.Cels[k]
	}
	if c == nil || c.Linked {
		if v == Transparent {
			return
		}
		c = &Cel{Pix: make([]Index, d.W*d.H)}
		d.Cels[k] = c
	}
	c.Pix[y*d.W+x] = v
}

// ApplyPixels sets every delta's After value, or its Before value when
// inverse is true. Inverse deltas are applied in reverse order.
func (d *Doc) ApplyPixels(deltas []PixelDelta, inverse bool) {
	if !inverse {
		for _, p := range deltas {
			d.SetPixel(p.Layer, p.Frame, p.X, p.Y, p.After)
		}
		return
	}
	for _, p := range slices.Backward(deltas) {
		d.SetPixel(p.Layer, p.Frame, p.X, p.Y, p.Before)
	}
}

// Header returns a deep copy of everything except the cels, with Rev 0. Rev
// belongs to the engine, so it is not part of a meta change.
func (d *Doc) Header() *Doc {
	h := *d
	h.Rev = 0
	h.Cels = map[CelKey]*Cel{}
	h.Palette.Entries = slices.Clone(d.Palette.Entries)
	h.Ramps = cloneMap(d.Ramps, func(r Ramp) Ramp { r.Steps = slices.Clone(r.Steps); return r })
	h.Layers = slices.Clone(d.Layers)
	h.Frames = make([]Frame, len(d.Frames))
	for i, f := range d.Frames {
		h.Frames[i] = Frame{DurationMS: f.DurationMS, Anchors: maps.Clone(f.Anchors)}
	}
	h.Tags = slices.Clone(d.Tags)
	h.Regions = maps.Clone(d.Regions)
	h.Anchors = maps.Clone(d.Anchors)
	h.Variants = cloneMap(d.Variants, func(v Variant) Variant {
		return Variant{
			Ramps:   cloneMap(v.Ramps, slices.Clone[[]RGBA]),
			Entries: maps.Clone(v.Entries),
		}
	})
	h.Meta.RegionLights = slices.Clone(d.Meta.RegionLights)
	h.Lint.Disable = slices.Clone(d.Lint.Disable)
	h.Lint.AllowAlpha = slices.Clone(d.Lint.AllowAlpha)
	h.Parts = cloneMap(d.Parts, func(p Part) Part {
		p.Pix, p.Anchors = slices.Clone(p.Pix), maps.Clone(p.Anchors)
		return p
	})
	h.Data = cloneMap(d.Data, maps.Clone[map[string]any])
	return &h
}

// SetHeader replaces everything except the cels and Rev with a deep copy of
// h's header. When h has another canvas size, the cels are resized to it
// (see Resize).
func (d *Doc) SetHeader(h *Doc) {
	d.Resize(h.W, h.H)
	n := h.Header()
	n.Rev, n.Cels = d.Rev, d.Cels
	*d = *n
}

// Clone returns a deep copy of d.
func (d *Doc) Clone() *Doc {
	c := d.Header()
	c.Rev = d.Rev
	for k, cel := range d.Cels {
		n := *cel
		n.Pix = slices.Clone(cel.Pix)
		c.Cels[k] = &n
	}
	return c
}

func cloneMap[V any](m map[string]V, f func(V) V) map[string]V {
	if m == nil {
		return nil
	}
	out := make(map[string]V, len(m))
	for k, v := range m {
		out[k] = f(v)
	}
	return out
}
