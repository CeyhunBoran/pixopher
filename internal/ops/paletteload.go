package ops

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/importer"
	"github.com/CeyhunBoran/pixopher/internal/lint"
	"github.com/CeyhunBoran/pixopher/palettes"
)

func init() { Default.Register(paletteLoadOp{}) }

// ReadFile reads the file at path that the argument arg names. Each front end
// has its own: mcp checks the path against its root.
type ReadFile func(path, arg string) ([]byte, error)

// fileArg is an op with an argument that may name a palette file.
type fileArg interface{ paletteArg() string }

// Inline replaces a palette file that c names with the list of its colors,
// so that the call says everything itself: it can be sent to a server that
// runs in another directory, and the history log doesn't depend on a file
// that may change. Whoever parses a command calls it, and an op never opens a
// file. Other calls are left alone.
func Inline(c *Call, read ReadFile) error {
	f, ok := c.Op.(fileArg)
	if !ok || !c.Args.Has(f.paletteArg()) {
		return nil
	}
	arg := f.paletteArg()
	path := c.Args.String(arg)
	if !importer.IsPaletteFile(path) {
		return nil
	}
	data, err := read(path, arg)
	if err != nil {
		return err
	}
	list, err := importer.ReadPalette(path, data)
	if err != nil {
		return withArg(err, arg)
	}
	c.Args[arg] = swatchText(list)
	c.Line = Format(c.Op.Spec(), c.Args)
	return nil
}

// swatchText is the form of a palette in a command line:
// #1a1c2c=ink,#5d275d.
func swatchText(list []importer.Swatch) string {
	parts := make([]string, len(list))
	for i, s := range list {
		if parts[i] = color.Hex(s.Color); s.Name != "" {
			parts[i] += "=" + s.Name
		}
	}
	return strings.Join(parts, ",")
}

// source is a palette to load: a built-in one, or a list of colors.
type source struct {
	builtin *doc.Doc // its palette and ramps, or nil
	list    []importer.Swatch
}

// paletteSource reads text: a list of #hex colors, each with an optional
// =name, or the name of a built-in palette. Colors that repeat an earlier one
// and fully transparent ones are left out.
func paletteSource(arg, text string) (source, error) {
	if !strings.HasPrefix(text, "#") {
		if importer.IsPaletteFile(text) {
			return source{}, errs.New(errs.Usage, "the palette file %q was not read", text).WithArg(arg)
		}
		pal, ok := palettes.Load(text)
		if !ok {
			if ext := filepath.Ext(text); ext != "" {
				return source{}, errs.New(errs.UnsupportedFormat, "can't read a palette from %q: unknown format %q", text, ext).
					WithHint("use a file ending in %s", importer.PaletteFormats).WithArg(arg)
			}
			return source{}, errs.New(errs.Usage, "no built-in palette %q", text).
				WithHint("use %s, a file ending in %s, or a list such as '#1a1c2c=ink,#b13e53'", strings.Join(palettes.Names(), ", "), importer.PaletteFormats).WithArg(arg)
		}
		return source{builtin: pal}, nil
	}
	var list []importer.Swatch
	seen := map[doc.RGBA]bool{}
	for part := range strings.SplitSeq(text, ",") {
		hex, name, named := strings.Cut(strings.TrimSpace(part), "=")
		c, err := hexArg(arg, hex)
		if err != nil {
			return source{}, err
		}
		if named {
			if err := nameArg(arg, name); err != nil {
				return source{}, err
			}
		}
		if c.A == 0 || seen[c] {
			continue
		}
		seen[c] = true
		list = append(list, importer.Swatch{Color: c, Name: name})
	}
	if len(list) == 0 {
		return source{}, errs.New(errs.Usage, "the palette has no visible color").WithArg(arg)
	}
	return source{list: list}, nil
}

// newPalette is the palette and ramps of a new document. A list of more
// colors than one-character keys can name starts the document at key width 2.
func (src source) newPalette(d *doc.Doc) error {
	if src.builtin != nil {
		d.Palette, d.Ramps = src.builtin.Palette, src.builtin.Ramps
		return nil
	}
	if len(src.list) > doc.MaxKeys(1) {
		d.Widen()
	}
	entries, _, err := loadEntries(d, src, nil)
	if err != nil {
		return err
	}
	d.Palette.Entries = entries
	nameNew(d)
	return nil
}

