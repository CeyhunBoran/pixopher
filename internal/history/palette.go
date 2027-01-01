package history

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// Palette-aware undo. Palette entries are matched by key, not index:
// a step only checks and restores the entries it changed, and pixel indices
// are carried from the palette they were written against to the document's
// palette through keys.

// keyIndex maps the keys of a palette to their indices.
func keyIndex(es []doc.Entry) map[string]doc.Index {
	m := make(map[string]doc.Index, len(es))
	for i, e := range es {
		m[e.Key] = doc.Index(i)
	}
	return m
}

// translator carries palette indices from one palette to another through
// keys.
type translator struct {
	from  []doc.Entry
	to    map[string]doc.Index
	width int  // key width of the target palette
	same  bool // the palettes are equal, so indices carry over as they are
}

func newTranslator(from, to []doc.Entry) translator {
	pal := doc.Palette{Entries: to}
	return translator{from: from, to: keyIndex(to), width: pal.Width(), same: slices.Equal(from, to)}
}

// identity is a translator that keeps every index.
var identity = translator{same: true}

// index returns the index in the target palette of the entry v is in the
// source palette, and false when the target has no entry with its key.
func (tr translator) index(v doc.Index) (doc.Index, bool) {
	if tr.same || v == doc.Transparent {
		return v, true
	}
	if int(v) >= len(tr.from) {
		return 0, false
	}
	k, ok := doc.KeyAt(tr.from[v].Key, tr.width) // the palette may have been widened in between
	if !ok {
		return 0, false
	}
	i, ok := tr.to[k]
	return i, ok
}

// entry returns the entry with key k in es.
func entry(es []doc.Entry, k string) (doc.Entry, bool) {
	i := slices.IndexFunc(es, func(e doc.Entry) bool { return e.Key == k })
	if i < 0 {
		return doc.Entry{}, false
	}
	return es[i], true
}

// sameEntry reports whether a and b hold the same entry for key k, or both
// have none.
func sameEntry(a, b []doc.Entry, k string) bool {
	ea, oka := entry(a, k)
	eb, okb := entry(b, k)
	return oka == okb && ea == eb
}

// touchedKeys returns the keys whose entry differs between palettes a and b
// (added, removed, renamed or recolored): a's order first, then the keys
// only b has, in b's order. reordered reports whether the keys both have
// appear in a different order.
func touchedKeys(a, b []doc.Entry) (keys []string, reordered bool) {
	ai, bi := keyIndex(a), keyIndex(b)
	var sa, sb []string
	for _, e := range a {
		j, ok := bi[e.Key]
		if !ok || b[j] != e {
			keys = append(keys, e.Key)
		}
		if ok {
			sa = append(sa, e.Key)
		}
	}
	for _, e := range b {
		if _, ok := ai[e.Key]; ok {
			sb = append(sb, e.Key)
		} else {
			keys = append(keys, e.Key)
		}
	}
	return keys, !slices.Equal(sa, sb)
}

// mergePalette applies a step's palette change to cur, key by key: each
// touched key takes its entry in to, or is removed when to has none. An
// entry cur lacks is inserted after the closest entry before it in to that
// cur has, so undoing and redoing an addition puts it back where it was.
// Entries the step didn't touch keep their order.
func mergePalette(cur, to []doc.Entry, touched []string) []doc.Entry {
	out := slices.Clone(cur)
	ti := keyIndex(to)
	for _, k := range touched {
		if _, ok := ti[k]; !ok {
			out = slices.DeleteFunc(out, func(e doc.Entry) bool { return e.Key == k })
		}
	}
	for i, e := range to {
		if !slices.Contains(touched, e.Key) {
			continue
		}
		if j := slices.IndexFunc(out, func(x doc.Entry) bool { return x.Key == e.Key }); j >= 0 {
			out[j] = e
			continue
		}
		at := 1 // after transparent
		for _, prev := range slices.Backward(to[:i]) {
			if j := slices.IndexFunc(out, func(x doc.Entry) bool { return x.Key == prev.Key }); j >= 0 {
				at = j + 1
				break
			}
		}
		out = slices.Insert(out, at, e)
	}
	return out
}

// reorderPalette is mergePalette for a step that reorders entries, as palette
// load does: the result has the order of to. A touched key takes its entry in
// to, any other keeps the one it has in cur, or stays away when it was removed
// since. The entries only cur has were added since and follow at the end.
func reorderPalette(cur, to []doc.Entry, touched []string) []doc.Entry {
	out := make([]doc.Entry, 0, len(cur))
	for _, e := range to {
		if !slices.Contains(touched, e.Key) {
			var ok bool
			if e, ok = entry(cur, e.Key); !ok {
				continue
			}
		}
		out = append(out, e)
	}
	ti := keyIndex(to)
	for _, e := range cur {
		if _, ok := ti[e.Key]; !ok && !slices.Contains(touched, e.Key) {
			out = append(out, e)
		}
	}
	return out
}

