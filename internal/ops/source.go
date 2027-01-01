package ops

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// What ops take from another document: parts and colors
// (docs/drawing.md#parts-of-another-document-done).

func init() { Default.Register(paletteSyncOp{}) }

var addColorsArg = ArgSpec{Name: "add-colors", Kind: KindBool, Flag: true,
	Help: "for a part of another document: add the colors that the palette has no match for, instead of taking the closest"}

// cutSource splits house.pxo:door into the file and the part. ok is false for
// the name of a part of the document itself.
func cutSource(text string) (path, part string, ok bool) {
	i := strings.LastIndex(text, Ext+":")
	if i < 0 {
		return "", "", false
	}
	i += len(Ext)
	return text[:i], text[i+1:], true
}

// source is Inline for an argument that names another document. The file
// is read here, once, and what the op needs of it becomes the call's payload:
// a small document with the palette, the ramps and the parts.
func (in *Inliner) source(c *Call) (done bool, err error) {
	if c.Op == nil {
		return false, nil
	}
	for _, a := range c.Op.Spec().Args {
		var path, part, text string
		switch v := c.Args[a.Name].(type) {
		case string:
			var other bool
			if path, part, other = cutSource(v); a.Source != SourcePart || !other {
				continue
			}
			text = v
		case *File:
			if a.Source == SourceNone {
				continue
			}
			path, text = v.Path, v.Path
			if !strings.HasSuffix(path, Ext) {
				return true, errs.New(errs.UnsupportedFormat, "%q is not a document", path).
					WithHint("use a file ending in %s", Ext).WithArg(a.Name)
			}
		default:
			continue
		}
		d, err := in.document(path, a.Name)
		if err != nil {
			return true, err
		}
		keep := func(string) bool { return a.Source == SourceParts }
		if a.Source == SourcePart {
			if _, err := partArg(d, a.Name, part); err != nil {
				return true, inSource(path, err)
			}
			keep = func(name string) bool { return name == part }
		}
		data, err := pxofile.Serialize(extract(d, keep))
		if err != nil {
			return true, err
		}
		c.Args[a.Name] = &File{Path: text, Data: data}
		c.Line = Format(c.Op.Spec(), c.Args) // without the folder
		return true, nil
	}
	return false, nil
}

// document is the document at path, which must not be changed.
func (in *Inliner) document(path, arg string) (*doc.Doc, error) {
	if d := in.docs[path]; d != nil {
		return d, nil
	}
	data, err := in.read(path, arg)
	if err != nil {
		return nil, err
	}
	d, err := pxofile.Parse(data)
	if err != nil {
		return nil, withArg(inSource(path, err), arg)
	}
	in.docs[path] = d
	return d, nil
}

// inSource says in err which file it is about.
func inSource(path string, err error) error {
	e, ok := errors.AsType[*errs.Error](err)
	if !ok {
		return err
	}
	out := *e
	out.Message = path + ": " + e.Message
	return &out
}

// extract is a document with the palette and ramps of d, and those of its
// parts that keep wants, with their data.
func extract(d *doc.Doc, keep func(part string) bool) *doc.Doc {
	out, _ := doc.New(1, 1)
	out.KeyWidth, out.Palette, out.Ramps = d.KeyWidth, d.Palette, d.Ramps
	for name, p := range d.Parts {
		if !keep(name) {
			continue
		}
		p.From = ""
		out.Parts[name] = p
		for on, vs := range d.Data {
			if onPart(on, name) {
				out.Data[on] = vs
			}
		}
	}
	return out
}

// source is the document that the argument called name holds.
func (a Args) source(name string) (d *doc.Doc, f *File, err error) {
	if f, err = a.File(name); err != nil {
		return nil, nil, err
	}
	if d, err = pxofile.Parse(f.Data); err != nil {
		return nil, nil, withArg(err, name)
	}
	return d, f, nil
}

