package ops

import (
	"fmt"
	"slices"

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
	place := func(x, y int) (t, n int) { // how far along the gradient, and its length
		switch dir {
		case "down":
			return y - r.Y, r.H
		case "up":
			return r.Y + r.H - 1 - y, r.H
		case "right":
			return x - r.X, r.W
		}
		return r.X + r.W - 1 - x, r.W // left
	}
	for y := c.Y; y < c.Y+c.H; y++ {
		for x := c.X; x < c.X+c.W; x++ {
			t, n := place(x, y)
			px, py := ctx.Fold(x, y) // so that the pattern goes on across the edge
			ctx.Set(x, y, ramp.Steps[fx.GradientStep(t, n, len(ramp.Steps), pat, px, py)])
		}
	}
	if pat != nil {
		warnPattern(ctx, "dither", args.String("dither"), c, dir, func(p fx.Pattern, x, y, px, py int) int {
			t, n := place(x, y)
			return fx.GradientStep(t, n, len(ramp.Steps), &p, px, py)
		})
	}
	return nil
}

// warnPattern warns when the pattern that a call just drew on area doesn't go on
// where the canvas repeats. Only lines that the call painted on both sides of the
// edge count. color is what the call gives the pixel x,y, a point of area, with the
// threshold that pattern p has at px,py. dir is the direction of a gradient, or empty:
// along it, an end of the area at the edge is where the ramp starts over, which
// shows with any pattern.
func warnPattern(ctx *Ctx, flag, name string, area doc.Rect, dir string, color func(p fx.Pattern, x, y, px, py int) int) {
	d := ctx.Doc
	look := func(upright, along bool) {
		start, n, size, lines, side, edges := area.Y, area.H, d.H, doc.Rect{X: area.X, W: area.W}, "high", "top and the bottom"
		if upright {
			start, n, size, lines, side, edges = area.X, area.W, d.W, doc.Rect{X: area.Y, W: area.H}, "wide", "left and the right"
		}
		edge, reach := start-mod(start, size)+size, tileReach // the first edge after start
		if along {
			if edge >= start+n {
				return
			}
			reach = start + n - edge
		}
		// at is the color of the pixel i after the edge on a line, with the
		// threshold at pos.
		at := func(p fx.Pattern, line, i, pos int) int {
			if upright {
				_, py := ctx.Fold(0, line)
				return color(p, edge+i, line, pos, py)
			}
			px, _ := ctx.Fold(line, 0)
			return color(p, line, edge+i, px, pos)
		}
		var both []int // the lines painted on both sides
		for line := lines.X; line < lines.X+lines.W; line++ {
			var a, b int
			if upright {
				_, y := ctx.Fold(0, line)
				a, b = y*d.W, y*d.W+d.W-1
			} else {
				x, _ := ctx.Fold(line, 0)
				a, b = x, (d.H-1)*d.W+x
			}
			if ctx.drawn[a] && ctx.drawn[b] {
				both = append(both, line)
			}
		}
		// differs reports whether the pattern moved by that many pixels is another one.
		differs := func(p fx.Pattern, by int) bool {
			for _, line := range both {
				for i := range min(p.Size(), reach) {
					if at(p, line, i, i) != at(p, line, i, i+by) {
						return true
					}
				}
			}
			return false
		}
		p := fx.Patterns[name]
		if !differs(p, size) {
			return
		}
		period := 1
		for differs(p, period) {
			period *= 2
		}
		other := ""
		for _, o := range slices.Backward(fx.PatternNames) {
			// One that is the same moved by a pixel is no pattern at this level.
			if q := fx.Patterns[o]; !differs(q, size) && differs(q, 1) {
				other = fmt.Sprintf(", or use --%s %s", flag, o)
				break
			}
		}
		text := fmt.Sprintf("the tile is %d px %s and %s repeats every %d, so the pattern breaks where the %s edge meet: make it a multiple of %d %s%s",
			size, side, name, period, edges, period, side, other)
		if !slices.Contains(ctx.notes, text) {
			ctx.Warn("%s", text)
		}
	}
	tx, ty := d.Tiles()
	if tx {
		look(true, dir == "left" || dir == "right")
	}
	if ty {
		look(false, dir == "up" || dir == "down")
	}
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
	warnPattern(ctx, "pattern", args.String("pattern"), c, "", func(p fx.Pattern, _, _, px, py int) int {
		if p.Second(px, py, int64(level), NumberScale) {
			return 1
		}
		return 0
	})
	return nil
}
