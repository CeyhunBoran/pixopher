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

func init() { Default.Register(lintOp{}) }

// lintArgs are the flags of lint. Like show it reads one frame of the
// composite or of one layer, but the composite is the default,
// because that is what the viewer sees (docs/lint.md).
var lintArgs = []ArgSpec{
	{Name: "rule", Kind: KindString, Flag: true, Help: "run only these rules, a comma-separated list of ids; a rule named here runs even if [lint] disable lists it"},
	{Name: "fail-on", Kind: KindEnum, Flag: true, Enum: []string{"error", "warn", "info"}, Help: "exit 5 (lint_failed) if there is a finding at this severity or a more serious one; without it lint exits 0 whatever it finds"},
	{Name: "layer", Kind: KindString, Flag: true, Help: "lint this layer's cel instead of the composite (name or index)"},
	{Name: "composite", Kind: KindBool, Flag: true, Help: "lint the composite of the visible layers (the default); can't be combined with --layer"},
	{Name: "frame", Kind: KindString, Flag: true, Help: "lint this frame (index or tag:<name>); default: the active frame"},
	{Name: "all-frames", Kind: KindBool, Flag: true, Help: "lint every frame; the rules about the whole palette run once, and each finding about pixels names its frame; can't be combined with --frame"},
	{Name: "region", Kind: KindRect, Flag: true, Help: "only report findings about pixels inside this rect or %region (clipped to the canvas); findings about the whole document are left out"},
}

type lintOp struct{}

func (lintOp) Spec() Spec {
	return Spec{
		Name: "lint", Group: "observe",
		Summary:  "Check the document for common pixel art mistakes and print findings with coordinates",
		Args:     lintArgs,
		Examples: []string{"lint", "lint --json", "lint --fail-on warn", "lint --rule orphan-pixel", "lint --layer body --frame 1", "lint --all-frames --fail-on warn", "lint --region %head"},
	}
}

// LintReport is the result of lint. Its JSON form is the --json output of
// `pxo lint` (docs/lint.md); with --fail-on it is also the
// details of the lint_failed error.
type LintReport struct {
	Frame    *int           `json:"frame,omitempty"`  // the frame linted; omitted with --all-frames
	Frames   int            `json:"frames,omitempty"` // with --all-frames, how many frames were linted
	Layer    string         `json:"layer,omitempty"`  // the layer linted; omitted for the composite
	Region   *[4]int        `json:"region,omitempty"` // with --region, the rect as [x, y, w, h], clipped to the canvas
	Findings []lint.Finding `json:"findings"`         // most serious first (lint.Sort)
	Counts   LintCounts     `json:"counts"`
	Disabled []string       `json:"disabled,omitempty"` // the rules that didn't run because [lint] disable lists them; none with --rule
	failOn   lint.Severity
}

// LintCounts is how many findings each severity has.
type LintCounts struct {
	Error int `json:"error"`
	Warn  int `json:"warn"`
	Info  int `json:"info"`
}

// ruleList parses --rule: a comma-separated list of rule ids, each of which
// must exist.
func ruleList(args Args) ([]string, error) {
	var only []string
	if !args.Has("rule") {
		return nil, nil
	}
	for id := range strings.SplitSeq(args.String("rule"), ",") {
		if _, ok := lint.Lookup(id); !ok {
			return nil, unknownRule(id, "rule")
		}
		if !slices.Contains(only, id) {
			only = append(only, id)
		}
	}
	return only, nil
}

// regionArg returns --region clipped to the canvas, and whether there was one.
func regionArg(d *doc.Doc, args Args) (doc.Rect, bool, error) {
	if !args.Has("region") {
		return doc.Rect{}, false, nil
	}
	r := args.Rect("region")
	c, ok := clipTo(d, r)
	if !ok {
		return doc.Rect{}, false, errs.New(errs.OutOfBounds, "rect %d,%d %d,%d is off the canvas", r.X, r.Y, r.W, r.H).
			WithHint("canvas is %dx%d", d.W, d.H).WithArg("region")
	}
	return c, true, nil
}