// nameNew names the entries that loadEntries left without a name after their
// color. The ramps must be settled by then: a generated name avoids theirs.
func nameNew(d *doc.Doc) {
	taken := takenNames(d)
	for i, e := range d.Palette.Entries {
		if e.Name == "" {
			d.Palette.Entries[i].Name = colorName(e.Color, taken)
		}
	}
}

// loadEntries is the palette a load gives d: the source's colors in its
// order, then the other entries of d that stay (keep). A color that d has
// already keeps its key, and its name when the source has none for it. A new
// one without a name in the source has an empty name (see nameNew). The
// source's names win over those of the other entries that stay, which get a
// number. It also returns to, which says what each entry of
// d becomes; one that goes becomes transparent.
func loadEntries(d *doc.Doc, src source, keep map[doc.Index]bool) (entries []doc.Entry, to []doc.Index, err error) {
	old := d.Palette.Entries
	swatches := src.list
	keys := map[string]string{} // the built-in's key of each name
	if src.builtin != nil {
		for _, e := range src.builtin.Palette.Entries[1:] {
			swatches = append(swatches, importer.Swatch{Color: e.Color, Name: e.Name})
			if k, ok := doc.KeyAt(e.Key, d.KeyWidth); ok {
				keys[e.Name] = k
			}
		}
	}
	// at[i] is the entry of d with the color of swatch i. Of two with one
	// color, the one that stays anyway is taken.
	at := make([]doc.Index, len(swatches))
	stays := make([]bool, len(old))
	for i, s := range swatches {
		for v := 1; v < len(old); v++ {
			if old[v].Color == s.Color && (at[i] == 0 || keep[doc.Index(v)] && !keep[at[i]]) {
				at[i] = doc.Index(v)
			}
		}
		stays[at[i]] = true
	}
	stays[0] = true
	for v := range keep {
		stays[v] = true
	}

	inSource := map[doc.Index]bool{}
	for _, v := range at {
		inSource[v] = true
	}
	count := len(swatches)
	taken := map[string]bool{} // names
	held := map[string]bool{}  // keys, by any entry of d
	var going []string         // keys of the entries that go
	for v := 1; v < len(old); v++ {
		held[old[v].Key] = true
		if !stays[v] {
			going = append(going, old[v].Key)
			continue
		}
		if !inSource[doc.Index(v)] {
			count++
		}
	}
	if count > doc.MaxKeys(d.KeyWidth) {
		e := errs.New(errs.PaletteFull, "the palette would have %d colors, and there are keys for %d", count, doc.MaxKeys(d.KeyWidth))
		if d.KeyWidth == 1 {
			e = e.WithHint("run palette widen first, which doubles every key (o becomes oo) and makes room for more, or load a smaller palette")
		}
		return nil, nil, e
	}

	to = make([]doc.Index, len(old))
	entries = append(entries, old[0])
	add := func(v doc.Index, name string) {
		to[v] = doc.Index(len(entries))
		e := old[v]
		e.Name = name
		entries = append(entries, e)
	}
	// Names go to the source's own first, then to its colors that d has, then
	// to the rest.
	names := make([]string, len(swatches))
	for i, s := range swatches {
		if s.Name != "" && !variantRamp(d, at[i], s.Name) {
			names[i] = freeName(s.Name, taken)
		}
	}
	for i := range swatches {
		if v := at[i]; v != 0 && names[i] == "" && !old[v].IsAuto() {
			names[i] = freeName(old[v].Name, taken)
		}
	}
	// The built-in's own keys are taken first, then the free ones in order. A
	// key of an entry that goes is only used when no other is left: a script
	// that still says r should fail, not draw in another color.
	own := make([]string, len(swatches))
	for i, s := range swatches {
		if k := keys[s.Name]; at[i] == 0 && k != "" && !held[k] {
			own[i], held[k] = k, true
		}
	}
	var free []string
	for k := range doc.AutoKeys(d.KeyWidth) {
		if len(free) == len(swatches) {
			break
		}
		if !held[k] {
			free = append(free, k)
		}
	}
	free = append(free, going...)
	for i, s := range swatches {
		if at[i] != 0 {
			add(at[i], names[i])
			continue
		}
		e := doc.Entry{Key: own[i], Name: names[i], Color: s.Color}
		if e.Key == "" {
			e.Key, free = free[0], free[1:] // count says there is one
		}
		entries = append(entries, e)
	}
	for v := 1; v < len(old); v++ {
		if stays[v] && !inSource[doc.Index(v)] {
			add(doc.Index(v), freeName(old[v].Name, taken))
		}
	}
	return entries, to, nil
}

