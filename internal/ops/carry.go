package ops

import (
	"slices"
	"strconv"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// The machinery the transforms, resize and crop share: they pick up the
// opaque pixels of an area, clear it and put them down at their new places.

// carry describes where a transform puts the pixels of area.
type carry struct {
	area doc.Rect // the pixels it picks up, on the canvas before
	w, h int      // the canvas afterwards
	to   doc.Rect // where they can land, on the canvas afterwards
	// markers takes the regions and anchors along without --move-markers,
	// as a change of the canvas size does.
	markers bool
	// from returns the source of the destination q, one of the points of to.
	from func(q doc.Point) (doc.Point, bool)
	// cover returns what the pixel p of area covers afterwards.
	cover func(p doc.Point) doc.Rect
	// region moves a region that lies in area. Nil takes the box around
	// what its corners cover.
	region func(r doc.Rect) (doc.Rect, bool)
	// axes and light turn the document's symmetry axes and light with it,
	// when the whole document is transformed. Nil leaves them.
	axes  func(s doc.Symmetry) doc.Symmetry
	light func(deg int) int
	// turned says that a document's left and top sides trade places.
	turned bool
}

// inRect reports whether p lies in r.
func inRect(r doc.Rect, p doc.Point) bool {
	return p.X >= r.X && p.Y >= r.Y && p.X < r.X+r.W && p.Y < r.Y+r.H
}

// within reports whether inner lies entirely in outer.
func within(outer, inner doc.Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y &&
		inner.X+inner.W <= outer.X+outer.W && inner.Y+inner.H <= outer.Y+outer.H
}

// intersect returns the part that a and b share, which may be empty (W or H
// not above 0).
func intersect(a, b doc.Rect) doc.Rect {
	x0, y0 := max(a.X, b.X), max(a.Y, b.Y)
	return doc.Rect{X: x0, Y: y0, W: min(a.X+a.W, b.X+b.W) - x0, H: min(a.Y+a.H, b.Y+b.H) - y0}
}

// pixels returns the cel src, of the canvas sw x sh, as the transform leaves
// it on its canvas.
func (m carry) pixels(src []doc.Index, sw, sh int) []doc.Index {
	out := make([]doc.Index, m.w*m.h)
	for y := range min(sh, m.h) {
		for x := range min(sw, m.w) {
			if !inRect(m.area, doc.Point{X: x, Y: y}) {
				out[y*m.w+x] = src[y*sw+x]
			}
		}
	}
	old := intersect(m.area, doc.Rect{W: sw, H: sh})
	to := intersect(m.to, doc.Rect{W: m.w, H: m.h})
	for y := to.Y; y < to.Y+to.H; y++ {
		for x := to.X; x < to.X+to.W; x++ {
			p, ok := m.from(doc.Point{X: x, Y: y})
			if !ok || !inRect(old, p) {
				continue
			}
			if v := src[p.Y*sw+p.X]; v != doc.Transparent {
				out[y*m.w+x] = v
			}
		}
	}
	return out
}

// paint writes want, a w x h cel, to the cel (layer, frame) as changed
// pixels, and clears what the cel has beyond w x h. The call's --mask limits
// it.
func (c *Ctx) paint(layer, frame int, want []doc.Index, w, h int) {
	d := c.Doc
	for y := range d.H {
		for x := range d.W {
			var v doc.Index
			if x < w && y < h {
				v = want[y*w+x]
			}
			if v != d.Pixel(layer, frame, x, y) && (c.mask == nil || c.mask[y*d.W+x]) {
				c.SetAt(layer, frame, x, y, v)
			}
		}
	}
}

// carryCel applies m, which keeps the canvas size, to the target cel.
func (c *Ctx) carryCel(m carry) {
	d := c.Doc
	if src := d.Pixels(c.Layer, c.Frame); src != nil {
		c.paint(c.Layer, c.Frame, m.pixels(src, d.W, d.H), m.w, m.h)
	}
}

// ownCels returns the keys of the cels that hold pixels, so that a change to
// all of them reaches linked ones once.
func ownCels(d *doc.Doc) []doc.CelKey {
	return slices.DeleteFunc(d.CelKeys(), func(k doc.CelKey) bool { return d.Cels[k].Linked })
}

// carryDoc applies m to every cel, changing the canvas size when m does.
func (c *Ctx) carryDoc(m carry) {
	d := c.Doc
	keys := ownCels(d)
	want := make([][]doc.Index, len(keys))
	for i, k := range keys {
		want[i] = m.pixels(d.Cels[k].Pix, d.W, d.H)
	}
	oldW, oldH := d.W, d.H
	// Writes are on the canvas that holds both sizes, so that what is cut
	// off is recorded and undo brings it back.
	d.Resize(max(oldW, m.w), max(oldH, m.h))
	for i, k := range keys {
		c.paint(k.Layer, k.Frame, want[i], m.w, m.h)
	}
	d.Resize(m.w, m.h)
	switch s := d.Symmetry; {
	case s.Mode != doc.SymOff && m.axes != nil:
		s = m.axes(s)
		s.AxisX = min(max(s.AxisX, 0), float64(m.w))
		s.AxisY = min(max(s.AxisY, 0), float64(m.h))
		d.Symmetry = s
	case s.Mode == doc.SymOff && (m.w != oldW || m.h != oldH):
		d.Symmetry = doc.DefaultSymmetry(m.w, m.h)
	}
	if m.turned {
		switch d.Meta.Tile {
		case doc.TileX:
			d.Meta.Tile = doc.TileY
		case doc.TileY:
			d.Meta.Tile = doc.TileX
		}
	}
	if d.Meta.Light != "" && m.light != nil {
		d.Meta.Light = turnLight(d.Meta.Light, m.light)
	}
	if m.light != nil {
		for i, l := range d.Meta.RegionLights {
			d.Meta.RegionLights[i].Light = turnLight(l.Light, m.light)
		}
	}
}

// turnLight applies f, which maps degrees clockwise from the top, to a
// canonical light.
func turnLight(light string, f func(deg int) int) string {
	deg := slices.Index(doc.LightNames(), light) * 45
	if deg < 0 {
		deg, _ = strconv.Atoi(light)
	}
	l, _ := doc.ParseLight(strconv.Itoa((f(deg)%360 + 360) % 360))
	return l
}

// markerMove is where m takes the regions and anchors that lie in its area,
// for the frames whose pixels it moves.
type markerMove struct {
	m      carry
	frames []int // the frames that show the moved pixels
	arg    string
	hint   string // what to do besides removing the marker
}

func (mm markerMove) off(what, name, why string) error {
	return errs.New(errs.OutOfBounds, "%s %q would %s", what, name, why).
		WithHint("remove it first with %s rm %s%s", what, name, mm.hint).WithArg(mm.arg)
}

func (mm markerMove) anchor(name string, p doc.Point) (doc.Point, error) {
	r := mm.m.cover(p)
	q := doc.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	if !inRect(doc.Rect{W: mm.m.w, H: mm.m.h}, q) {
		return doc.Point{}, mm.off("anchor", name, "end up off the canvas")
	}
	return q, nil
}

func (mm markerMove) region(name string, r doc.Rect) (doc.Rect, error) {
	var out doc.Rect
	if mm.m.region != nil {
		var ok bool
		if out, ok = mm.m.region(r); !ok {
			return doc.Rect{}, mm.off("region", name, "wrap around the edge and fall into two parts")
		}
	} else {
		x0, y0, x1, y1 := 0, 0, 0, 0
		for i, p := range []doc.Point{
			{X: r.X, Y: r.Y}, {X: r.X + r.W - 1, Y: r.Y},
			{X: r.X, Y: r.Y + r.H - 1}, {X: r.X + r.W - 1, Y: r.Y + r.H - 1},
		} {
			c := mm.m.cover(p)
			if i == 0 {
				x0, y0, x1, y1 = c.X, c.Y, c.X+c.W, c.Y+c.H
				continue
			}
			x0, y0 = min(x0, c.X), min(y0, c.Y)
			x1, y1 = max(x1, c.X+c.W), max(y1, c.Y+c.H)
		}
		out = doc.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
	}
	out = intersect(out, doc.Rect{W: mm.m.w, H: mm.m.h})
	if out.W < 1 || out.H < 1 {
		return doc.Rect{}, mm.off("region", name, "end up off the canvas")
	}
	return out, nil
}

// move moves the markers of d, which still has its old size. When the moved
// pixels are every frame's, regions and anchors move; otherwise only the
// anchors of those frames do, as per-frame positions, since regions have
// none.
func (mm markerMove) move(d *doc.Doc) error {
	every := len(mm.frames) == len(d.Frames)
	anchors := doc.SortedKeys(d.Anchors)
	if every {
		for _, name := range doc.SortedKeys(d.Regions) {
			if r := d.Regions[name]; within(mm.m.area, r) {
				out, err := mm.region(name, r)
				if err != nil {
					return err
				}
				d.Regions[name] = out
			}
		}
		for _, name := range anchors {
			if p := d.Anchors[name]; inRect(mm.m.area, p) {
				q, err := mm.anchor(name, p)
				if err != nil {
					return err
				}
				d.Anchors[name] = q
			}
			for i := range d.Frames {
				if p, ok := d.Frames[i].Anchors[name]; ok && inRect(mm.m.area, p) {
					q, err := mm.anchor(name, p)
					if err != nil {
						return err
					}
					d.Frames[i].Anchors[name] = q
				}
			}
		}
		return nil
	}
	for _, f := range mm.frames {
		fr := &d.Frames[f]
		for _, name := range anchors {
			p, ok := fr.Anchors[name]
			if !ok {
				p = d.Anchors[name]
			}
			if !inRect(mm.m.area, p) {
				continue
			}
			q, err := mm.anchor(name, p)
			if err != nil {
				return err
			}
			if q == p {
				continue
			}
			if fr.Anchors == nil {
				fr.Anchors = map[string]doc.Point{}
			}
			fr.Anchors[name] = q
		}
	}
	return nil
}