// otherPart is the part of another document that the argument part names, in
// the colors of ctx's document. from is its doc.Part.From.
func otherPart(ctx *Ctx, args Args) (p doc.Part, src *doc.Doc, from, name string, err error) {
	src, f, err := args.source("part")
	if err != nil {
		return p, nil, "", "", err
	}
	path, name, _ := cutSource(f.Path)
	if p, err = partArg(src, "part", name); err != nil {
		return p, nil, "", "", err
	}
	file := filepath.Base(path)
	parts := map[string]doc.Part{name: p}
	if err := adopt(ctx, src, file, parts, args.Bool("add-colors")); err != nil {
		return p, nil, "", "", withArg(err, "part")
	}
	return parts[name], src, doc.PartFrom(file, name), name, nil
}

// stampPart is the part that stamp pastes.
func stampPart(ctx *Ctx, args Args) (doc.Part, error) {
	text, own := args["part"].(string)
	if own {
		if _, _, other := cutSource(text); !other {
			if args.Bool("add-colors") {
				return doc.Part{}, errs.New(errs.Usage, "--add-colors needs a part of another document").
					WithHint("%q is this document's own, so its colors are in the palette; the other form is house.pxo:%s", text, text).WithArg("add-colors")
			}
			return partArg(ctx.Doc, "part", text)
		}
	}
	p, _, _, _, err := otherPart(ctx, args)
	return p, err
}

// adopt turns the pixels of parts, which are of the document src called file,
// into colors of ctx's document. A color goes to the entry of the same name,
// else to the same step of the ramp of the same name, else to an equal color.
// Any other is added (add) or becomes the closest one. It warns about the
// colors that are not what they were.
func adopt(ctx *Ctx, src *doc.Doc, file string, parts map[string]doc.Part, add bool) error {
	d := ctx.Doc
	old := src.Palette.Entries
	used := map[doc.Index]bool{}
	for _, p := range parts {
		for _, v := range p.Pix {
			used[v] = true
		}
	}
	delete(used, doc.Transparent)
	to := make([]doc.Index, len(old))
	var other, left []doc.Index // matched in another color, and not matched
	for _, v := range slices.Sorted(maps.Keys(used)) {
		i, ok := counterpart(src, d, v)
		if ok {
			if d.Palette.Entries[i].Color != old[v].Color {
				other = append(other, v)
			}
		} else if i, ok = d.Palette.ByColor(old[v].Color); !ok {
			if old[v].Color.A != 0 { // a fully clear color becomes transparent
				left = append(left, v)
			}
			continue
		}
		to[v] = i
	}
	switch {
	case len(left) == 0:
	case add:
		for _, v := range left {
			e, err := newEntry(d, old[v])
			if err != nil {
				return err
			}
			to[v] = doc.Index(d.Palette.Len())
			d.Palette.Entries = append(d.Palette.Entries, e)
		}
	case d.Palette.Len() == 1:
		return errs.New(errs.UnknownColor, "the palette is empty, so it has no color for %q", old[left[0]].Name).
			WithHint("--add-colors adds the colors of %s", file)
	default:
		m := newMatcher(d.Palette.Entries)
		for _, name := range doc.SortedKeys(src.Ramps) {
			// The shades of one ramp are matched together, to stay apart.
			steps := slices.DeleteFunc(drawnSteps(src.Ramps[name], used), func(s doc.Index) bool { return old[s].Color.A == 0 })
			if slices.ContainsFunc(steps, func(s doc.Index) bool { return to[s] == doc.Transparent }) {
				m.matchRamp(steps, m.goals(), rampApart, old, to)
			}
		}
		for _, v := range left {
			if to[v] == doc.Transparent {
				to[v] = m.closest(old[v].Color)
			}
		}
	}
	for name, p := range parts {
		pix := make([]doc.Index, len(p.Pix))
		for i, v := range p.Pix {
			pix[i] = to[v]
		}
		p.Pix, p.Anchors = pix, maps.Clone(p.Anchors)
		parts[name] = p
	}

	pairs := func(vs []doc.Index) string {
		const most = 4
		var out []string
		for i, v := range vs {
			if i == most {
				out = append(out, fmt.Sprintf("and %d more", len(vs)-most))
				break
			}
			e, now := old[v], d.Palette.Entries[to[v]]
			out = append(out, fmt.Sprintf("%s %s -> %s %s", e.Name, color.Hex(e.Color), now.Name, color.Hex(now.Color)))
		}
		return strings.Join(out, ", ")
	}
	if len(other) > 0 {
		ctx.warnOnce("colors of %s that have the same name or ramp step here, but look different: %s", file, pairs(other))
	}
	if len(left) > 0 && !add {
		ctx.warnOnce("colors of %s without a match here became the closest: %s; --add-colors adds them instead", file, pairs(left))
	}
	return nil
}

