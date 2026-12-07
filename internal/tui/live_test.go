package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
	"github.com/CeyhunBoran/pixopher/internal/render"
	"github.com/CeyhunBoran/pixopher/internal/script"
)

// t0 is the time the engine stamps on the steps these tests write.
var t0 = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

// newDoc writes an 8x8 document with an ink entry (key o) at a new path.
func newDoc(t testing.TB) string {
	t.Helper()
	d, err := doc.New(8, 8)
	if err != nil {
		t.Fatal(err)
	}
	d.Palette.Entries = append(d.Palette.Entries,
		doc.Entry{Key: "o", Name: "ink", Color: doc.RGBA{R: 0x1a, G: 0x1c, B: 0x2c, A: 255}})
	data, err := pxofile.Serialize(d)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "hero.pxo")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// draw runs a script on the document, as `pxo run` does, and returns what
// the engine says it changed.
func draw(t testing.TB, path, src string) engine.Result {
	t.Helper()
	parsed, err := script.Parse(src, ops.Default, false)
	if err != nil {
		t.Fatal(err)
	}
	steps := make([]engine.Step, len(parsed))
	for i, s := range parsed {
		steps[i] = engine.Step{Msg: s.Msg, Calls: s.Calls}
	}
	res, err := engine.Direct{}.Apply(path, steps, engine.Options{Author: "agent", Now: func() time.Time { return t0 }})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// msgAt reads path as the follower does, and stamps it with now.
func msgAt(t testing.TB, path string, now time.Time) DocMsg {
	t.Helper()
	f := &Follower{path: path, b: engine.Direct{}}
	msg, ok := f.read(context.Background()).(DocMsg)
	if !ok {
		t.Fatal("the document did not read")
	}
	msg.At = now
	return msg
}

func send(m Model, msg tea.Msg) (Model, tea.Cmd) {
	next, cmd := m.Update(msg)
	return next.(Model), cmd
}

// viewer is a model of path in an 80x27 window, as it starts: the document
// loaded, nothing flashing.
func viewer(t testing.TB, path string, mode Mode) Model {
	t.Helper()
	d, err := engine.Direct{}.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	m := New("hero.pxo", d, mode, render.BgChecker)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 27})
	return next.(Model)
}

func bar(m Model) string { return strings.TrimRight(m.captionBar(), " ") }

func TestCaptionAndFlashFromTheLog(t *testing.T) {
	path := newDoc(t)
	m := viewer(t, path, Halfblock)
	if bar(m) != "" || m.flash != nil {
		t.Fatalf("a new document has a caption %q or a flash", bar(m))
	}
	res := draw(t, path, "--- draw the cork\nrect 1,1 3,2 o")
	m, cmd := send(m, msgAt(t, path, t0.Add(3*time.Second)))
	if got := bar(m); !strings.HasPrefix(got, `agent ▸ "draw the cork"`) || !strings.HasSuffix(got, "6 px  3s ago") {
		t.Errorf("caption bar = %q", got)
	}
	if m.flash.Len() != res.Changed || res.Changed == 0 {
		t.Errorf("flash has %d pixels, the step changed %d", m.flash.Len(), res.Changed)
	}
	if cmd == nil {
		t.Fatal("no command to end the flash")
	}
	flashed := m.Frame()
	// The flash ends when its time is up, and not before.
	m, _ = send(m, flashEnd(t0.Add(3*time.Second+FlashFor-time.Millisecond)))
	if m.flash == nil {
		t.Error("the flash ended early")
	}
	m, _ = send(m, flashEnd(t0.Add(3*time.Second+FlashFor)))
	if m.flash != nil || m.Frame() == flashed {
		t.Error("the flash did not end")
	}
	// The age moves with the heartbeat.
	m, again := send(m, ageTick(t0.Add(75*time.Second)))
	if !strings.HasSuffix(bar(m), "6 px  1m ago") || again == nil {
		t.Errorf("after a minute: %q, next tick %v", bar(m), again != nil)
	}
}

func TestAStepWithoutAMessageShowsItsFirstOp(t *testing.T) {
	path := newDoc(t)
	m := viewer(t, path, Halfblock)
	draw(t, path, "rect 0,0 2,2 o\nrect 4,4 2,2 o")
	m, _ = send(m, msgAt(t, path, t0))
	if got := bar(m); !strings.HasPrefix(got, "agent ▸ rect 0,0,2,2 o (+1 more)") {
		t.Errorf("caption bar = %q", got)
	}
}

// TestARunFlashesEveryStepAndNamesItsLength: a `run` with step markers is
// one write, so the viewer sees the rev jump and flashes all of it.
func TestARunFlashesEveryStepAndNamesItsLength(t *testing.T) {
	path := newDoc(t)
	m := viewer(t, path, Halfblock)
	res := draw(t, path, "--- outline\nrect 0,0 2,2 o\n--- body\nrect 4,4 2,2 o\n--- last\nrect 6,0 2,2 o")
	if res.Rev != 3 {
		t.Fatalf("rev %d, want 3", res.Rev)
	}
	m, _ = send(m, msgAt(t, path, t0))
	if m.flash.Len() != res.Changed {
		t.Errorf("flash has %d pixels, the run changed %d", m.flash.Len(), res.Changed)
	}
	if got := bar(m); !strings.HasPrefix(got, `agent ▸ step 3/3: "last"`) {
		t.Errorf("caption bar = %q", got)
	}
}

