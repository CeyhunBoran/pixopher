package tui

import (
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi/kitty"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/render"
)

// raws runs cmd and returns the raw terminal output it produces. Commands
// that wait (the heartbeat, the flash timer) are given a moment and dropped.
func raws(cmd tea.Cmd) []string {
	if cmd == nil {
		return nil
	}
	var (
		mu  sync.Mutex
		out []string
		wg  sync.WaitGroup
	)
	var run func(c tea.Cmd)
	run = func(c tea.Cmd) {
		done := make(chan tea.Msg, 1)
		go func() { done <- c() }()
		select {
		case msg := <-done:
			switch msg := msg.(type) {
			case tea.BatchMsg:
				for _, c := range msg {
					wg.Go(func() { run(c) })
				}
			case tea.RawMsg:
				mu.Lock()
				out = append(out, msg.Msg.(string))
				mu.Unlock()
			}
		case <-time.After(30 * time.Millisecond):
		}
	}
	run(cmd)
	wg.Wait()
	return out
}

func feed(t *testing.T, m Model, msgs ...tea.Msg) (Model, []string) {
	t.Helper()
	var sent []string
	for _, msg := range msgs {
		next, cmd := m.Update(msg)
		m = next.(Model)
		sent = append(sent, raws(cmd)...)
	}
	return m, sent
}

var (
	gfxOK     = uv.KittyGraphicsEvent{Options: kitty.Options{ID: render.KittyQueryID}, Payload: []byte("OK")}
	da1       = uv.PrimaryDeviceAttributesEvent{62, 4}
	size80x24 = tea.WindowSizeMsg{Width: 80, Height: 24}
)

func uploads(sent []string) (n int) {
	for _, s := range sent {
		if strings.Contains(s, "a=T,U=1") {
			n++
		}
	}
	return n
}

func probing(t *testing.T, g Graphics) Model {
	t.Helper()
	g.Probe = true
	return New("s.pxo", sprite(t, 16, 16), Halfblock, render.BgChecker).WithGraphics(g)
}

func TestProbeSwitchesToKittyWhenTheGraphicsReplyComesBeforeDA1(t *testing.T) {
	m, sent := feed(t, probing(t, Graphics{}), size80x24)
	if m.Mode() != Halfblock || uploads(sent) != 0 {
		t.Fatalf("mode %v and %d uploads before any answer, want halfblock and none", m.Mode(), uploads(sent))
	}
	m, _ = feed(t, m, tea.TerminalVersionMsg{Name: "kitty(0.35.2)"}, gfxOK)
	if m.Mode() != Halfblock {
		t.Fatal("switched before DA1 said the answers are complete")
	}
	m, sent = feed(t, m, da1)
	if m.Mode() != Kitty || uploads(sent) != 1 {
		t.Fatalf("mode %v with %d uploads after DA1, want kitty and one", m.Mode(), uploads(sent))
	}
	if !strings.ContainsRune(m.Frame(), kitty.Placeholder) {
		t.Error("the frame has no placeholder cells")
	}
}

func TestProbeAcceptsKittyFrom028(t *testing.T) {
	for _, name := range []string{"kitty(0.28.0)", "kitty(0.51.1)", "kitty(1.0.0)", "kitty"} {
		m, _ := feed(t, probing(t, Graphics{}), size80x24, tea.TerminalVersionMsg{Name: name}, gfxOK, da1)
		if m.Mode() != Kitty {
			t.Errorf("%s: mode %v, want kitty", name, m.Mode())
		}
	}
}

