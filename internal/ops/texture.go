package ops

import (
	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/fx"
)

func init() {
	for _, op := range []Op{gradientOp{}, ditherOp{}} {
		Default.Register(op)
	}
}

type gradientOp struct{}

func (gradientOp) Spec() Spec {
	return Spec{
		Name: "gradient", Group: "draw", Summary: "Fill a rectangle with the steps of a ramp, darkest first along a direction", Mutates: true, Sym: true, Mask: true,
		Args: []ArgSpec{
			{Name: "rect", Kind: KindRect, Required: true},
			{Name: "ramp", Kind: KindString, Required: true, Help: "ramp name"},
			{Name: "dir", Kind: KindEnum, Flag: true, Enum: []string{"down", "up", "right", "left"}, Default: "down", Help: "direction from the ramp's darkest step to its lightest"},
			{Name: "dither", Kind: KindEnum, Flag: true, Enum: append([]string{"none"}, fx.PatternNames...), Default: "none", Help: "ordered dither between steps"},
		},
		Examples: []string{"gradient 0,0 16,8 liquid", "gradient 0,0,16,16 glass --dir right --dither bayer4"},
	}
}

func (gradientOp) Apply(ctx *Ctx, args Args) error {
	if err := writable(ctx); err != nil {
		return err
	}
	name := args.String("ramp")
	ramp, ok := ctx.Doc.Ramps[name]
	if !ok {
		e := errs.New(errs.UnknownColor, "no ramp named %q", name).WithArg("ramp")
		if best := color.Closest(name, doc.SortedKeys(ctx.Doc.Ramps)); best != "" {
			e = e.WithHint("did you mean %q?", best)
		}
		return e
	}
	var pat *fx.Pattern
	if p, ok := fx.Patterns[args.String("dither")]; ok {
		pat = &p
	}
	r := args.Rect("rect")
	c, ok := clipReach(ctx, r)
	if !ok {
		return nil
	}
	dir := args.String("dir")
	for y := c.Y; y < c.Y+c.H; y++ {
		for x := c.X; x < c.X+c.W; x++ {
			var t, n int
			switch dir {
			case "down":
				t, n = y-r.Y, r.H
			case "up":
				t, n = r.Y+r.H-1-y, r.H
			case "right":
				t, n = x-r.X, r.W
			default: // left
				t, n = r.X+r.W-1-x, r.W
			}
			px, py := ctx.Fold(x, y) // so that the pattern goes on across the edge
			ctx.Set(x, y, ramp.Steps[fx.GradientStep(t, n, len(ramp.Steps), pat, px, py)])
		}
	}
	return nil
}

type ditherOp struct{}

func (ditherOp) Spec() Spec {
	return Spec{
		Name: "dither", Group: "draw", Summary: "Fill an area with an ordered dither of two colors", Mutates: true, Sym: true, Mask: true,
		Args: []ArgSpec{
			{Name: "area", Kind: KindArea, Required: true},
			{Name: "a", Kind: KindColor, Required: true, Help: "first color"},
			{Name: "b", Kind: KindColor, Required: true, Help: "second color"},
			{Name: "pattern", Kind: KindEnum, Flag: true, Enum: fx.PatternNames, Default: "bayer4", Help: "threshold matrix, anchored at the canvas origin"},
			{Name: "level", Kind: KindNumber, Flag: true, Default: "0.5", Help: "share of the second color, 0..1"},
		},
		Examples: []string{"dither 0,0 16,4 glass glass_light", "dither 2,2,8,8 ink . --pattern bayer8 --level 0.25"},
	}
}

func (ditherOp) Apply(ctx *Ctx, args Args) error {
	if err := writable(ctx); err != nil {
		return err
	}
	level := args.Number("level")
	if level < 0 || level > NumberScale {
		return errs.New(errs.Usage, "bad level %s", formatNumber(level)).
			WithHint("level is 0..1, the share of the second color").WithArg("level")
	}
	// Both colors resolve before painting, so a hex color given twice
	// shares one auto entry, as in px.
	ba, err := newBrush(ctx, "a", args.String("a"))
	if err != nil {
		return err
	}
	bb, err := newBrush(ctx, "b", args.String("b"))
	if err != nil {
		return err
	}
	if !ba.c.InPalette && !bb.c.InPalette && ba.c.Color == bb.c.Color {
		bb = ba
	}
	c, ok := clipReach(ctx, args.Rect("area"))
	if !ok {
		return nil
	}
	pat := fx.Patterns[args.String("pattern")]
	for y := c.Y; y < c.Y+c.H; y++ {
		for x := c.X; x < c.X+c.W; x++ {
			b := ba
			px, py := ctx.Fold(x, y)
			if pat.Second(px, py, int64(level), NumberScale) {
				b = bb
			}
			if b.set(x, y); b.err != nil {
				return b.err
			}
		}
	}
	return nil
}