// sameOrder reports whether the keys that a and b share come in one order.
func sameOrder(a, b []doc.Entry) bool {
	_, reordered := touchedKeys(a, b)
	return !reordered
}

// The header beyond the palette is compared and restored in items, so that a
// later change to one doesn't stand in the way of another: a tag added after a
// palette load that dropped a ramp. Each ramp, part and variant is an item of
// its own, and so is the data on each thing, and so are the two halves of the lint settings. The rest is one,
// because layers, frames and what lies on them depend on each other.
const (
	itemRamp    = "ramp "
	itemPart    = "part "
	itemVariant = "variant "
	itemData    = "data on "
	itemAllow   = "the lint setting allow_alpha"
	itemLint    = "the lint settings"
	itemOther   = "the document header (layers, frames, regions, ...)"
)

// headerItems returns the text of every item of d's header, without the view
// settings. Palette entries are named by key, so the text doesn't change when
// they move.
func headerItems(d *doc.Doc) (map[string]string, error) {
	keysOf := func(at []doc.Index) []string {
		out := make([]string, len(at))
		for i, v := range at {
			out[i] = d.Palette.Entries[v].Key
		}
		return out
	}
	items := map[string]string{}
	for name, r := range d.Ramps {
		items[itemRamp+name] = fmt.Sprint(r.Base, keysOf(r.Steps))
	}
	for name, p := range d.Parts {
		items[itemPart+name] = fmt.Sprint(p.W, p.H, keysOf(p.Pix), p.Anchors, p.From)
	}
	for name, v := range d.Variants {
		items[itemVariant+name] = fmt.Sprint(v.Ramps, v.Entries) // fmt sorts maps
	}
	for on, vs := range d.Data {
		items[itemData+on] = fmt.Sprintf("%#v", vs) // tells 24 from "24"
	}
	allow := keysOf(d.Lint.AllowAlpha)
	slices.Sort(allow)
	items[itemAllow] = fmt.Sprint(allow)
	l := d.Lint
	l.AllowAlpha = nil
	items[itemLint] = fmt.Sprintf("%+v", l)

	h := d.WithoutView()
	h.Ramps, h.Parts, h.Variants, h.Data, h.Lint = nil, nil, nil, nil, doc.LintConfig{}
	other, err := pxofile.HeaderRest(h)
	items[itemOther] = other
	return items, err
}

