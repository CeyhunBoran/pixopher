package ops

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

func init() {
	for _, op := range []Op{
		paletteListOp{}, paletteAddOp{}, paletteSetOp{}, paletteRenameOp{}, paletteRmOp{},
		rampAddOp{}, rampRmOp{},
	} {
		Default.Register(op)
	}
}

// entryArg finds the palette entry that text names: a key, then a name, or
// either one forced with a key: or name: prefix. Unlike color syntax it
// takes no ramp names, ramp steps or hex colors, so it never picks an entry
// by accident. The transparent entry is refused, because it is reserved.
// Errors name arg.
func entryArg(d *doc.Doc, arg, text string) (doc.Index, error) {
	p := &d.Palette
	i, ok := doc.Index(0), false
	switch {
	case strings.HasPrefix(text, "key:"):
		i, ok = p.ByKey(text[len("key:"):])
	case strings.HasPrefix(text, "name:"):
		i, ok = p.ByName(text[len("name:"):])
	case text == ".":
		i, ok = doc.Transparent, true
	default:
		if len(text) == d.KeyWidth {
			i, ok = p.ByKey(text)
		}
		if !ok {
			i, ok = p.ByName(text)
		}
	}
	switch {
	case ok && i == doc.Transparent:
		return 0, errs.New(errs.InvalidColor, "the transparent entry is reserved").
			WithHint("pick another entry by key or name").WithArg(arg)
	case ok:
		return i, nil
	case strings.HasPrefix(text, "#"):
		return 0, errs.New(errs.InvalidColor, "%q is a color, not a palette entry", text).
			WithHint("pick an entry by key or name; see `pixopher palette list`").WithArg(arg)
	}
	e := errs.New(errs.UnknownColor, "no palette entry %q", text).WithArg(arg)
	var cands []string
	for _, en := range p.Entries[1:] {
		cands = append(cands, en.Key, en.Name)
	}
	if best := color.Closest(strings.TrimPrefix(strings.TrimPrefix(text, "key:"), "name:"), cands); best != "" {
		e = e.WithHint("did you mean %q?", best)
	}
	return 0, e
}

// hexArg parses a #hex color for a palette entry. Entries may have any
// alpha, 0 included.
func hexArg(arg, text string) (doc.RGBA, error) {
	if !strings.HasPrefix(text, "#") {
		return doc.RGBA{}, errs.New(errs.InvalidColor, "palette colors are #hex colors, got %q", text).
			WithHint("use #rgb, #rrggbb or #rrggbbaa").WithArg(arg)
	}
	c, err := color.ParseHex(text)
	if e, ok := errors.AsType[*errs.Error](err); ok {
		e.Arg = arg
	}
	return c, err
}

// nameArg checks a new entry or ramp name. Names don't depend on the
// document, so a bad one is a usage error.
func nameArg(arg, name string) error {
	if doc.ValidName(name) {
		return nil
	}
	try := ""
	if s := strings.NewReplacer("-", "_", " ", "_", ".", "_").Replace(name); doc.ValidName(s) {
		try = fmt.Sprintf("did you mean %q? ", s)
	}
	return errs.New(errs.Usage, "invalid name %q", name).
		WithHint("%snames are letters, digits and _, start with a letter or _, and are at most %d characters; transparent, none, key and name are reserved", try, doc.MaxNameLen).
		WithArg(arg)
}

// newKey checks that key can name a new palette entry. Errors name arg.
func newKey(d *doc.Doc, arg, key string) error {
	if !doc.ValidKey(key, d.KeyWidth) {
		return errs.New(errs.InvalidColor, "invalid palette key %q", key).
			WithHint("keys are %d printable ASCII characters, not space or any of \" ' \\ # @ %% : + - , . _", d.KeyWidth).
			WithArg(arg)
	}
	if i, ok := d.Palette.ByKey(key); ok {
		return errs.New(errs.AlreadyExists, "palette key %q is taken by %q", key, d.Palette.Entries[i].Name).
			WithHint("pick another key").WithArg(arg)
	}
	return nil
}

// nameFree fails with already_exists when another entry than self is named
// name. Pass -1 as self for a new entry.
func nameFree(d *doc.Doc, arg, name string, self int) error {
	if i, ok := d.Palette.ByName(name); ok && int(i) != self {
		return errs.New(errs.AlreadyExists, "palette entry %q already exists", name).
			WithHint("pick another name, or rename the existing entry").WithArg(arg)
	}
	return nil
}

