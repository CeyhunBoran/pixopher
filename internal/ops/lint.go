package ops

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/lint"
)

func init() { Default.Register(lintOp{}) }

// lintArgs are the flags of lint. Like show it reads one frame of the
// composite or of one layer (D108), but the composite is the default,
// because that is what the viewer sees (docs/lint.md).
var lintArgs = []ArgSpec{
	{Name: "rule", Kind: KindString, Flag: true, Help: "run only these rules, a comma-separated list of ids; a rule named here runs even if [lint] disable lists it"},
	{Name: "fail-on", Kind: KindEnum, Flag: true, Enum: []string{"error", "warn", "info"}, Help: "exit 5 (lint_failed) if there is a finding at this severity or a more serious one; without it lint exits 0 whatever it finds"},
	{Name: "layer", Kind: KindString, Flag: true, Help: "lint this layer's cel instead of the composite (name or index)"},
	{Name: "composite", Kind: KindBool, Flag: true, Help: "lint the composite of the visible layers (the default); can't be combined with --layer"},
	{Name: "frame", Kind: KindString, Flag: true, Help: "lint this frame (index or tag:<name>); default: the active frame"},
}

type lintOp struct{}

func (lintOp) Spec() Spec {
	return Spec{
		Name: "lint", Group: "observe",
		Summary:  "Check the document for common pixel art mistakes and print findings with coordinates",
		Args:     lintArgs,
		Examples: []string{"lint", "lint --json", "lint --fail-on warn", "lint --rule orphan-pixel", "lint --layer body --frame 1"},
	}
}

// LintReport is the result of lint. Its JSON form is the --json output of
// `pxo lint` (docs/lint.md, D111); with --fail-on it is also the details of
// the lint_failed error.
type LintReport struct {
	Frame    int            `json:"frame"`           // the frame linted
	Layer    string         `json:"layer,omitempty"` // the layer linted; omitted for the composite
	Findings []lint.Finding `json:"findings"`        // most serious first (lint.Run)
	Counts   LintCounts     `json:"counts"`
	failOn   lint.Severity
}

// LintCounts is how many findings each severity has.
type LintCounts struct {
	Error int `json:"error"`
	Warn  int `json:"warn"`
	Info  int `json:"info"`
}

// Observe lints the chosen cel or composite.
func (lintOp) Observe(d *doc.Doc, args Args) (Report, error) {
	var only []string
	if args.Has("rule") {
		for id := range strings.SplitSeq(args.String("rule"), ",") {
			if _, ok := lint.Lookup(id); !ok {
				return nil, errs.New(errs.Usage, "there is no lint rule %q", id).
					WithHint("the rules are %s", strings.Join(lint.IDs(), ", ")).WithArg("rule")
			}
			if !slices.Contains(only, id) {
				only = append(only, id)
			}
		}
	}
	va := maps.Clone(args)
	if va == nil {
		va = Args{}
	}
	if !va.Has("layer") {
		va["composite"] = true // the default (D111)
	}
	view, err := readView(d, va)
	if err != nil {
		return nil, err
	}
	r := &LintReport{Frame: view.frame, failOn: lint.Severity(args.String("fail-on"))}
	if view.solo {
		r.Layer = d.Layers[view.layer].Name
	}
	r.Findings = lint.Run(&lint.Input{Doc: d, Pix: view.pix}, only)
	if r.Findings == nil {
		r.Findings = []lint.Finding{}
	}
	c := lint.Count(r.Findings)
	r.Counts = LintCounts{Error: c[lint.Error], Warn: c[lint.Warn], Info: c[lint.Info]}
	return r, nil
}

// Failure returns the lint_failed error when --fail-on was given and a
// finding is that serious, and nil otherwise. The CLI prints the report and
// then exits 5 (D111).
func (r *LintReport) Failure() *errs.Error {
	if r.failOn == "" {
		return nil
	}
	n := 0
	for _, f := range r.Findings {
		if f.Severity.AtLeast(r.failOn) {
			n++
		}
	}
	if n == 0 {
		return nil
	}
	return errs.New(errs.LintFailed, "%s at or above %s", plural(n, "finding"), r.failOn).WithDetails(r)
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// Text is the human form: one line per finding with its hint on the next,
// then a summary.
//
//	warn  orphan-pixel  12,7  single pixel of "skin_dark" surrounded by "skin"
//	      hint: paint it skin to clean it up, or leave it ...
//	1 finding (1 warn)
func (r *LintReport) Text() string {
	if len(r.Findings) == 0 {
		return "no findings\n"
	}
	rw, aw := 0, 0
	for _, f := range r.Findings {
		rw, aw = max(rw, len(f.Rule)), max(aw, len(at(f)))
	}
	var b strings.Builder
	for _, f := range r.Findings {
		fmt.Fprintf(&b, "%-5s %-*s  %-*s  %s\n", f.Severity, rw, f.Rule, aw, at(f), f.Message)
		if f.Hint != "" {
			fmt.Fprintf(&b, "      hint: %s\n", f.Hint)
		}
	}
	var parts []string
	for _, p := range []struct {
		n    int
		name string
	}{{r.Counts.Error, "error"}, {r.Counts.Warn, "warn"}, {r.Counts.Info, "info"}} {
		if p.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", p.n, p.name))
		}
	}
	fmt.Fprintf(&b, "%s (%s)\n", plural(len(r.Findings), "finding"), strings.Join(parts, ", "))
	return b.String()
}

func at(f lint.Finding) string {
	if f.At == nil {
		return "-"
	}
	return fmt.Sprintf("%d,%d", f.At[0], f.At[1])
}
