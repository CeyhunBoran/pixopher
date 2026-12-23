package ops

import (
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// resize and crop change the canvas size. Every cel moves with it, and so do
// the regions, anchors and symmetry axes.

func init() {
	for _, op := range []Op{resizeOp{}, cropOp{}} {
		Default.Register(op)
	}
}

// canvasAnchors places the old canvas on the new one: for each side, 0 is the
// start, 1 the middle and 2 the end.
var canvasAnchors = map[string][2]int{
	"tl": {0, 0}, "t": {1, 0}, "tr": {2, 0},
	"l": {0, 1}, "c": {1, 1}, "r": {2, 1},
	"bl": {0, 2}, "b": {1, 2}, "br": {2, 2},
}

// reframe gives the document a w x h canvas, moving what it has by dx,dy.
// Errors name arg.
func (c *Ctx) reframe(w, h, dx, dy int, arg string) error {
	d := c.Doc
	for _, k := range ownCels(d) {
		l := d.Layers[k.Layer]
		if !l.Locked || l.Reference { // a reference may lose what is off the canvas
			continue
		}
		for i, v := range d.Cels[k].Pix {
			if x, y := i%d.W+dx, i/d.W+dy; v != doc.Transparent && (x < 0 || y < 0 || x >= w || y >= h) {
				return errs.New(errs.LayerLocked, "layer %q is locked and would lose pixels", l.Name).
					WithHint("unlock it first with layer unlock %s", l.Name).WithArg(arg)
			}
		}
	}
	m := carry{
		area: doc.Rect{W: d.W, H: d.H}, w: w, h: h, to: doc.Rect{W: w, H: h},
		from:  func(q doc.Point) (doc.Point, bool) { return doc.Point{X: q.X - dx, Y: q.Y - dy}, true },
		cover: func(p doc.Point) doc.Rect { return onePixel(doc.Point{X: p.X + dx, Y: p.Y + dy}) },
		axes: func(s doc.Symmetry) doc.Symmetry {
			s.AxisX += float64(dx)
			s.AxisY += float64(dy)
			return s
		},
	}
	mm := markerMove{m: m, arg: arg}
	for f := range d.Frames {
		mm.frames = append(mm.frames, f)
	}
	if err := mm.move(d); err != nil {
		return err
	}
	c.carryDoc(m)
	return nil
}

// ---- resize

type resizeOp struct{}

func (resizeOp) Spec() Spec {
	return Spec{
		Name: "resize", Group: "transforms", Mutates: true,
		Summary: "Change the canvas size, keeping the pixels of every layer and frame",
		Args: []ArgSpec{
			{Name: "size", Kind: KindSize, Required: true, Help: "new canvas size"},
			{Name: "anchor", Kind: KindEnum, Flag: true, Enum: []string{"tl", "t", "tr", "l", "c", "r", "bl", "b", "br"}, Default: "tl",
				Help: "the corner, side or center that stays put; pixels beyond the new canvas are lost"},
		},
		Examples: []string{"resize 32,32", "resize 32x32 --anchor c", "resize 16,24 --anchor b"},
	}
}

func (resizeOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	s := a.Size("size")
	if err := doc.CheckSize(s.W, s.H); err != nil {
		return err
	}
	at := canvasAnchors[a.String("anchor")]
	// Division rounds toward zero, so growing and shrinking back from the
	// middle keeps every pixel where it was.
	return ctx.reframe(s.W, s.H, (s.W-d.W)*at[0]/2, (s.H-d.H)*at[1]/2, "size")
}

// ---- crop

type cropOp struct{}

// cropAuto is the word crop takes instead of a rect.
const cropAuto = "auto"

func (cropOp) Spec() Spec {
	return Spec{
		Name: "crop", Group: "transforms", Mutates: true,
		Summary: "Cut the canvas down to a rect, or to what is drawn",
		Args: []ArgSpec{
			{Name: "area", Kind: KindRect, Required: true, Enum: []string{cropAuto},
				Help: "rect or %region to keep, or auto: the box around every pixel of every layer but references, in all frames"},
		},
		Examples: []string{"crop auto", "crop 2,2 12,12", "crop %head"},
	}
}

func (cropOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	var r doc.Rect
	if a.String("area") == cropAuto {
		var ok bool
		if r, ok = contentBox(d); !ok {
			return errs.New(errs.Usage, "there is nothing to crop to: the document is empty").
				WithHint("give a rect instead of auto").WithArg("area")
		}
	} else {
		r = a.Rect("area")
		if !r.In(d.W, d.H) {
			return errs.New(errs.OutOfBounds, "rect %d,%d %d,%d reaches outside the canvas", r.X, r.Y, r.W, r.H).
				WithHint("canvas is %dx%d; resize makes it larger", d.W, d.H).WithArg("area")
		}
	}
	return ctx.reframe(r.W, r.H, -r.X, -r.Y, "area")
}

// contentBox returns the box around the pixels of every cel, reference layers
// aside, and false when there are none.
func contentBox(d *doc.Doc) (doc.Rect, bool) {
	x0, y0, x1, y1 := d.W, d.H, 0, 0
	for _, k := range ownCels(d) {
		if d.Layers[k.Layer].Reference {
			continue
		}
		for i, v := range d.Cels[k].Pix {
			if v == doc.Transparent {
				continue
			}
			x, y := i%d.W, i/d.W
			x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+1), max(y1, y+1)
		}
	}
	return doc.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, x1 > x0
}
