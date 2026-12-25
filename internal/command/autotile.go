package command

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/export"
	"github.com/CeyhunBoran/pixopher/internal/fx"
	"github.com/CeyhunBoran/pixopher/internal/lint"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/render"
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
		{Name: "preview", Kind: ops.KindString, Flag: true, Help: "also draw a made-up map with every tile of the sheet, to see whether they fit, and write it to this .png file"},
		{Name: "frame", Kind: ops.KindString, Flag: true, Help: "frame with the five tiles (index or tag:<name>); default: the active frame"},
	},
	Examples: []string{
		"tileset autotile grass -o grass-tiles.pxo",
		"tileset autotile grass -o grass-tiles.pxo --preview grass-map.png",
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
	Preview  string `json:"preview,omitempty"` // where the map was written
	Template string `json:"template"`
	Size     [2]int `json:"size"`      // of the sheet
	TileSize [2]int `json:"tile_size"` // of each tile
	Cols     int    `json:"cols"`
	// Neighbors is what the bits of a mask stand for, from bit 0.
	Neighbors []string       `json:"neighbors"`
	Tiles     []AutotileTile `json:"tiles"`
	Warnings  []string       `json:"warnings"`

	Map     []byte `json:"-"` // with --preview, the PNG
	mapText string
}

// AutotileTile is one tile of the sheet, for a cell of a map whose neighbors
// in Neighbors, and in Mask, have the same terrain.
type AutotileTile struct {
	Index     int      `json:"index"`
	Mask      int      `json:"mask"`
	Neighbors []string `json:"neighbors"`
	Rect      [4]int   `json:"rect"` // [x, y, w, h] on the sheet
}

// Text is what is printed without --json.
func (r AutotileResult) Text() string {
	return fmt.Sprintf("%s  %d tiles of %dx%d, %d in a row, %dx%d\n", r.Path, len(r.Tiles), r.TileSize[0], r.TileSize[1], r.Cols, r.Size[0], r.Size[1]) + r.mapText
}

// Autotile makes the sheet from the document at path and writes it as a new
// document at the path of --out, and with --preview a map made of it.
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
	preview := args.String("preview")
	if args.Has("preview") && !strings.EqualFold(filepath.Ext(preview), ".png") {
		return nil, errs.New(errs.UnsupportedFormat, "the preview is a PNG, not %q", preview).
			WithHint("use a path that ends in .png").WithArg("preview")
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
	warnings := pieceWarnings(d, g, template)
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
	// The notches of tiles that have nothing to do with each other meet on the
	// sheet, and look like holes.
	const noise = "silhouette-noise"
	if i, off := slices.BinarySearch(made.Lint.Disable, noise); !off {
		made.Lint.Disable = slices.Insert(slices.Clone(made.Lint.Disable), i, noise)
	}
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
	create := func(opt engine.Options) error {
		_, err := (engine.Direct{}).Create(out, ops.Call{Op: madeDoc{d: made}}, opt)
		if e, ok := errors.AsType[*errs.Error](err); ok && e.Arg == "file" {
			e.Arg = "out"
		}
		return err
	}
	if args.Has("preview") {
		res.Preview = preview
		if err := res.drawMap(made, tiles); err != nil {
			return nil, err
		}
		// Looked at before the sheet is made, so that a path that doesn't work
		// leaves no sheet behind.
		if !opt.DryRun {
			dry := opt
			dry.DryRun = true
			if err := create(dry); err != nil {
				return nil, err // before a directory is made for the preview
			}
			if err := canWrite(preview); err != nil {
				return nil, errs.New(errs.IO, "can't write the preview %s: %s", preview, reason(err)).WithArg("preview")
			}
		}
	}
	if err := create(opt); err != nil {
		return nil, err
	}
	if res.Map != nil && !opt.DryRun {
		if _, err := WriteFiles([]File{{Path: preview, Data: res.Map}}); err != nil {
			return nil, errs.New(errs.IO, "can't write the preview: %s", err).
				WithHint("%s was made; pass --force to make both again", out).WithArg("preview")
		}
	}
	return res, nil
}

// canWrite tries whether a file can be written at path, making its directory. It
// leaves a file that is there alone.
func canWrite(path string) error {
	if i, err := os.Stat(path); err == nil && i.IsDir() {
		return errors.New("it is a directory")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".preview-*")
	if err != nil {
		return err
	}
	return errors.Join(f.Close(), os.Remove(f.Name()))
}

// reason is err without the path it is about, which can be that of a file that
// was only made to try.
func reason(err error) string {
	if e, ok := errors.AsType[*fs.PathError](err); ok {
		return e.Err.Error()
	}
	return err.Error()
}

