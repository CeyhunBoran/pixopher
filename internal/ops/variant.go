package ops

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

func init() {
	for _, op := range []Op{variantAddOp{}, variantListOp{}, variantRmOp{}} {
		Default.Register(op)
	}
}

// UnknownVariant is the error for a variant d doesn't have, naming arg.
func UnknownVariant(d *doc.Doc, arg, name string) error {
	e := errs.New(errs.UnknownVariant, "no variant named %q", name).WithArg(arg)
	if best := color.Closest(name, doc.SortedKeys(d.Variants)); best != "" {
		return e.WithHint("did you mean %q?", best)
	}
	return e.WithHint("see `pixopher variant list`")
}

// rampArg finds the ramp called name. Errors name arg.
func rampArg(d *doc.Doc, arg, name string) (doc.Ramp, error) {
	r, ok := d.Ramps[name]
	if ok {
		return r, nil
	}
	e := errs.New(errs.UnknownColor, "no ramp named %q", name).WithArg(arg)
	if best := color.Closest(name, doc.SortedKeys(d.Ramps)); best != "" {
		e = e.WithHint("did you mean %q?", best)
	}
	return r, e
}

// splitPair splits "left=right". The first character is always part of
// left, so that the key "=" can be written. Errors name arg.
func splitPair(arg, text string) (left, right string, err error) {
	if i := strings.Index(text[min(1, len(text)):], "="); i >= 0 && i+2 < len(text) {
		return text[:i+1], text[i+2:], nil
	}
	return "", "", errs.New(errs.Usage, "%q is not name=value", text).
		WithHint("write pairs such as glass=liquid; several are separated by spaces inside quotes").WithArg(arg)
}

type variantAddOp struct{}

func (variantAddOp) Spec() Spec {
	return Spec{
		Name: "variant add", Group: "palette", Mutates: true,
		Summary: "Add a recolor variant: palette overrides, without copying any pixels",
		Args: []ArgSpec{
			{Name: "name", Kind: KindString, Required: true, Help: "variant name"},
			{Name: "ramp", Kind: KindString, Flag: true, Help: `new colors per ramp, one per step: "glass=#29366f,#3b5dc9 liquid=#000,#fff"`, Several: "glass=#29366f,#3b5dc9 liquid=#000,#fff"},
			{Name: "set", Kind: KindString, Flag: true, Help: `new colors per palette entry: "shine=#94b0c2 ink=#000"`, Several: "shine=#94b0c2 ink=#000"},
			{Name: "swap", Kind: KindString, Flag: true, Help: `give a ramp the colors another of its length has now: "leaves=snow bark=stone"`, Several: "leaves=snow bark=stone"},
			{Name: "from", Kind: KindString, Flag: true, Help: "start with the colors of this variant instead of the document's own"},
			{Name: "tint", Kind: KindColor, Flag: true, Help: "mix this color into every color, such as a dark blue for a night"},
			{Name: "amount", Kind: KindNumber, Flag: true, Help: fmt.Sprintf("with --tint: how much of it, 0 to 1 (default %v)", defaultTintAmount)},
			{Name: "darken", Kind: KindNumber, Flag: true, Help: "mix black into every color, 0 to 1"},
			{Name: "hue-shift", Kind: KindNumber, Flag: true, Help: fmt.Sprintf("degrees to turn the hue of every color, -%d to %d: up goes from red to yellow, green and blue, down from green to yellow and red", maxVariantHue, maxVariantHue)},
			{Name: "keep", Kind: KindString, Flag: true, Help: "ramps and palette entries that --tint, --darken and --hue-shift leave alone, such as lantern,window", Several: "lantern,window"},
			{Name: "only", Kind: KindString, Flag: true, Help: "the only ramps and palette entries that --tint, --darken and --hue-shift change, such as leaf,grass", Several: "leaf,grass"},
		},
		Examples: []string{
			"variant add night --ramp 'glass=#29366f,#3b5dc9,#41a6f6' --set 'shine=#94b0c2'",
			"variant add winter --swap leaves=snow",
			"variant add frost --swap 'leaves=snow bark=stone'",
			"variant add night --tint '#2a3f7a' --amount 0.5 --darken 0.25 --keep lantern,window",
			"variant add autumn --hue-shift -50 --only leaf,grass",
			"variant add autumn_night --from autumn --tint '#2a3f7a' --darken 0.25",
		},
	}
}

