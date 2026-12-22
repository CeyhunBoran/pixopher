package engine

import (
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestUndoAcrossWiden: what one author did before another widened the
// document can still be undone and redone, with its keys doubled: pixels, new
// colors and other header changes.
func TestUndoAcrossWiden(t *testing.T) {
	path := newFile(t)
	orig := read(t, path)
	apply(t, path, "a", step(t, "", "paint o 0,0 1,0"))
	apply(t, path, "a", step(t, "", "paint #ff0000 2,0"))
	apply(t, path, "a", builtin(t, "ramp add", "r", "o", "a"))
	apply(t, path, "b", builtin(t, "palette widen"))
	widened := read(t, path)
	apply(t, path, "b", step(t, "", "paint #00ff00 5,5"))
	if got := keys(t, path); got != ".. oo aa ab" {
		t.Fatalf("keys %q", got)
	}
	both := read(t, path)

	_ = undo(t, path, "a", history.Request{N: 3})
	if got := keys(t, path); got != ".. oo ab" || keyAt(t, path, 5, 5) != "ab" || keyAt(t, path, 0, 0) != ".." || keyAt(t, path, 2, 0) != ".." {
		t.Fatalf("after a's undo: keys %q, 5,5 is %s", got, keyAt(t, path, 5, 5))
	}
	_ = undo(t, path, "a", history.Request{Redo: true, N: 3})
	sameDoc(t, read(t, path), both)

	// The widen itself goes once nothing in the header changed after it.
	_ = undo(t, path, "b", history.Request{})
	sameDoc(t, read(t, path), widened)
	_ = undo(t, path, "b", history.Request{})
	if got := keys(t, path); got != ". o a" {
		t.Fatalf("keys %q after undoing the widen", got)
	}
	_ = undo(t, path, "a", history.Request{N: 3})
	sameDoc(t, read(t, path), orig)
}

// TestUndoAcrossWidenConflict: a conflict is still one when the document was
// widened in between, and names the later transaction.
func TestUndoAcrossWidenConflict(t *testing.T) {
	path := newFile(t)
	apply(t, path, "a", step(t, "", "paint #ff0000 1,1"))
	apply(t, path, "b", builtin(t, "palette widen"))
	apply(t, path, "b", builtin(t, "palette set", "aa", "#0000ff"))
	e := undoErr(t, path, "a", history.Request{}, errs.UndoConflict)
	if !strings.Contains(e.Message, "palette entry aa") || !strings.Contains(e.Hint, "t_0003") || strings.Contains(e.Hint, "t_0002") {
		t.Fatalf("%q, hint %q", e.Message, e.Hint)
	}
}

// TestWidenCountsOnlyDrawnPixels: in one step with a widen, a pixel painted
// again in its own color has not changed.
func TestWidenCountsOnlyDrawnPixels(t *testing.T) {
	path := newFile(t)
	apply(t, path, "a", step(t, "", "paint o 0,0"))
	s := Step{Calls: []ops.Call{}}
	for _, c := range []Step{builtin(t, "palette widen"), builtin(t, "px", "0,0", "oo", "1,0", "oo")} {
		s.Calls = append(s.Calls, c.Calls...)
	}
	res, err := Direct{}.Apply(path, []Step{s}, as("a"))
	if err != nil || res.Changed != 1 {
		t.Fatalf("%s, %v", asJSON(t, res), err)
	}
}
