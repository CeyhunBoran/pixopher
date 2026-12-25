package lint

import (
	"fmt"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// strayAlpha: a palette color that is partly see-through (alpha 1 to 254)
// is on the pixels being linted. Pixel art usually has pixels that are
// either there or not; a half-see-through one is mostly an accident, such
// as a color pasted from an image. A glass or a shadow that is meant to be
// see-through is allowed by naming it in [lint] allow_alpha.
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
		if !Stray(d, p) || !in.Inside(i%d.W, i/d.W) {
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
			Hint: fmt.Sprintf("make the color solid with `palette set %s #%02x%02x%02x`%s, or if see-through is deliberate allow it with `lint config set allow_alpha %s`",
				e.Key, e.Color.R, e.Color.G, e.Color.B, snapHint(d, doc.Index(k)), allowWith(d, doc.Index(k))),
		})
	}
	return out
}

// Stray reports whether p, a pixel being linted, is of a partly see-through
// palette color that [lint] allow_alpha doesn't list. lint fix asks the same,
// so it never touches what the rule allows.
func Stray(d *doc.Doc, p doc.Index) bool {
	return p != doc.Transparent && p != Blended && PartlyTransparent(d.Palette.Entries[p]) && !slices.Contains(d.Lint.AllowAlpha, p)
}

// OpaqueTwin returns the first fully opaque palette entry with the same RGB
// as entry k, and false when there is none.
func OpaqueTwin(d *doc.Doc, k doc.Index) (doc.Index, bool) {
	c := d.Palette.Entries[k].Color
	for i, e := range d.Palette.Entries {
		if i > 0 && e.Color.A == 255 && e.Color.R == c.R && e.Color.G == c.G && e.Color.B == c.B {
			return doc.Index(i), true
		}
	}
	return 0, false
}

// snapHint is what stray-alpha's hint says of lint fix for entry k: nothing
// when it would leave the pixels, for want of a solid color to give them.
func snapHint(d *doc.Doc, k doc.Index) string {
	if d.Palette.Entries[k].Color.A < 128 {
		return ", or `lint fix` to erase them"
	}
	if twin, ok := OpaqueTwin(d, k); ok {
		return fmt.Sprintf(", or `lint fix` to repaint them with the solid %q", d.Palette.Entries[twin].Name)
	}
	return ""
}

// allowWith is the value of allow_alpha that adds entry k to what it lists,
// since setting it replaces the list.
func allowWith(d *doc.Doc, k doc.Index) string {
	var names []string
	for _, a := range append(slices.Clone(d.Lint.AllowAlpha), k) {
		names = append(names, d.Palette.Entries[a].Name)
	}
	return strings.Join(names, ",")
}

// symmetryListed is how many pixels symmetry-break lists before it sums the
// rest up in one finding.
const symmetryListed = 16

// symmetryBreak: with symmetry on, a pixel differs from its mirror image.
// The mirror maps are the ones drawing uses (doc.Symmetry.Reflections), so
// anything drawn with symmetry on passes. A pair is reported once, at the
// pixel that comes first in reading order, against the first mirror that
// differs; a pixel whose mirror falls off the canvas, a pixel on the axis
// and a Blended pixel have nothing to compare. Two steps of one ramp are no
// break: light from a side makes the halves differ that way. At most symmetryListed
// pixels are listed; more are summed up in a finding without a position,
// which comes first among the rule's findings.
func symmetryBreak(in *Input) []Finding {
	d := in.Doc
	refl := d.Symmetry.Reflections()
	if len(refl) == 0 {
		return nil
	}
	name := func(p doc.Index) string { return colorName(d, p) }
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
				if j <= i || in.Pix[j] == Blended || in.Pix[j] == p || shades(d, p, in.Pix[j]) {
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
			Message: fmt.Sprintf("%d pixels differ from their mirror image; only the first %d get a finding", total, symmetryListed),
			Hint:    "compare the two halves with `show --rulers`, or turn symmetry off with `sym off` if the drawing is not meant to be symmetric",
		}}, out...)
	}
	return out
}

// shades reports whether a and b are steps of the same ramp.
func shades(d *doc.Doc, a, b doc.Index) bool {
	for _, r := range d.Ramps {
		if slices.Contains(r.Steps, a) && slices.Contains(r.Steps, b) {
			return true
		}
	}
	return false
}
