package ops

import (
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/lint"
)

func init() { Default.Register(lintFixOp{}) }

// lintFixOp applies the fixes of the fixable lint rules. It is its
// own op, and not a flag of lint, because lint is an Observer and an op is
// never both an Observer and a Mutator.
type lintFixOp struct{}

func (lintFixOp) Spec() Spec {
	return Spec{
		Name: "lint fix", Group: "document", Mutates: true, Mask: true,
		Summary: "Fix what the fixable lint rules find: merge near-duplicate colors, absorb orphan pixels, clear doubled corners, snap stray alpha",
		Args: []ArgSpec{
			{Name: "rule", Kind: KindString, Flag: true, Help: "fix only these rules, a comma-separated list of fixable ids; unused-color removes palette entries, so it only runs when named here"},
			{Name: "all-frames", Kind: KindBool, Flag: true, Help: "fix every frame of the layer in one step; can't be combined with --frame"},
		},
		Examples: []string{"lint fix", "lint fix --rule orphan-pixel", "lint fix --layer body --frame 1", "lint fix --all-frames", "lint fix --rule unused-color", "lint fix --mask %head"},
	}
}

// fixOrder is the order the rules are fixed in: palette merges first,
// because they renumber pixels, then the fixes of pixels, then the removal
// of entries nobody uses, which the earlier fixes may have caused.
var fixOrder = []string{"near-duplicate-color", "stray-alpha", "orphan-pixel", "doubled-line", "unused-color"}

// Apply fixes the target cel and the palette. The pixel fixes write only the
// target cel (--layer and --frame choose it), inside --mask when there is
// one; a composite pixel can't be traced back to one cel, so lint fix never
// looks at the composite. The palette fixes change the whole document, so
// they don't run under a mask.
func (lintFixOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	only, err := ruleList(args)
	if err != nil {
		return err
	}
	for _, id := range only {
		if r, _ := lint.Lookup(id); !r.Fixable {
			e := errs.New(errs.Usage, "lint rule %q has no fix", id).WithArg("rule")
			if id == "off-palette" {
				return e.WithHint("palette tidy names the colors it finds")
			}
			return e.WithHint("the fixable rules are %s", strings.Join(fixOrder, ", "))
		}
	}
	if args.Bool("all-frames") && args.Has(FrameArg.Name) {
		return errs.New(errs.Usage, "--all-frames and --frame can't be combined").
			WithHint("--frame fixes one frame; --all-frames fixes every one").WithArg("all-frames")
	}
	want := func(id string) bool {
		if len(only) > 0 {
			return slices.Contains(only, id)
		}
		return id != "unused-color" && !slices.Contains(d.Lint.Disable, id)
	}
	whole := ctx.mask == nil

	if whole && want("near-duplicate-color") {
		if err := mergeNearDuplicates(ctx); err != nil {
			return err
		}
	}
	var pixelRules []string
	for _, id := range []string{"stray-alpha", "orphan-pixel", "doubled-line"} {
		if want(id) {
			pixelRules = append(pixelRules, id)
		}
	}
	if len(pixelRules) > 0 {
		fix := func() error { return fixPixels(ctx, pixelRules) }
		if args.Bool("all-frames") {
			fix = func() error { return fixFrames(ctx, args, pixelRules) }
		}
		if err := fix(); err != nil {
			return err
		}
	}
	if whole && want("unused-color") {
		return removeUnused(ctx)
	}
	return nil
}

// fixFrames runs fixPixels on every frame of the target layer. A linked cel
// is skipped: it shows the pixels of another frame, which are fixed there.
func fixFrames(ctx *Ctx, args Args, rules []string) error {
	frame, mask := ctx.Frame, ctx.mask
	defer func() { ctx.Frame, ctx.mask = frame, mask }()
	for f := range ctx.Doc.Frames {
		if ctx.Doc.LinkOf(ctx.Layer, f) >= 0 {
			continue
		}
		ctx.Frame = f
		if args.Has(MaskArg.Name) {
			// A layer's mask is where it has pixels in the frame being fixed.
			if err := ctx.setMask(args[MaskArg.Name]); err != nil {
				return err
			}
		}
		if err := fixPixels(ctx, rules); err != nil {
			return err
		}
	}
	return nil
}