// inRegion reports whether a finding with a position is about a pixel inside r.
func inRegion(f lint.Finding, r doc.Rect) bool {
	return f.At[0] >= r.X && f.At[1] >= r.Y && f.At[0] < r.X+r.W && f.At[1] < r.Y+r.H
}

// Observe lints the chosen cel or composite, of one frame or of every frame.
func (lintOp) Observe(d *doc.Doc, args Args) (Report, error) {
	only, err := ruleList(args)
	if err != nil {
		return nil, err
	}
	if args.Bool("all-frames") && args.Has("frame") {
		return nil, errs.New(errs.Usage, "--all-frames and --frame can't be combined").
			WithHint("--frame lints one frame; --all-frames lints every one").WithArg("all-frames")
	}
	region, hasRegion, err := regionArg(d, args)
	if err != nil {
		return nil, err
	}
	va := maps.Clone(args)
	if va == nil {
		va = Args{}
	}
	if !va.Has("layer") {
		va["composite"] = true // the default
	}
	r := &LintReport{failOn: lint.Severity(args.String("fail-on"))}
	if len(only) == 0 {
		r.Disabled = d.Lint.Disable
	}
	start, _ := palettes.Load(palettes.Default)
	if hasRegion {
		r.Region = &[4]int{region.X, region.Y, region.W, region.H}
	}
	frames := []int{-1} // -1: the one frame readView picks
	if args.Bool("all-frames") {
		frames = frames[:0]
		for f := range d.Frames {
			frames = append(frames, f)
		}
		r.Frames = len(frames)
	}
	for n, f := range frames {
		if f >= 0 {
			va["frame"] = strconv.Itoa(f)
		}
		view, err := readView(d, va)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			if view.solo {
				r.Layer = d.Layers[view.layer].Name
			}
			if f < 0 {
				r.Frame = &view.frame
			}
		}
		in := &lint.Input{Doc: d, Pix: view.pix, Default: start.Palette.Entries}
		if hasRegion {
			in.Region = region
		}
		scope := lint.AllRules
		switch {
		case hasRegion:
			scope = lint.PixelRules // a finding about the whole document is not about a place
		case f >= 0 && n > 0:
			scope = lint.PixelRules // the whole-document rules ran with frame 0
		}
		for _, fd := range lint.RunScoped(in, only, scope) {
			// A finding about pixels without a position (symmetry-break's
			// total) is still about this frame and this region.
			if hasRegion && fd.At != nil && !inRegion(fd, region) {
				continue
			}
			if rule, _ := lint.Lookup(fd.Rule); f >= 0 && !rule.Whole {
				fd.Frame = &f
			}
			r.Findings = append(r.Findings, fd)
		}
	}
	lint.Sort(r.Findings)
	if r.Findings == nil {
		r.Findings = []lint.Finding{}
	}
	c := lint.Count(r.Findings)
	r.Counts = LintCounts{Error: c[lint.Error], Warn: c[lint.Warn], Info: c[lint.Info]}
	return r, nil
}

// Failure returns the lint_failed error when --fail-on was given and a
// finding is that serious, and nil otherwise. The CLI prints the report and
// then exits 5.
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
// then a summary, and the rules that are switched off.
//
//	warn  orphan-pixel  12,7  single pixel of "skin_dark" surrounded by "skin"
//	      hint: paint it skin to clean it up, or leave it ...
//	1 finding (1 warn)
//	disabled: banding
func (r *LintReport) Text() string {
	off := ""
	if len(r.Disabled) > 0 {
		off = "disabled: " + strings.Join(r.Disabled, ", ") + "\n"
	}
	if len(r.Findings) == 0 {
		return "no findings\n" + off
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
	b.WriteString(off)
	return b.String()
}

func at(f lint.Finding) string {
	if f.At == nil {
		if f.Frame != nil {
			return fmt.Sprintf("f%d", *f.Frame)
		}
		return "-"
	}
	if f.Frame != nil {
		return fmt.Sprintf("f%d %d,%d", *f.Frame, f.At[0], f.At[1])
	}
	return fmt.Sprintf("%d,%d", f.At[0], f.At[1])
}
