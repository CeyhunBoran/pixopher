package lint

import (
	"fmt"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// rules is every rule, in the order docs/lint.md builds them.
var rules = []Rule{
	{ID: "palette-overflow", Whole: true, Severity: Error, Summary: "more colors used than [lint] max_colors", check: paletteOverflow},
	{ID: "many-colors", Whole: true, Severity: Info, Summary: "far more colors used than a canvas of this size needs", check: manyColors},
	{ID: "off-palette", Whole: true, Severity: Warn, Summary: "a used color that was added for a raw hex color and never named", check: offPalette},
	{ID: "near-duplicate-color", Fixable: true, Whole: true, Severity: Warn, Summary: "two used palette colors too close to tell apart", check: nearDuplicateColor},
	{ID: "low-contrast-ramp", Whole: true, Severity: Warn, Summary: "neighboring ramp steps too close to tell apart", check: lowContrastRamp},
	{ID: "unused-color", Fixable: true, Whole: true, Severity: Info, Summary: "a palette color with no pixels", check: unusedColor},
	{ID: "orphan-pixel", Fixable: true, Severity: Warn, Summary: "a single pixel inside an area of another color", check: orphanPixel},
	{ID: "jaggy-line", Severity: Warn, Summary: "a 1-px line whose steps are uneven", check: jaggyLine},
	{ID: "doubled-line", Fixable: true, Severity: Warn, Summary: "a corner pixel that makes a 1-px line two pixels thick", check: doubledLine},
	{ID: "outline-gap", Severity: Warn, Summary: "a short break in an outline that otherwise encloses the shape", check: outlineGap},
	{ID: "banding", Severity: Info, Summary: "parallel color bands that follow an edge, stair-step for stair-step", check: banding},
	{ID: "pillow-shading", Severity: Info, Summary: "shading rings that follow the silhouette on every side", check: pillowShading},
	{ID: "light-inconsistency", Severity: Info, Summary: "light pixels on the side facing away from the light, the document's or their region's", check: lightInconsistency},
	{ID: "stray-alpha", Fixable: true, Severity: Warn, Summary: "a partly see-through color on the pixels", check: strayAlpha},
	{ID: "silhouette-noise", Severity: Info, Summary: "a single-pixel bump or hole in the silhouette", check: silhouetteNoise},
	{ID: "symmetry-break", Severity: Info, Summary: "a pixel that differs from its mirror image while symmetry is on", check: symmetryBreak},
	{ID: "seam", Severity: Warn, Summary: "in tile mode, an edge where the tile doesn't go on into its copy", check: seam},
	{ID: "empty-layer", Whole: true, Severity: Info, Summary: "a layer with no pixels in any frame", check: emptyLayer},
	{ID: "empty-frame", Whole: true, Severity: Info, Summary: "a frame with no pixels in any layer", check: emptyFrame},
	{ID: "frame-jitter", Whole: true, Severity: Info, Summary: "a frame whose silhouette jumps away from its neighbors", check: frameJitter},
}

// usage counts, for every palette entry, the pixels that use it in every
// cel of every layer (hidden ones too) and frame, and in every part. The
// palette rules read the whole document and not the pixels being linted:
// a color used only on a hidden layer or another frame is still used.
// Reference layers count only with refs: their colors are in use, but how
// they look is not the art's business.
func usage(d *doc.Doc, refs bool) []int {
	n := make([]int, d.Palette.Len())
	add := func(pix []doc.Index) {
		for _, v := range pix {
			if int(v) < len(n) {
				n[v]++
			}
		}
	}
	for k, c := range d.Cels {
		if !c.Linked && (refs || k.Layer >= len(d.Layers) || !d.Layers[k.Layer].Reference) {
			add(c.Pix)
		}
	}
	for _, p := range d.Parts {
		add(p.Pix)
	}
	return n
}

// paletteOverflow: with [lint] max_colors set, more distinct colors are in
// use than it allows. Transparent is not a color.
func paletteOverflow(in *Input) []Finding {
	limit := in.Doc.Lint.MaxColors
	if limit <= 0 {
		return nil
	}
	used := usedColors(in.Doc)
	if used <= limit {
		return nil
	}
	return []Finding{{
		Message: fmt.Sprintf("%d colors used, limit is %d", used, limit),
		Hint:    "merge close colors with `palette rm <entry> --replace <color>`, or allow more with `lint config set max_colors <n>`",
	}}
}

// usedColors is how many colors the art has, without transparent.
func usedColors(d *doc.Doc) int {
	used := 0
	for _, n := range usage(d, false)[1:] {
		if n > 0 {
			used++
		}
	}
	return used
}

// fewColors is how many colors any canvas may have before many-colors speaks:
// as many as the default palette.
const fewColors = 16

// ManyColors is the most colors many-colors accepts on a canvas of w x h: one
// and a half times the side of a square with as many pixels, so 24 at 16x16, 48
// at 32x32 and 96 at 64x64, and never under fewColors.
func ManyColors(w, h int) int {
	n := fewColors
	for 4*(n+1)*(n+1) <= 9*w*h {
		n++
	}
	return n
}

// manyColors: far more colors are in use than the canvas has room to show
// apart. A document with [lint] max_colors has a limit that someone chose, so
// it is palette-overflow's business.
func manyColors(in *Input) []Finding {
	d := in.Doc
	limit := ManyColors(d.W, d.H)
	used := usedColors(d)
	if d.Lint.MaxColors > 0 || used <= limit {
		return nil
	}
	return []Finding{{
		Message: fmt.Sprintf("%d colors used, and %dx%d has room for about %d that can be told apart", used, d.W, d.H, limit),
		Hint:    "use fewer: draw with 3 or 4 steps per material, or `palette load <palette> --remap` to a smaller palette; or say how many are fine with `lint config set max_colors <n>`",
	}}
}

// offPalette: a color in use that drawing added for a raw hex color
// (docs/file-format.md#palette-keys), named auto_rrggbb, and nobody has named.
func offPalette(in *Input) []Finding {
	var out []Finding
	for i, n := range usage(in.Doc, false) {
		e := in.Doc.Palette.Entries[i]
		if i == 0 || n == 0 || !e.IsAuto() {
			continue
		}
		out = append(out, Finding{
			Message: fmt.Sprintf("%q (key %s) was added for a raw color and has no real name", e.Name, e.Key),
			Hint: fmt.Sprintf("name every such color with `palette tidy`, or this one with `palette rename %s <name>`; `palette rm %s --replace <color>` repaints it",
				e.Key, e.Key),
		})
	}
	return out
}

// unusedColor: palette entries no pixel uses, auto entries too, except those
// that are as a built-in palette has them (Input.BuiltIn): nobody chose
// them. All of them are one finding, so a large palette gets one line of
// advice.
func unusedColor(in *Input) []Finding {
	d := in.Doc
	var names []string
	goes := false // whether lint fix would remove one of them
	for _, k := range Unused(d) {
		e := d.Palette.Entries[k]
		if slices.ContainsFunc(in.BuiltIn, func(p []doc.Entry) bool {
			return slices.ContainsFunc(p, func(o doc.Entry) bool { return sameEntry(o, e) })
		}) {
			continue
		}
		names = append(names, e.Name)
		goes = goes || removable(d, k)
	}
	if len(names) == 0 {
		return nil
	}
	list := strings.Join(names, ", ")
	if len(names) > unusedListed {
		list = strings.Join(names[:unusedListed], ", ") + fmt.Sprintf(", and %d more", len(names)-unusedListed)
	}
	count := fmt.Sprintf("%d palette colors have", len(names))
	if len(names) == 1 {
		count = "1 palette color has"
	}
	hint := "keep them for later, or remove one with `palette rm <entry>`; `lint fix --rule unused-color` removes every color and ramp that nothing uses, the built-in palette's too"
	if !goes {
		hint = "keep them: they are steps of a ramp in use or colors of a variant, so `lint fix --rule unused-color` leaves them too"
	}
	return []Finding{{Message: fmt.Sprintf("%s no pixels: %s", count, list), Hint: hint}}
}

// unusedListed is how many names an unused-color message lists.
const unusedListed = 6

// orphanPixel: a pixel whose eight neighbors are all one other opaque
// color, like a speck of dark skin in a patch of skin. Pixels on the
// canvas edge have no full ring of neighbors and are skipped, and so is
// every pixel next to a Blended one, whose color can't be compared. A lone
// pixel in transparent space is not an orphan: stars and sparkles are
// drawn that way, and floating specks are for a later rule. A pixel of a
// dither pattern is one of many on purpose (dithered).
func orphanPixel(in *Input) []Finding {
	d, pix := in.Doc, in.Pix
	var out []Finding
	for y := 1; y < d.H-1; y++ {
		for x := 1; x < d.W-1; x++ {
			p := pix[y*d.W+x]
			if p == doc.Transparent || p == Blended {
				continue
			}
			around := pix[(y-1)*d.W+x-1]
			if around == doc.Transparent || around == Blended || around == p {
				continue
			}
			ring := true
			for dy := -1; dy <= 1 && ring; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if (dx != 0 || dy != 0) && pix[(y+dy)*d.W+x+dx] != around {
						ring = false
						break
					}
				}
			}
			if !ring || dithered(in, x, y, p, around) {
				continue
			}
			pe, ae := d.Palette.Entries[p], d.Palette.Entries[around]
			out = append(out, Finding{
				At:      &[2]int{x, y},
				Message: fmt.Sprintf("single pixel of %q surrounded by %q", pe.Name, ae.Name),
				Hint: fmt.Sprintf("paint it %s to clean it up (or `lint fix`), or leave it if it is a deliberate detail such as an eye or a highlight",
					ae.Name),
			})
		}
	}
	return out
}

