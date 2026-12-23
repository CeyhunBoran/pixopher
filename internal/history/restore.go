package history

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// MaxCheckpointName is the longest checkpoint name, in characters.
const MaxCheckpointName = 64

// CheckName checks a checkpoint name: 1 to MaxCheckpointName
// printable characters, no space at either end, and not only digits, so
// that `restore 12` always means a rev.
func CheckName(name string) error {
	bad := func(why string) error {
		return errs.New(errs.Usage, "bad checkpoint name %q: %s", name, why).
			WithHint("a name such as \"before arms\": 1 to %d printable characters, not only digits", MaxCheckpointName).
			WithArg("name")
	}
	switch n := len([]rune(name)); {
	case n == 0:
		return bad("it is empty")
	case n > MaxCheckpointName:
		return bad(fmt.Sprintf("it is longer than %d characters", MaxCheckpointName))
	case strings.TrimSpace(name) != name:
		return bad("it starts or ends with a space")
	case strings.IndexFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0:
		return bad("it holds a control character")
	case isRev(name):
		return bad("a name of only digits would read as a rev")
	}
	return nil
}

func isRev(s string) bool {
	return s != "" && strings.IndexFunc(s, func(r rune) bool { return r < '0' || r > '9' }) < 0
}

// Checkpoint returns the rev of the newest checkpoint in the chain named
// name, and whether there is one.
func (c Chain) Checkpoint(name string) (int, bool) {
	for _, e := range slices.Backward(c.Entries) {
		if e.Kind == pxofile.KindCheckpoint && e.Name == name {
			return e.Rev, true
		}
	}
	return 0, false
}

// Resolve turns the argument of restore, a rev or a checkpoint name, into a
// rev. A rev must be in 0..rev of the document; a name must be a checkpoint
// in the chain, else it is no_history.
func (c Chain) Resolve(to string, rev int) (int, error) {
	if isRev(to) {
		n, err := strconv.Atoi(to)
		if err != nil || n > rev {
			return 0, errs.New(errs.OutOfBounds, "rev %s is not in 0..%d", to, rev).
				WithHint("the document is at rev %d", rev).WithArg("to")
		}
		return n, nil
	}
	if n, ok := c.Checkpoint(to); ok {
		return n, nil
	}
	e := errs.New(errs.NoHistory, "no checkpoint named %q", to).WithArg("to")
	if names := c.CheckpointNames(); len(names) > 0 {
		return 0, e.WithHint("the checkpoints are %s", strings.Join(names, ", "))
	}
	return 0, e.WithHint("make one with `pxo checkpoint <name>`, or restore a rev from `pxo log`")
}

// CheckpointNames lists the names of the chain's checkpoints, quoted, newest
// first, each once.
func (c Chain) CheckpointNames() []string {
	var out []string
	seen := map[string]bool{}
	for _, e := range slices.Backward(c.Entries) {
		if e.Kind == pxofile.KindCheckpoint && !seen[e.Name] {
			seen[e.Name] = true
			out = append(out, strconv.Quote(e.Name))
		}
	}
	return out
}

// Restore turns d into then, the same document at an earlier rev (At), as
// one step, and returns the change. The view settings of d stay, as undo
// leaves them, except that one naming a layer or frame then doesn't
// have falls back: the active layer to the bottom one, solo to none, the
// active frame to the last frame. The change goes through an ops.Ctx, so its
// pixels, links and header delta are recorded like any op's: links are taken
// away first, then the pixels cleared on the old canvas, the header set, the
// pixels of then written and its links made.
func Restore(d, then *doc.Doc) ops.Change {
	layer, frame := ops.Target(d)
	ctx := ops.NewCtx(d, layer, frame)
	view := d.View()
	keys := d.CelKeys()
	for _, k := range keys {
		if d.LinkOf(k.Layer, k.Frame) >= 0 {
			ctx.SetLink(k.Layer, k.Frame, -1)
		}
	}
	for _, k := range keys {
		for i, v := range d.Pixels(k.Layer, k.Frame) {
			if v != doc.Transparent {
				ctx.SetAt(k.Layer, k.Frame, i%d.W, i/d.W, doc.Transparent)
			}
		}
	}
	d.SetHeader(then)
	d.TrimCels()
	d.SetView(restoreView(d, view, view, view))
	for _, k := range then.CelKeys() {
		if then.LinkOf(k.Layer, k.Frame) >= 0 {
			continue
		}
		for i, v := range then.Pixels(k.Layer, k.Frame) {
			if v != doc.Transparent {
				ctx.SetAt(k.Layer, k.Frame, i%d.W, i/d.W, v)
			}
		}
	}
	for _, k := range then.CelKeys() {
		if to := then.LinkOf(k.Layer, k.Frame); to >= 0 {
			ctx.SetLink(k.Layer, k.Frame, to)
		}
	}
	ch := ctx.Finish()
	d.PruneEmptyCels()
	return ch
}