// differ returns the names of the items that a and b don't share, sorted.
func differ(a, b map[string]string) []string {
	var out []string
	for name, text := range a {
		if other, ok := b[name]; !ok || other != text {
			out = append(out, name)
		}
	}
	for name := range b {
		if _, ok := a[name]; !ok {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// headerPlan is how a step with a meta delta checks and restores the header.
type headerPlan struct {
	want, to *doc.Doc // what the document holds if nothing changed since, and what the step restores

	// whole compares and restores the whole header, indices as they are: for
	// key width changes, and for a reordering step that gave a key to another
	// color, where keys can't match entries up.
	whole     bool
	touched   []string // palette keys the step changes
	reordered bool     // the step changes the order of the palette
	items     []string // the items beyond the palette it changes
	wantItems map[string]string
}

// changes reports whether the step changes the item called name.
func (p *headerPlan) changes(name string) bool { return slices.Contains(p.items, name) }

func planHeader(want, to, cur *doc.Doc) (*headerPlan, error) {
	// A step from before the document was widened is compared and restored
	// as if it had been made with the doubled keys.
	if want.KeyWidth == 1 && to.KeyWidth == 1 && cur.KeyWidth == 2 {
		want, to = want.Header(), to.Header()
		want.Widen()
		to.Widen()
	}
	p := &headerPlan{want: want, to: to}
	p.touched, p.reordered = touchedKeys(want.Palette.Entries, to.Palette.Entries)
	if want.KeyWidth != to.KeyWidth || cur.KeyWidth != want.KeyWidth ||
		p.reordered && slices.ContainsFunc(p.touched, func(k string) bool {
			w, inWant := entry(want.Palette.Entries, k)
			t, inTo := entry(to.Palette.Entries, k)
			return inWant && inTo && w.Color != t.Color
		}) {
		p.whole = true
		return p, nil
	}
	var err error
	if p.wantItems, err = headerItems(want); err != nil {
		return nil, err
	}
	t, err := headerItems(to)
	if err != nil {
		return nil, err
	}
	p.items = differ(p.wantItems, t)
	return p, nil
}

// changedItems returns the items the step changes that are no longer in cur
// what the step left.
func (p *headerPlan) changedItems(cur *doc.Doc) ([]string, error) {
	c, err := headerItems(cur)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(differ(p.wantItems, c), func(name string) bool { return !p.changes(name) }), nil
}

// changedKeys returns the touched keys whose entry in cur is no longer the
// one the step left.
func (p *headerPlan) changedKeys(cur []doc.Entry) []string {
	var out []string
	for _, k := range p.touched {
		if !sameEntry(cur, p.want.Palette.Entries, k) {
			out = append(out, k)
		}
	}
	return out
}

// palette is the palette the step leaves when it is applied to cur. The order
// goes back only while it is the one the step left: another load since has set
// its own, and an order is nothing to refuse over.
func (p *headerPlan) palette(cur []doc.Entry) []doc.Entry {
	if p.reordered && sameOrder(cur, p.want.Palette.Entries) {
		return reorderPalette(cur, p.to.Palette.Entries, p.touched)
	}
	return mergePalette(cur, p.to.Palette.Entries, p.touched)
}

// reusedKeys returns the keys that the step, with the script lines ops, gave to
// another color. A key that palette set recolored isn't one: what is drawn with
// it follows the color, also back.
func (p *headerPlan) reusedKeys(ops []string) []string {
	has := func(starts ...string) bool {
		return slices.ContainsFunc(ops, func(op string) bool {
			return slices.ContainsFunc(starts, func(s string) bool { return strings.HasPrefix(op, s) })
		})
	}
	// A key gets another color in place, or by going and coming back. When the
	// step has lines for both, the key counts as reused, which is the safe side.
	if has("palette set ", "recolor --variant") &&
		!has("palette load ", "palette rm ", "palette tidy", "lint fix", "restore ") {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(p.touched), func(k string) bool {
		w, inWant := entry(p.want.Palette.Entries, k)
		t, inTo := entry(p.to.Palette.Entries, k)
		return !inWant || !inTo || w.Color == t.Color
	})
}

// dependents returns the ramps, the parts and the lint setting that were made
// or changed since the step and use one of keys: undoing it would change their
// colors.
func (p *headerPlan) dependents(cur *doc.Doc, keys []string) ([]string, error) {
	was, err := headerItems(p.want)
	if err != nil {
		return nil, err
	}
	now, err := headerItems(cur)
	if err != nil {
		return nil, err
	}
	var out []string
	check := func(name string, at []doc.Index) {
		if was[name] != now[name] && slices.ContainsFunc(at, func(v doc.Index) bool {
			return slices.Contains(keys, cur.Palette.Entries[v].Key)
		}) {
			out = append(out, name)
		}
	}
	for name, r := range cur.Ramps {
		check(itemRamp+name, r.Steps)
	}
	for name, part := range cur.Parts {
		check(itemPart+name, part.Pix)
	}
	check(itemAllow, cur.Lint.AllowAlpha)
	slices.Sort(out)
	return out, nil
}

// movedVariants returns the variants that would recolor other entries than
// they do now, or than they did if the step brings them back. A variant names
// ramps and entries, and the step can change what a name stands for. deps are
// the items and keys behind that, for blame.
func (p *headerPlan) movedVariants(cur *doc.Doc) (moved, deps []string) {
	keysOf := func(d *doc.Doc) map[string][]string {
		out := map[string][]string{}
		for name, r := range d.Ramps {
			for _, s := range r.Steps {
				out[name] = append(out[name], d.Palette.Entries[s].Key)
			}
		}
		return out
	}
	now, back := keysOf(cur), keysOf(p.to)
	pal, ramps := p.palette(cur.Palette.Entries), mergeItems(p, itemRamp, now, back)
	check := func(name string, v doc.Variant, before map[string]doc.RGBA) {
		after, ok := recolors(v, pal, ramps)
		if !ok || before == nil || maps.Equal(before, after) {
			return // a missing name leaves an invalid document, which is refused later
		}
		moved = append(moved, itemVariant+name)
		for rn := range v.Ramps {
			deps = append(deps, itemRamp+rn)
		}
		for k, c := range before {
			if a, ok := after[k]; !ok || a != c {
				deps = append(deps, k)
			}
		}
		for k := range after {
			if _, ok := before[k]; !ok {
				deps = append(deps, k)
			}
		}
	}
	for name, v := range cur.Variants {
		if p.changes(itemVariant + name) {
			continue
		}
		before, _ := recolors(v, cur.Palette.Entries, now)
		if w, had := p.want.Variants[name]; had {
			if left, _ := recolors(w, p.want.Palette.Entries, keysOf(p.want)); maps.Equal(left, before) {
				continue // as the step left it
			}
		}
		check(name, v, before)
	}
	for name, v := range p.to.Variants {
		if p.changes(itemVariant + name) {
			before, _ := recolors(v, p.to.Palette.Entries, back)
			check(name, v, before)
		}
	}
	return moved, deps
}

// recolors returns the colors that v gives to entries, by key, and false when
// it names a ramp or an entry that isn't there. ramps holds the keys of the
// steps of each ramp.
func recolors(v doc.Variant, entries []doc.Entry, ramps map[string][]string) (map[string]doc.RGBA, bool) {
	out := map[string]doc.RGBA{}
	for name, colors := range v.Ramps {
		steps := ramps[name]
		if len(steps) != len(colors) {
			return nil, false
		}
		for i, k := range steps {
			out[k] = colors[i]
		}
	}
	for name, c := range v.Entries {
		i := slices.IndexFunc(entries, func(e doc.Entry) bool { return e.Name == name })
		if i < 0 {
			return nil, false
		}
		out[entries[i].Key] = c // an entry wins over a ramp that holds it
	}
	return out, true
}

// clash returns the first entry the step restores whose key or name another
// entry has taken since, and that entry. Restoring it would recolor that
// entry's pixels, so not even --force does it.
func (p *headerPlan) clash(cur []doc.Entry) (restored, taken doc.Entry, ok bool) {
	for _, k := range p.touched {
		e, has := entry(p.to.Palette.Entries, k)
		if !has {
			continue
		}
		if _, before := entry(p.want.Palette.Entries, k); !before {
			if c, taken := entry(cur, k); taken && c != e {
				return e, c, true
			}
		}
		for _, c := range cur {
			if c.Name == e.Name && c.Key != k && !slices.Contains(p.touched, c.Key) {
				return e, c, true
			}
		}
	}
	return doc.Entry{}, doc.Entry{}, false
}

// paletteAt returns the palette the pixel deltas of the entry at rev refer
// to, for an entry without a meta delta: the palette before the next entry
// in the chain that changed the header, or start (the document's palette
// before this undo or redo) when none did.
func (c Chain) paletteAt(rev int, start []doc.Entry) ([]doc.Entry, error) {
	i := slices.IndexFunc(c.Entries, func(e pxofile.Entry) bool { return e.Rev == rev })
	for _, e := range c.Entries[i+1:] {
		if len(e.Undo.Meta) == 0 {
			continue
		}
		m, err := pxofile.DecodeMeta(e.Undo.Meta)
		if err != nil {
			return nil, err
		}
		return m.Before.Palette.Entries, nil
	}
	return start, nil
}

// keysSince returns the key that each pixel written after rev had before the
// first of those writes. start is as in paletteAt.
func (c Chain) keysSince(rev int, start []doc.Entry) (map[pixKey]string, error) {
	out := map[pixKey]string{}
	pal := start
	for _, e := range slices.Backward(c.Entries) {
		if e.Rev <= rev {
			break
		}
		if len(e.Undo.Meta) > 0 {
			m, err := pxofile.DecodeMeta(e.Undo.Meta)
			if err != nil {
				return nil, err
			}
			pal = m.Before.Palette.Entries
		}
		err := pxofile.EachPixel(e.Undo.Pixels, func(p doc.PixelDelta) {
			if int(p.Before) < len(pal) {
				out[pixelKey(p.Layer, p.Frame, p.X, p.Y)] = pal[p.Before].Key
			}
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// headerHit is the part of the header an undo conflicts on, for blame.
type headerHit struct {
	whole bool     // the whole header
	keys  []string // these palette entries
	items []string // these items beyond the palette
	deps  []string // items and entries that count for blame only
}

func (h headerHit) any() bool { return h.whole || len(h.keys) > 0 || len(h.items) > 0 }

// touches reports whether the meta delta of e changed the part of the
// header h names. An entry whose delta can't be read counts.
func (h headerHit) touches(e pxofile.Entry) bool {
	if len(e.Undo.Meta) == 0 || !h.any() {
		return false
	}
	if h.whole {
		return true
	}
	m, err := pxofile.DecodeMeta(e.Undo.Meta)
	if err != nil {
		return true
	}
	// Widening renames every key but changes no entry.
	if m.Before.KeyWidth != m.After.KeyWidth {
		m.Before.Widen()
		m.After.Widen()
	}
	keys, _ := touchedKeys(m.Before.Palette.Entries, m.After.Palette.Entries)
	if slices.ContainsFunc(keys, func(k string) bool {
		return slices.ContainsFunc(append(slices.Clone(h.keys), h.deps...), func(hk string) bool { return doc.SameKey(k, hk) })
	}) {
		return true
	}
	if len(h.items) == 0 {
		return false
	}
	b, err1 := headerItems(m.Before)
	a, err2 := headerItems(m.After)
	return err1 != nil || err2 != nil ||
		slices.ContainsFunc(differ(b, a), func(name string) bool { return slices.Contains(h.items, name) || slices.Contains(h.deps, name) })
}
