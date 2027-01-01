package engine

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// DefaultAuthor is the author of history entries when none is given.
const DefaultAuthor = "cli"

// DefaultLockTimeout is how long a writer waits for the file lock.
const DefaultLockTimeout = 2 * time.Second

// Options are the per-transaction settings behind the common flags of
// mutating commands (docs/cli.md#common-flags-all-mutating-commands).
type Options struct {
	Author      string           // --as; DefaultAuthor when empty
	ExpectRev   *int             // --expect-rev; nil when not given
	DryRun      bool             // --dry-run: compute and report, write nothing
	Force       bool             // --force for creating ops: replace an existing document
	Message     string           // -m for Undo; Apply's steps carry their own captions
	LockTimeout time.Duration    // DefaultLockTimeout when zero
	Now         func() time.Time // clock for entry timestamps; time.Now when nil

	// ContinueOnError makes Apply skip a call that fails, undoing what it
	// wrote, and report it as a warning instead of failing (run
	// --continue-on-error).
	ContinueOnError bool
	// OnOp, when set, gets one event per call as it applies. Direct mode
	// has no live viewer to send them to, so the CLI leaves it nil there.
	OnOp func(OpEvent)
	// Pace is run --pace, carried to the server, which waits it after each
	// call while a viewer is subscribed. Apply itself never waits.
	Pace time.Duration
	// OnCommit, when set, is called once the document is written, by
	// Apply, Create and Undo. A dry run or a transaction that changes
	// nothing writes nothing and doesn't call it.
	OnCommit func(Commit)
}

// Commit is what a transaction wrote.
type Commit struct {
	Rev     int             // the document's rev now
	Data    []byte          // the bytes of the document file
	Entries []pxofile.Entry // the history entries, one per step; none for Create
}

// OpEvent is one call of a transaction as it applies, for live viewers:
// the `op` event of docs/live-view.md#event-model.
type OpEvent struct {
	Rev    int              // the rev of the step the call is in, once that step is written
	Op     string           // the call's canonical line
	Pixels []doc.PixelDelta // what the call wrote: Before is the value at the start of its step
	// Doc is the document as the call left it, to read the names, the
	// colors and the size Pixels refer to. It is only valid during OnOp.
	Doc *doc.Doc
}

// Step is one history entry's worth of calls, with its caption.
type Step struct {
	Msg   string
	Calls []ops.Call
}

// Result is the outcome of a transaction. Its JSON form is the --json
// output of a mutating command (docs/cli.md#output-done).
type Result struct {
	OK       bool     `json:"ok"`
	Rev      int      `json:"rev"`                // rev after the transaction (would-be rev for a dry run)
	Changed  int      `json:"changed"`            // pixels that look different from before the transaction
	BBox     []int    `json:"bbox,omitempty"`     // [x, y, w, h] of the changed pixels
	Undone   []Target `json:"undone,omitempty"`   // undo: the entries reverted, in order
	Redone   []Target `json:"redone,omitempty"`   // redo: the entries applied again, in order
	Restored *int     `json:"restored,omitempty"` // restore: the rev the document is back at
	// Checkpoint is the name of the checkpoint written.
	Checkpoint string `json:"checkpoint,omitempty"`
	// Ramp is the ramp that ramp gen made, when it was the command. A script
	// can make several: Ramps are those that are there at its end, by name.
	Ramp  *ops.PaletteRamp           `json:"ramp,omitempty"`
	Ramps map[string]ops.PaletteRamp `json:"ramps,omitempty"`
	// Fixed is what lint fix changed, by rule. It is empty, and written, when
	// lint fix was the command and found nothing, and nil when a script fixed
	// nothing.
	Fixed []ops.RuleCount `json:"fixed,omitzero"`
	// Imported has the fields that only import has; nil for the rest.
	*ops.Imported
	Warnings []string `json:"warnings"`          // never null
	DryRun   bool     `json:"dry_run,omitempty"` // true when nothing was written
}

