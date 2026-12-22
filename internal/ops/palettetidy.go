package ops

import (
	"fmt"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
)

func init() {
	Default.Register(paletteTidyOp{})
	Default.Register(paletteWidenOp{})
}

type paletteTidyOp struct{}

func (paletteTidyOp) Spec() Spec {
	return Spec{
		Name: "palette tidy", Group: "palette", Mutates: true,
		Summary: "Clean up the palette without changing how the drawing looks: merge equal colors and name the auto_ ones",
		Args: []ArgSpec{
			{Name: "unused", Kind: KindBool, Flag: true, Help: "also remove the colors no pixel uses, except ramp steps and variant colors"},
		},
		Examples: []string{"palette tidy", "palette tidy --unused"},
	}
}

// Apply merges first, then removes, then names, so that no name goes to an
// entry that is about to disappear.
func (paletteTidyOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	had := d.Palette.Len()
	if err := mergeEqual(ctx); err != nil {
		return err
	}
	if args.Bool("unused") {
		if err := removeUnused(ctx); err != nil {
			return err
		}
	}
	if had > 1 && d.Palette.Len() == 1 {
		ctx.Warn("the palette is empty now: nothing is drawn, so every color was unused")
	}
	taken := takenNames(d)
	for i := 1; i < d.Palette.Len(); i++ {
		if e := d.Palette.Entries[i]; e.IsAuto() {
			if err := renameEntry(d, doc.Index(i), colorName(e.Color, taken)); err != nil {
				return err
			}
		}
	}
	return nil
}

// takenNames are the names a generated entry name must avoid: those of the
// entries, and those of the ramps, because a color argument finds an entry
// before a ramp, and `green` would stop meaning the ramp green.
func takenNames(d *doc.Doc) map[string]bool {
	taken := map[string]bool{}
	for _, e := range d.Palette.Entries {
		taken[e.Name] = true
	}
	for name := range d.Ramps {
		taken[name] = true
	}
	return taken
}

// colorName is a name for an entry of color c, such as dark_red or
// dark_red_2. It adds the name to taken.
func colorName(c doc.RGBA, taken map[string]bool) string { return freeName(color.Name(c), taken) }

// freeName returns name, with _2, _3, ... after it when it is taken, and adds
// the result to taken.
func freeName(name string, taken map[string]bool) string {
	out := name
	for n := 2; taken[out]; n++ {
		end := fmt.Sprintf("_%d", n)
		out = name[:min(len(name), doc.MaxNameLen-len(end))] + end
	}
	taken[out] = true
	return out
}

// mergeEqual merges the entries that have the same color, in every variant
// too: a pair that a variant tells apart is two colors. The entry that stays
// is the one that can't be removed (a ramp step or a variant color), else the
// one with a real name, else the earlier one. Two that can't be removed both
// stay.
func mergeEqual(ctx *Ctx) error {
	d := ctx.Doc
	for i := 1; i < d.Palette.Len(); i++ {
		for j := i + 1; j < d.Palette.Len(); j++ {
			a, b := doc.Index(i), doc.Index(j)
			if !sameLook(d, a, b) {
				continue
			}
			if protectedEntry(d, b) || !protectedEntry(d, a) && d.Palette.Entries[a].IsAuto() && !d.Palette.Entries[b].IsAuto() {
				a, b = b, a
			}
			if protectedEntry(d, b) {
				continue
			}
			if err := removeEntry(ctx, b, a); err != nil {
				return err
			}
			// The entry at i, or the one that took its place, is compared again
			// with everything after it.
			i--
			break
		}
	}
	return nil
}

// sameLook reports whether entries a and b have the same color, in the
// document's palette and in each variant.
func sameLook(d *doc.Doc, a, b doc.Index) bool {
	if d.Palette.Entries[a].Color != d.Palette.Entries[b].Color {
		return false
	}
	for _, v := range d.Variants {
		if es := d.WithVariant(v).Palette.Entries; es[a].Color != es[b].Color {
			return false
		}
	}
	return true
}

type paletteWidenOp struct{}

func (paletteWidenOp) Spec() Spec {
	return Spec{
		Name: "palette widen", Group: "palette", Mutates: true,
		Summary:  "Make room for more than 82 colors: double every key (o becomes oo), so grids take two characters per pixel",
		Examples: []string{"palette widen"},
	}
}

// Apply doubles the keys. On a document that has two-character keys already
// it changes nothing.
func (paletteWidenOp) Apply(ctx *Ctx, _ Args) error {
	ctx.Doc.Widen()
	return nil
}
