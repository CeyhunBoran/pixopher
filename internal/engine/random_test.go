package engine

import (
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// To hunt for longer: go test ./internal/engine -run Random -random-docs 2000
var (
	randomDocs = flag.Int("random-docs", 32, "how many documents TestRandomHistory draws")
	randomSeed = flag.Uint64("random-seed", 1, "the seed of the first of them")
)

// TestRandomHistory draws documents with random calls of every op, by two
// authors who also undo, redo and restore, and checks after each transaction what
// must hold whatever they do:
//
//   - nothing panics, and every error has a code and leaves the file alone;
//   - a dry run reports what the real run does;
//   - every earlier rev is rebuilt from the log as it was;
//   - an undo and its redo give back the same drawing.
//
// The seeds are fixed, so a failure happens again with the seed it names.
func TestRandomHistory(t *testing.T) {
	docs := *randomDocs
	if testing.Short() {
		docs = min(docs, 8)
	}
	for i := range docs {
		seed := *randomSeed + uint64(i)
		t.Run(strconv.FormatUint(seed, 10), func(t *testing.T) {
			t.Parallel()
			newRandomRun(t, seed).run()
		})
	}
}

type randomRun struct {
	t      *testing.T
	r      *rand.Rand
	path   string
	d      *doc.Doc       // the document as it is now
	first  int            // its rev at the start
	states map[int]string // what it was at each rev
	trail  []string       // what was done, for a failure
}

func newRandomRun(t *testing.T, seed uint64) *randomRun {
	run := &randomRun{t: t, r: rand.New(rand.NewPCG(seed, 0)), path: potionFile(t), states: map[int]string{}}
	run.load()
	run.first = run.d.Rev
	run.states[run.first] = run.text(run.d)
	return run
}

func (run *randomRun) fatalf(format string, a ...any) {
	run.t.Helper()
	run.t.Fatalf("%s\nafter:\n  %s", fmt.Sprintf(format, a...), strings.Join(run.trail, "\n  "))
}

func (run *randomRun) load() {
	run.t.Helper()
	d, err := Direct{}.Load(run.path)
	if err != nil {
		run.fatalf("the document can't be read: %v", err)
	}
	run.d = d
}

// text is d without its rev, which every write moves.
func (run *randomRun) text(d *doc.Doc) string {
	run.t.Helper()
	c := d.Clone()
	c.Rev = 0
	data, err := pxofile.Serialize(c)
	if err != nil {
		run.fatalf("the document can't be written: %v", err)
	}
	return string(data)
}

func (run *randomRun) run() {
	defer func() {
		if p := recover(); p != nil {
			run.t.Logf("panic after:\n  %s", strings.Join(run.trail, "\n  "))
			panic(p)
		}
	}()
	for range 14 {
		run.transaction()
	}
	run.undoAndRedo()
}

func (run *randomRun) transaction() {
	b, before := Direct{}, run.d.Rev
	opt := opts()
	opt.Author = run.pick("ann", "ann", "bob")
	var (
		what string
		res  Result
		err  error
	)
	switch k := run.r.IntN(12); {
	case k == 0:
		what = "undo"
		res, err = b.Undo(run.path, history.Request{N: 1, Any: run.r.IntN(2) == 0}, opt)
	case k == 1:
		what = "redo"
		res, err = b.Undo(run.path, history.Request{N: 1, Redo: true}, opt)
	case k == 2 && before > run.first:
		to := strconv.Itoa(run.first + run.r.IntN(before-run.first))
		what = "restore " + to
		res, err = b.Restore(run.path, to, opt)
	default:
		opt.ContinueOnError = run.r.IntN(2) == 0
		var steps []Step
		for range 1 + run.r.IntN(3) {
			if c, ok := run.call(); ok {
				steps = append(steps, Step{Calls: []ops.Call{c}})
				what += c.Line + "; "
			}
		}
		dry := opt
		dry.DryRun = true
		want, dryErr := b.Apply(run.path, steps, dry)
		res, err = b.Apply(run.path, steps, opt)
		want.DryRun = false
		if errs.CodeOf(dryErr) != errs.CodeOf(err) || err == nil && !reflect.DeepEqual(want, res) {
			run.fatalf("%s: the dry run says %+v, %v and the run %+v, %v", what, want, dryErr, res, err)
		}
	}
	run.trail = append(run.trail, fmt.Sprintf("%s: %s (rev %d, %v)", opt.Author, what, res.Rev, err))
	run.load()
	if err != nil {
		run.coded(what, err)
		if run.d.Rev != before || run.text(run.d) != run.states[before] {
			run.fatalf("%s failed and still wrote", what)
		}
		return
	}
	if run.d.Rev == before && run.text(run.d) != run.states[before] {
		run.fatalf("%s changed the document and not its rev", what)
	}
	run.states[run.d.Rev] = run.text(run.d)
	run.checkRevs()
}

// checkRevs rebuilds every rev there was after a transaction.
func (run *randomRun) checkRevs() {
	d, chain, err := Direct{}.History(run.path)
	if err != nil {
		run.fatalf("the history can't be read: %v", err)
	}
	for rev, want := range run.states {
		at, err := history.At(d, chain, rev)
		if err != nil {
			run.fatalf("rev %d can't be rebuilt from rev %d: %v", rev, d.Rev, err)
		}
		if got := run.text(at); got != want {
			run.fatalf("rev %d is rebuilt from rev %d as\n%s\nand was\n%s", rev, d.Rev, got, want)
		}
	}
}

// undoAndRedo takes the newest transaction back and does it again. The view
// settings don't count: one that named a layer or frame that the undo removed
// doesn't come back (docs/cli.md).
func (run *randomRun) undoAndRedo() {
	opt := opts()
	opt.Author = "zed"
	want := run.text(run.d.WithoutView()) + run.pixels()
	if _, err := (Direct{}).Undo(run.path, history.Request{N: 1, Any: true}, opt); err != nil {
		run.coded("the last undo", err) // nothing to undo, or a conflict
		return
	}
	if _, err := (Direct{}).Undo(run.path, history.Request{N: 1, Redo: true}, opt); err != nil {
		run.fatalf("a redo right after its undo: %v", err)
	}
	run.load()
	if got := run.text(run.d.WithoutView()) + run.pixels(); got != want {
		run.fatalf("after an undo and a redo the document is\n%s\nand was\n%s", got, want)
	}
}

// pixels is every cel of the document, which its header leaves out.
func (run *randomRun) pixels() string {
	var b strings.Builder
	for l := range run.d.Layers {
		for f := range run.d.Frames {
			fmt.Fprintln(&b, l, f, run.d.Pixels(l, f))
		}
	}
	return b.String()
}

func (run *randomRun) coded(what string, err error) {
	run.t.Helper()
	if _, ok := errors.AsType[*errs.Error](err); !ok {
		run.fatalf("%s fails without a code: %v", what, err)
	}
}

func (run *randomRun) pick(v ...string) string { return v[run.r.IntN(len(v))] }

// call is a random call of a random op. Many fail when they run, which is as
// good a test; one whose arguments don't even parse is left out.
func (run *randomRun) call() (ops.Call, bool) {
	var all []ops.Mutator
	for _, o := range ops.Default.All() {
		if m, ok := o.(ops.Mutator); ok && !o.Spec().Creates {
			all = append(all, m)
		}
	}
	op := all[run.r.IntN(len(all))]
	if run.r.IntN(3) == 0 { // more of what the others need to work on
		o, _ := ops.Default.Lookup(run.pick("rect", "line", "grid", "shift", "frame add", "layer add", "palette add", "part add", "cel link", "resize", "data set", "anchor set", "part import"))
		op = o.(ops.Mutator)
	}
	spec := op.Spec()
	var tokens []string
	for _, a := range spec.Args {
		switch {
		case a.Flag && run.r.IntN(5) != 0, !a.Flag && !a.Required && run.r.IntN(2) == 0:
		case a.Flag && a.Kind == ops.KindBool:
			tokens = append(tokens, "--"+a.Name)
		case a.Flag:
			tokens = append(tokens, "--"+a.Name+"="+run.value(spec.Name, a))
		default:
			n := 1
			if a.Repeat {
				n = max(1+run.r.IntN(3), a.Min)
			}
			for range n {
				tokens = append(tokens, run.value(spec.Name, a))
			}
		}
	}
	args, err := ops.Parse(spec.Args, tokens)
	if err != nil {
		run.coded(spec.Name, err)
		return ops.Call{}, false
	}
	c := ops.Call{Op: op, Args: args, Line: ops.Format(spec, args)}
	err = ops.Inline(&c, func(path, _ string) ([]byte, error) {
		if strings.HasSuffix(path, Ext) {
			return os.ReadFile(filepath.Join("..", "..", "testdata", path))
		}
		return os.ReadFile(filepath.Join("..", "..", "testdata", "images", path))
	})
	if err != nil {
		run.coded(c.Line, err)
		return ops.Call{}, false
	}
	return c, true
}

// value is a random value for the argument a of op, mostly one that the
// document has a use for.
func (run *randomRun) value(op string, a ops.ArgSpec) string {
	r, d := run.r, run.d
	names := []string{"n1", "n2", "n3"}
	switch a.Name {
	case "layer", "into", "below", "above", "to-layer", "occluder":
		return d.Layers[r.IntN(len(d.Layers))].Name
	case "frames", "range":
		x, y := r.IntN(len(d.Frames)), r.IntN(len(d.Frames))
		return fmt.Sprintf("%d-%d", min(x, y), max(x, y))
	case "key":
		return strconv.Itoa(1 + r.IntN(8))
	case "entry":
		return d.Palette.Entries[r.IntN(d.Palette.Len())].Key
	case "palette":
		return run.pick("pico8", "default", "db16", "doc")
	case "ramp", "base":
		if a.Kind == ops.KindString && len(d.Ramps) > 0 {
			return run.pick(doc.SortedKeys(d.Ramps)...)
		}
	case "source":
		return run.pick("house.pxo", "potion.pxo")
	case "part":
		if a.Source == ops.SourcePart && (op == "part import" || r.IntN(3) == 0) {
			return run.pick("house.pxo:door", "house.pxo:lamp", "house.pxo:window", "potion.pxo:bubble")
		}
		return run.pick(append(doc.SortedKeys(d.Parts), "n1")...)
	case "light":
		return run.pick("top-left", "top", "right", "bottom-right")
	case "ms":
		return strconv.Itoa(20 + r.IntN(300))
	case "on":
		ons := []string{"doc", "part:bubble", "region:neck", "anchor:cork", "part:bubble/n1", "part:n1", "region:n1", "anchor:n1"}
		return run.pick(ons...)
	case "value":
		return run.pick("n1=1", "n1=x y", "n2=2.5", "n2=true", `n3="24"`, "name=-3")
	case "index":
		return strconv.Itoa(r.IntN(len(d.Layers)))
	}
	if a.Kind == ops.KindString && (slices.Contains([]string{"frame", "after", "from"}, a.Name) || op == "frame mv") {
		return strconv.Itoa(r.IntN(len(d.Frames)))
	}
	at := func() int { return r.IntN(22) - 4 }
	switch a.Kind {
	case ops.KindInt:
		return strconv.Itoa(1 + r.IntN(4))
	case ops.KindEnum:
		return run.pick(a.Enum...)
	case ops.KindPoint, ops.KindHalfPoint:
		return fmt.Sprintf("%d,%d", at(), at())
	case ops.KindSize:
		return fmt.Sprintf("%dx%d", 1+r.IntN(20), 1+r.IntN(20))
	case ops.KindRect, ops.KindArea:
		return fmt.Sprintf("%d,%d,%d,%d", at(), at(), 1+r.IntN(12), 1+r.IntN(12))
	case ops.KindColor:
		return run.pick("#ff0000", "#12345680", ".", d.Palette.Entries[r.IntN(d.Palette.Len())].Key)
	case ops.KindNumber:
		return run.pick("0.25", "0.5", "1", "4.5", "8")
	case ops.KindMask:
		return d.Layers[r.IntN(len(d.Layers))].Name
	case ops.KindFile:
		return run.pick("gem.png", "roll.gif")
	case ops.KindGrid:
		w := 1 + r.IntN(5)
		var rows []string
		for range 1 + r.IntN(5) {
			row := ""
			for range w {
				row += d.Palette.Entries[r.IntN(d.Palette.Len())].Key
			}
			rows = append(rows, row)
		}
		return strings.Join(rows, "\n")
	}
	return run.pick(names...)
}