// count fills in Changed and BBox for the changes that left d.
func (r *Result) count(chs []ops.Change, d *doc.Doc) {
	n, box := ops.Visible(chs, d)
	if r.Changed = n; n > 0 {
		r.BBox = rectSlice(box)
	}
}

// NewStep is a step of calls captioned msg. Without a caption, a step that is
// one call takes the call's own: palette load has the name of its file.
func NewStep(msg string, calls []ops.Call) Step {
	if msg == "" && len(calls) == 1 {
		msg = calls[0].Caption
	}
	return Step{Msg: msg, Calls: calls}
}

// Target names a history entry that undo reverted or redo applied again.
type Target struct {
	Rev int    `json:"rev"`
	Tx  string `json:"tx"`
}

// Backend runs transactions on documents: in process (Direct) or through a
// running server (internal/server).
type Backend interface {
	// Apply runs steps on the document at path as one transaction.
	Apply(path string, steps []Step, opt Options) (Result, error)
	// Create makes the document at path with a creating op.
	Create(path string, call ops.Call, opt Options) (Result, error)
	// Undo reverts (or, with req.Redo, re-applies) history entries of the
	// document at path as one transaction.
	Undo(path string, req history.Request, opt Options) (Result, error)
	// Checkpoint names the document's current state.
	Checkpoint(path, name string, opt Options) (Result, error)
	// Restore brings the document at path back to a rev, or to the rev of
	// a checkpoint, as one transaction.
	Restore(path, to string, opt Options) (Result, error)
	// Load reads the document at path.
	Load(path string) (*doc.Doc, error)
	// History reads the document at path and its effective history.
	History(path string) (*doc.Doc, history.Chain, error)
}

// Direct is the in-process backend (docs/architecture.md#direct-mode-default-no-daemon).
// The zero value is what the CLI uses; `serve` sets both fields.
type Direct struct {
	// Held says the caller already holds the lock of every document it
	// passes in (Lock), so no transaction takes it.
	Held bool
	// Cache, when set, hands Load documents it parsed ahead of time.
	Cache *Cache
}

var _ Backend = Direct{}

// Load reads and parses the document at path. It takes no lock: writers
// replace the file atomically, so a reader never sees a partial write.
func (b Direct) Load(path string) (*doc.Doc, error) {
	d, _, err := b.load(path)
	return d, err
}

// load is Load that also returns the bytes it parsed.
func (b Direct) load(path string) (*doc.Doc, []byte, error) {
	data, err := pxofile.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, noFile(path)
	}
	if err != nil {
		return nil, nil, ioErr(err)
	}
	if d := b.Cache.take(path, data); d != nil {
		return d, data, nil
	}
	d, err := pxofile.Parse(data)
	return d, data, err
}

func noFile(path string) error {
	if strings.ContainsAny(path, "*?[") {
		// A shell hands a pattern over as it is when nothing matches.
		return errs.New(errs.NoFile, "%s does not exist", path).
			WithHint("no file matches this pattern here; check the folder")
	}
	return errs.New(errs.NoFile, "%s does not exist", path).
		WithHint("create it with `pxo new %s --size 32x32`", path)
}