func TestProbeStaysHalfblock(t *testing.T) {
	for _, c := range []struct {
		name string
		g    Graphics
		msgs []tea.Msg
	}{
		{"DA1 answers first: no graphics", Graphics{}, []tea.Msg{tea.TerminalVersionMsg{Name: "kitty(0.35)"}, da1, gfxOK}},
		{"no answer to the graphics query", Graphics{}, []tea.Msg{tea.TerminalVersionMsg{Name: "kitty(0.35)"}, da1}},
		{"WezTerm takes graphics but not placeholders", Graphics{}, []tea.Msg{tea.TerminalVersionMsg{Name: "WezTerm 20240203"}, gfxOK, da1}},
		{"Konsole, the same", Graphics{}, []tea.Msg{tea.TerminalVersionMsg{Name: "Konsole 23.08"}, gfxOK, da1}},
		{"kitty 0.21 has no placeholders", Graphics{}, []tea.Msg{tea.TerminalVersionMsg{Name: "kitty(0.21.2)"}, gfxOK, da1}},
		{"kitty 0.21 under the environment hint", Graphics{Hint: true}, []tea.Msg{tea.TerminalVersionMsg{Name: "kitty(0.21.2)"}, gfxOK, da1}},
		{"no name and no hint", Graphics{}, []tea.Msg{gfxOK, da1}},
		{"a graphics reply for some other image", Graphics{Hint: true}, []tea.Msg{
			uv.KittyGraphicsEvent{Options: kitty.Options{ID: 7}, Payload: []byte("OK")}, da1}},
		{"an error reply", Graphics{Hint: true}, []tea.Msg{
			uv.KittyGraphicsEvent{Options: kitty.Options{ID: render.KittyQueryID}, Payload: []byte("ENOTSUPPORTED:no")}, da1}},
	} {
		m, sent := feed(t, probing(t, c.g), append([]tea.Msg{size80x24}, c.msgs...)...)
		if m.Mode() != Halfblock || uploads(sent) != 0 || strings.ContainsRune(m.Frame(), kitty.Placeholder) {
			t.Errorf("%s: mode %v, %d uploads", c.name, m.Mode(), uploads(sent))
		}
	}
}

func TestProbeUsesTheEnvironmentHintWhenTheTerminalGivesNoName(t *testing.T) {
	m, _ := feed(t, probing(t, Graphics{Hint: true}), size80x24, gfxOK, da1)
	if m.Mode() != Kitty {
		t.Errorf("mode = %v, want kitty", m.Mode())
	}
	// The probe ends with the first DA1; a later reply, or a late graphics
	// answer, changes nothing.
	m, _ = feed(t, m, da1, gfxOK)
	if m.Mode() != Kitty {
		t.Error("left kitty")
	}
}

func TestInitAsksOnlyWhenItNeedsTo(t *testing.T) {
	// Probing: the name, the graphics query, the cell size, then DA1 last.
	got := strings.Join(raws(probing(t, Graphics{}).Init()), "")
	want := "\x1b[>q" + render.KittyQuery + "\x1b[16t" + "\x1b[c"
	if got != want {
		t.Errorf("probe sends %q, want %q", got, want)
	}
	// Forced kitty asks for the cell size only.
	forced := New("s", sprite(t, 4, 4), Kitty, render.BgChecker).WithGraphics(Graphics{})
	if got := strings.Join(raws(forced.Init()), ""); got != "\x1b[16t" {
		t.Errorf("forced kitty sends %q", got)
	}
	// Halfblock, ascii and the tmux default send nothing.
	for _, mode := range []Mode{Halfblock, ASCII} {
		if got := raws(New("s", sprite(t, 4, 4), mode, render.BgChecker).Init()); len(got) != 0 {
			t.Errorf("%v sends %q", mode, got)
		}
	}
}

func kittyModel(t *testing.T, g Graphics) Model {
	t.Helper()
	return New("s.pxo", sprite(t, 16, 16), Kitty, render.BgChecker).WithGraphics(g)
}