// warnOnce is Warn for a warning that a step would repeat for every stamp.
func (c *Ctx) warnOnce(format string, a ...any) {
	if s := fmt.Sprintf(format, a...); !slices.Contains(c.notes, s) {
		c.notes = append(c.notes, s)
	}
}

// counterpart finds entry v of the document a in b: the entry of that name, or
// the same step of the ramp of the same name. In a ramp of another length it
// is the step as far from the base. A name that was made for a raw color says
// nothing.
func counterpart(a, b *doc.Doc, v doc.Index) (doc.Index, bool) {
	if e := a.Palette.Entries[v]; !e.IsAuto() {
		if i, ok := b.Palette.ByName(e.Name); ok {
			return i, true
		}
	}
	for _, name := range doc.SortedKeys(a.Ramps) {
		r := a.Ramps[name]
		i := slices.Index(r.Steps, v)
		same, ok := b.Ramps[name]
		if i < 0 || !ok {
			continue
		}
		if len(same.Steps) != len(r.Steps) {
			i += same.Base - r.Base
		}
		if i >= 0 && i < len(same.Steps) {
			return same.Steps[i], true
		}
	}
	return 0, false
}

// newEntry is the entry that e, of another document, becomes in d, which has no entry of that
// name: with its key when that is free.
func newEntry(d *doc.Doc, e doc.Entry) (doc.Entry, error) {
	out, err := d.Palette.AutoEntry(e.Color, d.KeyWidth)
	if err != nil {
		return doc.Entry{}, err
	}
	if !e.IsAuto() {
		out.Name = e.Name
	}
	if k, ok := doc.KeyAt(e.Key, d.KeyWidth); ok {
		if _, taken := d.Palette.ByKey(k); !taken {
			out.Key = k
		}
	}
	return out, nil
}

// putPart stores p, a part of src called from there, as the part called name,
// with the data that src has on it. It replaces the part and its data, and
// returns what goes that src doesn't have.
func putPart(d, src *doc.Doc, p doc.Part, from, name string) (gone []string) {
	old := d.Parts[name]
	d.Parts[name] = p
	data := map[string]map[string]any{}
	for on, vs := range src.Data {
		if onPart(on, from) {
			data[doc.DataOn(doc.DataPart, name)+strings.TrimPrefix(on, doc.DataOn(doc.DataPart, from))] = maps.Clone(vs)
		}
	}
	for _, a := range doc.SortedKeys(old.Anchors) {
		if _, ok := p.Anchors[a]; !ok {
			gone = append(gone, "anchor "+a)
		}
	}
	for _, on := range doc.SortedKeys(d.Data) {
		if !onPart(on, name) {
			continue
		}
		for _, k := range doc.SortedKeys(d.Data[on]) {
			if _, ok := data[on][k]; !ok {
				gone = append(gone, fmt.Sprintf("%s on %s", k, on))
			}
		}
		delete(d.Data, on)
	}
	maps.Copy(d.Data, data)
	return gone
}

func warnGone(ctx *Ctx, file, name string, gone []string) {
	if len(gone) > 0 {
		ctx.Warn("part %q lost what it doesn't have in %s: %s", name, file, strings.Join(gone, ", "))
	}
}

type partImportOp struct{}

func (partImportOp) Spec() Spec {
	return Spec{
		Name: "part import", Group: "parts", Mutates: true,
		Summary: "Copy a part of another document into this one, with its anchors and data",
		Args: []ArgSpec{
			{Name: "part", Kind: KindString, Required: true, Source: SourcePart, Help: "the other document and the part in it, as house.pxo:door"},
			{Name: "name", Kind: KindString, Flag: true, Help: "name of the copy; default: the same name"},
			{Name: "replace", Kind: KindBool, Flag: true, Help: "take the place of a part that has the name already, with its anchors and data"},
			addColorsArg,
		},
		Examples: []string{"part import house.pxo:door", "part import ../shared/house.pxo:door --name gate", "part import house.pxo:door --replace"},
	}
}