// Apply runs steps as one transaction: lock, load, check --expect-rev, apply
// every step, write the document atomically, append one history entry per
// step, unlock. Every step that changes something bumps the rev; a step that
// changes nothing writes no entry, and a transaction that changes nothing
// writes no file. If any call fails, nothing is written. A dry run takes no
// lock and writes nothing, but reports the same result and errors.
func (b Direct) Apply(path string, steps []Step, opt Options) (Result, error) {
	t, err := b.begin(path, &opt)
	if err != nil {
		return Result{}, err
	}
	defer t.release()
	d := t.doc

	var (
		changes  []ops.Change
		entries  []pxofile.Entry
		tx       string
		warnings = []string{}
		ramp     *ops.PaletteRamp
		ramps    []string
		fixed    []ops.RuleCount
		left     []ops.LeftCheck
	)
	// The target cel carries over from one step to the next, so an @set
	// holds until the next one.
	layer, frame := ops.Target(d)
	for _, st := range steps {
		ctx := ops.NewCtx(d, layer, frame)
		var lines []string
		if dl, df := ops.Target(d); layer != dl || frame != df {
			// Each entry names its own target, so it replays on its own.
			lines = append(lines, ops.SetLine(d, layer, frame))
		}
		for _, c := range st.Calls {
			skipped, err := applyCall(ctx, c, &opt)
			if err != nil {
				return Result{}, err
			}
			if skipped != "" {
				warnings = append(warnings, skipped)
				continue
			}
			lines = append(lines, c.Line)
			if opt.OnOp != nil && !ops.IsSet(c) {
				opt.OnOp(OpEvent{Rev: d.Rev + 1, Op: c.Line, Pixels: ctx.Written(), Doc: d})
			}
		}
		layer, frame = ctx.Layer, ctx.Frame
		warnings = append(warnings, ctx.Warnings()...)
		left = append(left, ctx.Left()...)
		if len(st.Calls) == 1 && st.Calls[0].LineNo == 0 {
			ramp, fixed = ctx.Ramp(), ctx.Fixed()
		} else {
			ramps = append(ramps, ctx.Ramps()...)
			if sum := ops.AddCounts(fixed, ctx.Fixed()); len(sum) > 0 {
				fixed = sum
			}
		}
		ch := ctx.Finish()
		if ch.Empty() {
			continue
		}
		d.Rev++
		if tx == "" {
			tx = TxID(d.Rev)
		}
		e, err := entry(d, d.W, ch, lines, st.Msg, tx, "", opt.Author)
		if err != nil {
			return Result{}, err
		}
		changes = append(changes, ch)
		entries = append(entries, e)
	}
	warnings = append(warnings, ops.LeftWarnings(d, left)...)
	// The entries are stamped when they are written, not when the run
	// started: a paced run can take minutes.
	ts := opt.Now().UTC().Format(time.RFC3339)
	for i := range entries {
		entries[i].TS = ts
	}

	res := Result{OK: true, Rev: d.Rev, Ramp: ramp, Ramps: ops.RampReports(d, ramps), Fixed: fixed, Warnings: warnings, DryRun: opt.DryRun}
	res.count(changes, d)
	if len(entries) == 0 {
		return res, nil
	}
	return t.commit(res, entries, opt)
}

// applyCall runs one call on ctx. A failing call from a script line fails as a
// script_error naming the line. With opt.ContinueOnError, its writes are
// undone instead and apply returns the warning that reports the skip.
func applyCall(ctx *ops.Ctx, c ops.Call, opt *Options) (skipped string, err error) {
	if opt.ContinueOnError || opt.OnOp != nil {
		ctx.Mark()
	}
	err = ops.Run(ctx, c)
	if err == nil {
		return "", nil
	}
	if !opt.ContinueOnError {
		if c.LineNo > 0 {
			err = errs.AtLine(c.LineNo, err)
		}
		return "", err
	}
	ctx.Rollback()
	return skipWarning(c.LineNo, err), nil
}

// skipWarning is the warning for a call skipped by --continue-on-error:
// `line 7 skipped: unknown_color: unknown color "inc" (did you mean "ink"?)`.
func skipWarning(line int, err error) string {
	w := "skipped: "
	if line > 0 {
		w = fmt.Sprintf("line %d skipped: ", line)
	}
	e, ok := errors.AsType[*errs.Error](err)
	if !ok {
		return w + err.Error()
	}
	w += fmt.Sprintf("%s: %s", e.Code, e.Message)
	if e.Hint != "" {
		w += " (" + e.Hint + ")"
	}
	return w
}