// protectedEntry reports whether palette rm would refuse to remove entry k:
// it is a step of a ramp or overridden by a variant.
func protectedEntry(d *doc.Doc, k doc.Index) bool {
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

// removeEntry runs palette rm on entry k, repainting its pixels with
// replace (or leaving it unused when replace is 0, which rm only allows for
// an entry nobody uses).
func removeEntry(ctx *Ctx, k, replace doc.Index) error {
	a := Args{"entry": "key:" + ctx.Doc.Palette.Entries[k].Key}
	if replace != doc.Transparent {
		a["replace"] = "key:" + ctx.Doc.Palette.Entries[replace].Key
	}
	return paletteRmOp{}.Apply(ctx, a)
}

// mergeNearDuplicates merges each near-duplicate pair into its earlier
// color, one pair at a time, looking again after each merge because the
// palette has moved. A pair whose later color is a ramp step or overridden
// by a variant is left for the person: palette rm refuses to remove those.
func mergeNearDuplicates(ctx *Ctx) error {
	d := ctx.Doc
	for {
		merged := false
		for _, p := range lint.NearDuplicates(d) {
			if protectedEntry(d, p.B) {
				continue
			}
			if err := removeEntry(ctx, p.B, p.A); err != nil {
				return err
			}
			merged = true
			break
		}
		if !merged {
			return nil
		}
	}
}

// removeUnused removes the palette entries no pixel uses, from the last to
// the first so the indices still to remove don't move. Ramp steps and
// variant overrides stay: they are designed, not forgotten.
func removeUnused(ctx *Ctx) error {
	d := ctx.Doc
	unused := lint.Unused(d)
	for _, k := range slices.Backward(unused) {
		if protectedEntry(d, k) {
			continue
		}
		if err := removeEntry(ctx, k, doc.Transparent); err != nil {
			return err
		}
	}
	return nil
}

// fixPixels lints the target cel with rules and repairs the findings in one
// pass, reading a snapshot, so a fix never changes what another one sees. A
// pixel is fixed once, by the first rule that claims it.
//
//   - stray-alpha snaps the colors that [lint] allow_alpha doesn't list: a
//     pixel under half opaque (alpha below 128) is
//     erased, and a pixel from half up gets the fully opaque palette color
//     with the same RGB. With no such color it is left, because adding one
//     here would make off-palette ask for a name.
//   - orphan-pixel absorbs: the pixel takes the color of the ring around it.
//   - doubled-line clears the corner pixel, when nothing is on the outside of
//     the bend. Otherwise it is part of a shape, such as a band of shading,
//     and is left. It is also left when clearing it would open a hole between
//     layers.
//
// It fails with layer_locked when the layer is locked and there is
// something to fix, like every op that writes pixels.
func fixPixels(ctx *Ctx, rules []string) error {
	d := ctx.Doc
	pix := slices.Clone(d.Pixels(ctx.Layer, ctx.Frame))
	if len(pix) == 0 {
		return nil // an empty cel has nothing to fix
	}
	fixed := map[int]bool{}
	set := func(x, y int, v doc.Index) {
		if i := y*d.W + x; !fixed[i] && pix[i] != v {
			fixed[i] = true
			ctx.Set(x, y, v)
		}
	}
	findings := lint.RunScoped(&lint.Input{Doc: d, Pix: pix}, rules, lint.PixelRules)
	if len(findings) > 0 {
		if err := writable(ctx); err != nil {
			return err
		}
	}
	// The findings are in the order of fixOrder, so that when two rules want
	// the same pixel the first of them gets it.
	slices.SortStableFunc(findings, func(a, b lint.Finding) int {
		return slices.Index(fixOrder, a.Rule) - slices.Index(fixOrder, b.Rule)
	})
	snapped := false
	for _, f := range findings {
		switch f.Rule {
		case "stray-alpha":
			if snapped {
				continue // a finding names one color; the first one snaps every such pixel
			}
			snapped = true
			e := d.Palette.Entries
			for i, p := range pix {
				if !lint.Stray(d, p) {
					continue
				}
				x, y := i%d.W, i/d.W
				if e[p].Color.A < 128 {
					set(x, y, doc.Transparent)
				} else if twin, ok := lint.OpaqueTwin(d, p); ok {
					set(x, y, twin)
				}
			}
		case "orphan-pixel":
			x, y := f.At[0], f.At[1]
			set(x, y, pix[(y-1)*d.W+x-1]) // the ring is one color (orphanPixel)
		case "doubled-line":
			x, y := f.At[0], f.At[1]
			if lint.OpenCorner(d, pix, x, y) && !opensHole(ctx, x, y) {
				set(x, y, doc.Transparent)
			}
		}
	}
	return nil
}

// opensHole reports whether clearing the target cel's pixel at x,y would
// leave a see-through pixel with drawing on all four sides: no other
// visible layer has a pixel there, but some visible layer does next to it on
// every side. A cel that other frames link to is looked at in each of them,
// since clearing the pixel clears it there too.
func opensHole(ctx *Ctx, x, y int) bool {
	for f := range ctx.Doc.Frames {
		if sharedCel(ctx.Doc, ctx.Layer, f) == sharedCel(ctx.Doc, ctx.Layer, ctx.Frame) && opensHoleIn(ctx, f, x, y) {
			return true
		}
	}
	return false
}

// sharedCel is the frame whose cel holds the pixels layer shows in frame.
func sharedCel(d *doc.Doc, layer, frame int) int {
	if f := d.LinkOf(layer, frame); f >= 0 {
		return f
	}
	return frame
}

func opensHoleIn(ctx *Ctx, frame, x, y int) bool {
	d := ctx.Doc
	drawn := func(x, y int, other bool) bool {
		if x < 0 || y < 0 || x >= d.W || y >= d.H {
			return false
		}
		for l := range d.Layers {
			if other && l == ctx.Layer || !d.Layers[l].Visible && l != ctx.Layer {
				continue
			}
			if d.Pixel(l, frame, x, y) != doc.Transparent {
				return true
			}
		}
		return false
	}
	return !drawn(x, y, true) && drawn(x-1, y, false) && drawn(x+1, y, false) && drawn(x, y-1, false) && drawn(x, y+1, false)
}
