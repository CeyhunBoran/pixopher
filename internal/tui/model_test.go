package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/render"
)

// sprite is a w x h document with a diagonal of one opaque color on a
// transparent canvas.
func sprite(t *testing.T, w, h int) *doc.Doc {
	t.Helper()
	d, err := doc.New(w, h)
	if err != nil {
		t.Fatal(err)
	}
	d.Palette.Entries = append(d.Palette.Entries,
		doc.Entry{Key: "a", Name: "red", Color: doc.RGBA{R: 200, G: 40, B: 40, A: 255}})
	pix := make([]doc.Index, w*h)
	for i := range min(w, h) {
		pix[i*w+i] = 1
	}
	d.Cels[doc.CelKey{}] = &doc.Cel{Pix: pix}
	return d
}

func press(t *testing.T, m Model, keys ...string) Model {
	t.Helper()
	for _, k := range keys {
		next, _ := m.Update(keyMsg(k))
		m = next.(Model)
	}
	return m
}

func keyMsg(k string) tea.KeyPressMsg {
	switch k {
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	}
	r := []rune(k)[0]
	return tea.KeyPressMsg{Code: r, Text: k}
}

func resize(t *testing.T, m Model, w, h int) Model {
	t.Helper()
	next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return next.(Model)
}

func TestAutoFitFollowsTheWindow(t *testing.T) {
	m := New("s.pxo", sprite(t, 16, 16), Halfblock, render.BgChecker)
	if m.Frame() != "" {
		t.Error("a frame before the window size is known")
	}
	// 80x27: the canvas gets 24 rows = 48 units; 16x16 fits at zoom 3, which
	// halfblock rounds down to 2 so pixel edges stay on cell edges.
	m = resize(t, m, 80, 27)
	if m.view.Zoom != 2 {
		t.Errorf("zoom after the first size = %d, want 2", m.view.Zoom)
	}
	m = resize(t, m, 200, 43) // 80 rows of units: zoom 5, rounded to 4
	if m.view.Zoom != 4 {
		t.Errorf("zoom after growing = %d, want 4", m.view.Zoom)
	}
	// A manual zoom stops following the window, and f follows it again.
	m = press(t, m, "+")
	m = resize(t, m, 80, 27)
	if m.view.Zoom != 6 {
		t.Errorf("manual zoom after a resize = %d, want 6", m.view.Zoom)
	}
	m = press(t, m, "f")
	if m.view.Zoom != 2 {
		t.Errorf("zoom after f = %d, want 2", m.view.Zoom)
	}
}

func TestZoomKeysAndLimits(t *testing.T) {
	m := resize(t, New("s", sprite(t, 16, 16), Halfblock, render.BgChecker), 80, 27)
	// Halfblock zooms in steps of 2 above 1, so edges stay on cell edges.
	m = press(t, m, "+", "+", "=")
	if m.view.Zoom != 8 {
		t.Errorf("zoom = %d, want 8", m.view.Zoom)
	}
	m = press(t, m, "-", "-", "-", "-", "-", "-", "-", "_")
	if m.view.Zoom != 1 {
		t.Errorf("zoom floor = %d, want 1", m.view.Zoom)
	}
	for range render.MaxZoom + 5 {
		m = press(t, m, "+")
	}
	if m.view.Zoom != render.MaxZoom {
		t.Errorf("zoom cap = %d, want %d", m.view.Zoom, render.MaxZoom)
	}
}

func TestPanKeysMoveAndClamp(t *testing.T) {
	// 100x100 on 40 columns x 12 rows (24 units): zoom 1 and a viewport.
	m := resize(t, New("s", sprite(t, 100, 100), Halfblock, render.BgChecker), 40, 15)
	if m.view.Zoom != 1 || m.view.X != 0 || m.view.Y != 0 {
		t.Fatalf("start view = %+v", m.view)
	}
	m = press(t, m, "right", "l")
	if m.view.X != 10 { // a step is an eighth of the 40 columns: 5
		t.Errorf("X after two steps right = %d, want 10", m.view.X)
	}
	m = press(t, m, "down", "j", "j")
	if m.view.Y != 9 { // an eighth of 24 units: 3
		t.Errorf("Y after three steps down = %d, want 9", m.view.Y)
	}
	m = press(t, m, "h", "left", "k", "up", "up", "up", "up")
	if m.view.X != 0 || m.view.Y != 0 {
		t.Errorf("view after panning back = %+v, want the corner", m.view)
	}
	for range 100 {
		m = press(t, m, "l", "j")
	}
	if m.view.X != 60 || m.view.Y != 76 { // 100-40 and 100-24
		t.Errorf("view at the far corner = %+v, want X 60 Y 76", m.view)
	}
}

func TestPanDoesNothingWhenTheCanvasFits(t *testing.T) {
	m := resize(t, New("s", sprite(t, 8, 8), Halfblock, render.BgChecker), 80, 27)
	before := m.view
	m = press(t, m, "l", "j", "right", "down")
	if m.view != before {
		t.Errorf("view moved from %+v to %+v", before, m.view)
	}
}