// Undo runs an undo or redo as one transaction under the lock: it reads the
// log, builds the document's chain, and writes one entry per reverted
// or re-applied entry, each bumping the rev. Entries are written even when a
// forced step changes nothing, because they change what can be undone next.
// opt.Author is the author of the new entries and, unless req.Author is
// set, whose history is undone.
func (b Direct) Undo(path string, req history.Request, opt Options) (Result, error) {
	t, err := b.begin(path, &opt)
	if err != nil {
		return Result{}, err
	}
	defer t.release()
	d := t.doc
	log, err := pxofile.ReadLog(pxofile.LogPath(t.path))
	if err != nil {
		return Result{}, err
	}
	chain := history.Build(log, d.Rev)
	if req.Author == "" {
		req.Author = opt.Author
	}
	width := d.W // of the canvas that each step in turn leaves
	steps, err := history.Run(d, chain, req)
	if err != nil {
		return Result{}, err
	}
	kind := pxofile.KindUndo
	if req.Redo {
		kind = pxofile.KindRedo
	}
	ts := opt.Now().UTC().Format(time.RFC3339)
	tx := TxID(d.Rev + 1)
	var (
		changes []ops.Change
		entries []pxofile.Entry
		targets []Target
	)
	for _, st := range steps {
		d.Rev++
		if st.Change.Meta != nil {
			width = st.Change.Meta.After.W
		}
		e, err := entry(d, width, st.Change, nil, opt.Message, tx, ts, opt.Author)
		if err != nil {
			return Result{}, err
		}
		e.Kind, e.Target = kind, st.Target.Rev
		changes = append(changes, st.Change)
		entries = append(entries, e)
		targets = append(targets, Target{Rev: st.Target.Rev, Tx: st.Target.Tx})
	}
	res := Result{OK: true, Rev: d.Rev, Warnings: chain.Warnings, DryRun: opt.DryRun}
	res.count(changes, d)
	if res.Warnings == nil {
		res.Warnings = []string{}
	}
	if req.Redo {
		res.Redone = targets
	} else {
		res.Undone = targets
	}
	return t.commit(res, entries, opt)
}

// Checkpoint writes a checkpoint entry named name, which takes a rev of its
// own and changes nothing else. A name already used moves to the new
// rev, with a warning.
func (b Direct) Checkpoint(path, name string, opt Options) (Result, error) {
	if err := history.CheckName(name); err != nil {
		return Result{}, err
	}
	t, err := b.begin(path, &opt)
	if err != nil {
		return Result{}, err
	}
	defer t.release()
	d := t.doc
	log, err := pxofile.ReadLog(pxofile.LogPath(t.path))
	if err != nil {
		return Result{}, err
	}
	chain := history.Build(log, d.Rev)
	warnings := append([]string{}, chain.Warnings...)
	if old, ok := chain.Checkpoint(name); ok {
		warnings = append(warnings, fmt.Sprintf("checkpoint %q moves from rev %d", name, old))
	}
	d.Rev++
	e, err := entry(d, d.W, ops.Change{}, nil, opt.Message, TxID(d.Rev), opt.Now().UTC().Format(time.RFC3339), opt.Author)
	if err != nil {
		return Result{}, err
	}
	e.Kind, e.Name = pxofile.KindCheckpoint, name
	res := Result{OK: true, Rev: d.Rev, Checkpoint: name, Warnings: warnings, DryRun: opt.DryRun}
	return t.commit(res, []pxofile.Entry{e}, opt)
}

// Restore brings the document back to the rev to names (a rev, or a
// checkpoint) as one normal entry, so undo takes it back like any step.
// The rev is rebuilt from the log's deltas, and the view
// settings stay. A restore that changes nothing writes nothing.
func (b Direct) Restore(path, to string, opt Options) (Result, error) {
	t, err := b.begin(path, &opt)
	if err != nil {
		return Result{}, err
	}
	defer t.release()
	d := t.doc
	log, err := pxofile.ReadLog(pxofile.LogPath(t.path))
	if err != nil {
		return Result{}, err
	}
	chain := history.Build(log, d.Rev)
	rev, err := chain.Resolve(to, d.Rev)
	if err != nil {
		return Result{}, err
	}
	then, err := history.At(d, chain, rev)
	if e, ok := errors.AsType[*errs.Error](err); ok {
		e.Arg = "to" // At names diff's argument
	}
	if err != nil {
		return Result{}, err
	}
	ch := history.Restore(d, then)
	res := Result{OK: true, Rev: d.Rev, Restored: &rev, Warnings: append([]string{}, chain.Warnings...), DryRun: opt.DryRun}
	if ch.Empty() {
		return res, nil
	}
	d.Rev++
	e, err := entry(d, d.W, ch, []string{fmt.Sprintf("restore %d", rev)}, opt.Message, TxID(d.Rev),
		opt.Now().UTC().Format(time.RFC3339), opt.Author)
	if err != nil {
		return Result{}, err
	}
	res.Rev = d.Rev
	res.count([]ops.Change{ch}, d)
	return t.commit(res, []pxofile.Entry{e}, opt)
}