// variantRamp reports whether a variant that recolors entry v also recolors a
// ramp called name. A variant can't hold one name twice, so the entry can't
// take it.
func variantRamp(d *doc.Doc, v doc.Index, name string) bool {
	return v != doc.Transparent && variantOf(d, func(vr doc.Variant) bool {
		_, entry := vr.Entries[d.Palette.Entries[v].Name]
		_, ramp := vr.Ramps[name]
		return entry && ramp
	}) != ""
}

type paletteLoadOp struct{}

func (paletteLoadOp) paletteArg() string { return "palette" }

func (paletteLoadOp) Spec() Spec {
	return Spec{
		Name: "palette load", Group: "palette", Mutates: true,
		Summary: "Replace the palette with another one; colors the drawing uses stay, unless --remap repaints them",
		Args: []ArgSpec{
			{Name: "palette", Kind: KindString, Required: true,
				Help: "a file ending in " + importer.PaletteFormats + ", a built-in palette (" + strings.Join(palettes.Names(), ", ") + "), or a list such as '#1a1c2c=ink,#b13e53'"},
			{Name: "remap", Kind: KindBool, Flag: true, Help: "repaint the drawing with the closest new colors, so that no old color is left"},
		},
		Examples: []string{"palette load pico-8.hex", "palette load pico-8.hex --remap", "palette load '#1a1c2c=ink,#b13e53,#ffcd75=gold'", "palette load default"},
	}
}

// Apply gives the document the palette's colors, in its order. What stays
// besides them depends on --remap:
//
//   - without it, every entry that a pixel uses or a variant recolors, so the
//     drawing looks the same. A ramp stays when all its steps do.
//   - with it, nothing. A pixel goes to the closest new color, and a ramp the
//     drawing uses goes along when its steps are still different colors from
//     dark to light.
func (paletteLoadOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	src, err := paletteSource("palette", args.String("palette"))
	if err != nil {
		return err
	}
	remap := args.Bool("remap")
	used, keep := usedEntries(d), map[doc.Index]bool{}
	if !remap {
		keep = used
	}
	entries, to, err := loadEntries(d, src, keep)
	if err != nil {
		return withArg(err, "palette")
	}
	old := d.Palette.Entries
	if remap {
		for v := 1; v < len(old); v++ {
			if to[v] == doc.Transparent {
				to[v] = closest(old[v].Color, entries)
			}
		}
	}
	var lost []string // ramps the drawing uses that go
	for _, name := range doc.SortedKeys(d.Ramps) {
		if rampSurvives(d.Ramps[name], used, old, entries, to) {
			continue
		}
		if v := variantOf(d, func(v doc.Variant) bool { _, ok := v.Ramps[name]; return ok }); v != "" {
			return errs.New(errs.InUse, "ramp %q would go, and variant %q recolors it", name, v).
				WithHint("remove the variant first (variant rm %s), or load without --remap", v).WithArg("remap")
		}
		if slices.ContainsFunc(d.Ramps[name].Steps, func(s doc.Index) bool { return used[s] }) {
			lost = append(lost, name)
		}
		delete(d.Ramps, name)
	}
	for i := 1; i < len(old); i++ {
		name := old[i].Name
		if entries[to[i]].Key == old[i].Key {
			continue
		}
		if v := variantOf(d, func(v doc.Variant) bool { _, ok := v.Entries[name]; return ok }); v != "" {
			return errs.New(errs.InUse, "palette entry %q would go, and variant %q recolors it", name, v).
				WithHint("remove the variant first (variant rm %s), or load without --remap", v).WithArg("remap")
		}
	}
	ctx.setPalette(entries, to)
	if src.builtin != nil {
		addRamps(d, src.builtin)
	}
	nameNew(d)
	renamed := map[string]string{}
	for i := 1; i < len(old); i++ {
		renamed[old[i].Name] = d.Palette.Entries[to[i]].Name
	}
	for name, v := range d.Variants {
		entries := make(map[string]doc.RGBA, len(v.Entries))
		for e, c := range v.Entries {
			entries[renamed[e]] = c
		}
		if v.Entries != nil {
			v.Entries = entries
			d.Variants[name] = v
		}
	}
	if merged := mergedColors(d, used, old, to); merged != "" {
		ctx.Warn("colors that became one: %s", merged)
	}
	// A built-in palette may have brought a ramp of the same name.
	lost = slices.DeleteFunc(lost, func(name string) bool { _, ok := d.Ramps[name]; return ok })
	if len(lost) > 0 {
		ctx.Warn("ramps that are gone though the drawing uses their colors: %s; make new ones with ramp add", strings.Join(lost, ", "))
	}
	return nil
}

