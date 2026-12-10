package doc

import "slices"

// Variant names that mean something else to `export --variants`.
const (
	BaseVariant = "default" // the document's own palette
	AllVariants = "all"     // every variant
)

// ApplyVariant gives the palette the colors v overrides. Ramps go in name
// order, then single entries, so an entry named on its own wins over the
// color its ramp gives it (D121).
func (d *Doc) ApplyVariant(v Variant) {
	es := d.Palette.Entries
	for _, name := range SortedKeys(v.Ramps) {
		for i, step := range d.Ramps[name].Steps {
			if i < len(v.Ramps[name]) {
				es[step].Color = v.Ramps[name][i]
			}
		}
	}
	for _, name := range SortedKeys(v.Entries) {
		if i, ok := d.Palette.ByName(name); ok && i != Transparent {
			es[i].Color = v.Entries[name]
		}
	}
}

// WithVariant returns d drawn in the colors of v, for rendering. It has its
// own palette and shares everything else, the pixels included, with d, so it
// must not be changed.
func (d *Doc) WithVariant(v Variant) *Doc {
	c := *d
	c.Palette.Entries = slices.Clone(d.Palette.Entries)
	c.ApplyVariant(v)
	return &c
}