// History reads the document at path and its effective history. Like Load,
// it takes no lock. A writer replaces the document and then appends to the
// log, so while one is at work the log can be a step behind the document read
// here, or ahead of it by what was written since. Neither is damage.
func (b Direct) History(path string) (*doc.Doc, history.Chain, error) {
	d, data, err := b.load(path)
	if err != nil {
		return nil, history.Chain{}, err
	}
	file := pxofile.RealPath(path)
	var log []pxofile.Entry
	last := func() int { // 0 before the first append
		if len(log) == 0 {
			return 0
		}
		return log[len(log)-1].Rev
	}
	for try := 0; ; try++ {
		if log, err = pxofile.ReadLog(pxofile.LogPath(file)); err != nil {
			return nil, history.Chain{}, err
		}
		if last() >= d.Rev || try == historyRetries {
			break
		}
		waitForAppend(try)
	}
	if last() > d.Rev {
		if now, err := pxofile.ReadFile(file); err == nil && !bytes.Equal(now, data) {
			log = slices.DeleteFunc(log, func(e pxofile.Entry) bool { return e.Rev > d.Rev })
		}
	}
	return d, history.Build(log, d.Rev), nil
}

// historyRetries is how often History reads the log again.
const historyRetries = 7

// waitForAppend is the pause before each of those reads: 2 ms, then twice as
// long each time, about a quarter of a second in all. An append takes far less,
// but a slow disk can hold it up. Only a log that is really behind waits for all
// of it. Tests replace it.
var waitForAppend = func(try int) { time.Sleep(2 * time.Millisecond << try) }

// txn is a transaction on one document: what begin read, for the change to be
// made to doc and commit to write.
type txn struct {
	name    string // the path begin was given, for messages
	path    string // the document's file, with a link followed
	doc     *doc.Doc
	data    []byte // the file as it was read
	release func() // drops the lock; the caller of begin must call it
}