// mergedColors lists the entries of old in use that share an entry of d now,
// such as "wood and wood_light -> brown; ...".
func mergedColors(d *doc.Doc, used map[doc.Index]bool, old []doc.Entry, to []doc.Index) string {
	from := make([][]string, d.Palette.Len())
	for i := 1; i < len(old); i++ {
		if used[doc.Index(i)] {
			from[to[i]] = append(from[to[i]], old[i].Name)
		}
	}
	var out []string
	for i, names := range from {
		if len(names) > 1 {
			out = append(out, strings.Join(names, " and ")+" -> "+d.Palette.Entries[i].Name)
		}
	}
	return strings.Join(out, "; ")
}

// usedEntries are the entries that a pixel of any cel or part uses or a
// variant recolors, by name or in a ramp.
func usedEntries(d *doc.Doc) map[doc.Index]bool {
	used := map[doc.Index]bool{}
	unused := lint.Unused(d)
	for i := 1; i < d.Palette.Len(); i++ {
		if _, ok := slices.BinarySearch(unused, doc.Index(i)); !ok {
			used[doc.Index(i)] = true
		}
	}
	for _, v := range d.Variants {
		for name := range v.Entries {
			if i, ok := d.Palette.ByName(name); ok {
				used[i] = true
			}
		}
		for name := range v.Ramps {
			for _, s := range d.Ramps[name].Steps {
				used[s] = true
			}
		}
	}
	return used
}

// variantOf returns the first variant, by name, that has reports true for.
func variantOf(d *doc.Doc, has func(doc.Variant) bool) string {
	for _, name := range doc.SortedKeys(d.Variants) {
		if has(d.Variants[name]) {
			return name
		}
	}
	return ""
}

// closest returns the index of the entry that looks most like c. Alpha counts
// too, so that a solid color doesn't become a see-through one.
func closest(c doc.RGBA, entries []doc.Entry) doc.Index {
	best, at := 0.0, doc.Transparent
	for i := 1; i < len(entries); i++ {
		e := entries[i].Color
		diff := color.DeltaE(c, e) + 100*float64(max(c.A, e.A)-min(c.A, e.A))/255
		if at == doc.Transparent || diff < best {
			best, at = diff, doc.Index(i)
		}
	}
	return at
}

// rampSurvives reports whether the steps of r are still a ramp once each of
// the old entries has become to: no step is gone, no two are one color, and a
// step that moved to another color doesn't break the order from dark to light.
// A ramp that nothing uses only survives as it is: a ramp called blue in a
// palette of greens would mislead.
func rampSurvives(r doc.Ramp, used map[doc.Index]bool, old, entries []doc.Entry, to []doc.Index) bool {
	moved := func(s doc.Index) bool { return entries[to[s]].Key != old[s].Key }
	light := func(s doc.Index) float64 { return color.ToLab(entries[to[s]].Color).L }
	if slices.ContainsFunc(r.Steps, moved) && !slices.ContainsFunc(r.Steps, func(s doc.Index) bool { return used[s] }) {
		return false
	}
	seen := map[doc.Index]bool{}
	for i, s := range r.Steps {
		if to[s] == doc.Transparent || seen[to[s]] {
			return false
		}
		seen[to[s]] = true
		if i > 0 {
			if prev := r.Steps[i-1]; (moved(s) || moved(prev)) && light(s) < light(prev) {
				return false
			}
		}
	}
	return true
}

// addRamps adds the ramps of a built-in palette whose name is free. Its
// colors are all in the palette of d by now.
func addRamps(d *doc.Doc, pal *doc.Doc) {
	for name, r := range pal.Ramps {
		if _, ok := d.Ramps[name]; ok {
			continue
		}
		steps := make([]doc.Index, len(r.Steps))
		for i, s := range r.Steps {
			steps[i], _ = d.Palette.ByColor(pal.Palette.Entries[s].Color)
		}
		d.Ramps[name] = doc.Ramp{Steps: steps, Base: r.Base}
	}
}
