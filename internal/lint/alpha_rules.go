package lint

import (
	"fmt"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// strayAlpha: a palette color that is partly see-through (alpha 1 to 254)
// is on the pixels being linted. Pixel art usually has pixels that are
// either there or not; a half-see-through one is mostly an accident, such
// as a color pasted from an image. A glass or a shadow that is meant to be
// see-through is allowed by putting stray-alpha in [lint] disable (D113).
//
// One finding per such color, at its first pixel in reading order, with the
// number of pixels, so a glass area is one line of advice and not two
// hundred. A composite pixel blended from a layer's opacity or blend mode
// is Blended and skipped: that is a deliberate effect, not a stray color.
func strayAlpha(in *Input) []Finding {
	d := in.Doc
	n := make([]int, d.Palette.Len())
	first := make([]int, d.Palette.Len())
	for i, p := range in.Pix {
		if p == doc.Transparent || p == Blended || !PartlyTransparent(d.Palette.Entries[p]) || !in.Inside(i%d.W, i/d.W) {
			continue
		}
		if n[p] == 0 {
			first[p] = i
		}
		n[p]++
	}
	var out []Finding
	for k, c := range n {
		if c == 0 {
			continue
		}
		e := d.Palette.Entries[k]
		pixels := fmt.Sprintf("%d pixels use", c)
		if c == 1 {
			pixels = "1 pixel uses"
		}
		out = append(out, Finding{
			At:      &[2]int{first[k] % d.W, first[k] / d.W},
			Message: fmt.Sprintf("%s %q, which is only %d/255 opaque", pixels, e.Name, e.Color.A),
			Hint: fmt.Sprintf("make the color solid with `palette set %s #%02x%02x%02x`, or `lint fix` to snap them (erased under half opaque, otherwise repainted with a solid palette color of the same RGB if there is one), or put stray-alpha in the [lint] disable list if see-through is deliberate",
				e.Key, e.Color.R, e.Color.G, e.Color.B),
		})
	}
	return out
}

// symmetryListed is how many pixels symmetry-break lists before it sums the
// rest up in one finding.
const symmetryListed = 16

// symmetryBreak: with symmetry on, a pixel differs from its mirror image.
// The mirror maps are the ones drawing uses (doc.Symmetry.Reflections), so
// anything drawn with symmetry on passes. A pair is reported once, at the
// pixel that comes first in reading order, against the first mirror that
// differs; a pixel whose mirror falls off the canvas, a pixel on the axis
// and a Blended pixel have nothing to compare. At most symmetryListed
// pixels are listed; more are summed up in a finding without a position,
// which comes first among the rule's findings.
func symmetryBreak(in *Input) []Finding {
	d := in.Doc
	refl := d.Symmetry.Reflections()
	if len(refl) == 0 {
		return nil
	}
	name := func(p doc.Index) string {
		if p == doc.Transparent {
			return "empty"
		}
		return fmt.Sprintf("%q", d.Palette.Entries[p].Name)
	}
	var out []Finding
	total := 0
	for y := range d.H {
		for x := range d.W {
			i := y*d.W + x
			p := in.Pix[i]
			if p == Blended || !in.Inside(x, y) {
				continue
			}
			for _, m := range refl {
				q := m(doc.Point{X: x, Y: y})
				if q.X < 0 || q.Y < 0 || q.X >= d.W || q.Y >= d.H {
					continue
				}
				j := q.Y*d.W + q.X
				if j <= i || in.Pix[j] == Blended || in.Pix[j] == p {
					continue
				}
				total++
				if total <= symmetryListed {
					out = append(out, Finding{
						At:      &[2]int{x, y},
						Message: fmt.Sprintf("%s here, but its mirror at %d,%d is %s", name(p), q.X, q.Y, name(in.Pix[j])),
						Hint:    "paint one side to match the other, or turn symmetry off with `sym off` if the difference is deliberate",
					})
				}
				break
			}
		}
	}
	if total > symmetryListed {
		out = append([]Finding{{
			Message: fmt.Sprintf("%d pixels differ from their mirror image; the first %d are listed", total, symmetryListed),
			Hint:    "compare the two halves with `show --rulers`, or turn symmetry off with `sym off` if the drawing is not meant to be symmetric",
		}}, out...)
	}
	return out
}
