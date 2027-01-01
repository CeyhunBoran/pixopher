package ops

import (
	"fmt"
	"image"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/render"
)

func init() { Default.Register(diffOp{}) }

// DiffMaxCells is the most changed pixels diff lists, in --json and in the
// text form. --grid draws every changed pixel inside the bbox.
const DiffMaxCells = 64

// Base is the other state of a document that diff compares with: an earlier
// rev rebuilt from the history log, or another file. Label names it in the
// report ("rev 12", or the file's path).
type Base struct {
	Doc   *doc.Doc
	Label string
}

// Comparer is an Observer that compares the document with a Base (diff).
// The caller works out the Base from the op's own argument, because that
// needs the history log or another file, which ops can't read.
type Comparer interface {
	Observer
	// BaseArg is the name of the positional that says what to compare with.
	BaseArg() string
	// ObserveAgainst is Observe with the base to compare with.
	ObserveAgainst(d *doc.Doc, base Base, args Args) (Report, error)
}

// ObserveAgainst runs o like Observe does, after resolving the references in args.
func ObserveAgainst(o Comparer, d *doc.Doc, base Base, args Args) (Report, error) {
	_, frame := Target(d)
	args, err := Resolve(d, frame, o.Spec(), args)
	if err != nil {
		return nil, err
	}
	return o.ObserveAgainst(d, base, args)
}

type diffOp struct{}

func (diffOp) BaseArg() string { return "since" }

func (diffOp) Spec() Spec {
	return Spec{
		Name: "diff", Group: "observe",
		Summary: "Show what changed since a rev, a checkpoint or another file, as changed pixels and header changes",
		Args: append([]ArgSpec{
			{Name: "since", Kind: KindString, Help: "a rev number, a checkpoint's name, or a .pxo file to compare with; default: the state before the latest transaction"},
			{Name: "grid", Kind: KindBool, Flag: true, Help: "draw the changed pixels as a grid of palette keys, with spaces for the rest"},
		}, viewArgs...),
		Examples: []string{"diff", "diff 12", "diff 'before arms'", "diff old.pxo", "diff --grid", "diff 12 --composite --frame 2"},
	}
}

// DiffReport is the result of diff. Its JSON form is the --json output of
// `pxo diff` (docs/cli.md#observation-non-mutating).
type DiffReport struct {
	From    string     `json:"from"`            // what the document is compared with: "rev 12", or a file path
	To      string     `json:"to"`              // the document: "rev 14"
	Frame   int        `json:"frame"`           // the frame compared
	Layer   string     `json:"layer,omitempty"` // the layer compared; omitted for the composite
	Changed int        `json:"changed"`         // pixels of that view whose color differs
	BBox    []int      `json:"bbox,omitempty"`  // [x, y, w, h] of the changed pixels
	Cells   []DiffCell `json:"cells"`           // the first DiffMaxCells changed pixels, by row; never null
	More    int        `json:"more,omitempty"`  // changed pixels not listed in cells
	Cels    []DiffCel  `json:"cels"`            // every cel that differs, by frame and layer; never null
	Header  []string   `json:"header"`          // changes outside the pixels; never null
	Origin  *[2]int    `json:"origin,omitempty"`
	Rows    []string   `json:"rows,omitempty"` // with --grid: the bbox, changed pixels as their key and the rest as spaces

	keyWidth int
	grid     bool
	legend   []legendKey
}

