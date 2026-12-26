package ops

import (
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// The transforms (docs/drawing.md#transforms-done). They move the pixels of
// the target cel, of a region of it, or of the whole document.

func init() {
	for _, op := range []Op{flipOp{}, rotateOp{}, shiftOp{}, shearOp{}, scaleOp{}} {
		Default.Register(op)
	}
}

// transformSpec returns the spec of a transform: its own arguments followed
// by the ones every transform takes. The registry adds --mask, --layer and
// --frame.
func transformSpec(name, summary string, examples []string, args ...ArgSpec) Spec {
	return Spec{
		Name: name, Group: "transforms", Summary: summary, Mutates: true, Mask: true,
		Args: append(args,
			ArgSpec{Name: "region", Kind: KindRect, Flag: true, Help: "only the pixels of this rect; default: the whole cel"},
			ArgSpec{Name: "all", Kind: KindBool, Flag: true, Help: "the whole document: every layer and frame, with the light and symmetry axes"},
			ArgSpec{Name: "move-markers", Kind: KindBool, Flag: true, Help: "move the regions and anchors in the transformed area too"},
		),
		Examples: examples,
	}
}

// transform runs the carry that build makes for the area the call names, on
// the canvas as it is.
func transform(ctx *Ctx, a Args, build func(area doc.Rect, all bool) (carry, error)) error {
	d := ctx.Doc
	all := a.Bool("all")
	if all {
		for _, name := range []string{"region", LayerArg.Name, FrameArg.Name, MaskArg.Name} {
			if a.Has(name) {
				return errs.New(errs.Usage, "--all and --%s can't be used together", name).WithArg(name)
			}
		}
	}
	area := doc.Rect{W: d.W, H: d.H}
	if a.Has("region") {
		var ok bool
		if area, ok = clip(ctx, a.Rect("region")); !ok {
			return nil
		}
	}
	m, err := build(area, all)
	if err != nil {
		return err
	}
	if all {
		if err := unlocked(d); err != nil {
			return err
		}
	} else if err := writable(ctx); err != nil {
		return err
	}
	// The markers move when asked, and always with a canvas that changes.
	if a.Bool("move-markers") || m.markers || m.w != d.W || m.h != d.H {
		mm := markerMove{m: m, arg: "move-markers", hint: ", or leave out --move-markers"}
		for f := range d.Frames {
			if all || celRoot(d, ctx.Layer, f) == celRoot(d, ctx.Layer, ctx.Frame) {
				mm.frames = append(mm.frames, f)
			}
		}
		if err := mm.move(d); err != nil {
			return err
		}
	}
	if all {
		ctx.carryDoc(m)
	} else {
		ctx.carryCel(m)
	}
	return nil
}

// celRoot is the frame whose cel holds the pixels of (layer, frame).
func celRoot(d *doc.Doc, layer, frame int) int {
	if f := d.LinkOf(layer, frame); f >= 0 {
		return f
	}
	return frame
}

// unlocked fails when a locked layer has pixels, for changes to the whole
// document. A reference layer goes along, so that it still fits the drawing.
func unlocked(d *doc.Doc) error {
	for _, k := range ownCels(d) {
		if l := d.Layers[k.Layer]; l.Locked && !l.Reference && !d.Cels[k].Empty() {
			return errs.New(errs.LayerLocked, "layer %q is locked and has pixels", l.Name).
				WithHint("unlock it first with layer unlock %s", l.Name)
		}
	}
	return nil
}

// onePixel is a cover that is one pixel.
func onePixel(p doc.Point) doc.Rect { return doc.Rect{X: p.X, Y: p.Y, W: 1, H: 1} }

// ---- flip

type flipOp struct{}

func (flipOp) Spec() Spec {
	return transformSpec("flip", "Mirror pixels left to right (h) or top to bottom (v)",
		[]string{"flip h", "flip h --all --move-markers", "flip v --region %head", "flip h --layer cape"},
		ArgSpec{Name: "dir", Kind: KindEnum, Required: true, Enum: []string{"h", "v"}, Help: "h mirrors left and right, v top and bottom"})
}

func (flipOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	h := a.String("dir") == "h"
	return transform(ctx, a, func(area doc.Rect, _ bool) (carry, error) {
		flip := func(p doc.Point) doc.Point {
			if h {
				return doc.Point{X: 2*area.X + area.W - 1 - p.X, Y: p.Y}
			}
			return doc.Point{X: p.X, Y: 2*area.Y + area.H - 1 - p.Y}
		}
		fw, fh := float64(d.W), float64(d.H)
		return carry{
			area: area, w: d.W, h: d.H, to: area,
			from:  func(q doc.Point) (doc.Point, bool) { return flip(q), true },
			cover: func(p doc.Point) doc.Rect { return onePixel(flip(p)) },
			axes: func(s doc.Symmetry) doc.Symmetry {
				if h {
					s.AxisX = fw - s.AxisX
				} else {
					s.AxisY = fh - s.AxisY
				}
				return s
			},
			light: func(deg int) int {
				if h {
					return -deg
				}
				return 180 - deg
			},
		}, nil
	})
}

// ---- rotate

type rotateOp struct{}

func (rotateOp) Spec() Spec {
	return transformSpec("rotate", "Turn pixels clockwise by a quarter, half or three quarters",
		[]string{"rotate 90", "rotate 180 --region %gem", "rotate 270 --all"},
		ArgSpec{Name: "degrees", Kind: KindEnum, Required: true, Enum: []string{"90", "180", "270"}, Help: "degrees clockwise"})
}

func (rotateOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	deg := a.String("degrees")
	turned := deg != "180"
	turn := map[string]int{"90": 90, "180": 180, "270": 270}[deg]
	return transform(ctx, a, func(area doc.Rect, all bool) (carry, error) {
		aw, ah := area.W, area.H
		w, h := d.W, d.H
		dest := area
		if turned {
			// About the area's center. Division rounds toward zero, so a
			// quarter turn and its opposite undo each other.
			dest = doc.Rect{X: area.X + (aw-ah)/2, Y: area.Y + (ah-aw)/2, W: ah, H: aw}
			if all {
				w, h = d.H, d.W
				dest = doc.Rect{W: w, H: h}
			}
		}
		fw, fh := float64(d.W), float64(d.H)
		return carry{
			area: area, w: w, h: h, to: dest,
			// A quarter turn of the document takes the markers along on a
			// square canvas too, so that both shapes behave alike.
			markers: all && turned,
			from: func(q doc.Point) (doc.Point, bool) {
				if !inRect(dest, q) {
					return doc.Point{}, false
				}
				u, v := q.X-dest.X, q.Y-dest.Y
				var x, y int
				switch deg {
				case "90":
					x, y = v, ah-1-u
				case "180":
					x, y = aw-1-u, ah-1-v
				default:
					x, y = aw-1-v, u
				}
				return doc.Point{X: area.X + x, Y: area.Y + y}, true
			},
			cover: func(p doc.Point) doc.Rect {
				x, y := p.X-area.X, p.Y-area.Y
				var u, v int
				switch deg {
				case "90":
					u, v = ah-1-y, x
				case "180":
					u, v = aw-1-x, ah-1-y
				default:
					u, v = y, aw-1-x
				}
				return onePixel(doc.Point{X: dest.X + u, Y: dest.Y + v})
			},
			axes: func(s doc.Symmetry) doc.Symmetry {
				ax, ay := s.AxisX, s.AxisY
				switch deg {
				case "90":
					s.AxisX, s.AxisY = fh-ay, ax
				case "180":
					s.AxisX, s.AxisY = fw-ax, fh-ay
				default:
					s.AxisX, s.AxisY = ay, fw-ax
				}
				if turned {
					switch s.Mode {
					case doc.SymX:
						s.Mode = doc.SymY
					case doc.SymY:
						s.Mode = doc.SymX
					}
				}
				return s
			},
			light:  func(l int) int { return l + turn },
			turned: turned,
		}, nil
	})
}

// ---- shift

type shiftOp struct{}

func (shiftOp) Spec() Spec {
	return transformSpec("shift", "Move pixels by dx,dy; what leaves the canvas is lost unless --wrap",
		[]string{"shift 0,-1", "shift 1,0 --region %eye --move-markers", "shift 8,0 --wrap", "shift 0,1 --all"},
		ArgSpec{Name: "by", Kind: KindPoint, Required: true, Help: "dx,dy in pixels; negative is left and up"},
		ArgSpec{Name: "wrap", Kind: KindBool, Flag: true, Help: "bring what leaves one side of the area back on the other, for tiles"})
}

// mod is a modulo b with a result in 0..b-1.
func mod(a, b int) int { return (a%b + b) % b }

func (shiftOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	by := a.Point("by")
	wrap := a.Bool("wrap")
	return transform(ctx, a, func(area doc.Rect, _ bool) (carry, error) {
		add := func(p doc.Point, dx, dy int) doc.Point {
			x, y := p.X+dx, p.Y+dy
			if wrap {
				x, y = area.X+mod(x-area.X, area.W), area.Y+mod(y-area.Y, area.H)
			}
			return doc.Point{X: x, Y: y}
		}
		m := carry{
			area: area, w: d.W, h: d.H, to: doc.Rect{W: d.W, H: d.H},
			from:  func(q doc.Point) (doc.Point, bool) { return add(q, -by.X, -by.Y), true },
			cover: func(p doc.Point) doc.Rect { return onePixel(add(p, by.X, by.Y)) },
		}
		if !wrap {
			m.axes = func(s doc.Symmetry) doc.Symmetry {
				s.AxisX += float64(by.X)
				s.AxisY += float64(by.Y)
				return s
			}
			return m, nil
		}
		m.to = area
		m.region = func(r doc.Rect) (doc.Rect, bool) {
			// A side as long as the area's wraps onto itself.
			if r.W < area.W {
				r.X = area.X + mod(r.X-area.X+by.X, area.W)
			}
			if r.H < area.H {
				r.Y = area.Y + mod(r.Y-area.Y+by.Y, area.H)
			}
			return r, within(area, r)
		}
		return m, nil
	})
}

// ---- shear

type shearOp struct{}

func (shearOp) Spec() Spec {
	return transformSpec("shear", "Lean pixels: h moves rows sideways, v moves columns up or down",
		[]string{"shear h 1 --step 4", "shear h -1 --region %body --step 3", "shear v 1 --step 8"},
		ArgSpec{Name: "dir", Kind: KindEnum, Required: true, Enum: []string{"h", "v"},
			Help: "h keeps the bottom row and moves the rows above it; v keeps the left column and moves the ones right of it"},
		ArgSpec{Name: "k", Kind: KindInt, Required: true, Help: "pixels per step: positive leans right (h) or down (v)"},
		ArgSpec{Name: "step", Kind: KindInt, Flag: true, Default: "1", Help: "rows or columns per step"})
}

func (shearOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	h := a.String("dir") == "h"
	k, step := a.Int("k"), a.Int("step")
	if k < -doc.MaxSize || k > doc.MaxSize {
		return errs.New(errs.Usage, "k %d is beyond ±%d", k, doc.MaxSize).WithArg("k")
	}
	if step < 1 {
		return errs.New(errs.Usage, "--step %d is not 1 or more", step).WithArg("step")
	}
	return transform(ctx, a, func(area doc.Rect, _ bool) (carry, error) {
		// lean is how far the pixel's row or column moves.
		lean := func(p doc.Point) doc.Point {
			if h {
				return doc.Point{X: k * ((area.Y + area.H - 1 - p.Y) / step)}
			}
			return doc.Point{Y: k * ((p.X - area.X) / step)}
		}
		to := doc.Rect{Y: area.Y, W: d.W, H: area.H}
		if !h {
			to = doc.Rect{X: area.X, W: area.W, H: d.H}
		}
		return carry{
			area: area, w: d.W, h: d.H, to: to,
			from: func(q doc.Point) (doc.Point, bool) {
				o := lean(q)
				return doc.Point{X: q.X - o.X, Y: q.Y - o.Y}, true
			},
			cover: func(p doc.Point) doc.Rect {
				o := lean(p)
				return onePixel(doc.Point{X: p.X + o.X, Y: p.Y + o.Y})
			},
		}, nil
	})
}

// ---- scale

type scaleOp struct{}

func (scaleOp) Spec() Spec {
	return transformSpec("scale", "Enlarge pixels n times, around the area's center; --all enlarges the canvas",
		[]string{"scale 2", "scale 2 --region %gem", "scale 4 --all"},
		ArgSpec{Name: "n", Kind: KindInt, Required: true, Help: "whole factor, 1 or more"})
}

func (scaleOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	n := a.Int("n")
	if n < 1 || n > doc.MaxSize {
		return errs.New(errs.Usage, "n %d is not in 1..%d", n, doc.MaxSize).WithArg("n")
	}
	return transform(ctx, a, func(area doc.Rect, all bool) (carry, error) {
		w, h := d.W, d.H
		// A cel keeps its canvas, so the area grows around its center.
		dest := doc.Rect{X: area.X - area.W*(n-1)/2, Y: area.Y - area.H*(n-1)/2, W: area.W * n, H: area.H * n}
		if all {
			w, h = d.W*n, d.H*n
			if err := doc.CheckSize(w, h); err != nil {
				return carry{}, err
			}
			dest = doc.Rect{W: w, H: h}
		}
		return carry{
			area: area, w: w, h: h, to: dest,
			from: func(q doc.Point) (doc.Point, bool) {
				if !inRect(dest, q) {
					return doc.Point{}, false
				}
				return doc.Point{X: area.X + (q.X-dest.X)/n, Y: area.Y + (q.Y-dest.Y)/n}, true
			},
			cover: func(p doc.Point) doc.Rect {
				return doc.Rect{X: dest.X + (p.X-area.X)*n, Y: dest.Y + (p.Y-area.Y)*n, W: n, H: n}
			},
			axes: func(s doc.Symmetry) doc.Symmetry {
				s.AxisX *= float64(n)
				s.AxisY *= float64(n)
				return s
			},
		}, nil
	})
}
