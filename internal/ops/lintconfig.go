package ops

import (
	"slices"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/lint"
)

func init() { Default.Register(lintConfigOp{}) }

// lintConfigOp changes the document's [lint] table (docs/lint.md#config-done).
// What is being done is an argument and not a third word of the name,
// because the names of ops have at most two.
type lintConfigOp struct{}

func (lintConfigOp) Spec() Spec {
	return Spec{
		Name: "lint config", Group: "document", Mutates: true,
		Summary: "Set a lint threshold, allow a see-through color, or turn a lint rule off or on for this document",
		Args: []ArgSpec{
			{Name: "action", Kind: KindEnum, Required: true, Enum: []string{"set", "reset", "disable", "enable"}, Help: "set a key to a value, reset a key to its default, disable rules, or enable them again"},
			{Name: "name", Kind: KindString, Required: true, Help: "for set and reset a key: " + strings.Join(lintKeys(), ", ") + "; for disable and enable a comma-separated list of rule ids"},
			{Name: "value", Kind: KindString, Help: "for set: a number, or for allow_alpha a comma-separated list of palette entries, which replaces the list"},
		},
		Examples: []string{"lint config set max_colors 16", "lint config set allow_alpha glass,smoke", "lint config reset max_colors", "lint config disable banding,jaggy-line", "lint config enable banding"},
	}
}

// lintInt and lintDE are the keys of [lint] that hold a number, with the
// field each sets.
var (
	lintInt = map[string]struct {
		max   int
		field func(*doc.LintConfig) *int
	}{
		"max_colors":      {doc.MaxSize * doc.MaxSize, func(l *doc.LintConfig) *int { return &l.MaxColors }},
		"jaggy_tolerance": {doc.MaxJaggyTolerance, func(l *doc.LintConfig) *int { return &l.JaggyTolerance }},
		"frame_jitter_px": {doc.MaxFrameJitterPx, func(l *doc.LintConfig) *int { return &l.FrameJitterPx }},
	}
	lintDE = map[string]func(*doc.LintConfig) *float64{
		"near_duplicate_delta_e": func(l *doc.LintConfig) *float64 { return &l.NearDuplicateDE },
		"low_contrast_delta_e":   func(l *doc.LintConfig) *float64 { return &l.LowContrastDE },
	}
)

// lintKeys are the keys lint config sets, in the order the file has them.
func lintKeys() []string {
	return []string{"max_colors", "near_duplicate_delta_e", "low_contrast_delta_e", "jaggy_tolerance", "frame_jitter_px", "allow_alpha"}
}

func (lintConfigOp) Apply(ctx *Ctx, args Args) error {
	action, name := args.String("action"), args.String("name")
	if action != "set" && args.Has("value") {
		return errs.New(errs.Usage, "lint config %s takes no value", action).
			WithHint("write lint config %s %s", action, name).WithArg("value")
	}
	d := ctx.Doc
	switch action {
	case "disable", "enable":
		return switchRules(d, action, name)
	case "set":
		if !args.Has("value") {
			return errs.New(errs.Usage, "lint config set needs a value for %s", name).
				WithHint("write lint config set %s <value>, or lint config reset %s for the default", name, name).WithArg("value")
		}
	}
	if !slices.Contains(lintKeys(), name) {
		e := errs.New(errs.Usage, "there is no lint setting %q", name).WithArg("name")
		_, isRule := lint.Lookup(name)
		switch best := color.Closest(name, lintKeys()); {
		case name == "disable":
			return e.WithHint("turn rules off with lint config disable <rule>, and on again with lint config enable <rule>")
		case isRule && action == "reset":
			return e.WithHint("%s is a rule: turn it on again with lint config enable %s", name, name)
		case isRule:
			return e.WithHint("%s is a rule: turn it off with lint config disable %s", name, name)
		case best != "":
			return e.WithHint("did you mean %q?", best)
		}
		return e.WithHint("the settings are %s", strings.Join(lintKeys(), ", "))
	}
	return setLintKey(d, name, args.String("value"), action == "reset")
}

// switchRules adds the rules of list to [lint] disable, or takes them out.
func switchRules(d *doc.Doc, action, list string) error {
	off := slices.Clone(d.Lint.Disable)
	for id := range strings.SplitSeq(list, ",") {
		id = strings.TrimSpace(id)
		i, listed := slices.BinarySearch(off, id)
		// A listed id that is no rule comes from another version, and may go.
		if _, ok := lint.Lookup(id); !ok && (action == "disable" || !listed) {
			return unknownRule(id, "name")
		}
		switch {
		case action == "disable" && !listed:
			off = slices.Insert(off, i, id)
		case action == "enable" && listed:
			off = slices.Delete(off, i, i+1)
		}
	}
	if len(off) == 0 {
		off = nil // one form for each state
	}
	d.Lint.Disable = off
	return nil
}

func setLintKey(d *doc.Doc, key, value string, reset bool) error {
	bad := func(want string, a ...any) error {
		return errs.New(errs.Usage, "bad %s %q", key, value).
			WithHint(want+", or lint config reset "+key+" for the default", a...).WithArg("value")
	}
	if k, ok := lintInt[key]; ok {
		n := 0
		if !reset {
			// 0 is how the file says "the default", so setting it would not
			// do what it says.
			v, err := strconv.Atoi(value)
			if err != nil || v < 1 || v > k.max {
				return bad("it is a whole number from 1 to %d", k.max)
			}
			n = v
		}
		*k.field(&d.Lint) = n
		return nil
	}
	if field, ok := lintDE[key]; ok {
		n := Number(0)
		if !reset {
			v, ok := parseNumber(value)
			if !ok || v <= 0 || v > doc.MaxLintDE*NumberScale {
				return bad("it is a number above 0 and up to %d, with at most 4 decimals", int(doc.MaxLintDE))
			}
			n = v
		}
		*field(&d.Lint) = float64(n) / NumberScale
		return nil
	}
	var allow []doc.Index // allow_alpha
	if !reset {
		if strings.TrimSpace(value) == "" {
			return errs.New(errs.Usage, "allow_alpha needs at least one palette entry").
				WithHint("lint config reset allow_alpha empties the list").WithArg("value")
		}
		for name := range strings.SplitSeq(value, ",") {
			i, err := entryArg(d, "value", strings.TrimSpace(name))
			if err != nil {
				return err
			}
			allow = append(allow, i)
		}
	}
	slices.Sort(allow)
	d.Lint.AllowAlpha = slices.Compact(allow)
	return nil
}

// unknownRule is the error for a lint rule that doesn't exist.
func unknownRule(id, arg string) error {
	e := errs.New(errs.Usage, "there is no lint rule %q", id).WithArg(arg)
	if best := color.Closest(id, lint.IDs()); best != "" {
		return e.WithHint("did you mean %q?", best)
	}
	return e.WithHint("the rules are %s", strings.Join(lint.IDs(), ", "))
}