func (variantAddOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	name := args.String("name")
	if err := nameArg("name", name); err != nil {
		return err
	}
	if name == doc.BaseVariant || name == doc.AllVariants {
		return errs.New(errs.Usage, "%q is reserved", name).
			WithHint("%s is the document's own palette and %s every variant", doc.BaseVariant, doc.AllVariants).WithArg("name")
	}
	if _, ok := d.Variants[name]; ok {
		return errs.New(errs.AlreadyExists, "variant %q already exists", name).
			WithHint("pick another name, or remove it first: variant rm %s", name).WithArg("name")
	}
	adjust, adjusts, err := adjustArgs(d, args)
	if err != nil {
		return err
	}
	// start is d in the colors that the variant begins with.
	start := d.WithVariant(doc.Variant{})
	if args.Has("from") {
		from, ok := d.Variants[args.String("from")]
		if !ok {
			return UnknownVariant(d, "from", args.String("from"))
		}
		start = d.WithVariant(from)
	}
	var swapped []string
	v := doc.Variant{Ramps: map[string][]doc.RGBA{}, Entries: map[string]doc.RGBA{}}
	twice := func(arg, what, n string) error {
		return errs.New(errs.Usage, "%s %q is given twice", what, n).WithArg(arg)
	}
	// each calls do with every pair of the flag arg.
	each := func(arg string, do func(left, right string) error) error {
		if !args.Has(arg) {
			return nil
		}
		fields := strings.Fields(args.String(arg))
		if len(fields) == 0 {
			return errs.New(errs.Usage, "--%s is empty", arg).WithArg(arg)
		}
		for _, f := range fields {
			left, right, err := splitPair(arg, f)
			if err != nil {
				return err
			}
			if err := do(left, right); err != nil {
				return err
			}
		}
		return nil
	}
	err = each("ramp", func(left, right string) error {
		r, err := rampArg(d, "ramp", left)
		if err != nil {
			return err
		}
		if _, ok := v.Ramps[left]; ok {
			return twice("ramp", "ramp", left)
		}
		texts := strings.Split(right, ",")
		if len(texts) != len(r.Steps) {
			return errs.New(errs.InvalidColor, "ramp %q has %d steps, got %d colors", left, len(r.Steps), len(texts)).
				WithHint("give one #hex color per step, darkest first, separated by commas").WithArg("ramp")
		}
		cs := make([]doc.RGBA, len(texts))
		for i, t := range texts {
			if cs[i], err = hexArg("ramp", t); err != nil {
				return err
			}
		}
		v.Ramps[left] = cs
		return nil
	})
	if err != nil {
		return err
	}
	err = each("swap", func(left, right string) error {
		to, err := rampArg(d, "swap", left)
		if err != nil {
			return err
		}
		from, err := rampArg(d, "swap", right)
		if err != nil {
			return err
		}
		if _, ok := v.Ramps[left]; ok {
			return twice("swap", "ramp", left)
		}
		if len(from.Steps) != len(to.Steps) {
			return errs.New(errs.InvalidColor, "ramp %q has %d steps and %q has %d", left, len(to.Steps), right, len(from.Steps)).
				WithHint("only ramps of the same length can be swapped").WithArg("swap")
		}
		cs := make([]doc.RGBA, len(from.Steps))
		for i, s := range from.Steps {
			cs[i] = start.Palette.Entries[s].Color
		}
		v.Ramps[left] = cs
		swapped = append(swapped, left)
		return nil
	})
	if err != nil {
		return err
	}
	err = each("set", func(left, right string) error {
		i, err := entryArg(d, "set", left)
		if err != nil {
			return err
		}
		entry := d.Palette.Entries[i].Name
		if _, ok := v.Entries[entry]; ok {
			return twice("set", "palette entry", entry)
		}
		v.Entries[entry], err = hexArg("set", right)
		return err
	})
	if err != nil {
		return err
	}
	if adjusts || args.Has("from") {
		// A rule works on colors that several ramps can share, so the variant
		// is stored as one color per entry.
		p := start.Palette.Entries
		take := func(ramps []string) {
			for _, name := range ramps {
				for i, s := range d.Ramps[name].Steps {
					p[s].Color = v.Ramps[name][i]
				}
				delete(v.Ramps, name)
			}
		}
		slices.Sort(swapped)
		take(swapped)
		if adjusts {
			if err := adjustPalette(ctx, args, adjust, p); err != nil {
				return err
			}
		}
		take(doc.SortedKeys(v.Ramps))
		for i := range p {
			if c, ok := v.Entries[p[i].Name]; ok {
				p[i].Color = c
			}
			if p[i].Color != d.Palette.Entries[i].Color {
				v.Entries[p[i].Name] = p[i].Color
			} else {
				delete(v.Entries, p[i].Name)
			}
		}
		if len(v.Entries) == 0 {
			return errs.New(errs.Usage, "the variant would have the document's own colors").
				WithHint("adjust more, or other colors").WithArg("name")
		}
		if adjusts {
			warnCloseSteps(ctx, name, p)
		}
		d.Variants[name] = v
		return nil
	}
	for _, entry := range doc.SortedKeys(v.Entries) {
		if _, ok := v.Ramps[entry]; ok {
			return errs.New(errs.Usage, "a variant can't override both a ramp and a palette entry named %q", entry).
				WithHint("give that color in the ramp's list, or rename the entry first: palette rename %s <name>", entry).WithArg("set")
		}
	}
	if len(v.Ramps) == 0 && len(v.Entries) == 0 {
		return errs.New(errs.Usage, "a variant needs --ramp, --set, --swap, --from, --tint, --darken or --hue-shift").WithArg("ramp")
	}
	d.Variants[name] = v
	return nil
}