type paletteListOp struct{}

func (paletteListOp) Spec() Spec {
	return Spec{
		Name: "palette list", Group: "palette",
		Summary:  "List the palette entries (key, color, name) and the ramps",
		Examples: []string{"palette list", "palette list --json"},
	}
}

// PaletteReport is the result of palette list. Its JSON form is the --json
// output of `pxo palette list` (docs/palettes.md#palette-commands).
type PaletteReport struct {
	KeyWidth int                    `json:"key_width"`
	Entries  []PaletteEntry         `json:"entries"` // in palette order, without transparent
	Ramps    map[string]PaletteRamp `json:"ramps"`
}

// PaletteEntry is one palette entry of a PaletteReport.
type PaletteEntry struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Color string `json:"color"` // #rrggbb, or #rrggbbaa when not opaque
}

// PaletteRamp is one ramp of a PaletteReport.
type PaletteRamp struct {
	Steps []string `json:"steps"` // keys, dark to light
	Base  int      `json:"base"`  // index into steps
}

// Text is the keys of the ramp with its base step in brackets: o [g] G.
func (r PaletteRamp) Text() string {
	steps := slices.Clone(r.Steps)
	steps[r.Base] = "[" + steps[r.Base] + "]"
	return strings.Join(steps, " ")
}

// RampReports is the report of the ramps called names that d still has, or nil
// when it has none of them.
func RampReports(d *doc.Doc, names []string) map[string]PaletteRamp {
	var out map[string]PaletteRamp
	for _, name := range names {
		if r, ok := d.Ramps[name]; ok {
			if out == nil {
				out = map[string]PaletteRamp{}
			}
			out[name] = rampReport(d, r)
		}
	}
	return out
}

// rampReport is ramp r of d as the output shows it.
func rampReport(d *doc.Doc, r doc.Ramp) PaletteRamp {
	steps := make([]string, len(r.Steps))
	for i, s := range r.Steps {
		steps[i] = d.Palette.Entries[s].Key
	}
	return PaletteRamp{Steps: steps, Base: r.Base}
}

// Observe lists the palette and ramps.
func (paletteListOp) Observe(d *doc.Doc, _ Args) (Report, error) { return ReportPalette(d), nil }

// ReportPalette is the palette and ramps of d as palette list shows them.
func ReportPalette(d *doc.Doc) *PaletteReport {
	r := PaletteReport{KeyWidth: d.KeyWidth, Entries: []PaletteEntry{}, Ramps: map[string]PaletteRamp{}}
	for _, e := range d.Palette.Entries[1:] {
		r.Entries = append(r.Entries, PaletteEntry{Key: e.Key, Name: e.Name, Color: color.Hex(e.Color)})
	}
	for name, rp := range d.Ramps {
		r.Ramps[name] = rampReport(d, rp)
	}
	return &r
}

// Text is the human form: one line per entry, then one per ramp with its
// base step in brackets.
//
//	o  #1a1c2c  ink
//	g  #38b764  glass
//	ramp glass  o [g] G
func (r *PaletteReport) Text() string {
	var b strings.Builder
	if len(r.Entries) == 0 {
		b.WriteString("no colors\n")
	}
	cw := 0
	for _, e := range r.Entries {
		cw = max(cw, len(e.Color))
	}
	for _, e := range r.Entries {
		fmt.Fprintf(&b, "%s  %-*s  %s\n", e.Key, cw, e.Color, e.Name)
	}
	width := 0
	for name := range r.Ramps {
		width = max(width, len(name))
	}
	for _, name := range doc.SortedKeys(r.Ramps) {
		rp := r.Ramps[name]
		fmt.Fprintf(&b, "ramp %-*s  %s\n", width, name, rp.Text())
	}
	return b.String()
}

type paletteAddOp struct{}

