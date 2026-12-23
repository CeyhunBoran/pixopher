package ops

import (
	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// Op is one registered operation. Every op is either a Mutator (its spec
// has Mutates) or an Observer; Registry.Register checks this.
type Op interface {
	Spec() Spec
}

// Mutator is an op that changes a document.
type Mutator interface {
	Op
	// Apply changes ctx.Doc. Pixel writes go through ctx.Set so they are
	// recorded; header fields (palette, ramps, ...) may be changed directly,
	// and Ctx.Finish detects that. On error the engine discards the document.
	Apply(ctx *Ctx, args Args) error
}

// Creator is implemented by ops whose spec has Creates, such as new.
// Create returns the new document for args, and what to say about it. The
// engine then runs Apply on it as the creating step (new paints --bg there)
// and writes the result at rev 0, without a history entry.
type Creator interface {
	Mutator
	Create(args Args) (d *doc.Doc, made Made, err error)
}

// Made is what a Creator says about the document it made.
type Made struct {
	Warnings []string
	Imported *Imported // import only
}

// Observer is an op that only looks at a document: info, palette
// list, show, get and stats, and later lint. It gets the loaded document
// and never a Ctx, so it can't write, bump the rev or log by construction.
// The engine takes no lock for it. Observe must not modify d.
type Observer interface {
	Op
	Observe(d *doc.Doc, args Args) (Report, error)
}

// Observe runs o on d after resolving the references in args, reading
// anchors of the target frame. Callers use it instead of
// o.Observe.
func Observe(o Observer, d *doc.Doc, args Args) (Report, error) {
	_, frame := Target(d)
	args, err := Resolve(d, frame, o.Spec(), args)
	if err != nil {
		return nil, err
	}
	return o.Observe(d, args)
}

// Report is what an Observer returns. Its JSON form, from encoding/json
// on the value, is the --json output after "ok": true, so it must marshal
// to an object and its field names are public API (docs/cli.md). Text is
// the human form, ending in a newline.
type Report interface {
	Text() string
}

// Args holds parsed argument values keyed by ArgSpec.Name: string for
// KindString, KindEnum, KindColor and KindGrid, int for KindInt, bool for
// KindBool, doc.Point for KindPoint, doc.Rect for KindRect and KindArea,
// Size for KindSize, HalfPoint for KindHalfPoint and Number for
// KindNumber, doc.Rect (a %region) or string (a layer) for KindMask, and *File for
// KindFile. A repeated positional holds a slice of its element type. Parse
// leaves a Ref where a reference was written (a []any for a repeated
// positional that has one); Run and Observe resolve them before the op sees
// its Args.
// Missing arguments are absent; the getters then return the zero value.
type Args map[string]any

// Size is a width and height.
type Size struct{ W, H int }

// HalfPoint is a point whose coordinates are whole or .5, stored doubled
// so that all shape math stays in integers: 16.5,12 is {X2: 33, Y2: 24}.
// Coordinates name pixel edges: pixel x spans x..x+1, so its center is at
// x+.5.
type HalfPoint struct{ X2, Y2 int }

// Number is a decimal number in units of 1/NumberScale: 0.5 is 5000.
type Number int64

// NumberScale is the number of Number units in 1.
const NumberScale = 10000

// String returns the string argument called name.
func (a Args) String(name string) string { v, _ := a[name].(string); return v }

// Int returns the int argument called name.
func (a Args) Int(name string) int { v, _ := a[name].(int); return v }

// Bool returns the bool argument called name.
func (a Args) Bool(name string) bool { v, _ := a[name].(bool); return v }

// Point returns the point argument called name.
func (a Args) Point(name string) doc.Point { v, _ := a[name].(doc.Point); return v }

// Rect returns the rect argument called name.
func (a Args) Rect(name string) doc.Rect { v, _ := a[name].(doc.Rect); return v }

// HalfPoint returns the half point argument called name.
func (a Args) HalfPoint(name string) HalfPoint { v, _ := a[name].(HalfPoint); return v }

// Number returns the number argument called name.
func (a Args) Number(name string) Number { v, _ := a[name].(Number); return v }

// Size returns the size argument called name.
func (a Args) Size(name string) Size { v, _ := a[name].(Size); return v }

// Has reports whether the argument called name was given.
func (a Args) Has(name string) bool { _, ok := a[name]; return ok }

// Call is one invocation of a mutating op.
type Call struct {
	Op   Mutator
	Args Args
	// Line is the canonical script line from Format, such as
	// "rect 6,1 4,3 ink". It is stored in the history log for replay and
	// captions.
	Line string
	// Caption is what the history can call the step when nobody captioned it,
	// or "". Inline sets it, before the step is made.
	Caption string
	// LineNo is the call's 1-based line in a batch script, or 0 when it
	// comes from elsewhere. The engine wraps the call's errors in a
	// script_error naming that line.
	LineNo int
}
