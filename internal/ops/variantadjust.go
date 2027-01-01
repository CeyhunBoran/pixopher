package ops

import (
	"fmt"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/lint"
)

// The defaults and limits of the adjustments of `variant add`.
const (
	defaultTintAmount = 0.5
	maxVariantHue     = 180
	maxCloseListed    = 6 // ramps that the warning about close steps names
)

// adjustFlags are the flags of variant add that change colors by a rule, and
// pickFlags those that say which colors.
var (
	adjustFlags = []string{"tint", "darken", "hue-shift"}
	pickFlags   = []string{"keep", "only"}
)

// adjustArgs reads the adjustment that args ask for; ok is false without one.
func adjustArgs(d *doc.Doc, args Args) (a color.Adjustment, ok bool, err error) {
	ok = slices.ContainsFunc(adjustFlags, args.Has)
	if !ok {
		for _, f := range pickFlags {
			if args.Has(f) {
				return a, false, errs.New(errs.Usage, "--%s says which colors to adjust, and nothing adjusts them", f).
					WithHint("add --tint, --darken or --hue-shift").WithArg(f)
			}
		}
	}
	if args.Has("amount") && !args.Has("tint") {
		return a, false, errs.New(errs.Usage, "--amount says how much of --tint to mix in").
			WithHint("add --tint <color>, or use --darken").WithArg("amount")
	}
	share := func(name string) (float64, error) {
		n := args.Number(name)
		if n < 0 || n > NumberScale {
			return 0, errs.New(errs.Usage, "--%s is 0 to 1", name).WithArg(name)
		}
		return float64(n) / NumberScale, nil
	}
	if args.Has("tint") {
		c, err := color.Resolve(d, args.String("tint"))
		if err != nil {
			return a, false, withArg(err, "tint")
		}
		if c.Color.A != 255 {
			return a, false, errs.New(errs.Usage, "the tint %q is see-through", args.String("tint")).
				WithHint("give a solid color, such as #2a3f7a, and say how much of it with --amount").WithArg("tint")
		}
		a.Tint, a.Amount = c.Color, defaultTintAmount
		if args.Has("amount") {
			if a.Amount, err = share("amount"); err != nil {
				return a, false, err
			}
		}
	}
	if args.Has("darken") {
		if a.Darken, err = share("darken"); err != nil {
			return a, false, err
		}
	}
	if args.Has("hue-shift") {
		a.Hue = float64(args.Number("hue-shift")) / NumberScale
		if a.Hue < -maxVariantHue || a.Hue > maxVariantHue {
			return a, false, errs.New(errs.Usage, "--hue-shift is -%d to %d degrees", maxVariantHue, maxVariantHue).WithArg("hue-shift")
		}
	}
	return a, ok, nil
}

// pickEntries returns the entries that the flag arg names: a comma-separated
// list of ramps and palette entries. A ramp comes before an entry of its name.
// shared says which of them other ramps hold too, as "roof (M)", for the ramps
// in the list.
func pickEntries(d *doc.Doc, arg, text string) (picked map[doc.Index]bool, shared []string, err error) {
	picked = map[doc.Index]bool{}
	ramps, ofRamps := map[string]bool{}, map[doc.Index]bool{}
	for name := range strings.SplitSeq(text, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, nil, errs.New(errs.Usage, "--%s has an empty name", arg).
				WithHint("write ramps and palette entries separated by commas, such as lantern,window").WithArg(arg)
		}
		if r, ok := d.Ramps[name]; ok {
			ramps[name] = true
			for _, s := range r.Steps {
				picked[s], ofRamps[s] = true, true
			}
			continue
		}
		i, err := entryArg(d, arg, name)
		if err != nil {
			if best := color.Closest(name, doc.SortedKeys(d.Ramps)); best != "" {
				return nil, nil, errs.New(errs.UnknownColor, "no ramp or palette entry named %q", name).
					WithHint("did you mean %q?", best).WithArg(arg)
			}
			return nil, nil, err
		}
		picked[i] = true
	}
	for _, name := range doc.SortedKeys(d.Ramps) {
		if ramps[name] {
			continue
		}
		var keys []string
		for _, s := range d.Ramps[name].Steps {
			if ofRamps[s] && !slices.Contains(keys, d.Palette.Entries[s].Key) {
				keys = append(keys, d.Palette.Entries[s].Key)
			}
		}
		if len(keys) > 0 {
			shared = append(shared, fmt.Sprintf("%s (%s)", name, strings.Join(keys, " ")))
		}
	}
	return picked, shared, nil
}

// adjustPalette changes the colors of p, a palette of d's entries in other
// colors, as a says, where --only and --keep let it.
func adjustPalette(ctx *Ctx, args Args, a color.Adjustment, p []doc.Entry) error {
	d := ctx.Doc
	var only, keep map[doc.Index]bool
	for _, f := range []struct {
		name, does string
		to         *map[doc.Index]bool
	}{{"only", "change", &only}, {"keep", "keep their color", &keep}} {
		if !args.Has(f.name) {
			continue
		}
		picked, shared, err := pickEntries(d, f.name, args.String(f.name))
		if err != nil {
			return err
		}
		if len(shared) > 0 {
			ctx.Warn("--%s: other ramps share steps that %s too: %s", f.name, f.does, strings.Join(shared, ", "))
		}
		*f.to = picked
	}
	for i := 1; i < len(p); i++ {
		v := doc.Index(i)
		if p[i].Color.A != 0 && !keep[v] && (only == nil || only[v]) {
			p[i].Color = a.Apply(p[i].Color)
		}
	}
	return nil
}

// warnCloseSteps warns about neighbors on a ramp that could be told apart in
// d's own colors and can't in those of p. The limit is that of near-duplicate
// colors and not the higher one of low-contrast-ramp: a night has less contrast
// than the day on purpose.
func warnCloseSteps(ctx *Ctx, name string, p []doc.Entry) {
	d := ctx.Doc
	limit := d.Lint.NearDuplicateDE
	if limit == 0 {
		limit = lint.DefaultNearDuplicateDE
	}
	n := 0
	var ramps []string
	for _, ramp := range doc.SortedKeys(d.Ramps) {
		steps := d.Ramps[ramp].Steps
		var pairs []string
		for i := range len(steps) - 1 {
			a, b := steps[i], steps[i+1]
			if p[a].Color.A == 0 || p[a].Color.A != p[b].Color.A ||
				color.DeltaE(p[a].Color, p[b].Color) >= limit || color.DeltaE(d.Palette.Entries[a].Color, d.Palette.Entries[b].Color) < limit {
				continue
			}
			pairs = append(pairs, fmt.Sprintf("%d-%d", i, i+1))
		}
		if len(pairs) > 0 {
			n += len(pairs)
			ramps = append(ramps, ramp+" "+strings.Join(pairs, " "))
		}
	}
	if n == 0 {
		return
	}
	more := ""
	if extra := len(ramps) - maxCloseListed; extra > 0 {
		ramps, more = ramps[:maxCloseListed], fmt.Sprintf(" and %d more ramps", extra)
	}
	ctx.Warn("in %s, neighboring ramp steps look the same (ΔE under %v): %s%s; less --amount or --darken keeps them apart", name, limit, strings.Join(ramps, ", "), more)
}
