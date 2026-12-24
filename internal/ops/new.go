package ops

import (
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/importer"
	"github.com/CeyhunBoran/pixopher/palettes"
)

// Ext is the document file extension, matched case-sensitively.
const Ext = ".pxo"

type newOp struct{}

func (newOp) Spec() Spec {
	return Spec{
		Name: "new", Group: "document", Summary: "Create a document", Mutates: true, Creates: true,
		Args: []ArgSpec{
			{Name: "file", Kind: KindString, Required: true, Help: "path of the new document, ending in .pxo"},
			{Name: "size", Kind: KindSize, Flag: true, Default: "32x32", Help: "canvas size, up to 1024x1024"},
			{Name: "bg", Kind: KindColor, Flag: true, Help: "fill the canvas with this color (a #hex color adds an entry)"},
			{Name: "palette", Kind: KindString, Flag: true, Default: palettes.Default, Help: "palette to start with: a built-in one (" + paletteChoices() + " for an empty palette), a file ending in " + importer.PaletteFiles + ", or a list such as '#1a1c2c=ink,#b13e53'"},
			rampsArg,
			{Name: "tile", Kind: KindEnum, Flag: true, Enum: []string{doc.TileX, doc.TileY, doc.TileXY}, Help: "tile mode: the art repeats left to right (x), top to bottom (y) or both (xy), and drawing wraps around those edges"},
		},
		Examples: []string{"new hero.pxo", "new brick.pxo --size 16x16 --tile xy", "new icon.pxo --size 16x16 --bg ink", "new blank.pxo --palette none --bg '#1a1c2c'", "new hero.pxo --palette pico-8.hex"},
	}
}

// PaletteNone is the --palette value for a palette holding only ".".
const PaletteNone = "none"

// paletteChoices lists the --palette values: the built-in names, then none
// ("default or none", "a, b or none").
func paletteChoices() string {
	names := append(palettes.Names(), PaletteNone)
	return strings.Join(names[:len(names)-1], ", ") + " or " + PaletteNone
}

func (newOp) paletteArg() string { return "palette" }

// Create returns the empty document: one layer, one frame, and the palette of
// --palette (with its ramps, for a built-in one), or only "." for none.
func (newOp) Create(args Args) (*doc.Doc, Made, error) {
	if err := newFile(args); err != nil {
		return nil, Made{}, err
	}
	s := args.Size("size")
	d, err := doc.New(s.W, s.H)
	if err != nil {
		return nil, Made{}, err
	}
	if name := args.String("palette"); name != PaletteNone {
		src, err := paletteSource("palette", name, PaletteNone+" for an empty palette")
		if err != nil {
			return nil, Made{}, err
		}
		if err := src.newPalette(d); err != nil {
			return nil, Made{}, withArg(err, "palette")
		}
	}
	d.Meta.Tile = args.String("tile")
	if args.String("ramps") == rampsAuto {
		autoRamps(d)
	}
	return d, Made{}, nil
}

// newFile checks the name of a document to create.
func newFile(args Args) error {
	if f := args.String("file"); !strings.HasSuffix(f, Ext) || f == Ext {
		return errs.New(errs.Usage, "document %q must end in %s", f, Ext).
			WithHint("use a name like hero%s", Ext).WithArg("file")
	}
	return nil
}

// Apply paints the background, if one is given.
func (newOp) Apply(ctx *Ctx, args Args) error {
	if !args.Has("bg") {
		return nil
	}
	b, err := newBrush(ctx, "bg", args.String("bg"))
	if err != nil {
		return err
	}
	for y := range ctx.Doc.H {
		for x := range ctx.Doc.W {
			b.set(x, y)
		}
	}
	return b.err
}
