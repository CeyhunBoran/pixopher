package command

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/fx"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// AutotileSpec is tileset autotile. It reads one document and makes another,
// which no registry op does, so like export it is a plain command; MCP gets it
// as its own tool.
var AutotileSpec = ops.Spec{
	Name:    "tileset autotile",
	Group:   "output",
	Summary: "Make a new document with every tile a terrain needs, from five tiles drawn side by side",
	Args: []ops.ArgSpec{
		{Name: "layer", Kind: ops.KindString, Required: true, Help: "layer (name or index) with the five tiles in a row: " + strings.Join(fx.AutotilePieces, ", ") + "; see `pxo guide tiles`"},
		{Name: "template", Kind: ops.KindEnum, Flag: true, Enum: fx.AutotileTemplates, Default: fx.Blob47, Help: "blob47 has a tile for all 8 neighbors, inner corners included; wang16 looks at the 4 sides only, for paths one tile wide"},
		{Name: "out", Short: "o", Kind: ops.KindString, Flag: true, Help: "the document to make, ending in .pxo (needed)"},
		{Name: "frame", Kind: ops.KindString, Flag: true, Help: "frame with the five tiles (index or tag:<name>); default: the active frame"},
	},
	Examples: []string{
		"tileset autotile grass -o grass-tiles.pxo",
		"tileset autotile rock --template wang16 -o rock-tiles.pxo --json",
	},
}

// AutotileUsage replaces the usage line made from AutotileSpec, which would
// show the output as optional: a spec has no required flags.
const AutotileUsage = "tileset autotile <layer> -o <out.pxo>"

// AutotileFlags are the common flags of tileset autotile.
var AutotileFlags = []ops.ArgSpec{FileFlag, JSONFlag, dryRunFlag, forceFlag}

// AutotileResult is the --json output of tileset autotile.
type AutotileResult struct {
	OK       bool   `json:"ok"`
	Path     string `json:"path"`
	Template string `json:"template"`
	Size     [2]int `json:"size"`      // of the sheet
	TileSize [2]int `json:"tile_size"` // of each tile
	Cols     int    `json:"cols"`
	// Neighbors is what the bits of a mask stand for, from bit 0.
	Neighbors []string       `json:"neighbors"`
	Tiles     []AutotileTile `json:"tiles"`
	Warnings  []string       `json:"warnings"`
}

// AutotileTile is one tile of the sheet, for a cell of a map whose neighbors
// in Neighbors, and in Mask, have the same terrain.
type AutotileTile struct {
	Index     int      `json:"index"`
	Mask      int      `json:"mask"`
	Neighbors []string `json:"neighbors"`
	Rect      [4]int   `json:"rect"` // [x, y, w, h] on the sheet
}

// Text is the line printed without --json.
func (r AutotileResult) Text() string {
	return fmt.Sprintf("%s  %d tiles of %dx%d, %d in a row, %dx%d\n", r.Path, len(r.Tiles), r.TileSize[0], r.TileSize[1], r.Cols, r.Size[0], r.Size[1])
}