func TestKittyUploadsOnlyWhatChanged(t *testing.T) {
	m, sent := feed(t, kittyModel(t, Graphics{}), size80x24)
	if uploads(sent) != 1 {
		t.Fatalf("%d uploads for the first frame, want 1", uploads(sent))
	}
	// The same document again, a heartbeat, and keys that change nothing on
	// screen send nothing.
	m, sent = feed(t, m, DocMsg{Doc: m.d, At: time.Unix(10, 0)}, ageTick(time.Unix(11, 0)), keyMsg("f"), keyMsg("x"))
	if uploads(sent) != 0 {
		t.Errorf("%d uploads for nothing new, want 0", uploads(sent))
	}
	// Zoom, background and a new rev change the picture.
	for _, step := range []struct {
		name string
		msg  tea.Msg
	}{
		{"zoom", keyMsg("-")},
		{"background", keyMsg("b")},
	} {
		var s []string
		m, s = feed(t, m, step.msg)
		if uploads(s) != 1 {
			t.Errorf("%s: %d uploads, want 1", step.name, uploads(s))
		}
	}
	d := sprite(t, 16, 16)
	d.Rev = 1
	d.Cels[doc.CelKey{}].Pix[3] = 1
	var s []string
	if m, s = feed(t, m, DocMsg{Doc: d, At: time.Unix(12, 0)}); uploads(s) != 1 {
		t.Errorf("a changed document: %d uploads, want 1", uploads(s))
	}
	// A bigger window only moves the canvas: the image is the same, so the
	// terminal keeps it and the placeholders move to where it now goes.
	before := m.kf.Col
	m, s = feed(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	if uploads(s) != 0 || m.kf.Col <= before {
		t.Errorf("resize: %d uploads, canvas at column %d (was %d); want none and further right", uploads(s), m.kf.Col, before)
	}
	// Panning a canvas that is bigger than the window shows other pixels.
	for range 70 {
		m = press(t, m, "+")
	}
	m, s = feed(t, m, keyMsg("l"))
	if uploads(s) != 1 {
		t.Errorf("pan: %d uploads, want 1", uploads(s))
	}
}

func TestKittyUsesTheCellSizeTheTerminalReports(t *testing.T) {
	m, _ := feed(t, kittyModel(t, Graphics{}), size80x24)
	// 80x21 cells of the assumed 8x16 pixels: 640x336, so 16x16 fits at 21.
	if m.view.Zoom != 21 {
		t.Fatalf("zoom with the assumed cell = %d, want 21", m.view.Zoom)
	}
	m, sent := feed(t, m, uv.CellSizeEvent{Width: 10, Height: 20})
	// 800x420: zoom 26, a canvas of 416x416 pixels centered at x 192, which
	// the whole cells it touches (19 to 60 of 10 pixels) make 420x420.
	if m.view.Zoom != 26 || uploads(sent) != 1 || !strings.Contains(strings.Join(sent, ""), ",s=420,v=420,") {
		t.Errorf("zoom %d, %d uploads; want zoom 26 and an image of 420x420 pixels", m.view.Zoom, uploads(sent))
	}
	if !strings.Contains(strings.SplitN(m.Frame(), "\n", 2)[0], "zoom 26 px  kitty  checker") {
		t.Errorf("header %q", strings.SplitN(m.Frame(), "\n", 2)[0])
	}
	// A report of nothing is ignored.
	if m2, _ := feed(t, m, uv.CellSizeEvent{}); m2.view.Zoom != 26 {
		t.Error("an empty cell size changed the zoom")
	}
}

func TestKittyFrameShape(t *testing.T) {
	m, _ := feed(t, kittyModel(t, Graphics{}), size80x24)
	lines := strings.Split(m.Frame(), "\n")
	if len(lines) != 24 {
		t.Fatalf("%d lines, want 24", len(lines))
	}
	n := 0
	for _, l := range lines[1 : len(lines)-2] {
		n += strings.Count(l, string(kitty.Placeholder))
	}
	if want := m.kf.Cols * m.kf.Rows; n != want || n == 0 {
		t.Errorf("%d placeholder cells, want %d", n, want)
	}
	if !strings.Contains(m.Frame(), "\x1b[38;2;80;88;80m") {
		t.Error("the placeholders do not carry the image id in their color")
	}
	// Zoom steps by one in screen pixels, not through the even zooms of halfblock.
	if z := press(t, m, "-").view.Zoom; z != m.view.Zoom-1 {
		t.Errorf("zoom after - is %d, want %d", z, m.view.Zoom-1)
	}
}

func TestCleanupDeletesTheImageOnlyIfThereWasOne(t *testing.T) {
	fresh := kittyModel(t, Graphics{Tmux: true})
	if fresh.Cleanup() != "" {
		t.Error("cleanup before any upload")
	}
	m, _ := feed(t, fresh, size80x24)
	want := render.KittyDelete(render.KittyID, true)
	if got := m.Cleanup(); got != want || !strings.HasPrefix(got, "\x1bPtmux;") {
		t.Errorf("cleanup = %q, want %q", got, want)
	}
	if got := probing(t, Graphics{}).Cleanup(); got != "" {
		t.Errorf("a halfblock viewer cleans up %q", got)
	}
	// q quits, and with an image on screen it deletes it first.
	if _, cmd := m.Update(keyMsg("q")); cmd == nil {
		t.Error("q does nothing")
	}
}

func TestKittyInTmuxWrapsTheUpload(t *testing.T) {
	_, sent := feed(t, kittyModel(t, Graphics{Tmux: true}), size80x24)
	if len(sent) != 1 || !strings.HasPrefix(sent[0], "\x1bPtmux;\x1b\x1b_G") {
		t.Errorf("upload in tmux = %.40q", strings.Join(sent, ""))
	}
}