// begin fills in opt's defaults, takes the lock (not for a dry run), loads
// the document and checks --expect-rev.
func (b Direct) begin(path string, opt *Options) (*txn, error) {
	if opt.Author == "" {
		opt.Author = DefaultAuthor
	}
	if !utf8.ValidString(opt.Author) {
		// The log would keep another name, and undo by this one find nothing.
		return nil, errs.New(errs.Usage, "the author %q is not UTF-8", opt.Author).WithArg("as")
	}
	if opt.LockTimeout == 0 {
		opt.LockTimeout = DefaultLockTimeout
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	t := &txn{name: path, path: pxofile.RealPath(path), release: func() {}}
	if !opt.DryRun && !b.Held {
		// Don't leave a stray lock file next to a document that isn't there.
		if _, err := os.Stat(t.path); errors.Is(err, fs.ErrNotExist) {
			return nil, noFile(path)
		}
		l, err := acquire(LockPath(t.path), opt.LockTimeout)
		if err != nil {
			return nil, err
		}
		t.release = func() { _ = l.release() }
	}
	var err error
	if t.doc, t.data, err = b.load(t.path); err != nil {
		t.release()
		return nil, err
	}
	if opt.ExpectRev != nil && *opt.ExpectRev != t.doc.Rev {
		t.release()
		return nil, errs.New(errs.RevConflict, "%s is at rev %d, not %d", path, t.doc.Rev, *opt.ExpectRev).
			WithHint("another write happened; look at the document again, then retry with --expect-rev %d", t.doc.Rev).
			WithArg("expect-rev")
	}
	return t, nil
}

// commit writes the document and appends entries to its log, unless
// opt.DryRun is set, and returns res. An error means that nothing was
// written.
func (t *txn) commit(res Result, entries []pxofile.Entry, opt Options) (Result, error) {
	data, err := pxofile.Serialize(t.doc)
	if err != nil {
		return Result{}, err
	}
	if opt.DryRun {
		return res, nil
	}
	log := pxofile.LogPath(t.path)
	if err := pxofile.CheckLog(log); err != nil {
		if e, ok := errors.AsType[*errs.Error](err); ok {
			_ = e.WithHint("nothing was changed; make the history log writable, then retry")
		}
		return Result{}, err
	}
	// The lock doesn't stop an editor or git, and a paced run takes long
	// enough for someone to use one.
	if now, err := pxofile.ReadFile(t.path); err != nil || !bytes.Equal(now, t.data) {
		return Result{}, errs.New(errs.RevConflict, "another program changed %s while this command ran", t.name).
			WithHint("its change was kept and nothing was written; look at the document again, then retry")
	}
	// The document is the source of truth, so it is written first. If the
	// process dies before the log append, the document is intact and only
	// the history is cut short.
	if err := writeAtomic(t.path, data); err != nil {
		return Result{}, err
	}
	// The document has changed even when the log can't be appended to (a full
	// disk), so that is no error: a retry would make the change twice.
	if err := pxofile.AppendLog(log, entries); err != nil {
		res.Warnings = append(res.Warnings, fmt.Sprintf(
			"the change was written, but the history log wasn't (%v), so it can't be undone and earlier revs can't be restored", err))
	}
	if opt.OnCommit != nil {
		opt.OnCommit(Commit{Rev: t.doc.Rev, Data: data, Entries: entries})
	}
	return res, nil
}

// Create runs a creating op and writes its document at rev 0, with no
// history entry. It fails with file_exists when path exists, unless
// opt.Force is set; then the document is replaced and its history log is
// removed, because the old entries don't apply to the new document.
// Changed counts the pixels that differ from an empty canvas (--bg).
func (b Direct) Create(path string, call ops.Call, opt Options) (Result, error) {
	path = pxofile.RealPath(path)
	if opt.LockTimeout == 0 {
		opt.LockTimeout = DefaultLockTimeout
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	c, ok := call.Op.(ops.Creator)
	if !ok {
		return Result{}, fmt.Errorf("engine: %s is not a creating op", call.Op.Spec().Name)
	}
	d, made, err := c.Create(call.Args)
	if err != nil {
		return Result{}, err
	}
	d.Meta.Created = opt.Now().UTC().Truncate(time.Second)
	layer, frame := ops.Target(d)
	ctx := ops.NewCtx(d, layer, frame)
	if err := c.Apply(ctx, call.Args); err != nil {
		return Result{}, err
	}
	ctx.Finish()
	res := Result{OK: true, Rev: d.Rev, Warnings: append(append([]string{}, made.Warnings...), ctx.Warnings()...), DryRun: opt.DryRun,
		Imported: made.Imported}
	// Counted here and not from ctx: Create may have drawn already.
	if n, box := drawn(d); n > 0 {
		res.Changed, res.BBox = n, rectSlice(box)
	}
	data, err := pxofile.Serialize(d)
	if err != nil {
		return Result{}, err
	}
	// Checked before the lock, so a failure leaves no lock file behind and a
	// dry run fails the same way a real run would.
	if err := checkCreate(path, opt.Force); err != nil {
		return Result{}, err
	}
	if opt.DryRun {
		return res, nil
	}
	// The lock keeps two writers from creating or replacing the same
	// document at once. The existence check runs again under it, because
	// another writer may have created the file in between.
	if !b.Held {
		lock, err := Lock(path, opt.LockTimeout)
		if err != nil {
			return Result{}, err
		}
		defer lock.Release()
	}
	if err := checkCreate(path, opt.Force); err != nil {
		return Result{}, err
	}
	// The old log goes out of the way first: next to the new document it would
	// be the history of another drawing.
	log := pxofile.LogPath(path)
	old, err := setAside(log)
	if err != nil {
		return Result{}, err
	}
	if err := writeAtomic(path, data); err != nil {
		if old != "" {
			_ = os.Rename(old, log)
		}
		return Result{}, err
	}
	if old != "" {
		if err := os.Remove(old); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("the document was replaced, but its old history log is still there: %v", err))
		}
	}
	if opt.OnCommit != nil {
		opt.OnCommit(Commit{Rev: d.Rev, Data: data})
	}
	return res, nil
}

