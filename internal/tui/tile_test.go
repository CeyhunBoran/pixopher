package tui

import (
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/render"
)

// TestTileShowsTheRepeat: a tile document starts with its copies around it, in
// the directions it repeats, t switches them, and another document shows 3x3.
func TestTileShowsTheRepeat(t *testing.T) {
	copies := func(m Model) [2]int { x, y := m.view.Copies(); return [2]int{x, y} }
	for mode, want := range map[string][2]int{"x": {3, 1}, "y": {1, 3}, "xy": {3, 3}} {
		d := sprite(t, 8, 8)
		d.Meta.Tile = mode
		m := resize(t, New("t.pxo", d, ASCII, render.BgDark), 100, 60)
		if copies(m) != want {
			t.Errorf("tile %s shows %v copies, want %v", mode, copies(m), want)
		}
		if !strings.Contains(m.help(), "t tile") || !strings.Contains(m.header(), "tiled") {
			t.Errorf("header %q and help %q don't say so", m.header(), m.help())
		}
		if m = press(t, m, "t"); copies(m) != [2]int{1, 1} {
			t.Errorf("t left %v copies", copies(m))
		}
	}
	m := resize(t, New("s.pxo", sprite(t, 8, 8), ASCII, render.BgDark), 100, 60)
	if copies(m) != [2]int{1, 1} {
		t.Error("a sprite starts repeated")
	}
	if m = press(t, m, "t"); copies(m) != [2]int{3, 3} {
		t.Error("t doesn't repeat a sprite")
	}
}

// TestTileRowsRepeat: every copy shows the same pixels, right next to each other.
func TestTileRowsRepeat(t *testing.T) {
	d := sprite(t, 8, 8)
	d.Meta.Tile = "x"
	m := New("t.pxo", d, ASCII, render.BgDark)
	m = resize(t, m, 24, 8+ChromeRows)
	rows := render.ASCII(m.d, m.pix, m.view, nil, 24, 8)
	for y, r := range rows {
		if len(r) != 24 || r[:8] != r[8:16] || r[:8] != r[16:] {
			t.Errorf("row %d is %q", y, r)
		}
	}
}

// TestTileKeepsThePlace: with a zoom of the user's, t keeps what is on screen.
func TestTileKeepsThePlace(t *testing.T) {
	m := resize(t, New("s.pxo", sprite(t, 64, 64), ASCII, render.BgDark), 20, 20+ChromeRows)
	m = press(t, m, "+", "l", "l", "j")
	x, y := m.view.X, m.view.Y
	m = press(t, m, "t")
	if m.view.X != 64+x || m.view.Y != 64+y {
		t.Errorf("at %d,%d after t, was %d,%d", m.view.X, m.view.Y, x, y)
	}
	if m = press(t, m, "t"); m.view.X != x || m.view.Y != y {
		t.Errorf("at %d,%d after t twice, was %d,%d", m.view.X, m.view.Y, x, y)
	}
}