func (paletteAddOp) Spec() Spec {
	return Spec{
		Name: "palette add", Group: "palette", Summary: "Add a palette entry at the end", Mutates: true,
		Args: []ArgSpec{
			{Name: "key", Kind: KindString, Required: true, Help: `grid key: one character, or two after palette widen; letters, digits and signs, but not a space or any of " ' \ # @ % : + - , . _`},
			{Name: "color", Kind: KindColor, Required: true, Help: "a #hex color"},
			{Name: "name", Kind: KindString, Required: true, Help: "entry name"},
		},
		Examples: []string{"palette add k '#ffcc99' skin"},
	}
}

func (paletteAddOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	key, name := args.String("key"), args.String("name")
	if err := nameArg("name", name); err != nil {
		return err
	}
	if err := newKey(d, "key", key); err != nil {
		return err
	}
	if err := nameFree(d, "name", name, -1); err != nil {
		return err
	}
	c, err := hexArg("color", args.String("color"))
	if err != nil {
		return err
	}
	d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: key, Name: name, Color: c})
	return nil
}

type paletteSetOp struct{}

func (paletteSetOp) Spec() Spec {
	return Spec{
		Name: "palette set", Group: "palette", Mutates: true,
		Summary: "Change a palette entry's color; every pixel using it changes",
		Args: []ArgSpec{
			{Name: "entry", Kind: KindString, Required: true, Help: "entry key or name"},
			{Name: "color", Kind: KindColor, Required: true, Help: "a #hex color"},
		},
		Examples: []string{"palette set skin '#ffd0a0'"},
	}
}

func (paletteSetOp) Apply(ctx *Ctx, args Args) error {
	i, err := entryArg(ctx.Doc, "entry", args.String("entry"))
	if err != nil {
		return err
	}
	c, err := hexArg("color", args.String("color"))
	if err != nil {
		return err
	}
	ctx.Doc.Palette.Entries[i].Color = c
	return nil
}

type paletteRenameOp struct{}

func (paletteRenameOp) Spec() Spec {
	return Spec{
		Name: "palette rename", Group: "palette", Summary: "Rename a palette entry", Mutates: true,
		Args: []ArgSpec{
			{Name: "entry", Kind: KindString, Required: true, Help: "entry key or name"},
			{Name: "name", Kind: KindString, Required: true, Help: "new name"},
		},
		Examples: []string{"palette rename skin flesh"},
	}
}

func (paletteRenameOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	i, err := entryArg(d, "entry", args.String("entry"))
	if err != nil {
		return err
	}
	name := args.String("name")
	if err := nameArg("name", name); err != nil {
		return err
	}
	if err := nameFree(d, "name", name, int(i)); err != nil {
		return err
	}
	return renameEntry(d, i, name)
}

// renameEntry gives entry i a name that no other entry has, also where the
// variants name it.
func renameEntry(d *doc.Doc, i doc.Index, name string) error {
	old := d.Palette.Entries[i].Name
	if old == name {
		return nil
	}
	for _, v := range doc.SortedKeys(d.Variants) {
		_, entry := d.Variants[v].Entries[old]
		if _, ramp := d.Variants[v].Ramps[name]; entry && ramp {
			return errs.New(errs.InUse, "variant %q overrides this entry and a ramp called %q, which can't share a name", v, name).
				WithHint("pick another name, or remove the variant first: variant rm %s", v).WithArg("name")
		}
	}
	d.Palette.Entries[i].Name = name
	for _, v := range d.Variants {
		if c, ok := v.Entries[old]; ok {
			delete(v.Entries, old)
			v.Entries[name] = c
		}
	}
	return nil
}

type paletteRmOp struct{}

func (paletteRmOp) Spec() Spec {
	return Spec{
		Name: "palette rm", Group: "palette", Mutates: true,
		Summary: "Remove a palette entry; pixels using it need --replace",
		Args: []ArgSpec{
			{Name: "entry", Kind: KindString, Required: true, Help: "entry key or name"},
			{Name: "replace", Kind: KindColor, Flag: true, Help: "repaint pixels using the entry with this palette color"},
		},
		Examples: []string{"palette rm k", "palette rm auto_ff0000 --replace red"},
	}
}

