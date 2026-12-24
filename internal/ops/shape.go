package ops

import (
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/raster"
)

func init() {
	for _, op := range []Op{ellipseOp{}, circleOp{}, polyOp{}, polylineOp{}} {
		Default.Register(op)
	}
}

// canvas returns the whole canvas as a rect, the clip for shapes.
func canvas(ctx *Ctx) doc.Rect { return doc.Rect{W: ctx.Doc.W, H: ctx.Doc.H} }

func badRadius(r int) error {
	return errs.New(errs.Usage, "bad radius %d", r).
		WithHint("radius is 1..%d", raster.MaxRadius).WithArg("radius")
}

// drawEllipse paints e with the color argument, filled or as its border.
func drawEllipse(ctx *Ctx, args Args, e raster.Ellipse) error {
	if err := writable(ctx); err != nil {
		return err
	}
	b, err := newBrush(ctx, "color", args.String("color"))
	if err != nil {
		return err
	}
	e.Draw(args.Bool("outline"), canvas(ctx), b.set)
	return b.err
}

type ellipseOp struct{}

func (ellipseOp) Spec() Spec {
	return Spec{
		Name: "ellipse", Group: "draw", Summary: "Draw a filled ellipse, or its 1-px border, clipped to the canvas", Mutates: true, Sym: true, Mask: true,
		Args: []ArgSpec{
			{Name: "center", Kind: KindHalfPoint, Required: true, Help: "whole numbers give an even width, .5 (a pixel's center) an odd one"},
			{Name: "radius", Kind: KindSize, Required: true, Help: "rx,ry: half the width and height, each a whole number, 1..16384"},
			{Name: "color", Kind: KindColor, Required: true},
			{Name: "outline", Kind: KindBool, Flag: true, Help: "draw only the 1-px border"},
		},
		Examples: []string{"ellipse 8,8 6,4 skin", "ellipse 8.5,6.5 5,3 ink --outline"},
	}
}

func (ellipseOp) Apply(ctx *Ctx, args Args) error {
	c, r := args.HalfPoint("center"), args.Size("radius")
	for _, v := range []int{r.W, r.H} {
		if v > raster.MaxRadius {
			return badRadius(v)
		}
	}
	return drawEllipse(ctx, args, raster.Ellipse{CX2: c.X2, CY2: c.Y2, RX: r.W, RY: r.H})
}

type circleOp struct{}

func (circleOp) Spec() Spec {
	return Spec{
		Name: "circle", Group: "draw", Summary: "Draw a filled circle, or its 1-px border, clipped to the canvas", Mutates: true, Sym: true, Mask: true,
		Args: []ArgSpec{
			{Name: "center", Kind: KindHalfPoint, Required: true, Help: "whole numbers give an even width, .5 (a pixel's center) an odd one"},
			{Name: "radius", Kind: KindInt, Required: true, Help: "1..16384; the width is 2*radius, plus 1 for a .5 center"},
			{Name: "color", Kind: KindColor, Required: true},
			{Name: "outline", Kind: KindBool, Flag: true, Help: "draw only the 1-px border"},
		},
		Examples: []string{"circle 8,8 4 glass", "circle 8.5,8.5 3 ink --outline"},
	}
}

func (circleOp) Apply(ctx *Ctx, args Args) error {
	c, r := args.HalfPoint("center"), args.Int("radius")
	if r < 1 || r > raster.MaxRadius {
		return badRadius(r)
	}
	return drawEllipse(ctx, args, raster.Ellipse{CX2: c.X2, CY2: c.Y2, RX: r, RY: r})
}

type polyOp struct{}

func (polyOp) Spec() Spec {
	return Spec{
		Name: "poly", Group: "draw", Summary: "Fill a polygon (even-odd rule, pixel centers), clipped to the canvas", Mutates: true, Sym: true, Mask: true,
		Args: []ArgSpec{
			{Name: "point", Kind: KindHalfPoint, Required: true, Repeat: true, Min: 3, Help: "vertex; whole numbers are pixel corners, .5 pixel centers"},
			{Name: "color", Kind: KindColor, Required: true},
		},
		Examples: []string{"poly 2,14 8,2 14,14 glass", "poly 0.5,0.5 7.5,0.5 4,6 ink"},
	}
}

func (polyOp) Apply(ctx *Ctx, args Args) error {
	if err := writable(ctx); err != nil {
		return err
	}
	b, err := newBrush(ctx, "color", args.String("color"))
	if err != nil {
		return err
	}
	hp, _ := args["point"].([]HalfPoint)
	v := make([]doc.Point, len(hp))
	for i, p := range hp {
		v[i] = doc.Point{X: p.X2, Y: p.Y2}
	}
	raster.Polygon(v, canvas(ctx), b.set)
	return b.err
}

type polylineOp struct{}

func (polylineOp) Spec() Spec {
	return Spec{
		Name: "polyline", Group: "draw", Summary: "Draw lines joining points, without L-corners at the joints, clipped to the canvas", Mutates: true, Sym: true, Mask: true,
		Args: []ArgSpec{
			{Name: "point", Kind: KindPoint, Required: true, Repeat: true, Min: 2},
			{Name: "color", Kind: KindColor, Required: true},
			{Name: "closed", Kind: KindBool, Flag: true, Help: "join the last point back to the first"},
			{Name: "raw", Kind: KindBool, Flag: true, Help: "keep the L-corners that joints make"},
		},
		Examples: []string{"polyline 1,14 5,8 9,10 14,2 ink", "polyline 2,2 13,2 13,13 2,13 ink --closed"},
	}
}

func (polylineOp) Apply(ctx *Ctx, args Args) error {
	if err := writable(ctx); err != nil {
		return err
	}
	b, err := newBrush(ctx, "color", args.String("color"))
	if err != nil {
		return err
	}
	pts, _ := args["point"].([]doc.Point)
	raster.Polyline(pts, args.Bool("closed"), args.Bool("raw"), canvas(ctx), b.set)
	return b.err
}