// DiffCell is one changed pixel. Before and After are palette keys of the
// base and of the document, or #rrggbb[aa] where no entry has the color
// (a blended composite pixel).
type DiffCell struct {
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// DiffCel is a cel, of any layer and frame, whose pixels differ.
type DiffCel struct {
	Layer   string `json:"layer"`
	Frame   int    `json:"frame"`
	Changed int    `json:"changed"`
}

type legendKey struct{ key, name, color string }

// Observe has nothing to compare with: a Base needs the history or a file.
func (diffOp) Observe(*doc.Doc, Args) (Report, error) {
	return nil, errs.New(errs.Usage, "diff needs a rev or a file to compare with").
		WithHint("run `pxo diff` as its own command")
}

// rgba is a pixel's color with every fully transparent color the same.
type rgba = doc.RGBA

// viewColors returns the colors of the view (layer, frame) of d as a
// w x h grid, where layer is a name and "" means the composite. Anything
// d doesn't have (the layer, the frame, the area beyond its canvas) is
// transparent.
func viewColors(d *doc.Doc, layer string, composite bool, frame, w, h int) []rgba {
	out := make([]rgba, w*h)
	if frame >= len(d.Frames) {
		return out
	}
	if composite {
		img := render.Art(d, frame)
		for y := range min(h, d.H) {
			for x := range min(w, d.W) {
				out[y*w+x] = nrgba(img, x, y)
			}
		}
		return out
	}
	l := d.LayerIndex(layer)
	if l < 0 {
		return out
	}
	pix := d.Pixels(l, frame)
	if pix == nil {
		return out
	}
	for y := range min(h, d.H) {
		for x := range min(w, d.W) {
			if c := d.Palette.Entries[pix[y*d.W+x]].Color; c.A != 0 {
				out[y*w+x] = c
			}
		}
	}
	return out
}

func nrgba(img *image.NRGBA, x, y int) rgba {
	px := img.Pix[(y*img.Stride + x*4):]
	if px[3] == 0 {
		return rgba{}
	}
	return rgba{R: px[0], G: px[1], B: px[2], A: px[3]}
}

// keyOf names color c in d: the key of the first palette entry with the
// color, the transparent key for alpha 0, or its hex when there is none.
func keyOf(d *doc.Doc, c rgba) string {
	if c.A == 0 {
		return d.Palette.Entries[doc.Transparent].Key
	}
	for _, e := range d.Palette.Entries[1:] {
		if e.Color == c {
			return e.Key
		}
	}
	return color.Hex(c)
}

// ObserveAgainst compares one view of d, the target cel unless --layer or
// --composite say otherwise, with the same view of the base, pixel by pixel
// by color. Layers are matched by name and frames by index.
func (diffOp) ObserveAgainst(d *doc.Doc, base Base, args Args) (Report, error) {
	v, err := readView(d, args)
	if err != nil {
		return nil, err
	}
	b := base.Doc
	w, h := max(d.W, b.W), max(d.H, b.H)
	r := &DiffReport{
		From: base.Label, To: fmt.Sprintf("rev %d", d.Rev), Frame: v.frame,
		Cells: []DiffCell{}, Cels: []DiffCel{}, Header: headerChanges(b, d),
		keyWidth: d.KeyWidth, grid: args.Bool("grid"),
	}
	layer := ""
	if !v.composite {
		layer = d.Layers[v.layer].Name
		r.Layer = layer
	}
	cur := viewColors(d, layer, v.composite, v.frame, w, h)
	old := viewColors(b, layer, v.composite, v.frame, w, h)
	x0, y0, x1, y1 := w, h, -1, -1
	var changed []int // indices into the w x h grid, in row order
	for i := range cur {
		if cur[i] == old[i] {
			continue
		}
		changed = append(changed, i)
		x, y := i%w, i/w
		x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
	}
	r.Changed = len(changed)
	for _, i := range changed[:min(len(changed), DiffMaxCells)] {
		r.Cells = append(r.Cells, DiffCell{X: i % w, Y: i / w, Before: keyOf(b, old[i]), After: keyOf(d, cur[i])})
	}
	r.More = len(changed) - len(r.Cells)
	r.Cels = changedCels(d, b)
	if len(changed) == 0 {
		return r, nil
	}
	r.BBox = []int{x0, y0, x1 - x0 + 1, y1 - y0 + 1}
	if r.grid {
		r.drawGrid(d, cur, w, changed, x0, y0, x1, y1)
	}
	return r, nil
}

// drawGrid fills Origin, Rows and the legend: the bbox of the changes, with
// the key of the document's color at each changed pixel and spaces elsewhere.
func (r *DiffReport) drawGrid(d *doc.Doc, cur []rgba, w int, changed []int, x0, y0, x1, y1 int) {
	pad := strings.Repeat(" ", d.KeyWidth)
	rows := make([][]string, y1-y0+1)
	for y := range rows {
		rows[y] = slices.Repeat([]string{pad}, x1-x0+1)
	}
	used := map[string]rgba{}
	var order []string
	for _, i := range changed {
		c := cur[i]
		k := keyOf(d, c)
		if len(k) != d.KeyWidth { // a color with no entry: the + of a blended pixel
			k = strings.Repeat("+", d.KeyWidth)
		}
		rows[i/w-y0][i%w-x0] = k
		if _, ok := used[k]; !ok {
			used[k] = c
			order = append(order, k)
		}
	}
	r.Origin = &[2]int{x0, y0}
	r.Rows = make([]string, len(rows))
	for y, row := range rows {
		r.Rows[y] = strings.Join(row, "")
	}
	// The legend lists the keys in palette order, then +.
	for _, e := range d.Palette.Entries {
		if _, ok := used[e.Key]; ok {
			lk := legendKey{key: e.Key, name: e.Name}
			if e.Key != d.Palette.Entries[doc.Transparent].Key {
				lk.color = color.Hex(e.Color)
			}
			r.legend = append(r.legend, lk)
		}
	}
	if plus := strings.Repeat("+", d.KeyWidth); slices.Contains(order, plus) {
		if _, isEntry := d.Palette.ByKey(plus); !isEntry {
			r.legend = append(r.legend, legendKey{key: plus, name: "blended"})
		}
	}
}

// changedCels lists the cels of every layer and frame whose pixels differ
// between b and d, by frame, then layer order of d, then the layers only b
// has. A layer is matched by name.
func changedCels(d, b *doc.Doc) []DiffCel {
	w, h := max(d.W, b.W), max(d.H, b.H)
	names := make([]string, 0, len(d.Layers)+len(b.Layers))
	for _, l := range d.Layers {
		names = append(names, l.Name)
	}
	for _, l := range b.Layers {
		if !slices.Contains(names, l.Name) {
			names = append(names, l.Name)
		}
	}
	out := []DiffCel{}
	for f := range max(len(d.Frames), len(b.Frames)) {
		for _, name := range names {
			cur := viewColors(d, name, false, f, w, h)
			old := viewColors(b, name, false, f, w, h)
			n := 0
			for i := range cur {
				if cur[i] != old[i] {
					n++
				}
			}
			if n > 0 {
				out = append(out, DiffCel{Layer: name, Frame: f, Changed: n})
			}
		}
	}
	return out
}

// headerChanges describes what differs between b and d outside the pixels,
// in one line each, in a fixed order: size, frames, layers, key width, palette, tags,
// then named things (ramps, regions, anchors, parts, variants, data), the lights,
// tile mode, symmetry and the lint settings.
func headerChanges(b, d *doc.Doc) []string {
	out := []string{}
	if b.W != d.W || b.H != d.H {
		out = append(out, fmt.Sprintf("size %dx%d -> %dx%d", b.W, b.H, d.W, d.H))
	}
	if len(b.Frames) != len(d.Frames) {
		out = append(out, fmt.Sprintf("frames %d -> %d", len(b.Frames), len(d.Frames)))
	}
	for i := range min(len(b.Frames), len(d.Frames)) {
		if b.Frames[i].DurationMS != d.Frames[i].DurationMS {
			out = append(out, fmt.Sprintf("frame %d duration %d -> %d ms", i, b.Frames[i].DurationMS, d.Frames[i].DurationMS))
		}
	}
	out = append(out, layerChanges(b, d)...)
	if b.KeyWidth != d.KeyWidth {
		out = append(out, fmt.Sprintf("key width %d -> %d", b.KeyWidth, d.KeyWidth))
	}
	out = append(out, paletteChanges(b, d)...)
	out = append(out, tagChanges(b, d)...)
	out = append(out, namedChanges("ramp", keyedRamps(b), keyedRamps(d))...)
	out = append(out, namedChanges("region", b.Regions, d.Regions)...)
	out = append(out, namedChanges("anchor", b.Anchors, d.Anchors)...)
	out = append(out, namedChanges("part", keyedParts(b), keyedParts(d))...)
	out = append(out, namedChanges("variant", b.Variants, d.Variants)...)
	out = append(out, namedChanges("data", b.Data, d.Data)...)
	if b.Meta.Light != d.Meta.Light {
		out = append(out, fmt.Sprintf("light %s -> %s", orNone(b.Meta.Light), orNone(d.Meta.Light)))
	}
	if bl, dl := regionLightsText(b), regionLightsText(d); bl != dl {
		out = append(out, fmt.Sprintf("region lights %s -> %s", orNone(bl), orNone(dl)))
	}
	if b.Meta.Tile != d.Meta.Tile {
		out = append(out, fmt.Sprintf("tile %s -> %s", orOff(b.Meta.Tile), orOff(d.Meta.Tile)))
	}
	// With symmetry off the axes only follow the canvas size.
	if bs, ds := b.Symmetry, d.Symmetry; bs.Mode != ds.Mode || ds.Mode != doc.SymOff && bs != ds {
		out = append(out, "symmetry changed")
	}
	if !sameLint(b, d) {
		out = append(out, "lint settings changed")
	}
	return out
}

// sameLint reports whether b and d have the same lint settings. The colors
// allow_alpha lists are compared by key: their indices move with the palette.
func sameLint(b, d *doc.Doc) bool {
	settings := func(d *doc.Doc) (doc.LintConfig, []string) {
		l := d.Lint
		var keys []string
		for _, k := range l.AllowAlpha {
			key, _ := doc.KeyAt(d.Palette.Entries[k].Key, 2)
			keys = append(keys, key)
		}
		slices.Sort(keys)
		l.AllowAlpha = nil
		return l, keys
	}
	bl, bk := settings(b)
	dl, dk := settings(d)
	return reflect.DeepEqual(bl, dl) && slices.Equal(bk, dk)
}

// keyedRamp and keyedPart hold palette keys, two characters wide, where a ramp
// and a part hold indices, which move with the palette.
type keyedRamp struct {
	steps []string
	base  int
}

type keyedPart struct {
	w, h    int
	pix     []string
	anchors map[string]doc.Point
	from    string
}

func wideKeys(d *doc.Doc, at []doc.Index) []string {
	keys := make([]string, len(at))
	for i, v := range at {
		keys[i], _ = doc.KeyAt(d.Palette.Entries[v].Key, 2)
	}
	return keys
}

func keyedRamps(d *doc.Doc) map[string]keyedRamp {
	out := map[string]keyedRamp{}
	for name, r := range d.Ramps {
		out[name] = keyedRamp{wideKeys(d, r.Steps), r.Base}
	}
	return out
}

func keyedParts(d *doc.Doc) map[string]keyedPart {
	out := map[string]keyedPart{}
	for name, p := range d.Parts {
		out[name] = keyedPart{p.W, p.H, wideKeys(d, p.Pix), p.Anchors, p.From}
	}
	return out
}

func layerChanges(b, d *doc.Doc) []string {
	var out []string
	for _, l := range b.Layers {
		if d.LayerIndex(l.Name) < 0 {
			out = append(out, "layer -"+l.Name)
		}
	}
	var common []string // the layers in both, in d's order
	for _, l := range d.Layers {
		bi := b.LayerIndex(l.Name)
		if bi < 0 {
			out = append(out, "layer +"+l.Name)
			continue
		}
		common = append(common, l.Name)
		o := b.Layers[bi]
		switch {
		case o.Visible != l.Visible && l.Visible:
			out = append(out, fmt.Sprintf("layer %s shown", l.Name))
		case o.Visible != l.Visible:
			out = append(out, fmt.Sprintf("layer %s hidden", l.Name))
		}
		switch {
		case o.Locked != l.Locked && l.Locked:
			out = append(out, fmt.Sprintf("layer %s locked", l.Name))
		case o.Locked != l.Locked:
			out = append(out, fmt.Sprintf("layer %s unlocked", l.Name))
		}
		if o.Opacity != l.Opacity {
			out = append(out, fmt.Sprintf("layer %s opacity %d -> %d", l.Name, o.Opacity, l.Opacity))
		}
		if o.Blend != l.Blend {
			out = append(out, fmt.Sprintf("layer %s blend %s -> %s", l.Name, o.Blend, l.Blend))
		}
		switch {
		case o.Reference != l.Reference && l.Reference:
			out = append(out, fmt.Sprintf("layer %s is a reference now", l.Name))
		case o.Reference != l.Reference:
			out = append(out, fmt.Sprintf("layer %s is no reference any more", l.Name))
		}
	}
	var before []string // the same layers in b's order
	for _, l := range b.Layers {
		if slices.Contains(common, l.Name) {
			before = append(before, l.Name)
		}
	}
	if !slices.Equal(before, common) {
		out = append(out, "layers reordered")
	}
	return out
}

// paletteChanges compares the entries by key. When one of the documents was
// widened, a doubled key is the key it came from.
func paletteChanges(b, d *doc.Doc) []string {
	var out []string
	in := func(d *doc.Doc, key string) (doc.Index, bool) {
		k, ok := doc.KeyAt(key, d.KeyWidth)
		if !ok {
			return 0, false
		}
		return d.Palette.ByKey(k)
	}
	for _, e := range b.Palette.Entries[1:] {
		if _, ok := in(d, e.Key); !ok {
			out = append(out, fmt.Sprintf("palette -%s %s", e.Key, e.Name))
		}
	}
	for _, e := range d.Palette.Entries[1:] {
		i, ok := in(b, e.Key)
		if !ok {
			out = append(out, fmt.Sprintf("palette +%s %s %s", e.Key, e.Name, color.Hex(e.Color)))
			continue
		}
		o := b.Palette.Entries[i]
		if o.Name != e.Name {
			out = append(out, fmt.Sprintf("palette %s renamed %s -> %s", e.Key, o.Name, e.Name))
		}
		if o.Color != e.Color {
			out = append(out, fmt.Sprintf("palette %s %s %s -> %s", e.Key, e.Name, color.Hex(o.Color), color.Hex(e.Color)))
		}
	}
	return out
}

func tagChanges(b, d *doc.Doc) []string {
	var out []string
	find := func(tags []doc.Tag, name string) (doc.Tag, bool) {
		i := slices.IndexFunc(tags, func(t doc.Tag) bool { return t.Name == name })
		if i < 0 {
			return doc.Tag{}, false
		}
		return tags[i], true
	}
	for _, t := range b.Tags {
		if _, ok := find(d.Tags, t.Name); !ok {
			out = append(out, "tag -"+t.Name)
		}
	}
	for _, t := range d.Tags {
		o, ok := find(b.Tags, t.Name)
		switch {
		case !ok:
			out = append(out, fmt.Sprintf("tag +%s %d-%d", t.Name, t.From, t.To))
		case o != t:
			out = append(out, fmt.Sprintf("tag %s %d-%d -> %d-%d", t.Name, o.From, o.To, t.From, t.To))
		}
	}
	return out
}

// namedChanges lists the names added, removed and changed between two maps,
// in sorted order, each as "<kind> +name", "-name" or "name changed".
func namedChanges[V any](kind string, b, d map[string]V) []string {
	var out []string
	for _, k := range slices.Sorted(maps.Keys(b)) {
		if _, ok := d[k]; !ok {
			out = append(out, kind+" -"+k)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(d)) {
		o, ok := b[k]
		switch {
		case !ok:
			out = append(out, kind+" +"+k)
		case !reflect.DeepEqual(o, d[k]):
			out = append(out, kind+" "+k+" changed")
		}
	}
	return out
}

// Text is the human form: a header line, the changed pixels (with --grid,
// as a grid and its legend), the other cels that changed, and the header
// changes.
func (r *DiffReport) Text() string {
	var b strings.Builder
	view := "frame " + strconv.Itoa(r.Frame)
	if r.Layer != "" {
		view = "layer " + r.Layer + ", " + view
	} else {
		view = "composite, " + view
	}
	fmt.Fprintf(&b, "diff %s -> %s  (%s)\n", r.From, r.To, view)
	if r.Changed == 0 {
		b.WriteString("no pixels changed\n")
	} else {
		fmt.Fprintf(&b, "changed %d px  bbox %d,%d %d,%d\n", r.Changed, r.BBox[0], r.BBox[1], r.BBox[2], r.BBox[3])
		if r.grid {
			fmt.Fprintf(&b, "origin %d,%d\n", r.Origin[0], r.Origin[1])
			for _, row := range r.Rows {
				b.WriteString(strings.TrimRight(row, " "))
				b.WriteByte('\n')
			}
			b.WriteString("legend:")
			for i, l := range r.legend {
				if i > 0 {
					b.WriteByte(' ')
				}
				fmt.Fprintf(&b, " %s %s", l.key, l.name)
				if l.color != "" {
					b.WriteString(" " + l.color)
				}
			}
			b.WriteByte('\n')
		} else {
			for _, c := range r.Cells {
				fmt.Fprintf(&b, "  %d,%d  %s -> %s\n", c.X, c.Y, c.Before, c.After)
			}
			if r.More > 0 {
				fmt.Fprintf(&b, "  ... and %d more (--grid draws them all)\n", r.More)
			}
		}
	}
	for _, c := range r.Cels {
		if c.Layer == r.Layer && c.Frame == r.Frame && r.Layer != "" {
			continue // the view above
		}
		fmt.Fprintf(&b, "cel %s frame %d: %d px changed\n", c.Layer, c.Frame, c.Changed)
	}
	for _, h := range r.Header {
		b.WriteString(h + "\n")
	}
	return b.String()
}
