package ops

import (
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

func init() {
	for _, op := range []Op{symModeOp{}, mirrorOp{}} {
		Default.Register(op)
	}
}

// NoSymArg is the flag the registry adds to every op whose spec has Sym.
var NoSymArg = ArgSpec{Name: "no-sym", Kind: KindBool, Flag: true, Help: "ignore the document's symmetry for this call"}

// flagOp is how the registry holds an op that takes symmetry or a mask: the
// op with NoSymArg and MaskArg added to its arguments.
type flagOp struct {
	Mutator
	sym, mask bool
}

func (o flagOp) Spec() Spec {
	s := o.Mutator.Spec()
	s.Args = slices.Clip(s.Args)
	if o.sym {
		s.Args = append(s.Args, NoSymArg)
	}
	if o.mask {
		s.Args = append(s.Args, MaskArg, LayerArg, FrameArg)
	}
	return s
}

// symSkipper is implemented by an op whose spec has Sym but that some of
// its calls don't mirror, such as fill --contiguous=false, which recolors
// by color and has no geometry to mirror.
type symSkipper interface {
	skipSym(args Args) bool
}

// Run applies call c to ctx. When the document's symmetry is on, the op
// takes symmetry and the call has no --no-sym, it then mirrors every pixel
// the call wrote across the symmetry axes, with the value the call left
// there, in the same step (docs/drawing.md#symmetry, D70). The call's own
// pixels win over mirrored ones; among mirrored pixels that land on the same
// spot, the first source in row-major order wins, mirrored across x before
// y before both.
//
// A call with --mask writes only inside the mask, mirrored pixels included
// (D89).
//
// References in c.Args (@anchor, %region) are resolved against the document
// as it is when the call runs, reading anchors of the target frame (D85).
func Run(ctx *Ctx, c Call) error {
	// Only ops that take the flags: other ops have their own arguments
	// called layer or frame.
	if c.Op.Spec().Mask && (c.Args.Has(LayerArg.Name) || c.Args.Has(FrameArg.Name)) {
		restore, err := ctx.retarget(c.Args)
		if err != nil {
			return err
		}
		defer restore()
	}
	args, err := Resolve(ctx.Doc, ctx.Frame, c.Op.Spec(), c.Args)
	if err != nil {
		return err
	}
	c.Args = args
	if c.Args.Has(MaskArg.Name) {
		if err := ctx.setMask(c.Args[MaskArg.Name]); err != nil {
			return err
		}
		defer func() { ctx.mask = nil }()
	}
	if !mirrors(ctx.Doc, c) {
		return c.Op.Apply(ctx, c.Args)
	}
	ctx.writes = []doc.Point{}
	err = c.Op.Apply(ctx, c.Args)
	written := ctx.writes
	ctx.writes = nil
	if err != nil {
		return err
	}
	mirrorWrites(ctx, written)
	return nil
}

func mirrors(d *doc.Doc, c Call) bool {
	if d.Symmetry.Mode == doc.SymOff || !c.Op.Spec().Sym || c.Args.Bool(NoSymArg.Name) {
		return false
	}
	if o, ok := c.Op.(flagOp); ok {
		if s, ok := o.Mutator.(symSkipper); ok && s.skipSym(c.Args) {
			return false
		}
	}
	return true
}

// reflections returns the mirror maps of the document's symmetry, in the
// order Run applies them. Axes are doubled so the math stays in integers:
// pixel x spans x..x+1, so across the axis a it lands on 2a-1-x.
func reflections(s doc.Symmetry) []func(doc.Point) doc.Point {
	ax, ay := int(s.AxisX*2), int(s.AxisY*2)
	mx := func(p doc.Point) doc.Point { return doc.Point{X: ax - 1 - p.X, Y: p.Y} }
	my := func(p doc.Point) doc.Point { return doc.Point{X: p.X, Y: ay - 1 - p.Y} }
	switch s.Mode {
	case doc.SymX:
		return []func(doc.Point) doc.Point{mx}
	case doc.SymY:
		return []func(doc.Point) doc.Point{my}
	case doc.SymXY:
		return []func(doc.Point) doc.Point{mx, my, func(p doc.Point) doc.Point { return mx(my(p)) }}
	}
	return nil
}

func mirrorWrites(ctx *Ctx, written []doc.Point) {
	own := make(map[doc.Point]bool, len(written))
	var src []doc.Point
	for _, p := range written {
		if !own[p] {
			own[p] = true
			src = append(src, p)
		}
	}
	slices.SortFunc(src, func(a, b doc.Point) int {
		if a.Y != b.Y {
			return a.Y - b.Y
		}
		return a.X - b.X
	})
	claimed := map[doc.Point]bool{}
	refl := reflections(ctx.Doc.Symmetry)
	for _, p := range src {
		v := ctx.Pixel(p.X, p.Y)
		for _, f := range refl {
			q := f(p)
			if !ctx.In(q.X, q.Y) || own[q] || claimed[q] {
				continue
			}
			claimed[q] = true
			ctx.Set(q.X, q.Y, v)
		}
	}
}

// symModeOp is `sym`, which sets the document's symmetry.
type symModeOp struct{}

func (symModeOp) Spec() Spec {
	return Spec{
		Name: "sym", Group: "symmetry", Mutates: true,
		Summary: "Set the document's symmetry: draw ops are mirrored across the axes",
		Args: []ArgSpec{
			{Name: "mode", Kind: KindEnum, Required: true, Enum: []string{doc.SymOff, doc.SymX, doc.SymY, doc.SymXY},
				Help: "x mirrors left and right, y top and bottom, xy into all four quadrants"},
			{Name: "axis-x", Kind: KindNumber, Flag: true, Help: "vertical axis: a whole number between pixels (even width) or .5 through a pixel's center (odd width); default: keep, at first the canvas center"},
			{Name: "axis-y", Kind: KindNumber, Flag: true, Help: "horizontal axis, like --axis-x"},
		},
		Examples: []string{"sym x", "sym x --axis-x 16", "sym xy --axis-x 8.5 --axis-y 8.5", "sym off"},
	}
}

func (symModeOp) Apply(ctx *Ctx, args Args) error {
	s := ctx.Doc.Symmetry
	s.Mode = args.String("mode")
	for _, a := range []struct {
		name string
		size int
		axis *float64
	}{{"axis-x", ctx.Doc.W, &s.AxisX}, {"axis-y", ctx.Doc.H, &s.AxisY}} {
		if !args.Has(a.name) {
			continue
		}
		n := args.Number(a.name)
		if n%(NumberScale/2) != 0 {
			return errs.New(errs.Usage, "%s %s is not a whole number or .5", a.name, formatNumber(n)).
				WithHint("a whole axis lies between pixels, a .5 axis through a pixel's center").WithArg(a.name)
		}
		if n < 0 || n > Number(a.size)*NumberScale {
			return errs.New(errs.OutOfBounds, "%s %s is outside the canvas", a.name, formatNumber(n)).
				WithHint("canvas is %dx%d; %s is 0..%d", ctx.Doc.W, ctx.Doc.H, a.name, a.size).WithArg(a.name)
		}
		*a.axis = float64(n) / NumberScale
	}
	ctx.Doc.Symmetry = s
	return nil
}

// mirrorOp is `mirror`, which copies one half of the canvas or a rect onto
// the other half once.
type mirrorOp struct{}

func (mirrorOp) Spec() Spec {
	return Spec{
		Name: "mirror", Group: "symmetry", Mutates: true, Mask: true,
		Summary: "Copy one half onto the other, mirrored, across the symmetry axis or a rect's center",
		Args: []ArgSpec{
			{Name: "dir", Kind: KindEnum, Required: true, Enum: []string{"h", "v"},
				Help: "h copies left and right across a vertical axis, v top and bottom across a horizontal one"},
			{Name: "region", Kind: KindRect, Flag: true, Help: "mirror inside this rect, across its center; default: the canvas, across the symmetry axis"},
			{Name: "from", Kind: KindEnum, Flag: true, Enum: []string{"left", "right", "top", "bottom"},
				Help: "the half to copy: left or right for h (default left), top or bottom for v (default top)"},
		},
		Examples: []string{"mirror h", "mirror h --from right", "mirror v --region 4,4,8,8"},
	}
}

func (mirrorOp) Apply(ctx *Ctx, args Args) error {
	if err := writable(ctx); err != nil {
		return err
	}
	h := args.String("dir") == "h"
	from := args.String("from")
	switch {
	case from == "":
		from = map[bool]string{true: "left", false: "top"}[h]
	case h && from != "left" && from != "right", !h && from != "top" && from != "bottom":
		want := map[bool]string{true: "left or right", false: "top or bottom"}[h]
		return errs.New(errs.Usage, "mirror %s copies from %s, not %s", args.String("dir"), want, from).
			WithHint("h mirrors left and right, v top and bottom").WithArg("from")
	}
	d := ctx.Doc
	area := doc.Rect{W: d.W, H: d.H}
	a2 := int(d.Symmetry.AxisX * 2)
	if !h {
		a2 = int(d.Symmetry.AxisY * 2)
	}
	if args.Has("region") {
		r := args.Rect("region")
		a2 = 2*r.X + r.W
		if !h {
			a2 = 2*r.Y + r.H
		}
		var ok bool
		if area, ok = clip(ctx, r); !ok {
			return nil
		}
	}
	// Pixel c (a column for h, a row for v) is on the side named by from
	// when its center 2c+1 is before the doubled axis for left and top,
	// after it for right and bottom. It lands on a2-1-c.
	first := from == "left" || from == "top"
	for y := area.Y; y < area.Y+area.H; y++ {
		for x := area.X; x < area.X+area.W; x++ {
			c, lo, hi := x, area.X, area.X+area.W
			if !h {
				c, lo, hi = y, area.Y, area.Y+area.H
			}
			if first && 2*c+1 >= a2 || !first && 2*c+1 <= a2 {
				continue
			}
			t := a2 - 1 - c
			if t < lo || t >= hi {
				continue
			}
			if h {
				ctx.Set(t, y, ctx.Pixel(x, y))
			} else {
				ctx.Set(x, t, ctx.Pixel(x, y))
			}
		}
	}
	return nil
}
