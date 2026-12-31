package ops

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/lint"
)

func init() { Default.Register(rampGenOp{}) }

// Limits and defaults of `ramp gen`.
const (
	DefaultRampSteps = 5
	MaxRampSteps     = 16
	DefaultHueShift  = "10"
	MaxHueShift      = 60
)

// stepName is the name ramp gen gives step i of the ramp called ramp.
func stepName(ramp string, i int) string { return fmt.Sprintf("%s_%d", ramp, i) }

type rampGenOp struct{}

func (rampGenOp) Spec() Spec {
	return Spec{
		Name: "ramp gen", Group: "palette", Mutates: true,
		Summary: "Generate a ramp from one color, with new palette entries name_0 (darkest) and up",
		Args: []ArgSpec{
			{Name: "name", Kind: KindString, Required: true, Help: "name of the ramp, and the prefix of its entries"},
			{Name: "base", Kind: KindColor, Required: true, Help: "the color the ramp is built around; it is one of the steps, the middle one unless it is very light or dark"},
			{Name: "steps", Kind: KindInt, Flag: true, Help: fmt.Sprintf("how many colors, 2 to %d (default: the number of --keys, else %d)", MaxRampSteps, DefaultRampSteps)},
			{Name: "hue-shift", Kind: KindNumber, Flag: true, Default: DefaultHueShift, Help: fmt.Sprintf("degrees the hue turns per step, toward blue-purple in the dark and yellow in the light, 0 to %d", MaxHueShift)},
			{Name: "keys", Kind: KindString, Flag: true, Help: `palette keys for the steps, darkest first, such as "S s t T" (default: free keys)`},
			{Name: "if-missing", Kind: KindBool, Flag: true, Help: "keep a ramp that already has this name, whatever its colors, instead of failing"},
		},
		Examples: []string{"ramp gen skin '#e0a070'", "ramp gen skin '#e0a070' --steps 4 --hue-shift 12 --keys 'S s t T'", "ramp gen moss green", "ramp gen steel '#959e9d' --if-missing"},
	}
}

func (rampGenOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	name := args.String("name")
	if err := nameArg("name", name); err != nil {
		return err
	}
	old, exists := d.Ramps[name]
	if exists && !args.Bool("if-missing") {
		// Not "ramp rm": the entries name_0 and up would stay and be in the way.
		return errs.New(errs.AlreadyExists, "ramp %q already exists", name).
			WithHint("it has %d steps; use it (--if-missing keeps it instead of failing), or pick another name", len(old.Steps)).WithArg("name")
	}
	keys := strings.Fields(args.String("keys"))
	n := DefaultRampSteps
	switch {
	case args.Has("steps"):
		n = args.Int("steps")
		if args.Has("keys") && len(keys) != n {
			return errs.New(errs.Usage, "--keys has %d keys for %d steps", len(keys), n).
				WithHint("give one key per step, separated by spaces").WithArg("keys")
		}
	case args.Has("keys"):
		n = len(keys)
	}
	if n < 2 || n > MaxRampSteps {
		arg := "steps"
		if !args.Has("steps") {
			arg = "keys"
		}
		return errs.New(errs.Usage, "a ramp has 2 to %d steps, not %d", MaxRampSteps, n).WithArg(arg)
	}
	shift := float64(args.Number("hue-shift")) / NumberScale
	if shift < 0 || shift > MaxHueShift {
		return errs.New(errs.Usage, "--hue-shift is 0 to %d degrees", MaxHueShift).WithArg("hue-shift")
	}
	if exists {
		keepRamp(ctx, name, n, keys)
		return nil
	}
	base, err := color.Resolve(d, args.String("base"))
	if err != nil {
		if e, ok := errors.AsType[*errs.Error](err); ok {
			e.Arg = "base"
		}
		return err
	}
	if base.Color.A == 0 {
		return errs.New(errs.InvalidColor, "a ramp can't be built around a transparent color").WithArg("base")
	}

	// The steps are at least as far apart as lint asks of this document.
	least := d.Lint.LowContrastDE
	if least == 0 {
		least = lint.DefaultLowContrastDE
	}
	colors, at, ok := color.Ramp(base.Color, n, shift, least)
	if !ok {
		e := errs.New(errs.Usage, "%d steps from %s can't be told apart: neighbors must differ by %v (ΔE)", n, color.Hex(base.Color), least).WithArg("steps")
		for m := n - 1; m >= 2; m-- {
			if _, _, fits := color.Ramp(base.Color, m, shift, least); fits {
				return e.WithHint("use at most %d steps, or lower the limit with lint config set low_contrast_delta_e <n>", m)
			}
		}
		return e.WithHint("lower the limit with lint config set low_contrast_delta_e <n>")
	}

	had := d.Palette.Len()
	steps := make([]doc.Index, n)
	for i, c := range colors {
		entry := stepName(name, i)
		if err := nameArg("name", entry); err != nil {
			return err
		}
		if err := nameFree(d, "name", entry, -1); err != nil {
			return err
		}
		var key string
		if args.Has("keys") {
			key = keys[i]
			if err := newKey(d, "keys", key); err != nil {
				return err
			}
		} else {
			e, err := d.Palette.AutoEntry(c, d.KeyWidth)
			if err != nil {
				return err
			}
			key = e.Key
		}
		steps[i] = doc.Index(d.Palette.Len())
		d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: key, Name: entry, Color: c})
	}
	d.Ramps[name] = doc.Ramp{Steps: steps, Base: at}
	ctx.ramp, ctx.ramps = new(rampReport(d, d.Ramps[name])), append(ctx.ramps, name)
	warnTwin(ctx, steps[at], had)
	return nil
}

// keepRamp reports the ramp called name, which ramp gen --if-missing leaves as
// it is, and warns when its steps or keys are not the n steps and the keys
// asked for: later lines may count on those.
func keepRamp(ctx *Ctx, name string, n int, keys []string) {
	r := rampReport(ctx.Doc, ctx.Doc.Ramps[name])
	ctx.ramp, ctx.ramps = &r, append(ctx.ramps, name)
	var differs []string
	if len(r.Steps) != n {
		differs = append(differs, fmt.Sprintf("%d steps, not %d", len(r.Steps), n))
	}
	if len(keys) > 0 && !slices.Equal(keys, r.Steps) {
		differs = append(differs, fmt.Sprintf("the keys %s, not %s", strings.Join(r.Steps, " "), strings.Join(keys, " ")))
	}
	if len(differs) > 0 {
		ctx.Warn("ramp %s was there already and is kept: it has %s", name, strings.Join(differs, ", and "))
	}
}

// warnTwin warns when one of the first had entries has the color of base, the
// base step of a new ramp: a grid names the first of the two for both. Of
// several, it names one that palette tidy merges into the ramp.
func warnTwin(ctx *Ctx, base doc.Index, had int) {
	d := ctx.Doc
	twin, merges := doc.Transparent, false
	for v := doc.Index(1); int(v) < had && !merges; v++ {
		if d.Palette.Entries[v].Color != d.Palette.Entries[base].Color {
			continue
		}
		if merges = lint.SameLook(d, v, base) && !lint.Protected(d, v); merges || twin == doc.Transparent {
			twin = v
		}
	}
	if twin == doc.Transparent {
		return
	}
	e, what := d.Palette.Entries[twin], "palette tidy merges the two"
	if !merges {
		what = "both stay, because each belongs to a ramp or a variant"
	}
	ctx.Warn("palette entry %s (key %s) already has the base color, which is now %s too; %s", e.Name, e.Key, d.Palette.Entries[base].Name, what)
}
