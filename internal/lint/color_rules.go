package lint

import (
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// limitText prints a threshold the way the document wrote it.
func limitText(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// colorsComparable reports whether two palette entries are colors whose ΔE means
// something: both have pixels' worth of alpha and the same alpha. A glass
// at alpha 128 next to an opaque color of the same RGB is not a duplicate.
func colorsComparable(a, b doc.Entry) bool {
	return a.Color.A != 0 && a.Color.A == b.Color.A
}

// Pair is two palette entries, A before B, and the ΔE between them.
type Pair struct {
	A, B doc.Index
	DE   float64
}

// NearDuplicates returns the pairs of used palette colors closer than the
// document's near_duplicate_delta_e, in palette order. It is what the rule
// reports and what `lint fix` merges. Two colors of one of the builtIn palettes
// are no pair: their author put both there.
func NearDuplicates(d *doc.Doc, builtIn [][]doc.Entry) []Pair {
	limit := orDefault(d.Lint.NearDuplicateDE, DefaultNearDuplicateDE)
	used := usage(d, false)
	var out []Pair
	for i := 1; i < d.Palette.Len(); i++ {
		for j := i + 1; j < d.Palette.Len(); j++ {
			a, b := d.Palette.Entries[i], d.Palette.Entries[j]
			if used[i] == 0 || used[j] == 0 || !colorsComparable(a, b) {
				continue
			}
			if de := color.DeltaE(a.Color, b.Color); de < limit && !together(builtIn, a, b) {
				out = append(out, Pair{A: doc.Index(i), B: doc.Index(j), DE: de})
			}
		}
	}
	return out
}

// together reports whether one of the palettes has both a and b.
func together(palettes [][]doc.Entry, a, b doc.Entry) bool {
	return slices.ContainsFunc(palettes, func(p []doc.Entry) bool {
		return slices.ContainsFunc(p, func(o doc.Entry) bool { return sameEntry(o, a) }) &&
			slices.ContainsFunc(p, func(o doc.Entry) bool { return sameEntry(o, b) })
	})
}

// sameEntry reports whether a and b have the same name and color. Their keys
// can differ: a load keeps the key of a color that the document had already.
func sameEntry(a, b doc.Entry) bool { return a.Name == b.Name && a.Color == b.Color }

// Unused returns the palette entries no pixel uses, in palette order.
func Unused(d *doc.Doc) []doc.Index {
	var out []doc.Index
	for i, n := range usage(d, true) {
		if i > 0 && n == 0 {
			out = append(out, doc.Index(i))
		}
	}
	return out
}

// InUse returns the entries that have a pixel, in the drawing or in a part, or
// that a variant recolors, by itself or as a step of a ramp.
func InUse(d *doc.Doc) map[doc.Index]bool {
	used := map[doc.Index]bool{}
	for i, n := range usage(d, true) {
		if i > 0 && n > 0 {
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

// UnusedRamps returns the names of the ramps that neither the drawing nor a
// variant uses, sorted: none of their steps is in use.
func UnusedRamps(d *doc.Doc) []string {
	used := InUse(d)
	return slices.DeleteFunc(doc.SortedKeys(d.Ramps), func(name string) bool {
		return slices.ContainsFunc(d.Ramps[name].Steps, func(s doc.Index) bool { return used[s] })
	})
}

// removable reports whether `lint fix --rule unused-color` removes the unused
// entry k: no variant names it, and no ramp that stays has it as a step.
func removable(d *doc.Doc, k doc.Index) bool {
	h := *d
	h.Ramps = maps.Clone(d.Ramps)
	for _, name := range UnusedRamps(d) {
		delete(h.Ramps, name)
	}
	return !Protected(&h, k)
}

// Protected reports whether palette rm would refuse to remove entry k:
// it is a step of a ramp or overridden by a variant.
func Protected(d *doc.Doc, k doc.Index) bool {
	for _, r := range d.Ramps {
		if slices.Contains(r.Steps, k) {
			return true
		}
	}
	name := d.Palette.Entries[k].Name
	for _, v := range d.Variants {
		if _, ok := v.Entries[name]; ok {
			return true
		}
	}
	return false
}

// SameLook reports whether entries a and b have the same color, in the
// document's palette and in each variant.
func SameLook(d *doc.Doc, a, b doc.Index) bool {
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

// PartlyTransparent reports whether e has an alpha that is neither 0 nor
// 255, the colors stray-alpha looks for.
func PartlyTransparent(e doc.Entry) bool { return e.Color.A != 0 && e.Color.A != 255 }

// nearDuplicateColor: two palette colors that are in use and closer than
// [lint] near_duplicate_delta_e (ΔE in OKLab x 100). Like the other palette
// rules it reads the whole document. Colors nobody uses are left to
// unused-color. One finding per pair, in palette order. A pair that are
// also neighbors in a ramp is reported here and by low-contrast-ramp:
// the two rules are independent, so disabling one never hides a
// problem.
func nearDuplicateColor(in *Input) []Finding {
	d := in.Doc
	limit := orDefault(d.Lint.NearDuplicateDE, DefaultNearDuplicateDE)
	inRamp := map[doc.Index]bool{}
	for _, r := range d.Ramps {
		for _, s := range r.Steps {
			inRamp[s] = true
		}
	}
	var out []Finding
	for _, p := range NearDuplicates(d, in.BuiltIn) {
		a, b := d.Palette.Entries[p.A], d.Palette.Entries[p.B]
		hint := fmt.Sprintf("merge them with `palette rm %s --replace %s` (or `lint fix`), or lower the limit with `lint config set near_duplicate_delta_e <n>` if both are deliberate", b.Key, a.Key)
		if inRamp[p.A] || inRamp[p.B] {
			hint = fmt.Sprintf("push them apart with `palette set %s <color>`, or lower the limit with `lint config set near_duplicate_delta_e <n>` if both are deliberate", b.Key)
		}
		if SameLook(d, p.A, p.B) && (!Protected(d, p.A) || !Protected(d, p.B)) {
			hint = "they are the same color: merge them with `palette tidy`"
		}
		out = append(out, Finding{
			Message: fmt.Sprintf("%q (key %s) and %q (key %s) differ by only %.2f, under %s", a.Name, a.Key, b.Name, b.Key, p.DE, limitText(limit)),
			Hint:    hint,
		})
	}
	return out
}

// lowContrastRamp: two neighboring steps of a ramp closer than [lint]
// low_contrast_delta_e, so shading with them doesn't read as two shades.
// Every ramp is checked, used or not, because a ramp is a design and not
// a pixel count. Ramps are visited by name, steps dark to light.
func lowContrastRamp(in *Input) []Finding {
	d := in.Doc
	limit := orDefault(d.Lint.LowContrastDE, DefaultLowContrastDE)
	var out []Finding
	for _, name := range doc.SortedKeys(d.Ramps) {
		steps := d.Ramps[name].Steps
		for k := 0; k+1 < len(steps); k++ {
			a, b := d.Palette.Entries[steps[k]], d.Palette.Entries[steps[k+1]]
			if !colorsComparable(a, b) {
				continue
			}
			de := color.DeltaE(a.Color, b.Color)
			if de >= limit {
				continue
			}
			out = append(out, Finding{
				Message: fmt.Sprintf("ramp %q: steps %q and %q differ by only %.2f, under %s", name, a.Name, b.Name, de, limitText(limit)),
				Hint: fmt.Sprintf("spread them with `palette set %s <color>` so they read as two shades, or lower the limit with `lint config set low_contrast_delta_e <n>` if the ramp is meant to be subtle",
					b.Key),
			})
		}
	}
	return out
}