// Apply removes the entry. Entries after it move down one index, so every
// pixel on every cel and part is renumbered, whatever layer it is on and
// whether that layer is locked: the document would not be valid otherwise.
func (paletteRmOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	k, err := entryArg(d, "entry", args.String("entry"))
	if err != nil {
		return err
	}
	e := d.Palette.Entries[k]
	for _, name := range doc.SortedKeys(d.Ramps) {
		if slices.Contains(d.Ramps[name].Steps, k) {
			return errs.New(errs.InUse, "palette entry %q is a step of ramp %q", e.Name, name).
				WithHint("remove the ramp first: ramp rm %s", name).WithArg("entry")
		}
	}
	for _, name := range doc.SortedKeys(d.Variants) {
		if _, ok := d.Variants[name].Entries[e.Name]; ok {
			return errs.New(errs.InUse, "palette entry %q is overridden by variant %q", e.Name, name).
				WithHint("remove the variant first: variant rm %s", name).WithArg("entry")
		}
	}
	repl := doc.Transparent
	if args.Has("replace") {
		r, err := color.Resolve(d, args.String("replace"))
		if ee, ok := errors.AsType[*errs.Error](err); ok {
			ee.Arg = "replace"
		}
		switch {
		case err != nil:
			return err
		case !r.InPalette:
			return errs.New(errs.UnknownColor, "%s is not in the palette", args.String("replace")).
				WithHint("add it with palette add, or change this entry's color with palette set").WithArg("replace")
		case r.Index == k:
			return errs.New(errs.InvalidColor, "--replace is the entry being removed").
				WithHint("pick another color").WithArg("replace")
		}
		repl = r.Index
	} else if n := uses(d, k); n > 0 {
		px := "pixels"
		if n == 1 {
			px = "pixel"
		}
		return errs.New(errs.InUse, "palette entry %q is used by %d %s", e.Name, n, px).
			WithHint("repaint them with --replace <color>, or erase them first").WithArg("entry")
	}
	to := make([]doc.Index, d.Palette.Len())
	for i := range to {
		if to[i] = doc.Index(i); i > int(k) {
			to[i]--
		}
	}
	to[k] = to[repl]
	ctx.setPalette(slices.Delete(slices.Clone(d.Palette.Entries), int(k), int(k)+1), to)
	return nil
}

// setPalette replaces the palette with entries and renumbers everything that
// holds a palette index: the pixels of every cel and part, the ramps and
// [lint] allow_alpha. to[i] is what entry i becomes: its new index, or for an
// entry that goes, the one that takes over its pixels (transparent erases
// them). An entry that stays keeps its key. The caller sees to it that the
// steps of a ramp stay distinct. Locked layers are renumbered too: the
// document would not be valid otherwise.
func (c *Ctx) setPalette(entries []doc.Entry, to []doc.Index) {
	d := c.Doc
	old := d.Palette.Entries
	stays := func(v doc.Index) bool { return entries[to[v]].Key == old[v].Key }
	for _, ck := range d.CelKeys() {
		cel := d.Cels[ck]
		if cel.Linked {
			continue // shares the pixels of an unlinked cel, renumbered once there
		}
		for p, v := range cel.Pix {
			if to[v] != v || !stays(v) {
				c.SetAt(ck.Layer, ck.Frame, p%d.W, p/d.W, to[v])
			}
		}
	}
	for _, part := range d.Parts {
		for p, v := range part.Pix {
			part.Pix[p] = to[v]
		}
	}
	for _, r := range d.Ramps {
		for s, v := range r.Steps {
			r.Steps[s] = to[v]
		}
	}
	// A permission for see-through pixels goes along with them when the color
	// that takes them over is see-through too, or lint fix would snap them.
	var allow []doc.Index
	for _, v := range d.Lint.AllowAlpha {
		if n := to[v]; stays(v) || n != doc.Transparent && entries[n].Color.A < 255 {
			allow = append(allow, n)
		}
	}
	slices.Sort(allow)
	d.Lint.AllowAlpha = slices.Compact(allow)
	d.Palette.Entries = entries
}

// uses counts the pixels of unlinked cels and parts that use entry k.
func uses(d *doc.Doc, k doc.Index) int {
	n := 0
	count := func(pix []doc.Index) {
		for _, v := range pix {
			if v == k {
				n++
			}
		}
	}
	for _, c := range d.Cels {
		if !c.Linked {
			count(c.Pix)
		}
	}
	for _, p := range d.Parts {
		count(p.Pix)
	}
	return n
}

type rampAddOp struct{}