func (partImportOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	if text, ok := args["part"].(string); ok {
		if _, _, other := cutSource(text); !other {
			return errs.New(errs.Usage, "%q doesn't name a part of another document", text).
				WithHint("write the file, a colon and the part: house.pxo:door").WithArg("part")
		}
	}
	p, src, from, part, err := otherPart(ctx, args)
	if err != nil {
		return err
	}
	name := part
	if args.Has("name") {
		name = args.String("name")
		if err := nameArg("name", name); err != nil {
			return err
		}
	}
	if _, taken := d.Parts[name]; taken && !args.Bool("replace") {
		return errs.New(errs.AlreadyExists, "part %q already exists", name).
			WithHint("take its place with --replace, or pick another name with --name").WithArg("part")
	}
	file, _, ok := doc.CutFrom(from)
	if !ok {
		return errs.New(errs.Usage, "the file name of %q can't be stored", from).
			WithHint("rename the file: its name may have no control characters or backslashes").WithArg("part")
	}
	p.From = from
	warnGone(ctx, file, name, putPart(d, src, p, part, name))
	return nil
}

type partSyncOp struct{}

func (partSyncOp) Spec() Spec {
	return Spec{
		Name: "part sync", Group: "parts", Mutates: true,
		Summary: "Copy the parts again that part import took from a document; pixels stamped before stay",
		Args: []ArgSpec{
			{Name: "source", Kind: KindFile, Required: true, Source: SourceParts, Help: "the document they are from; its file name counts, not its folder"},
			addColorsArg,
		},
		Examples: []string{"part sync house.pxo"},
	}
}

func (partSyncOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	src, f, err := args.source("source")
	if err != nil {
		return err
	}
	file := filepath.Base(f.Path)
	parts := map[string]doc.Part{} // by their name here
	var missing []string
	for _, name := range doc.SortedKeys(d.Parts) {
		from, part, _ := doc.CutFrom(d.Parts[name].From)
		if from != file {
			continue
		}
		if p, ok := src.Parts[part]; ok {
			p.From = d.Parts[name].From
			parts[name] = p
		} else {
			missing = append(missing, name)
		}
	}
	if len(parts) == 0 && len(missing) == 0 {
		ctx.Warn("no part here is from %s, so nothing changed; part list says where parts are from", file)
		return nil
	}
	if err := adopt(ctx, src, file, parts, args.Bool("add-colors")); err != nil {
		return withArg(err, "source")
	}
	for _, name := range doc.SortedKeys(parts) {
		_, part, _ := doc.CutFrom(parts[name].From)
		warnGone(ctx, file, name, putPart(d, src, parts[name], part, name))
	}
	if len(missing) > 0 {
		ctx.Warn("parts that are no longer in %s and stay as they are: %s", file, strings.Join(missing, ", "))
	}
	return nil
}

type paletteSyncOp struct{}

func (paletteSyncOp) Spec() Spec {
	return Spec{
		Name: "palette sync", Group: "palette", Mutates: true,
		Summary: "Take over the colors of another document, by name or ramp step",
		Args: []ArgSpec{
			{Name: "source", Kind: KindFile, Required: true, Source: SourcePalette, Help: "the document with the shared colors"},
		},
		Examples: []string{"palette sync style.pxo"},
	}
}

// Apply gives every entry the color of its counterpart in the other document.
// Nothing is added, removed or renamed, and variants keep their colors.
func (paletteSyncOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	src, f, err := args.source("source")
	if err != nil {
		return err
	}
	file := filepath.Base(f.Path)
	taken := map[doc.Index]bool{}
	for v := 1; v < d.Palette.Len(); v++ {
		if i, ok := counterpart(d, src, doc.Index(v)); ok {
			d.Palette.Entries[v].Color = src.Palette.Entries[i].Color
			taken[i] = true
		}
	}
	if len(taken) == 0 {
		ctx.Warn("no color here has the name or ramp step of one in %s, so nothing changed", file)
		return nil
	}
	var left []string
	for i, e := range src.Palette.Entries[1:] {
		if !taken[doc.Index(i+1)] {
			left = append(left, e.Name)
		}
	}
	if len(left) > 0 {
		ctx.Warn("%s of %s without a match here: %s", plural(len(left), "color"), file, strings.Join(left, ", "))
	}
	return nil
}