func TestBackgroundToggleAndQuit(t *testing.T) {
	m := resize(t, New("s", sprite(t, 8, 8), Halfblock, render.BgChecker), 80, 27)
	m = press(t, m, "b")
	if m.bg != render.BgDark || !strings.Contains(m.header(), "dark") {
		t.Errorf("after b: bg %v, header %q", m.bg, m.header())
	}
	for _, k := range []string{"q", "esc", "ctrl+c"} {
		_, cmd := m.Update(keyMsg(k))
		if cmd == nil {
			t.Fatalf("%s did not quit", k)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%s gave %T, not a quit", k, cmd())
		}
	}
	if _, cmd := m.Update(keyMsg("x")); cmd != nil {
		t.Error("an unbound key did something")
	}
}

func TestDocMsgReplacesTheDocument(t *testing.T) {
	m := resize(t, New("s", sprite(t, 8, 8), Halfblock, render.BgChecker), 80, 27)
	big := sprite(t, 100, 100)
	big.Rev = 7
	next, _ := m.Update(DocMsg{Doc: big})
	m = next.(Model)
	if m.view.Zoom != 1 || !strings.Contains(m.header(), "100x100  rev 7") {
		t.Errorf("zoom %d, header %q", m.view.Zoom, m.header())
	}
	// A manual view on a document that shrinks is clamped back inside it.
	m = press(t, m, "+")
	m = press(t, m, "l", "l", "l", "j", "j", "j")
	small := sprite(t, 20, 20)
	next, _ = m.Update(DocMsg{Doc: small})
	m = next.(Model)
	if m.view.X > 20 || m.view.Y > 20 {
		t.Errorf("view %+v is outside a 20x20 canvas", m.view)
	}
}

func TestHeaderShowsThePositionOnlyWhenPanning(t *testing.T) {
	m := resize(t, New("hero.pxo", sprite(t, 16, 16), Halfblock, render.BgChecker), 80, 27)
	if got := m.header(); got != "hero.pxo  16x16  rev 0  zoom 2 half-cells  checker" {
		t.Errorf("fit header = %q", got)
	}
	m = resize(t, New("hero.pxo", sprite(t, 100, 100), ASCII, render.BgChecker), 80, 27)
	if got := m.header(); got != "hero.pxo  100x100  rev 0  zoom 1 key  at 0,0  ascii" {
		t.Errorf("panning header = %q", got)
	}
}

func TestFrameFitsTheWindow(t *testing.T) {
	for _, mode := range []Mode{Halfblock, ASCII} {
		for _, size := range [][2]int{{80, 24}, {20, 6}, {5, 3}, {1, 1}, {200, 60}} {
			m := resize(t, New("a-rather-long-document-name.pxo", sprite(t, 33, 17), mode, render.BgChecker), size[0], size[1])
			lines := strings.Split(m.Frame(), "\n")
			if len(lines) > max(size[1], ChromeRows+1) {
				t.Errorf("%v %v: %d lines", mode, size, len(lines))
			}
			if len([]rune(lines[0])) > size[0] {
				t.Errorf("%v %v: header %q is wider than the window", mode, size, lines[0])
			}
		}
	}
}

func TestFrameGolden(t *testing.T) {
	var b strings.Builder
	for _, c := range []struct {
		name string
		m    Model
		w, h int
	}{
		{"halfblock 12x7 in 40x10", New("s.pxo", sprite(t, 12, 7), Halfblock, render.BgChecker), 40, 10},
		{"ascii 12x7 in 40x10", New("s.pxo", sprite(t, 12, 7), ASCII, render.BgChecker), 40, 10},
		{"ascii 30x30 panned in 20x7", New("s.pxo", sprite(t, 30, 30), ASCII, render.BgChecker), 20, 7},
	} {
		m := resize(t, c.m, c.w, c.h)
		if strings.HasPrefix(c.name, "ascii 30") {
			m = press(t, m, "l", "l", "j", "j")
		}
		b.WriteString("# " + c.name + "\n" + strings.ReplaceAll(m.Frame(), "\x1b", `\e`) + "\n\n")
	}
	golden.Check(t, "testdata/frame.golden", []byte(b.String()))
}

func TestAsciiHasNoBackground(t *testing.T) {
	m := resize(t, New("s", sprite(t, 8, 8), ASCII, render.BgChecker), 80, 27)
	m = press(t, m, "b")
	if m.bg != render.BgChecker {
		t.Errorf("b changed the background to %v in ascii", m.bg)
	}
	if strings.Contains(m.Frame(), "background") {
		t.Error("the ascii help offers a background key")
	}
}

// The header names the zoom in the unit the mode counts it in.
func TestZoomLabel(t *testing.T) {
	for _, c := range []struct {
		mode Mode
		zoom int
		want string
	}{
		{Kitty, 1, "zoom 1 px"}, {Kitty, 17, "zoom 17 px"},
		{Halfblock, 1, "zoom 1 half-cell"}, {Halfblock, 4, "zoom 4 half-cells"},
		{ASCII, 1, "zoom 1 key"}, {ASCII, 2, "zoom 2 keys"},
	} {
		m := Model{mode: c.mode}
		m.view.Zoom = c.zoom
		if got := m.zoomLabel(); got != c.want {
			t.Errorf("%v at %d: %q, want %q", c.mode, c.zoom, got, c.want)
		}
	}
}
