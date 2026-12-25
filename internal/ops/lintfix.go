package ops

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/lint"
	"github.com/CeyhunBoran/pixopher/palettes"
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
	count := map[string]int{}

	if whole && want("near-duplicate-color") {
		if count["near-duplicate-color"], err = mergeNearDuplicates(ctx); err != nil {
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
		err := eachFrame(ctx, args, func() error {
			if args.Bool("all-frames") && d.LinkOf(ctx.Layer, ctx.Frame) >= 0 {
				return nil // it shows the pixels of another frame, which are fixed there
			}
			return fixPixels(ctx, pixelRules, count)
		})
		if err != nil {
			return err
		}
	}
	var gone []string
	had := d.Palette.Len()
	if whole && want("unused-color") {
		gone = removeUnusedRamps(d)
		if count["unused-color"], err = removeUnused(ctx); err != nil {
			return err
		}
	}

	var fixed []RuleCount
	for _, id := range fixOrder {
		if count[id] > 0 {
			fixed = append(fixed, RuleCount{id, count[id]})
		}
	}
	ctx.fixed = AddCounts(ctx.fixed, fixed)
	if len(gone) > 0 {
		what := "ramp"
		if len(gone) > 1 {
			what = "ramps"
		}
		ctx.Warn("removed the %s %s too, which nothing uses", what, strings.Join(gone, ", "))
	}
	warnEmptied(ctx, had)
	if len(pixelRules) > 0 {
		ctx.left = append(ctx.left, LeftCheck{d.Layers[ctx.Layer].Name, ctx.Frame, args, pixelRules})
	}
	return nil
}

// RuleCount is how much `lint fix` changed for one rule: pixels, or for the
// rules about the palette the colors that are gone.
type RuleCount struct {
	Rule  string `json:"rule"`
	Count int    `json:"count"`
}

// AddCounts adds the counts of b to those of a, in the order that the rules are
// fixed in. The result is never nil.
func AddCounts(a, b []RuleCount) []RuleCount {
	out := []RuleCount{}
	for _, id := range fixOrder {
		n := 0
		for _, c := range slices.Concat(a, b) {
			if c.Rule == id {
				n += c.Count
			}
		}
		if n > 0 {
			out = append(out, RuleCount{id, n})
		}
	}
	return out
}

// LeftCheck is one lint fix that ran: on which layer and frame, with which
// arguments, and for which rules about pixels.
type LeftCheck struct {
	layer string
	frame int
	args  Args
	rules []string
}

// LeftWarnings are the warnings about what the lint fix calls of checks left on
// other layers of d. d is the document at the end of the run, so a layer that a
// later line of a script repaired gets none.
func LeftWarnings(d *doc.Doc, checks []LeftCheck) []string {
	var out []string
	for _, c := range checks {
		l := d.LayerIndex(c.layer)
		if l < 0 || c.frame >= len(d.Frames) {
			continue // a later line removed it
		}
		ctx := NewCtx(d, l, c.frame)
		if c.args.Has(MaskArg.Name) && ctx.setMask(c.args[MaskArg.Name]) != nil {
			continue // the layer it was masked by is gone
		}
		if warnLeft(ctx, c.args, c.rules) != nil {
			continue
		}
		for _, w := range ctx.Warnings() {
			if !slices.Contains(out, w) {
				out = append(out, w)
			}
		}
	}
	return out
}

// sameScope is the flags that make another lint fix look where the one with args
// did: its rules, frames and mask.
func sameScope(ctx *Ctx, args Args) string {
	d := ctx.Doc
	var out string
	if args.Has("rule") {
		only, _ := ruleList(args) // Apply has checked it
		out += " --rule " + strings.Join(only, ",")
	}
	if _, active := Target(d); args.Bool("all-frames") {
		out += " --all-frames"
	} else if ctx.Frame != active {
		out += " --frame " + strconv.Itoa(ctx.Frame)
	}
	switch m := args[MaskArg.Name].(type) {
	case string:
		out += " --mask " + Quote(m)
	case doc.Rect:
		for _, name := range slices.Sorted(maps.Keys(d.Regions)) {
			if d.Regions[name] == m {
				return out + " --mask " + Quote("%"+name)
			}
		}
	}
	return out
}