// TestTheLogMayLagTheDocument: the document is written before its log
// entry, so the new rev can arrive first. It shows at once, and the
// caption and the flash follow with the entry, once.
func TestTheLogMayLagTheDocument(t *testing.T) {
	path := newDoc(t)
	m := viewer(t, path, Halfblock)
	draw(t, path, "--- first\nrect 0,0 2,2 o")
	m, _ = send(m, msgAt(t, path, t0))
	draw(t, path, "--- second\nrect 4,4 2,2 o")
	full := msgAt(t, path, t0)
	lag := full
	lag.Log = full.Log[:1] // the log has not caught up with rev 2
	m, cmd := send(m, lag)
	if m.d.Rev != 2 || !strings.Contains(bar(m), `"first"`) {
		t.Errorf("rev %d, caption %q: want the new document and the old caption", m.d.Rev, bar(m))
	}
	if cmd != nil {
		t.Error("a step with no entry flashed")
	}
	m, cmd = send(m, full)
	if !strings.Contains(bar(m), `"second"`) || cmd == nil || m.flash.Len() != 4 {
		t.Errorf("caption %q, flash %d pixels, flash end %v", bar(m), m.flash.Len(), cmd != nil)
	}
	// The same state again changes nothing: no second flash.
	m.flash = nil
	if m, cmd = send(m, full); cmd != nil || m.flash != nil {
		t.Error("an entry flashed twice")
	}
	// A log that can't be read keeps the caption.
	nolog := full
	nolog.Log = nil
	if m, _ = send(m, nolog); !strings.Contains(bar(m), `"second"`) {
		t.Errorf("caption after a log that did not read = %q", bar(m))
	}
}

func TestAStartDoesNotFlashAndShowsTheLastStep(t *testing.T) {
	path := newDoc(t)
	draw(t, path, "--- cork\nrect 1,1 3,2 o")
	m := viewer(t, path, Halfblock) // starts at rev 1
	m, cmd := send(m, msgAt(t, path, t0.Add(10*time.Second)))
	if cmd != nil || m.flash != nil {
		t.Error("the viewer flashed a step it started with")
	}
	if got := bar(m); !strings.HasPrefix(got, `agent ▸ "cork"`) || !strings.HasSuffix(got, "10s ago") {
		t.Errorf("caption bar = %q", got)
	}
}

func TestUndoShowsInTheCaptionAndFlashes(t *testing.T) {
	path := newDoc(t)
	m := viewer(t, path, Halfblock)
	draw(t, path, "--- cork\nrect 1,1 3,2 o")
	m, _ = send(m, msgAt(t, path, t0))
	if _, err := (engine.Direct{}).Undo(path, historyRequest(), engine.Options{Author: "agent", Now: func() time.Time { return t0 }}); err != nil {
		t.Fatal(err)
	}
	m, cmd := send(m, msgAt(t, path, t0))
	if got := bar(m); !strings.HasPrefix(got, "agent ▸ undo of rev 1") || cmd == nil || m.flash.Len() != 6 {
		t.Errorf("caption %q, flash %d", got, m.flash.Len())
	}
}

// TestARevThatGoesDownIsAReload: `new --force` starts over at rev 0 and
// drops the log. Nothing flashes, and the old caption goes.
func TestARevThatGoesDownIsAReload(t *testing.T) {
	path := newDoc(t)
	m := viewer(t, path, Halfblock)
	draw(t, path, "--- cork\nrect 1,1 3,2 o")
	m, _ = send(m, msgAt(t, path, t0))
	fresh := newDoc(t)
	m, cmd := send(m, msgAt(t, fresh, t0))
	if m.d.Rev != 0 || m.shownRev != 0 || bar(m) != "" || m.flash != nil || cmd != nil {
		t.Errorf("rev %d, shown %d, caption %q, flash %v", m.d.Rev, m.shownRev, bar(m), m.flash != nil)
	}
	// The next step flashes as usual.
	draw(t, fresh, "rect 0,0 2,2 o")
	if m, cmd = send(m, msgAt(t, fresh, t0)); cmd == nil || m.flash.Len() == 0 {
		t.Error("the step after a reload did not flash")
	}
}

func TestAResizedCanvasDropsTheFlash(t *testing.T) {
	path := newDoc(t)
	m := viewer(t, path, Halfblock)
	draw(t, path, "rect 0,0 2,2 o")
	m, _ = send(m, msgAt(t, path, t0))
	if m.flash == nil {
		t.Fatal("no flash")
	}
	big := sprite(t, 16, 16)
	big.Rev = m.shownRev
	if m, _ = send(m, DocMsg{Doc: big}); m.flash != nil {
		t.Error("a flash of a canvas that is gone is still on")
	}
}