// drawMap draws the preview from the sheet.
func (r *AutotileResult) drawMap(sheet *doc.Doc, tiles []fx.Autotile) error {
	rects := make([]image.Rectangle, len(tiles))
	for i, t := range tiles {
		rects[i] = image.Rect(t.Rect.X, t.Rect.Y, t.Rect.X+t.Rect.W, t.Rect.Y+t.Rect.H)
	}
	cells := fx.AutotileMap(r.Template, tiles)
	img := render.TileMap(render.Composite(sheet, 0), rects, cells, r.TileSize[0], r.TileSize[1])
	var buf bytes.Buffer
	if err := export.PNG(&buf, img, export.PNGOptions{}); err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	r.Map = buf.Bytes()
	r.mapText = fmt.Sprintf("%s  a map of %dx%d cells, %dx%d\n", r.Preview, len(cells[0]), len(cells), img.Rect.Dx(), img.Rect.Dy())
	return nil
}

// pieceWarnings warns of the pieces that a template uses and that have no
// pixels, and of those that don't fit together or beside themselves.
func pieceWarnings(d *doc.Doc, g fx.Grid, template string) []string {
	w := g.W / len(fx.AutotilePieces)
	out := []string{}
	var empty []int
	for i, name := range fx.AutotilePieces {
		if slices.ContainsFunc(piece(g, i).Pix, func(v doc.Index) bool { return v != doc.Transparent }) {
			continue
		}
		empty = append(empty, i)
		if template != fx.Wang16 || name != "fill" { // which it doesn't use
			out = append(out, fmt.Sprintf("the %s tile (x %d-%d) is empty", name, i*w, i*w+w-1))
		}
	}

	color := func(v doc.Index) doc.RGBA {
		if c := d.Palette.Entries[v].Color; c.A != 0 {
			return c
		}
		return doc.RGBA{}
	}
	name := func(v doc.Index) string {
		if color(v).A == 0 {
			return "empty"
		}
		return d.Palette.Entries[v].Name
	}
	for _, m := range fx.AutotileMisfits(g, template, empty, func(a, b doc.Index) bool { return color(a) == color(b) }) {
		where, lines := "", "rows"
		switch m.Place {
		case fx.AutotileMiddleX:
			where = "in the middle, where left and right halves meet"
		case fx.AutotileMiddleY:
			where, lines = "in the middle, where upper and lower halves meet", "columns"
		case fx.AutotileLeft:
			where = "at the left edge"
		case fx.AutotileRight:
			where = "at the right edge"
		case fx.AutotileTop:
			where, lines = "at the top edge", "columns"
		case fx.AutotileBottom:
			where, lines = "at the bottom edge", "columns"
		}
		ax, bx := m.A*w+m.At.X, m.B*w+m.At.X
		out = append(out, fmt.Sprintf("the %s and %s tiles don't fit %s: %d of %d %s differ, first %s at %d,%d and %s at %d,%d",
			fx.AutotilePieces[m.A], fx.AutotilePieces[m.B], where, m.N, m.Of, lines,
			name(g.At(ax, m.At.Y)), ax, m.At.Y, name(g.At(bx, m.At.Y)), bx, m.At.Y))
	}

	// These lie beside themselves, as a tile in tile mode does.
	for _, r := range []struct{ name, tile string }{{"column", doc.TileY}, {"row", doc.TileX}, {"fill", doc.TileXY}} {
		i := slices.Index(fx.AutotilePieces, r.name)
		if slices.Contains(empty, i) || template == fx.Wang16 && r.name == "fill" {
			continue
		}
		p := piece(g, i)
		t := &doc.Doc{W: p.W, H: p.H, Palette: d.Palette, Meta: doc.Meta{Tile: r.tile}}
		for _, f := range lint.Run(&lint.Input{Doc: t, Pix: p.Pix}, []string{"seam"}) {
			if f.At != nil {
				out = append(out, fmt.Sprintf("the %s tile doesn't fit beside itself, at %d,%d: %s", r.name, i*w+f.At[0], f.At[1], f.Message))
				break // one is enough to go and look
			}
		}
	}
	return out
}

// piece is the i-th of the five tiles on g.
func piece(g fx.Grid, i int) fx.Grid {
	w := g.W / len(fx.AutotilePieces)
	p := fx.Grid{W: w, H: g.H}
	for y := range g.H {
		p.Pix = append(p.Pix, g.Pix[y*g.W+i*w:][:w]...)
	}
	return p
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
