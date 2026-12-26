package lint

import (
	"cmp"
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// Severity is how serious a finding is. Only objective violations are
// errors; most rules give warn or info (docs/lint.md#design-notes).
type Severity string

// Severities, most serious first.
const (
	Error Severity = "error"
	Warn  Severity = "warn"
	Info  Severity = "info"
)

// Severities lists every severity, most serious first.
func Severities() []Severity { return []Severity{Error, Warn, Info} }

// Rank orders severities: 0 for error, 1 for warn, 2 for info. An unknown
// severity ranks after them all.
func (s Severity) Rank() int {
	for i, o := range Severities() {
		if s == o {
			return i
		}
	}
	return len(Severities())
}

// AtLeast reports whether s is as serious as floor or more.
func (s Severity) AtLeast(floor Severity) bool { return s.Rank() <= floor.Rank() }

// Blended is the index a caller puts in Input.Pix for a composite pixel
// whose color is no palette entry's. Rules treat it as a color they
// can't compare, so they skip every pixel they would have to compare it to.
const Blended = doc.Index(0xFFFF)

// Finding is one thing a rule found. Its JSON form is public API
// (docs/cli.md, docs/lint.md).
type Finding struct {
	Rule     string   `json:"rule"`
	Severity Severity `json:"severity"`
	Frame    *int     `json:"frame,omitempty"` // with --all-frames, the frame of a finding about pixels; a pointer so frame 0 is kept
	At       *[2]int  `json:"at,omitempty"`    // canvas x, y; omitted for a finding about the whole document
	Message  string   `json:"message"`
	Hint     string   `json:"hint"` // what to do about it
}

// Input is what a rule looks at.
type Input struct {
	Doc *doc.Doc
	// Pix is the pixels being linted, row-major with len W*H: one cel, or a
	// composite. None at all, as an empty cel has, stands for all transparent.
	// It holds Blended for composite pixels that are no palette color.
	Pix []doc.Index
	// Region, when it has an area, limits where a rule that counts or lists
	// pixels (stray-alpha, symmetry-break) looks. Rules still read the whole
	// canvas for the neighbors they compare against, so a pixel at the edge of
	// a region is not wrongly flagged; the caller keeps only the findings at
	// positions inside it.
	Region doc.Rect
	// BuiltIn is the entries of each palette that ships with pixopher. Nobody
	// chose their colors one by one, so unused-color doesn't report the ones that
	// are still as they are here, and near-duplicate-color no pair of one palette.
	BuiltIn [][]doc.Entry
}

// Inside reports whether x,y is in the region, or anywhere when there is none.
func (in *Input) Inside(x, y int) bool {
	r := in.Region
	return r.W <= 0 || r.H <= 0 || x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H
}

// Rule is one lint rule.
type Rule struct {
	ID       string
	Severity Severity
	Summary  string // one line, for help and errors
	// Whole marks a rule about the whole document (every layer, frame and
	// part) and not about the pixels being linted. With several frames it
	// runs once.
	Whole bool
	// Fixable marks a rule that `lint fix` has a fix for.
	Fixable bool
	check   func(in *Input) []Finding
}

// Scope selects which rules RunScoped runs.
type Scope int

// Scopes: every rule, the rules about the whole document, or the rules about
// the pixels being linted.
const (
	AllRules Scope = iota
	WholeRules
	PixelRules
)

// Rules returns every rule that exists, in the order docs/lint.md builds
// them. The runner reports in a different order (see Run).
func Rules() []Rule { return slices.Clone(rules) }

// Lookup returns the rule with the given id.
func Lookup(id string) (Rule, bool) {
	for _, r := range rules {
		if r.ID == id {
			return r, true
		}
	}
	return Rule{}, false
}

// IDs returns the id of every rule.
func IDs() []string {
	ids := make([]string, len(rules))
	for i, r := range rules {
		ids[i] = r.ID
	}
	return ids
}

// Run checks in with the rules called only. With no names it runs every
// rule except those in the document's [lint] disable list; a rule that is
// named is run even when disabled, because asking for it is explicit. The
// names must be ids of existing rules (the caller checks).
//
// Findings are ordered by severity (error, warn, info), then rule id, then
// y, then x; a finding without a position comes first among its rule's, so
// agents can diff the output between iterations.
func Run(in *Input, only []string) []Finding { return RunScoped(in, only, AllRules) }

// RunScoped is Run limited to the rules in scope. Findings from several
// calls, one per frame, are put in order with Sort.
func RunScoped(in *Input, only []string, scope Scope) []Finding {
	if len(in.Pix) == 0 {
		blank := *in
		blank.Pix = make([]doc.Index, in.Doc.W*in.Doc.H)
		in = &blank
	}
	var out []Finding
	for _, r := range rules {
		if scope == WholeRules && !r.Whole || scope == PixelRules && r.Whole {
			continue
		}
		if len(only) > 0 && !slices.Contains(only, r.ID) {
			continue
		}
		if len(only) == 0 && slices.Contains(in.Doc.Lint.Disable, r.ID) {
			continue
		}
		for _, f := range r.check(in) {
			f.Rule, f.Severity = r.ID, r.Severity
			out = append(out, f)
		}
	}
	Sort(out)
	return out
}

// Sort puts findings in the order Run reports them: severity (error, warn,
// info), rule id, frame, y, x. A finding without a frame or a position comes
// first among its rule's.
func Sort(fs []Finding) {
	slices.SortStableFunc(fs, func(a, b Finding) int {
		return cmp.Or(
			cmp.Compare(a.Severity.Rank(), b.Severity.Rank()),
			cmp.Compare(a.Rule, b.Rule),
			cmp.Compare(frameOf(a), frameOf(b)),
			cmp.Compare(posY(a), posY(b)),
			cmp.Compare(posX(a), posX(b)),
		)
	})
}

func frameOf(f Finding) int {
	if f.Frame == nil {
		return -1
	}
	return *f.Frame
}

func posY(f Finding) int {
	if f.At == nil {
		return -1
	}
	return f.At[1]
}

func posX(f Finding) int {
	if f.At == nil {
		return -1
	}
	return f.At[0]
}

// Count returns how many findings have each severity.
func Count(fs []Finding) map[Severity]int {
	c := map[Severity]int{}
	for _, f := range fs {
		c[f.Severity]++
	}
	return c
}

// The default thresholds of the rules that have one. A document
// overrides each in its [lint] table (docs/lint.md#thresholds-done). They are
// exported so that `ramp gen`, when built, can keep its steps apart by the same ΔE.
const (
	DefaultNearDuplicateDE = 3.0 // near-duplicate-color: pairs closer than this (OKLab ΔE x 100)
	DefaultLowContrastDE   = 8.0 // low-contrast-ramp: neighbor steps closer than this
	DefaultJaggyTolerance  = 1   // jaggy-line: how many pixels a step may differ from its neighbors
	DefaultFrameJitterPx   = 2   // frame-jitter: how many pixels a silhouette may jump between frames
)

// orDefault returns v, or def when v is zero, the document's way of saying
// "not set".
func orDefault[T float64 | int](v, def T) T {
	if v == 0 {
		return def
	}
	return v
}
