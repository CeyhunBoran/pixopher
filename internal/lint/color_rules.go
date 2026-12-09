package lint

import (
	"fmt"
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

// nearDuplicateColor: two palette colors that are in use and closer than
// [lint] near_duplicate_delta_e (ΔE in OKLab x 100). Like the other palette
// rules it reads the whole document. Colors nobody uses are left to
// unused-color. One finding per pair, in palette order. A pair that are
// also neighbors in a ramp is reported here and by low-contrast-ramp
// (D112): the two rules are independent, so disabling one never hides a
// problem.
func nearDuplicateColor(in *Input) []Finding {
	d := in.Doc
	limit := orDefault(d.Lint.NearDuplicateDE, DefaultNearDuplicateDE)
	used := usage(d)
	inRamp := map[doc.Index]bool{}
	for _, r := range d.Ramps {
		for _, s := range r.Steps {
			inRamp[s] = true
		}
	}
	var out []Finding
	for i := 1; i < d.Palette.Len(); i++ {
		for j := i + 1; j < d.Palette.Len(); j++ {
			a, b := d.Palette.Entries[i], d.Palette.Entries[j]
			if used[i] == 0 || used[j] == 0 || !colorsComparable(a, b) {
				continue
			}
			de := color.DeltaE(a.Color, b.Color)
			if de >= limit {
				continue
			}
			hint := fmt.Sprintf("merge them with `palette rm %s --replace %s`, or lower near_duplicate_delta_e in the [lint] table if both are deliberate", b.Key, a.Key)
			if inRamp[doc.Index(i)] || inRamp[doc.Index(j)] {
				hint = fmt.Sprintf("push them apart with `palette set %s <color>`, or lower near_duplicate_delta_e in the [lint] table if both are deliberate", b.Key)
			}
			out = append(out, Finding{
				Message: fmt.Sprintf("%q (key %s) and %q (key %s) differ by only %.2f, under %s", a.Name, a.Key, b.Name, b.Key, de, limitText(limit)),
				Hint:    hint,
			})
		}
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
				Hint: fmt.Sprintf("spread them with `palette set %s <color>` so they read as two shades, or lower low_contrast_delta_e in the [lint] table if the ramp is meant to be subtle",
					b.Key),
			})
		}
	}
	return out
}