// Autotile makes the sheet from the document at path and writes it as a new
// document at the path of --out.
func Autotile(b engine.Backend, path string, args ops.Args, opt engine.Options) (*AutotileResult, error) {
	out := args.String("out")
	if !strings.HasSuffix(out, ops.Ext) || out == ops.Ext {
		if out == "" {
			return nil, errs.New(errs.Usage, "tileset autotile needs --out").
				WithHint("name the new document, such as tiles%s", ops.Ext).WithArg("out")
		}
		return nil, errs.New(errs.Usage, "document %q must end in %s", out, ops.Ext).
			WithHint("make the document, then `export` it as an image").WithArg("out")
	}
	d, err := b.Load(path)
	if err != nil {
		return nil, err
	}
	if sameFile(path, out) {
		return nil, errs.New(errs.Usage, "%s is the document with the five tiles", out).
			WithHint("name another one, so the tiles aren't lost").WithArg("out")
	}
	layer, err := ops.ResolveLayer(d, "layer", args.String("layer"))
	if err != nil {
		return nil, err
	}
	frame := d.ActiveFrame()
	if args.Has("frame") {
		if frame, err = ops.ResolveFrame(d, "frame", args.String("frame")); err != nil {
			return nil, err
		}
	}
	pieces := len(fx.AutotilePieces)
	if d.W%pieces != 0 || d.W < 2*pieces || d.H < 2 {
		return nil, errs.New(errs.Usage, "a canvas of %dx%d is not five tiles in a row", d.W, d.H).
			WithHint("draw %s side by side: for 16x16 tiles the canvas is 80x16", strings.Join(fx.AutotilePieces, ", ")).WithArg("layer")
	}
	g := fx.Grid{W: d.W, H: d.H, Pix: d.Pixels(layer, frame)}
	template := args.String("template")
	if !slices.ContainsFunc(g.Pix, func(v doc.Index) bool { return v != doc.Transparent }) {
		return nil, errs.New(errs.Usage, "layer %q is empty in frame %d", d.Layers[layer].Name, frame).
			WithHint("draw %s side by side on it", strings.Join(fx.AutotilePieces, ", ")).WithArg("layer")
	}
	warnings := emptyPieces(g, template)
	sheet, tiles := fx.AutotileSheet(g, template)

	made, err := doc.New(sheet.W, sheet.H)
	if err != nil {
		if e, ok := errors.AsType[*errs.Error](err); ok && e.Code == errs.TooLarge {
			e.Hint, e.Arg = fmt.Sprintf("a sheet can be %dx%d at most, so draw smaller tiles", doc.MaxSize, doc.MaxSize), "layer"
		}
		return nil, err
	}
	h := d.Header()
	made.KeyWidth, made.Palette, made.Ramps, made.Variants, made.Lint = h.KeyWidth, h.Palette, h.Ramps, h.Variants, h.Lint
	made.Meta.Light = h.Meta.Light
	made.Layers[0].Name = d.Layers[layer].Name
	made.Cels[doc.CelKey{}] = &doc.Cel{Pix: sheet.Pix}

	res := &AutotileResult{
		OK: true, Path: out, Template: template, Size: [2]int{sheet.W, sheet.H}, TileSize: [2]int{d.W / pieces, d.H},
		Cols: fx.AutotileCols(template), Neighbors: fx.AutotileNeighbors(template), Warnings: warnings,
	}
	for i, t := range tiles {
		r := t.Rect
		res.Tiles = append(res.Tiles, AutotileTile{Index: i, Mask: t.Mask, Neighbors: t.Neighbors, Rect: [4]int{r.X, r.Y, r.W, r.H}})
	}
	// Always in this process: a daemon only makes documents with the ops it
	// knows. One that serves the sheet has its lock, so replacing it then
	// fails with locked.
	if _, err := (engine.Direct{}).Create(out, ops.Call{Op: madeDoc{d: made}}, opt); err != nil {
		if e, ok := errors.AsType[*errs.Error](err); ok && e.Arg == "file" {
			e.Arg = "out"
		}
		return nil, err
	}
	return res, nil
}

// emptyPieces warns of the pieces that a template uses and that have no pixels.
func emptyPieces(g fx.Grid, template string) []string {
	w := g.W / len(fx.AutotilePieces)
	out := []string{}
	for i, name := range fx.AutotilePieces {
		if template == fx.Wang16 && name == "fill" {
			continue // it isn't used
		}
		used := false
		for y := range g.H {
			row := g.Pix[y*g.W+i*w:][:w]
			used = used || slices.ContainsFunc(row, func(v doc.Index) bool { return v != doc.Transparent })
		}
		if !used {
			out = append(out, fmt.Sprintf("the %s tile (x %d-%d) is empty", name, i*w, i*w+w-1))
		}
	}
	return out
}

// sameFile tells whether two paths are one file that is there.
func sameFile(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

// madeDoc is the creating op of a document that is there already. It is in no
// registry.
type madeDoc struct{ d *doc.Doc }

func (madeDoc) Spec() ops.Spec                                { return AutotileSpec }
func (madeDoc) Apply(*ops.Ctx, ops.Args) error                { return nil }
func (m madeDoc) Create(ops.Args) (*doc.Doc, ops.Made, error) { return m.d, ops.Made{}, nil }