func TestAnUnreadableDocumentShowsWhyUntilTheNextOne(t *testing.T) {
	path := newDoc(t)
	m := viewer(t, path, Halfblock)
	m, _ = send(m, ErrMsg{Err: errs.New(errs.NoFile, "no document hero.pxo")})
	if got := bar(m); got != "! no document hero.pxo" {
		t.Errorf("caption bar = %q", got)
	}
	if m, _ = send(m, msgAt(t, path, t0)); bar(m) != "" {
		t.Errorf("the error stayed: %q", bar(m))
	}
}

func TestCaptionBarFitsTheWindow(t *testing.T) {
	path := newDoc(t)
	draw(t, path, "--- a message that is a good deal longer than the window is wide, so it must be cut\nrect 1,1 3,2 o")
	for _, w := range []int{1, 5, 12, 20, 40, 120} {
		m := viewer(t, path, Halfblock)
		m, _ = send(m, tea.WindowSizeMsg{Width: w, Height: 27})
		m, _ = send(m, msgAt(t, path, t0.Add(time.Second)))
		got := m.captionBar()
		if n := len([]rune(got)); n > w {
			t.Errorf("width %d: caption bar is %d wide: %q", w, n, got)
		}
	}
}

func TestAge(t *testing.T) {
	for _, c := range []struct {
		d    time.Duration
		want string
	}{
		{-time.Second, "just now"}, {0, "just now"}, {1999 * time.Millisecond, "just now"},
		{2 * time.Second, "2s ago"}, {59 * time.Second, "59s ago"}, {time.Minute, "1m ago"},
		{59 * time.Minute, "59m ago"}, {time.Hour, "1h ago"}, {50 * time.Hour, "50h ago"},
	} {
		if got := age(t0.Add(c.d), t0); got != c.want {
			t.Errorf("age %v = %q, want %q", c.d, got, c.want)
		}
	}
}

// TestLiveFrameGolden: the caption bar and the flash, in both modes.
func TestLiveFrameGolden(t *testing.T) {
	var b strings.Builder
	for _, mode := range []Mode{Halfblock, ASCII} {
		path := newDoc(t)
		m := viewer(t, path, mode)
		m, _ = send(m, tea.WindowSizeMsg{Width: 36, Height: 12})
		draw(t, path, "--- shade the left side\nrect 0,0 3,3 o")
		m, _ = send(m, msgAt(t, path, t0.Add(4*time.Second)))
		b.WriteString("# " + mode.String() + ", flashing\n" + strings.ReplaceAll(m.Frame(), "\x1b", `\e`) + "\n\n")
		m, _ = send(m, flashEnd(t0.Add(time.Minute)))
		b.WriteString("# " + mode.String() + ", after the flash\n" + strings.ReplaceAll(m.Frame(), "\x1b", `\e`) + "\n\n")
	}
	golden.Check(t, "testdata/live.golden", []byte(b.String()))
}

func historyRequest() history.Request { return history.Request{N: 1, Author: "agent"} }

// TestAPaletteOnlyStepFlashesNothing: a step that changes no pixel has
// nothing to highlight, but its caption shows (D92).
func TestAPaletteOnlyStepFlashesNothing(t *testing.T) {
	path := newDoc(t)
	m := viewer(t, path, Halfblock)
	draw(t, path, "--- add a color\npalette add k #ffcc99 skin")
	m, cmd := send(m, msgAt(t, path, t0))
	if m.flash != nil || cmd != nil {
		t.Error("a step with no pixels flashed")
	}
	if got := bar(m); !strings.HasPrefix(got, `agent ▸ "add a color"`) || strings.Contains(got, "px") {
		t.Errorf("caption bar = %q", got)
	}
	if m.shownRev != 1 {
		t.Errorf("shown rev %d, want 1: the step must not flash again later", m.shownRev)
	}
}

// A poll re-reads a document that has not changed. That must leave the
// screen exactly as it was: no flash, the user's zoom and pan kept (D97).
func TestAnUnchangedRevChangesNothing(t *testing.T) {
	path := newDoc(t)
	draw(t, path, "--- dot\nrect 1,1 2,2 o")
	m := viewer(t, path, Halfblock)
	at := t0.Add(2 * time.Second)
	same := msgAt(t, path, at)
	m, _ = send(m, same)
	m, _ = send(m, flashEnd(at.Add(FlashFor)))
	for _, k := range []string{"+", "+", "+", "l", "j"} {
		m, _ = send(m, keyMsg(k))
	}
	before, view := m.Frame(), m.view
	if view.X == 0 && view.Y == 0 {
		t.Fatalf("the view did not pan: %+v", view)
	}
	// A fresh read, as a poll tick does, at the same clock so the age agrees.
	m, cmd := send(m, msgAt(t, path, at))
	if m.Frame() != before || m.view != view || m.flash != nil || cmd != nil {
		t.Errorf("a re-read of the same rev changed the view: %+v -> %+v, flash %v, cmd %v", view, m.view, m.flash != nil, cmd != nil)
	}
}