// drawn counts the pixels of every cel that are not transparent, and returns
// the box around them.
func drawn(d *doc.Doc) (n int, box doc.Rect) {
	x0, y0, x1, y1 := d.W, d.H, 0, 0
	for _, c := range d.Cels {
		for i, v := range c.Pix {
			if v != doc.Transparent {
				x, y := i%d.W, i/d.W
				n++
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+1), max(y1, y+1)
			}
		}
	}
	return n, doc.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// checkCreate fails with io when the directory for path is missing, and
// with file_exists when path exists, unless force is set and path is not a
// directory.
func checkCreate(path string, force bool) error {
	dir := filepath.Dir(path)
	if st, err := os.Stat(dir); err != nil {
		return ioErr(err)
	} else if !st.IsDir() {
		return errs.New(errs.IO, "%s is not a directory", dir)
	}
	st, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return ioErr(err)
	case st.IsDir():
		return errs.New(errs.FileExists, "%s is a directory", path).WithArg("file")
	case !force:
		return errs.New(errs.FileExists, "%s already exists", path).
			WithHint("pass --force to replace it (its history is removed too)").WithArg("file")
	}
	return nil
}

// TxID returns the transaction id for a transaction whose first entry has
// rev: "t_" and the rev, zero-padded to four digits.
func TxID(rev int) string { return fmt.Sprintf("t_%04d", rev) }

// entry is the log entry of the change ch, which left d at its rev. width is
// that of the canvas ch left: undo writes its entries after all of its steps
// have run, when d can already have another one.
func entry(d *doc.Doc, width int, ch ops.Change, lines []string, msg, tx, ts, author string) (pxofile.Entry, error) {
	meta, err := pxofile.EncodeMeta(ch.Meta)
	if err != nil {
		return pxofile.Entry{}, err
	}
	// A step that changes the canvas size has pixels on both canvases, so
	// they are encoded for the wider one.
	if ch.Meta != nil {
		width = max(ch.Meta.Before.W, ch.Meta.After.W)
	}
	e := pxofile.Entry{
		Rev: d.Rev, Tx: tx, TS: ts, Author: author, Msg: msg, Ops: lines,
		Undo: pxofile.Undo{Pixels: pxofile.EncodePixels(ch.Pixels, width), Meta: meta, Links: pxofile.EncodeLinks(ch.Links),
			Shifted: pxofile.EncodeShift(ch.Shift)},
	}
	if len(ch.Pixels) > 0 {
		e.BBox = rectSlice(ch.BBox)
	}
	return e, nil
}

func rectSlice(r doc.Rect) []int { return []int{r.X, r.Y, r.W, r.H} }

func ioErr(err error) error {
	if err == nil {
		return nil
	}
	return &errs.Error{Code: errs.IO, Message: err.Error()}
}

// setAside renames the file at path to a new name next to it and returns that,
// or "" when there is no such file.
func setAside(path string) (string, error) {
	st, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", ioErr(err)
	}
	if st.IsDir() { // Windows would let it be moved
		return "", errs.New(errs.IO, "%s is a directory", path)
	}
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".old-*")
	if err != nil {
		return "", ioErr(err)
	}
	_ = f.Close()
	if err := os.Rename(path, f.Name()); err != nil {
		_ = os.Remove(f.Name())
		return "", ioErr(err)
	}
	return f.Name(), nil
}
