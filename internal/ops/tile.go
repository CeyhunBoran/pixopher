package ops

import (
	"github.com/CeyhunBoran/pixopher/internal/doc"
)

func init() { Default.Register(tileOp{}) }

// tileOff is the mode of tile for a canvas that doesn't repeat.
const tileOff = "off"

// tileOp is `tile`, which says in which directions the canvas repeats
// (docs/drawing.md#tile-mode-done).
type tileOp struct{}

func (tileOp) Spec() Spec {
	return Spec{
		Name: "tile", Group: "document", Mutates: true,
		Summary: "Set tile mode: the canvas repeats, and drawing wraps around its edges",
		Args: []ArgSpec{
			{Name: "mode", Kind: KindEnum, Required: true, Enum: []string{tileOff, doc.TileX, doc.TileY, doc.TileXY},
				Help: "x repeats left to right (a ground strip), y top to bottom, xy both (bricks, water)"},
		},
		Examples: []string{"tile xy", "tile x", "tile off"},
	}
}

func (tileOp) Apply(ctx *Ctx, args Args) error {
	m := args.String("mode")
	if m == tileOff {
		m = ""
	}
	ctx.Doc.Meta.Tile = m
	return nil
}

func orOff(mode string) string {
	if mode == "" {
		return tileOff
	}
	return mode
}

// tileReach is how many pixels beyond a canvas edge that repeats a shape
// still wraps. What lies farther out is clipped, so that a huge shape on a
// small tile stays fast.
const tileReach = doc.MaxSize

// reach is where a shape can touch the canvas: the canvas itself, and in tile
// mode what wraps onto it. Shapes are drawn whole and clipped to it, and Set
// folds each pixel.
func reach(ctx *Ctx) doc.Rect {
	r := doc.Rect{W: ctx.Doc.W, H: ctx.Doc.H}
	tx, ty := ctx.Doc.Tiles()
	if tx {
		r.X, r.W = -tileReach, r.W+2*tileReach
	}
	if ty {
		r.Y, r.H = -tileReach, r.H+2*tileReach
	}
	return r
}

// clipReach returns r cut to reach, and false when nothing is left.
func clipReach(ctx *Ctx, r doc.Rect) (doc.Rect, bool) {
	c := intersect(reach(ctx), r)
	return c, c.W > 0 && c.H > 0
}

// Fold returns the canvas pixel that (x, y) is: itself, or in tile mode the
// one it repeats. A point off an edge that doesn't repeat stays off.
func (c *Ctx) Fold(x, y int) (int, int) {
	tx, ty := c.Doc.Tiles()
	if tx && (x < 0 || x >= c.Doc.W) {
		x = mod(x, c.Doc.W)
	}
	if ty && (y < 0 || y >= c.Doc.H) {
		y = mod(y, c.Doc.H)
	}
	return x, y
}
