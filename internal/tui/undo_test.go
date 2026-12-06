package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// engineUndo is the Undoer `watch` builds: the newest transaction by anyone
// to undo, the viewer's own redo stack to redo, written as "viewer".
func engineUndo(path string, at time.Time) Undoer {
	return func(redo bool) (time.Time, error) {
		_, err := engine.Direct{}.Undo(path, history.Request{Redo: redo, N: 1, Any: !redo},
			engine.Options{Author: "viewer", Now: func() time.Time { return at }})
		return at, err
	}
}

// pressUndo sends a key and, when it started an undo or redo, runs it and sends
// back how it ended, as bubbletea would.
func pressUndo(t *testing.T, m Model, k tea.KeyPressMsg) Model {
	t.Helper()
	m, cmd := send(m, k)
	if cmd == nil {
		return m
	}
	msg, ok := cmd().(undoneMsg)
	if !ok {
		t.Fatalf("the key started something other than an undo")
	}
	m, _ = send(m, msg)
	return m
}

// inked is whether the pixel at x,y of the viewer's document is not
// transparent.
func inked(m Model, x, y int) bool {
	layer, frame := ops.Target(m.d)
	return m.d.Pixel(layer, frame, x, y) != doc.Transparent
}

func TestUndoAndRedoFromTheViewer(t *testing.T) {
	path := newDoc(t)
	at := t0.Add(5 * time.Second)
	m := viewer(t, path, Halfblock).WithUndo(engineUndo(path, at))
	draw(t, path, "--- draw the cork\nrect 1,1 3,2 o")
	m, _ = send(m, msgAt(t, path, t0))
	if !inked(m, 1, 1) {
		t.Fatal("the agent's rect is not on the canvas")
	}

	// u takes back the agent's transaction, and the follower then shows it.
	m = pressUndo(t, m, keyMsg("u"))
	m, cmd := send(m, msgAt(t, path, at))
	if inked(m, 1, 1) {
		t.Error("the rect is still there after u")
	}
	if got := bar(m); !strings.HasPrefix(got, "viewer ▸ undo of rev 1") {
		t.Errorf("caption bar = %q, want the viewer's undo", got)
	}
	if m.flash == nil || m.flash.Len() != 6 || cmd == nil {
		t.Errorf("the undo flashes %v pixels, want the 6 it reverted", m.flash)
	}

	// U brings it back, and the agent's author is not what undoes it.
	m = pressUndo(t, m, keyMsg("U"))
	m, _ = send(m, msgAt(t, path, at))
	if !inked(m, 1, 1) {
		t.Error("the rect did not come back after U")
	}
	if got := bar(m); !strings.HasPrefix(got, "viewer ▸ redo of rev 1") {
		t.Errorf("caption bar = %q, want the viewer's redo", got)
	}
}

func TestUndoRevertsAWholeRun(t *testing.T) {
	path := newDoc(t)
	m := viewer(t, path, Halfblock).WithUndo(engineUndo(path, t0))
	draw(t, path, "rect 0,0 2,2 o\n---\nrect 4,4 2,2 o")
	m, _ = send(m, msgAt(t, path, t0))
	m = pressUndo(t, m, keyMsg("u"))
	m, _ = send(m, msgAt(t, path, t0))
	if inked(m, 0, 0) || inked(m, 4, 4) {
		t.Error("one u left part of the run")
	}
}

func TestFailedUndoShowsWhyAndExpires(t *testing.T) {
	path := newDoc(t)
	m := viewer(t, path, Halfblock).WithUndo(engineUndo(path, t0))
	m, _ = send(m, ageTick(t0))
	m = pressUndo(t, m, keyMsg("u")) // nothing was drawn
	if got := bar(m); !strings.HasPrefix(got, "! nothing to undo") {
		t.Errorf("caption bar = %q", got)
	}
	m, _ = send(m, ageTick(t0.Add(StatusFor-time.Millisecond)))
	if !strings.HasPrefix(bar(m), "! nothing to undo") {
		t.Errorf("the message ended early: %q", bar(m))
	}
	m, _ = send(m, ageTick(t0.Add(StatusFor)))
	if got := bar(m); strings.Contains(got, "nothing") {
		t.Errorf("the message stayed: %q", got)
	}
	if m.busy {
		t.Error("the viewer is still busy after a failed undo")
	}
}

func TestErrorHintShowsWithTheMessage(t *testing.T) {
	failing := func(bool) (time.Time, error) {
		return t0, errs.New(errs.UndoConflict, "undoing rev 2 would overwrite later changes").
			WithHint("pass --force to undo anyway")
	}
	m := viewer(t, newDoc(t), Halfblock).WithUndo(failing)
	m = pressUndo(t, m, keyMsg("u"))
	want := "! undoing rev 2 would overwrite later changes (pass --force to undo anyway)"
	if got := bar(m); got != want {
		t.Errorf("caption bar = %q, want %q", got, want)
	}
}

func TestOnlyOneUndoRunsAtATime(t *testing.T) {
	calls := 0
	slow := func(bool) (time.Time, error) { calls++; return t0, nil }
	m := viewer(t, newDoc(t), Halfblock).WithUndo(slow)
	m, first := send(m, keyMsg("u"))
	if first == nil || bar(m) != "undoing…" {
		t.Fatalf("the first u started nothing: caption %q", bar(m))
	}
	m, second := send(m, keyMsg("u"))
	if second != nil {
		t.Error("a second u started while the first was running")
	}
	m, third := send(m, keyMsg("U"))
	if third != nil {
		t.Error("U started while an undo was running")
	}
	m, _ = send(m, first())
	if calls != 1 || bar(m) == "undoing…" || m.busy {
		t.Errorf("calls %d, caption %q, busy %v", calls, bar(m), m.busy)
	}
	if _, again := send(m, keyMsg("U")); again == nil {
		t.Error("U did nothing once the undo had ended")
	}
}

func TestUAndShiftURedo(t *testing.T) {
	var got []bool
	record := func(redo bool) (time.Time, error) { got = append(got, redo); return t0, nil }
	m := viewer(t, newDoc(t), Halfblock).WithUndo(record)
	// A terminal with keyboard enhancements reports the capital as shift+u
	// with no text.
	for _, k := range []tea.KeyPressMsg{keyMsg("u"), keyMsg("U"), {Code: 'u', Mod: tea.ModShift}} {
		m = pressUndo(t, m, k)
	}
	if len(got) != 3 || got[0] || !got[1] || !got[2] {
		t.Errorf("redo flags = %v, want [false true true]", got)
	}
}

func TestReadOnlyViewerIgnoresUndo(t *testing.T) {
	path := newDoc(t)
	m := viewer(t, path, Halfblock)
	if m.CanUndo() {
		t.Error("a viewer without WithUndo can undo")
	}
	for _, k := range []string{"u", "U"} {
		if _, cmd := send(m, keyMsg(k)); cmd != nil {
			t.Errorf("%s did something in a read-only viewer", k)
		}
	}
	if strings.Contains(m.Frame(), "undo") {
		t.Error("the read-only help mentions undo")
	}
	if !strings.Contains(m.WithUndo(func(bool) (time.Time, error) { return t0, nil }).Frame(), "u undo  U redo") {
		t.Error("the help does not offer undo")
	}
}
