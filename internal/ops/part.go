package ops

import (
	"fmt"
	"maps"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

func init() {
	for _, op := range []Op{
		partSaveOp{}, partAddOp{}, partListOp{}, partShowOp{}, partRmOp{}, partImportOp{}, partSyncOp{}, stampOp{},
	} {
		Default.Register(op)
	}
}

// partArg returns the part called name, or unknown_part naming arg.
func partArg(d *doc.Doc, arg, name string) (doc.Part, error) {
	if p, ok := d.Parts[name]; ok {
		return p, nil
	}
	e := errs.New(errs.UnknownPart, "no part %q", name).WithArg(arg)
	names := doc.SortedKeys(d.Parts)
	switch best := color.Closest(name, names); {
	case best != "":
		e = e.WithHint("did you mean %q?", best)
	case len(names) == 0:
		e = e.WithHint("this document has no parts; add one with part add or part save")
	default:
		e = e.WithHint("parts: %s", strings.Join(names, ", "))
	}
	return doc.Part{}, e
}

// newPartName checks the name of a part to add: a valid name (usage) that
// no part has yet (already_exists).
func newPartName(d *doc.Doc, name string) error {
	if err := nameArg("name", name); err != nil {
		return err
	}
	if _, ok := d.Parts[name]; ok {
		return errs.New(errs.AlreadyExists, "part %q already exists", name).
			WithHint("remove it first with part rm %s, or pick another name", name).WithArg("name")
	}
	return nil
}

type partSaveOp struct{}

func (partSaveOp) Spec() Spec {
	return Spec{
		Name: "part save", Group: "parts", Mutates: true,
		Summary: "Save the pixels of a rect as a named part, transparent ones included",
		Args: []ArgSpec{
			{Name: "name", Kind: KindString, Required: true, Help: "part name"},
			{Name: "area", Kind: KindArea, Required: true, Help: "the rect to capture; it must lie on the canvas"},
			{Name: "layer", Kind: KindString, Flag: true, Help: "layer name or index to read; default: the target layer"},
		},
		Examples: []string{"part save eye 4,6 3,2", "part save hat 0,0,8,4 --layer body"},
	}
}

// Apply stores the rect's pixels of the target frame as the part, at the
// rect's size: transparent borders are kept, so the part aligns like the
// rect it came from.
func (partSaveOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	name := args.String("name")
	if err := newPartName(d, name); err != nil {
		return err
	}
	layer := ctx.Layer
	if args.Has("layer") {
		var err error
		if layer, err = layerArg(d, "layer", args.String("layer")); err != nil {
			return err
		}
	}
	r := args.Rect("area")
	if r.X < 0 || r.Y < 0 || r.X+r.W > d.W || r.Y+r.H > d.H {
		return errs.New(errs.OutOfBounds, "rect %d,%d %d,%d reaches outside the canvas", r.X, r.Y, r.W, r.H).
			WithHint("canvas is %dx%d; a part is saved from pixels on the canvas", d.W, d.H).WithArg("area")
	}
	p := doc.Part{W: r.W, H: r.H, Pix: make([]doc.Index, r.W*r.H)}
	for y := range r.H {
		for x := range r.W {
			p.Pix[y*r.W+x] = d.Pixel(layer, ctx.Frame, r.X+x, r.Y+y)
		}
	}
	d.Parts[name] = p
	return nil
}

type partAddOp struct{}

func (partAddOp) Spec() Spec {
	return Spec{
		Name: "part add", Group: "parts", Mutates: true,
		Summary: "Add a named part from a letter grid of palette keys",
		Args: []ArgSpec{
			{Name: "name", Kind: KindString, Required: true, Help: "part name"},
			{Name: "grid", Kind: KindGrid, Required: true, Help: "rows joined by commas, or one row per line on stdin when not given; . is transparent"},
		},
		Examples: []string{"part add bubble .w.,w.w,.w.", "part add eye <<'EOF'"},
	}
}

func (partAddOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	name := args.String("name")
	if err := newPartName(d, name); err != nil {
		return err
	}
	kw := d.KeyWidth
	rows, err := gridRows(args.String("grid"), kw)
	if err != nil {
		return err
	}
	w, h := len(rows[0])/kw, len(rows)
	if w > doc.MaxSize || h > doc.MaxSize {
		return errs.New(errs.TooLarge, "the part is %dx%d", w, h).
			WithHint("a part is at most %dx%d, like the canvas", doc.MaxSize, doc.MaxSize).WithArg("grid")
	}
	p := doc.Part{W: w, H: h, Pix: make([]doc.Index, w*h)}
	for y, r := range rows {
		for x := range w {
			v, e := partCell(d, r[x*kw:(x+1)*kw])
			if e != nil {
				return e.WithArg("grid").WithDetails(gridPos{Row: y + 1, Col: x + 1})
			}
			p.Pix[y*w+x] = v
		}
	}
	d.Parts[name] = p
	return nil
}

// partCell resolves one key of a part grid: the transparent marker or a
// palette key. A part has one kind of transparent, so the erase marker of
// grid paint is refused.
func partCell(d *doc.Doc, k string) (doc.Index, *errs.Error) {
	kw := d.KeyWidth
	transparent := doc.TransparentKey(kw)
	switch k {
	case transparent:
		return doc.Transparent, nil
	case doc.EraseKey(kw):
		return 0, errs.New(errs.InvalidColor, "%q erases in grid paint, but a part has no erase marker", k).
			WithHint("use %s for transparent pixels; stamp --opaque makes them clear the target", transparent)
	}
	if i, ok := d.Palette.ByKey(k); ok {
		return i, nil
	}
	if !doc.ValidKey(k, kw) {
		return 0, errs.New(errs.InvalidColor, "%q can't be a palette key", k).
			WithHint("a cell is a palette key, or %s for a transparent pixel", transparent)
	}
	keys := make([]string, 0, d.Palette.Len())
	for _, e := range d.Palette.Entries[1:] {
		keys = append(keys, e.Key)
	}
	return 0, errs.New(errs.UnknownColor, "unknown key %q", k).
		WithHint("add %q to the palette first; the keys are: %s", k, strings.Join(keys, " "))
}

type partRmOp struct{}

func (partRmOp) Spec() Spec {
	return Spec{
		Name: "part rm", Group: "parts", Mutates: true,
		Summary: "Remove a part; pixels stamped with it stay",
		Args: []ArgSpec{
			{Name: "name", Kind: KindString, Required: true, Help: "part name"},
		},
		Examples: []string{"part rm bubble"},
	}
}

func (partRmOp) Apply(ctx *Ctx, args Args) error {
	name := args.String("name")
	if _, err := partArg(ctx.Doc, "name", name); err != nil {
		return err
	}
	delete(ctx.Doc.Parts, name)
	maps.DeleteFunc(ctx.Doc.Data, func(on string, _ map[string]any) bool { return onPart(on, name) })
	return nil
}

// onPart reports whether the key on of Doc.Data is the part called name or one
// of its anchors.
func onPart(on, name string) bool {
	own := doc.DataOn(doc.DataPart, name)
	return on == own || strings.HasPrefix(on, own+"/")
}

type partListOp struct{}

func (partListOp) Spec() Spec {
	return Spec{
		Name: "part list", Group: "parts",
		Summary:  "List the parts with their sizes",
		Examples: []string{"part list", "part list --json"},
	}
}

// PartListReport is the result of part list. Its JSON form is the --json
// output of `pxo part list` (docs/cli.md#parts-regions-anchors-done).
type PartListReport struct {
	Parts []PartInfo `json:"parts"` // sorted by name
}

// PartInfo is one part of a PartListReport.
type PartInfo struct {
	Name string `json:"name"`
	Size [2]int `json:"size"`           // [w, h]
	From string `json:"from,omitempty"` // the part of another document it is a copy of
}

func (partListOp) Observe(d *doc.Doc, _ Args) (Report, error) {
	r := PartListReport{Parts: []PartInfo{}}
	for _, name := range doc.SortedKeys(d.Parts) {
		p := d.Parts[name]
		r.Parts = append(r.Parts, PartInfo{Name: name, Size: [2]int{p.W, p.H}, From: p.From})
	}
	return &r, nil
}

// Text is the human form: one line per part with its size, and where a copy
// is from.
//
//	bubble  3x3
//	door    6x9  from house.pxo:door
func (r *PartListReport) Text() string {
	if len(r.Parts) == 0 {
		return "no parts\n"
	}
	width := 0
	for _, p := range r.Parts {
		width = max(width, len(p.Name))
	}
	var b strings.Builder
	for _, p := range r.Parts {
		fmt.Fprintf(&b, "%-*s  %dx%d", width, p.Name, p.Size[0], p.Size[1])
		if p.From != "" {
			b.WriteString("  from " + p.From)
		}
		b.WriteString("\n")
	}
	return b.String()
}

type partShowOp struct{}

func (partShowOp) Spec() Spec {
	return Spec{
		Name: "part show", Group: "parts",
		Summary: "Print a part as a grid of palette keys",
		Args: []ArgSpec{
			{Name: "name", Kind: KindString, Required: true, Help: "part name"},
			{Name: "legend", Kind: KindBool, Flag: true, Help: "end with the name and color of each key shown"},
		},
		Examples: []string{"part show eye --legend", "part show eye --json"},
	}
}

// PartReport is the result of part show. Its JSON form is the --json
// output of `pxo part show`: rows and legend as in show, with the
// part's name and size. --legend only changes the human form.
type PartReport struct {
	Name   string                 `json:"name"`
	Size   [2]int                 `json:"size"` // [w, h]
	Rows   []string               `json:"rows"`
	Legend map[string]LegendEntry `json:"legend"` // every key in rows

	show *ShowReport
}

func (partShowOp) Observe(d *doc.Doc, args Args) (Report, error) {
	p, err := partArg(d, "name", args.String("name"))
	if err != nil {
		return nil, err
	}
	s := &ShowReport{Rows: make([]string, p.H), Legend: map[string]LegendEntry{}, keyWidth: d.KeyWidth, legend: args.Bool("legend")}
	used := make([]bool, d.Palette.Len())
	var b strings.Builder
	for y := range p.H {
		b.Reset()
		for x := range p.W {
			v := p.Pix[y*p.W+x]
			used[v] = true
			b.WriteString(d.Palette.Entries[v].Key)
		}
		s.Rows[y] = b.String()
	}
	for i, ok := range used {
		if ok {
			e := d.Palette.Entries[i]
			s.Legend[e.Key] = LegendEntry{Name: e.Name, Color: color.Hex(e.Color)}
			s.order = append(s.order, e.Key)
		}
	}
	return &PartReport{Name: args.String("name"), Size: [2]int{p.W, p.H}, Rows: s.Rows, Legend: s.Legend, show: s}, nil
}

// Text is the human form: the rows as show prints them, then the legend
// with --legend.
func (r *PartReport) Text() string { return r.show.Text() }

// alignArg says which point of a part goes to the point of a call.
var alignArg = ArgSpec{Name: "align", Kind: KindEnum, Flag: true, Enum: []string{"tl", "c", "bc"}, Default: "tl",
	Help: "tl puts the part's top-left at the point, c its center, bc its bottom-center; an even side puts the point right of or below the middle"}

// alignPart returns where the top-left of p goes for its align point to be at.
func alignPart(p doc.Part, at doc.Point, align string) doc.Point {
	switch align {
	case "c":
		return doc.Point{X: at.X - p.W/2, Y: at.Y - p.H/2}
	case "bc":
		return doc.Point{X: at.X - p.W/2, Y: at.Y - p.H + 1}
	}
	return at
}

type stampOp struct{}

func (stampOp) Spec() Spec {
	return Spec{
		Name: "stamp", Group: "draw", Mutates: true, Sym: true, Mask: true,
		Summary: "Paste a part at a point, optionally flipped and rotated",
		Args: []ArgSpec{
			{Name: "part", Kind: KindString, Required: true, Source: SourcePart, Help: "part name, or a part of another document as house.pxo:door"},
			{Name: "at", Kind: KindPoint, Required: true, Help: "where the part goes, as --align says; the part may reach off the canvas"},
			{Name: "flip", Kind: KindEnum, Flag: true, Enum: []string{"h", "v"}, Help: "mirror the part left-right (h) or top-bottom (v), before --rot"},
			{Name: "rot", Kind: KindEnum, Flag: true, Enum: []string{"90", "180", "270"}, Help: "rotate the part clockwise, after --flip"},
			alignArg,
			{Name: "opaque", Kind: KindBool, Flag: true, Help: "transparent pixels of the part clear the target instead of leaving it alone"},
			addColorsArg,
		},
		Examples: []string{"stamp eye 10,8", "stamp eye 21,8 --flip h", "stamp sword 12,20 --rot 90 --align c", "stamp tree 16,31 --align bc", "stamp house.pxo:door 4,8"},
	}
}

func (stampOp) Apply(ctx *Ctx, args Args) error {
	if err := writable(ctx); err != nil {
		return err
	}
	p, err := stampPart(ctx, args)
	if err != nil {
		return err
	}
	p = transformPart(p, args.String("flip"), args.String("rot"))
	o := alignPart(p, args.Point("at"), args.String("align"))
	opaque := args.Bool("opaque")
	for y := range p.H {
		for x := range p.W {
			if v := p.Pix[y*p.W+x]; v != doc.Transparent || opaque {
				ctx.Set(o.X+x, o.Y+y, v)
			}
		}
	}
	return nil
}

// transformPart returns p flipped ("h", "v" or "" for none), then rotated
// clockwise by rot degrees ("90", "180", "270" or "" for none).
func transformPart(p doc.Part, flip, rot string) doc.Part {
	w, h := p.W, p.H
	out := doc.Part{W: w, H: h, Pix: make([]doc.Index, w*h)}
	if rot == "90" || rot == "270" {
		out.W, out.H = h, w
	}
	for y := range h {
		for x := range w {
			sx, sy := x, y // the source pixel, after the flip
			switch flip {
			case "h":
				sx = w - 1 - x
			case "v":
				sy = h - 1 - y
			}
			// (x, y) of the flipped part lands on (dx, dy).
			dx, dy := x, y
			switch rot {
			case "90":
				dx, dy = h-1-y, x
			case "180":
				dx, dy = w-1-x, h-1-y
			case "270":
				dx, dy = y, w-1-x
			}
			out.Pix[dy*out.W+dx] = p.Pix[sy*w+sx]
		}
	}
	return out
}