func (rampAddOp) Spec() Spec {
	return Spec{
		Name: "ramp add", Group: "palette", Summary: "Add a ramp: palette entries ordered dark to light", Mutates: true,
		Args: []ArgSpec{
			{Name: "name", Kind: KindString, Required: true, Help: "ramp name"},
			{Name: "step", Kind: KindString, Required: true, Repeat: true, Help: "entry key or name, darkest first"},
			{Name: "base", Kind: KindString, Flag: true, Help: "the step used by the bare ramp name and by name+1 (default: the middle step)"},
		},
		Examples: []string{"ramp add skin S s t", "ramp add skin S s t --base t"},
	}
}

func (rampAddOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	name := args.String("name")
	if err := nameArg("name", name); err != nil {
		return err
	}
	if _, ok := d.Ramps[name]; ok {
		return errs.New(errs.AlreadyExists, "ramp %q already exists", name).
			WithHint("pick another name, or remove it first: ramp rm %s", name).WithArg("name")
	}
	texts, _ := args["step"].([]string)
	steps := make([]doc.Index, len(texts))
	for i, t := range texts {
		s, err := entryArg(d, "step", t)
		if err != nil {
			return err
		}
		if slices.Contains(steps[:i], s) {
			return errs.New(errs.InvalidColor, "palette entry %q is given twice", d.Palette.Entries[s].Name).
				WithHint("each entry can be one step of a ramp").WithArg("step")
		}
		steps[i] = s
	}
	base := doc.DefaultBase(len(steps))
	if args.Has("base") {
		b, err := entryArg(d, "base", args.String("base"))
		if err != nil {
			return err
		}
		if base = slices.Index(steps, b); base < 0 {
			return errs.New(errs.InvalidColor, "base %q is not a step of the ramp", args.String("base")).
				WithHint("pick one of the steps").WithArg("base")
		}
	}
	d.Ramps[name] = doc.Ramp{Steps: steps, Base: base}
	light := func(s doc.Index) float64 { return color.ToLab(d.Palette.Entries[s].Color).L }
	order := slices.Clone(steps)
	slices.SortStableFunc(order, func(a, b doc.Index) int { return cmp.Compare(light(a), light(b)) })
	if !slices.Equal(order, steps) {
		ctx.Warn("the steps of ramp %s don't go from dark to light, so shade would light the wrong side; that order is %s", name,
			strings.Join(rampReport(d, doc.Ramp{Steps: order}).Steps, " "))
	}
	warnSameBase(ctx, name)
	return nil
}

// warnSameBase warns when another ramp has the base of the new ramp name. A
// color is shaded along one ramp, so only one of them counts for it.
func warnSameBase(ctx *Ctx, name string) {
	d := ctx.Doc
	r := d.Ramps[name]
	base := r.Steps[r.Base]
	var others []string
	for _, o := range doc.SortedKeys(d.Ramps) {
		if s := d.Ramps[o]; o != name && s.Steps[s.Base] == base {
			others = append(others, o)
		}
	}
	if len(others) == 0 {
		return
	}
	verb := "has"
	if len(others) > 1 {
		verb = "have"
	}
	ctx.Warn("%s %s the same base as %s, %s; shade and highlight use %s for that color, the first by name; to change that, ramp rm %s and add it again with another --base",
		strings.Join(others, " and "), verb, name, d.Palette.Entries[base].Name, d.RampPositions()[base].Name, name)
}

type rampRmOp struct{}

func (rampRmOp) Spec() Spec {
	return Spec{
		Name: "ramp rm", Group: "palette", Summary: "Remove a ramp; its palette entries stay", Mutates: true,
		Args: []ArgSpec{
			{Name: "name", Kind: KindString, Required: true, Help: "ramp name"},
		},
		Examples: []string{"ramp rm skin"},
	}
}

func (rampRmOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	name := args.String("name")
	if _, err := rampArg(d, "name", name); err != nil {
		return err
	}
	for _, v := range doc.SortedKeys(d.Variants) {
		if _, ok := d.Variants[v].Ramps[name]; ok {
			return errs.New(errs.InUse, "ramp %q is overridden by variant %q", name, v).
				WithHint("remove the variant first: variant rm %s", v).WithArg("name")
		}
	}
	delete(d.Ramps, name)
	return nil
}