type variantRmOp struct{}

func (variantRmOp) Spec() Spec {
	return Spec{
		Name: "variant rm", Group: "palette", Summary: "Remove a recolor variant", Mutates: true,
		Args:     []ArgSpec{{Name: "name", Kind: KindString, Required: true, Help: "variant name"}},
		Examples: []string{"variant rm night"},
	}
}

func (variantRmOp) Apply(ctx *Ctx, args Args) error {
	name := args.String("name")
	if _, ok := ctx.Doc.Variants[name]; !ok {
		return UnknownVariant(ctx.Doc, "name", name)
	}
	delete(ctx.Doc.Variants, name)
	return nil
}

type variantListOp struct{}

func (variantListOp) Spec() Spec {
	return Spec{
		Name: "variant list", Group: "palette", Summary: "List the recolor variants and what each overrides",
		Examples: []string{"variant list", "variant list --json"},
	}
}

// VariantReport is the result of variant list. Its JSON form is the --json
// output of `pxo variant list` (docs/palettes.md#variants-done).
type VariantReport struct {
	Variants map[string]VariantEntry `json:"variants"`
}

// VariantEntry is what one variant of a VariantReport overrides.
type VariantEntry struct {
	Ramps map[string][]string `json:"ramps"` // ramp name to its colors, dark to light
	Set   map[string]string   `json:"set"`   // palette entry name to its color
}

// Observe lists the variants.
func (variantListOp) Observe(d *doc.Doc, _ Args) (Report, error) {
	r := VariantReport{Variants: map[string]VariantEntry{}}
	for name, v := range d.Variants {
		e := VariantEntry{Ramps: map[string][]string{}, Set: map[string]string{}}
		for ramp, cs := range v.Ramps {
			hex := make([]string, len(cs))
			for i, c := range cs {
				hex[i] = color.Hex(c)
			}
			e.Ramps[ramp] = hex
		}
		for entry, c := range v.Entries {
			e.Set[entry] = color.Hex(c)
		}
		r.Variants[name] = e
	}
	return &r, nil
}

// Text is the human form: one line per variant, its overrides written as
// `variant add` takes them.
//
//	night  ramp glass=#29366f,#3b5dc9  set shine=#94b0c2
func (r *VariantReport) Text() string {
	if len(r.Variants) == 0 {
		return "no variants\n"
	}
	var b strings.Builder
	width := 0
	for name := range r.Variants {
		width = max(width, len(name))
	}
	for _, name := range doc.SortedKeys(r.Variants) {
		v := r.Variants[name]
		fmt.Fprintf(&b, "%-*s", width, name)
		if len(v.Ramps) > 0 {
			b.WriteString("  ramp")
			for _, ramp := range doc.SortedKeys(v.Ramps) {
				fmt.Fprintf(&b, " %s=%s", ramp, strings.Join(v.Ramps[ramp], ","))
			}
		}
		if len(v.Set) > 0 {
			b.WriteString("  set")
			for _, entry := range doc.SortedKeys(v.Set) {
				fmt.Fprintf(&b, " %s=%s", entry, v.Set[entry])
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// withArg sets the argument an error names.
func withArg(err error, arg string) error {
	if e, ok := errors.AsType[*errs.Error](err); ok {
		e.Arg = arg
	}
	return err
}