// ditherSteps are the distances at which the ordered patterns of `dither` and
// `gradient --dither` repeat a lone pixel: 2 for bayer2, up to 4 for bayer4
// and up to 8 for bayer8.
var ditherSteps = []int{2, 4, 8}

// dithered reports whether the lone pixel of color p in an area of color
// around, at x,y, belongs to a dither pattern: it is one of three such
// pixels in a row or a column, or of four in a square, at a distance of
// ditherSteps. Two are not enough, because a pair of eyes is that too.
func dithered(in *Input, x, y int, p, around doc.Index) bool {
	d := in.Doc
	// The others may be at the edge of the canvas or touch what is drawn over
	// the pattern, so they need no full ring.
	lone := func(x, y int) bool {
		if x < 0 || y < 0 || x >= d.W || y >= d.H || in.Pix[y*d.W+x] != p {
			return false
		}
		n := 0
		for j := max(y-1, 0); j <= min(y+1, d.H-1); j++ {
			for i := max(x-1, 0); i <= min(x+1, d.W-1); i++ {
				switch in.Pix[j*d.W+i] {
				case p:
					if i != x || j != y {
						return false
					}
				case around:
					n++
				}
			}
		}
		return n >= 3 // all that a corner of the canvas has
	}
	for _, s := range ditherSteps {
		left, right, up, down := lone(x-s, y), lone(x+s, y), lone(x, y-s), lone(x, y+s)
		switch {
		case left && (right || lone(x-2*s, y)), right && lone(x+2*s, y),
			up && (down || lone(x, y-2*s)), down && lone(x, y+2*s),
			left && up && lone(x-s, y-s), left && down && lone(x-s, y+s),
			right && up && lone(x+s, y-s), right && down && lone(x+s, y+s):
			return true
		}
	}
	return false
}