// warnLeft warns about the findings of rules that `lint` still has for pixels
// of other layers: lint reads all the visible layers, and lint fix only one. It
// looks where the fixes looked, in the same frames and inside the mask.
func warnLeft(ctx *Ctx, args Args, rules []string) error {
	d := ctx.Doc
	type spot struct {
		rule string
		x, y int
	}
	// left counts the findings by layer and rule, apart for those that
	// lint fix would clear on that layer.
	left := make([][2]map[string]int, len(d.Layers))
	err := eachFrame(ctx, args, func() error {
		v, err := readView(d, Args{"composite": true, "frame": strconv.Itoa(ctx.Frame)})
		if err != nil {
			return err
		}
		fixes := map[int]map[spot]bool{} // by layer
		seen := map[[2]int]bool{}        // stray colors counted, by layer: lint has one finding per color
		add := func(rule string, x, y int) {
			l := topLayer(d, ctx.Frame, x, y)
			if l < 0 || l == ctx.Layer || !ctx.Open(x, y) {
				return
			}
			if rule == "stray-alpha" {
				k := [2]int{l, int(v.at(d, x, y))}
				if seen[k] {
					return
				}
				seen[k] = true
			}
			if fixes[l] == nil {
				fixes[l] = map[spot]bool{}
				// On a copy, because one fix can make way for the next.
				repeatFixes(NewCtx(d.Clone(), l, ctx.Frame), rules, func(rule string, x, y int) {
					fixes[l][spot{rule, x, y}] = true
				})
			}
			by := &left[l][0]
			if !fixes[l][spot{rule, x, y}] {
				by = &left[l][1]
			}
			if *by == nil {
				*by = map[string]int{}
			}
			(*by)[rule]++
		}
		for _, f := range lint.RunScoped(&lint.Input{Doc: d, Pix: v.pix}, rules, lint.PixelRules) {
			if f.Rule != "stray-alpha" { // it has one position for all the pixels of a color
				add(f.Rule, f.At[0], f.At[1])
			}
		}
		if slices.Contains(rules, "stray-alpha") {
			for i, p := range v.pix {
				if lint.Stray(d, p) {
					add("stray-alpha", i%d.W, i/d.W)
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	list := func(by map[string]int) string {
		var out []string
		for _, id := range rules {
			if by[id] > 0 {
				out = append(out, fmt.Sprintf("%s (%d)", id, by[id]))
			}
		}
		return strings.Join(out, ", ")
	}
	for l, by := range left {
		name := Quote(d.Layers[l].Name)
		if len(by[0]) > 0 {
			unlock := ""
			if d.Layers[l].Locked {
				unlock = fmt.Sprintf("; it is locked, so `layer unlock %s` first", name)
			}
			ctx.Warn("lint still finds %s on layer %s: lint fix repairs one layer, so run `lint fix --layer %s%s` too%s",
				list(by[0]), name, name, sameScope(ctx, args), unlock)
		}
		if len(by[1]) > 0 {
			ctx.Warn("lint still finds %s on layer %s, which lint fix can't repair there: leave it if it is a deliberate detail", list(by[1]), name)
		}
	}
	return nil
}

// topLayer is the topmost visible layer with a pixel at x,y in frame, or -1.
func topLayer(d *doc.Doc, frame, x, y int) int {
	for l := range slices.Backward(d.Layers) {
		if d.Layers[l].Art() && d.Pixel(l, frame, x, y) != doc.Transparent {
			return l
		}
	}
	return -1
}

// eachFrame calls do with the target frame of the call, or with --all-frames
// for every frame, as ctx.Frame and with the mask as it is there.
func eachFrame(ctx *Ctx, args Args, do func() error) error {
	if !args.Bool("all-frames") {
		return do()
	}
	frame, mask := ctx.Frame, ctx.mask
	defer func() { ctx.Frame, ctx.mask = frame, mask }()
	for f := range ctx.Doc.Frames {
		ctx.Frame = f
		if args.Has(MaskArg.Name) {
			// A layer's mask is where it has pixels in the frame being fixed.
			if err := ctx.setMask(args[MaskArg.Name]); err != nil {
				return err
			}
		}
		if err := do(); err != nil {
			return err
		}
	}
	return nil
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
// by a variant is left for the person: palette rm refuses to remove those. It
// returns how many colors are gone.
func mergeNearDuplicates(ctx *Ctx) (int, error) {
	d := ctx.Doc
	for n := 0; ; n++ {
		merged := false
		for _, p := range lint.NearDuplicates(d, palettes.Entries()) {
			if lint.Protected(d, p.B) {
				continue
			}
			if err := removeEntry(ctx, p.B, p.A); err != nil {
				return n, err
			}
			merged = true
			break
		}
		if !merged {
			return n, nil
		}
	}
}

// removeUnused removes the palette entries no pixel uses, from the last to
// the first so the indices still to remove don't move. Ramp steps and
// variant overrides stay: they are designed, not forgotten. It returns how many
// are gone.
func removeUnused(ctx *Ctx) (int, error) {
	d := ctx.Doc
	n := 0
	unused := lint.Unused(d)
	for _, k := range slices.Backward(unused) {
		if lint.Protected(d, k) {
			continue
		}
		if err := removeEntry(ctx, k, doc.Transparent); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// fixPixels repairs the target cel with pixelFixes, and counts the pixels that
// changed by rule. It fails with layer_locked when the layer is locked and has a
// finding, like every op that writes pixels.
func fixPixels(ctx *Ctx, rules []string, count map[string]int) error {
	d := ctx.Doc
	pix := d.Pixels(ctx.Layer, ctx.Frame)
	if len(pix) == 0 {
		return nil // an empty cel has nothing to fix
	}
	if len(lint.RunScoped(&lint.Input{Doc: d, Pix: pix}, rules, lint.PixelRules)) > 0 {
		if err := writable(ctx); err != nil {
			return err
		}
	}
	counted := map[int]bool{} // a pixel fixed twice counts once
	done := repeatFixes(ctx, rules, func(rule string, x, y int) {
		if i := y*d.W + x; !counted[i] {
			counted[i] = true
			count[rule]++
		}
	})
	if !done {
		ctx.Warn("lint fix stopped after %d rounds, with more to fix: run it again", maxFixRounds)
	}
	return nil
}

// maxFixRounds is a limit on the rounds of repeatFixes. Each round ends with
// fewer borders between colors or fewer pixels, so the rounds do end, but a
// long staircase could take one for every step.
const maxFixRounds = 100

// repeatFixes applies pixelFixes to the target cel of ctx until a round changes
// nothing, since a fix can uncover another finding: the corner behind a corner.
// It calls fixed for each pixel changed, and returns false when it gave up.
func repeatFixes(ctx *Ctx, rules []string, fixed func(rule string, x, y int)) bool {
	for range maxFixRounds {
		changed := false
		pixelFixes(ctx.Doc, ctx.Layer, ctx.Frame, rules, func(rule string, x, y int, v doc.Index) {
			if ctx.Set(x, y, v) {
				changed = true
				fixed(rule, x, y)
			}
		})
		if !changed {
			return true
		}
	}
	return false
}

// pixelFixes lints the cel (layer, frame) with rules and calls fix for every
// pixel that repairs a finding, with the rule and the pixel's new value. It reads
// a snapshot of the cel, so a fix never changes what another one sees. A pixel
// is fixed once, by the first rule that claims it.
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
func pixelFixes(d *doc.Doc, layer, frame int, rules []string, fix func(rule string, x, y int, v doc.Index)) {
	pix := slices.Clone(d.Pixels(layer, frame))
	if len(pix) == 0 {
		return
	}
	fixed := map[int]bool{}
	set := func(rule string, x, y int, v doc.Index) {
		if i := y*d.W + x; !fixed[i] && pix[i] != v {
			fixed[i] = true
			fix(rule, x, y, v)
		}
	}
	findings := lint.RunScoped(&lint.Input{Doc: d, Pix: pix}, rules, lint.PixelRules)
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
					set(f.Rule, x, y, doc.Transparent)
				} else if twin, ok := lint.OpaqueTwin(d, p); ok {
					set(f.Rule, x, y, twin)
				}
			}
		case "orphan-pixel":
			x, y := f.At[0], f.At[1]
			set(f.Rule, x, y, pix[(y-1)*d.W+x-1]) // the ring is one color (orphanPixel)
		case "doubled-line":
			x, y := f.At[0], f.At[1]
			if lint.OpenCorner(d, pix, x, y) && !opensHole(d, layer, frame, x, y) {
				set(f.Rule, x, y, doc.Transparent)
			}
		}
	}
}

// opensHole reports whether clearing the pixel at x,y of the cel (layer,
// frame) would
// leave a see-through pixel with drawing on all four sides: no other
// visible layer has a pixel there, but some visible layer does next to it on
// every side. A cel that other frames link to is looked at in each of them,
// since clearing the pixel clears it there too.
func opensHole(d *doc.Doc, layer, frame, x, y int) bool {
	for f := range d.Frames {
		if sharedCel(d, layer, f) == sharedCel(d, layer, frame) && opensHoleIn(d, layer, f, x, y) {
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

func opensHoleIn(d *doc.Doc, layer, frame, x, y int) bool {
	drawn := func(x, y int, other bool) bool {
		if x < 0 || y < 0 || x >= d.W || y >= d.H {
			return false
		}
		for l := range d.Layers {
			if other && l == layer || !d.Layers[l].Art() && l != layer {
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
