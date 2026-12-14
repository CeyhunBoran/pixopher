package ops

import (
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// restack describes a new layer order. Layers[i] is the layer at new index
// i and src[i] the old index whose cels it gets: i when they stay, another
// index when they move or are copied, -1 for no cels. keep maps each old
// index to its new one, or -1 when the layer is gone, in which case fall is
// the new index that takes over as the target and the active layer.
type restack struct {
	layers []doc.Layer
	src    []int
	keep   []int
	fall   int
}

// restack gives ctx's document the layer order rs, moving cels by pixel
// writes so the step undoes like any other. The active layer and the
// target layer follow their layers (D104).
func (c *Ctx) restack(rs restack) error {
	d := c.Doc
	if err := c.moveCels(layerAxis, len(d.Layers), rs.src); err != nil {
		return err
	}
	active := d.ActiveLayer()
	d.Layers = rs.layers
	d.TrimCels() // the cels of dropped layers are empty now
	d.SetActiveLayer(follow(rs.keep, rs.fall, active))
	if d.Meta.SoloLayer != "" && d.LayerIndex(d.Meta.SoloLayer) < 0 {
		d.Meta.SoloLayer = "" // the soloed layer is gone
	}
	c.Layer = follow(rs.keep, rs.fall, c.Layer)
	return nil
}

// follow returns the new index of the item that had index old, or fall when
// it is gone.
func follow(keep []int, fall, old int) int {
	if n := keep[old]; n >= 0 {
		return n
	}
	return fall
}

// frameRestack is the same for frames: frames[i] is the frame at new index
// i, src[i] the old frame whose cels it gets, keep and fall as in restack.
type frameRestack struct {
	frames []doc.Frame
	src    []int
	keep   []int
	fall   int
}

// restackFrames gives ctx's document the frame order fr, moving cels, and
// moves the tags, the active frame and the target frame with their frames
// (D105). A tag covers the new positions of the frames it covered, from
// the first to the last, so a frame inserted inside a tag joins it, and a
// tag whose frames are all gone is removed.
func (c *Ctx) restackFrames(fr frameRestack) error {
	d := c.Doc
	if err := c.moveCels(frameAxis, len(d.Frames), fr.src); err != nil {
		return err
	}
	active := d.ActiveFrame()
	var tags []doc.Tag
	for _, t := range d.Tags {
		lo, hi := -1, -1
		for f := t.From; f <= t.To; f++ {
			if n := fr.keep[f]; n >= 0 {
				if lo < 0 || n < lo {
					lo = n
				}
				hi = max(hi, n)
			}
		}
		if lo >= 0 {
			t.From, t.To = lo, hi
			tags = append(tags, t)
		}
	}
	d.Frames, d.Tags = fr.frames, tags
	d.TrimCels()
	d.SetActiveFrame(follow(fr.keep, fr.fall, active))
	c.Frame = follow(fr.keep, fr.fall, c.Frame)
	return nil
}

type axis int

const (
	layerAxis axis = iota
	frameAxis
)

// movedSlots returns the range of slots that hold other cels after going
// from oldN slots to the order src, as moveCels takes it.
func movedSlots(oldN int, src []int) doc.Span {
	var s doc.Span
	for i := range max(oldN, len(src)) {
		if i >= oldN || i >= len(src) || src[i] != i {
			s.Cover(doc.Span{From: i, To: i + 1})
		}
	}
	return s
}

// moveCels rewrites the cels along an axis: new slot i gets the cels of old
// slot src[i] (nothing for -1), and slots from len(src) up to oldN are
// emptied. Every slot is a layer or a frame, and the cels run across the
// other axis. It records pixel writes only where the pixels differ, which
// is all undo needs. Linked cels that would move are given pixels of their
// own first.
func (c *Ctx) moveCels(ax axis, oldN int, src []int) error {
	d := c.Doc
	newN := len(src)
	moved := movedSlots(oldN, src)
	if ax == layerAxis {
		c.shift.Layers.Cover(moved)
	} else {
		c.shift.Frames.Cover(moved)
	}
	others := len(d.Frames) // the cels of one layer
	key := func(slot, o int) doc.CelKey { return doc.CelKey{Layer: slot, Frame: o} }
	slotOf := func(k doc.CelKey) int { return k.Layer }
	if ax == frameAxis {
		others = len(d.Layers)
		key = func(slot, o int) doc.CelKey { return doc.CelKey{Layer: o, Frame: slot} }
		slotOf = func(k doc.CelKey) int { return k.Frame }
	}

	// Old slots whose cels this restack reads, overwrites or drops.
	touched := make([]bool, oldN)
	for i, s := range src {
		if s != i {
			if s >= 0 {
				touched[s] = true
			}
			if i < oldN {
				touched[i] = true
			}
		}
	}
	for j := newN; j < oldN; j++ {
		touched[j] = true
	}
	// A linked cel in a slot that moves, or whose pixels live in one, can't
	// move as a link: the links of a moved layer or of moved frames are
	// dropped. Such cels get pixels of their own first, which is
	// recorded like any write, so the appearance stays and undo brings the
	// links back (D106).
	for _, k := range d.CelKeys() {
		cel := d.Cels[k]
		if !cel.Linked {
			continue
		}
		if s := slotOf(k); s < oldN && touched[s] || ax == frameAxis && cel.LinkFrame < oldN && touched[cel.LinkFrame] {
			pix := slices.Clone(d.Pixels(k.Layer, k.Frame))
			c.SetLink(k.Layer, k.Frame, -1)
			for p, v := range pix {
				if v != doc.Transparent {
					c.SetAt(k.Layer, k.Frame, p%d.W, p/d.W, v)
				}
			}
		}
	}

	// Read every source before any write.
	old := map[doc.CelKey][]doc.Index{}
	for s, t := range touched {
		if !t {
			continue
		}
		for o := range others {
			old[key(s, o)] = slices.Clone(d.Pixels(key(s, o).Layer, key(s, o).Frame))
		}
	}
	write := func(slot, o int, want []doc.Index) {
		k := key(slot, o)
		have := d.Pixels(k.Layer, k.Frame)
		for p := range d.W * d.H {
			var w, h doc.Index
			if want != nil {
				w = want[p]
			}
			if have != nil {
				h = have[p]
			}
			if w != h {
				c.SetAt(k.Layer, k.Frame, p%d.W, p/d.W, w)
			}
		}
	}
	for i, s := range src {
		if s == i {
			continue
		}
		for o := range others {
			var want []doc.Index
			if s >= 0 {
				want = old[key(s, o)]
			}
			write(i, o, want)
		}
	}
	for j := newN; j < oldN; j++ {
		for o := range others {
			write(j, o, nil)
		}
	}
	return nil
}
