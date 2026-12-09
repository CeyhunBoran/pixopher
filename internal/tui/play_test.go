package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/render"
)

// anim is a 4x4 document with layers body and glow and four frames, each
// with a different pixel of body lit.
func anim(t *testing.T) *doc.Doc {
	t.Helper()
	d := sprite(t, 4, 4)
	d.Layers = append(d.Layers, doc.NewLayer("glow"))
	d.Frames = append(d.Frames, doc.Frame{DurationMS: 40}, doc.Frame{DurationMS: 60}, doc.Frame{DurationMS: 80})
	d.Frames[0].DurationMS = 20
	for f := range 4 {
		pix := make([]doc.Index, 16)
		pix[f] = 1
		d.Cels[doc.CelKey{Layer: 0, Frame: f}] = &doc.Cel{Pix: pix}
	}
	glow := make([]doc.Index, 16)
	glow[15] = 1
	d.Cels[doc.CelKey{Layer: 1, Frame: 0}] = &doc.Cel{Pix: glow}
	return d
}

func TestPlayOrder(t *testing.T) {
	d := anim(t)
	d.Tags = []doc.Tag{
		{Name: "up", From: 0, To: 1, Direction: doc.DirForward},
		{Name: "back", From: 2, To: 3, Direction: doc.DirReverse},
	}
	tests := []struct {
		frame int
		tags  []doc.Tag
		want  []int
		pos   int
	}{
		{1, nil, []int{0, 1, 2, 3}, 1},
		{1, d.Tags, []int{0, 1}, 1},
		{2, d.Tags, []int{3, 2}, 1},
		{1, []doc.Tag{{Name: "p", From: 0, To: 3, Direction: doc.DirPingpong}}, []int{0, 1, 2, 3, 2, 1}, 1},
		{3, []doc.Tag{{Name: "p", From: 0, To: 3, Direction: doc.DirPingpong}}, []int{0, 1, 2, 3, 2, 1}, 3},
		{2, []doc.Tag{{Name: "one", From: 2, To: 2, Direction: doc.DirPingpong}}, []int{2}, 0},
	}
	for _, tt := range tests {
		d.Tags = tt.tags
		got, pos := playOrder(d, tt.frame)
		if !slices.Equal(got, tt.want) || pos != tt.pos {
			t.Errorf("frame %d tags %v: %v at %d, want %v at %d", tt.frame, tt.tags, got, pos, tt.want, tt.pos)
		}
	}
}

func TestPlaybackStepsThroughTheFrames(t *testing.T) {
	m := resize(t, New("a.pxo", anim(t), Halfblock, render.BgDark), 20, 12)
	if m.playing {
		t.Fatal("playing at the start")
	}
	next, cmd := m.Update(keyMsg(" "))
	m = next.(Model)
	if !m.playing || cmd == nil || !strings.Contains(m.header(), "playing 0/3") {
		t.Fatalf("space did not start playback: %v %q", m.playing, m.header())
	}
	var shown []int
	for range 5 {
		shown = append(shown, m.frame)
		next, _ := m.Update(playTick{m.playGen})
		m = next.(Model)
	}
	if want := []int{0, 1, 2, 3, 0}; !slices.Equal(shown, want) {
		t.Errorf("frames shown %v, want %v", shown, want)
	}
	// A tick of an older run does nothing.
	pos := m.pos
	next, _ = m.Update(playTick{m.playGen - 1})
	if m = next.(Model); m.pos != pos {
		t.Error("a stale tick moved playback")
	}
	// Pausing goes back to the active frame.
	m = press(t, m, " ")
	if m.playing || m.frame != 0 || strings.Contains(m.header(), "playing") {
		t.Errorf("after pausing: playing %v, frame %d", m.playing, m.frame)
	}
}

func TestPlaybackNeedsFrames(t *testing.T) {
	m := resize(t, New("a.pxo", sprite(t, 4, 4), Halfblock, render.BgDark), 20, 12)
	if m = press(t, m, " "); m.playing {
		t.Error("a one-frame document is playing")
	}
}

func TestPlaybackStopsWhenFramesGoAway(t *testing.T) {
	m := resize(t, New("a.pxo", anim(t), Halfblock, render.BgDark), 20, 12)
	m = press(t, m, " ")
	d := anim(t)
	d.Frames = d.Frames[:2]
	next, _ := m.Update(DocMsg{Doc: d})
	if m = next.(Model); m.playing {
		t.Error("still playing frames the document no longer has")
	}
}

func TestSoloCyclesTheLayers(t *testing.T) {
	m := resize(t, New("a.pxo", anim(t), Halfblock, render.BgDark), 20, 12)
	var seen []string
	for range 4 {
		m = press(t, m, "L")
		seen = append(seen, m.solo)
	}
	if want := []string{"main", "glow", "", "main"}; !slices.Equal(seen, want) {
		t.Errorf("solo went %q, want %q", seen, want)
	}
	if !strings.Contains(m.header(), "solo main") {
		t.Errorf("header %q has no solo", m.header())
	}
}

func TestSoloShowsOnlyThatLayerEvenWhenHidden(t *testing.T) {
	d := anim(t)
	d.Layers[1].Visible = false
	m := resize(t, New("a.pxo", d, Halfblock, render.BgDark), 20, 12)
	if m.img.NRGBAAt(3, 3).A != 0 {
		t.Fatal("the hidden layer is drawn")
	}
	m = press(t, m, "L", "L")
	if m.solo != "glow" || m.img.NRGBAAt(3, 3).A == 0 || m.img.NRGBAAt(0, 0).A != 0 {
		t.Errorf("solo %q: glow pixel %v, body pixel %v", m.solo, m.img.NRGBAAt(3, 3), m.img.NRGBAAt(0, 0))
	}
}

func TestSettingsComeFromTheDocumentUntilItChanges(t *testing.T) {
	d := anim(t)
	d.Meta.SoloLayer, d.Meta.OnionBefore, d.Meta.OnionAfter = "glow", 1, 2
	m := resize(t, New("a.pxo", d, Halfblock, render.BgDark), 20, 12)
	if m.solo != "glow" || m.onionB != 1 || m.onionA != 2 {
		t.Fatalf("start: %q %d %d", m.solo, m.onionB, m.onionA)
	}
	m = press(t, m, "o")
	if m.onionB+m.onionA != 0 {
		t.Error("o did not turn the onion skin off")
	}
	m = press(t, m, "o")
	if m.onionB != 1 || m.onionA != 2 {
		t.Errorf("o back on gave %d %d, want the document's 1 2", m.onionB, m.onionA)
	}
	// The same document again keeps what the user chose.
	m = press(t, m, "L")
	next, _ := m.Update(DocMsg{Doc: d})
	if m = next.(Model); m.solo != "" {
		t.Errorf("a re-read of the same settings reset solo to %q", m.solo)
	}
	// Someone changing the setting wins.
	d2 := anim(t)
	d2.Meta.SoloLayer = "main"
	next, _ = m.Update(DocMsg{Doc: d2})
	if m = next.(Model); m.solo != "main" || m.onionB+m.onionA != 0 {
		t.Errorf("after a new setting: solo %q onion %d/%d", m.solo, m.onionB, m.onionA)
	}
}

func TestOnionIsLeftOutWhilePlaying(t *testing.T) {
	m := resize(t, New("a.pxo", anim(t), Halfblock, render.BgDark), 20, 12)
	m = press(t, m, "o") // 1/1 on frame 0: frame 1 is ghosted
	if !strings.Contains(m.header(), "onion 1/1") || m.img.NRGBAAt(1, 0).A == 0 {
		t.Fatalf("no ghost of the next frame: %q", m.header())
	}
	m = press(t, m, " ")
	if m.img.NRGBAAt(1, 0).A != 0 {
		t.Error("a ghost while playing")
	}
}

func TestHelpMentionsTheNewKeys(t *testing.T) {
	m := resize(t, New("a.pxo", anim(t), Halfblock, render.BgDark), 120, 12)
	if h := m.help(); !strings.Contains(h, "space play") || !strings.Contains(h, "L solo") {
		t.Errorf("help %q", h)
	}
	m = resize(t, New("a.pxo", sprite(t, 4, 4), Halfblock, render.BgDark), 120, 12)
	if h := m.help(); strings.Contains(h, "play") || strings.Contains(h, "solo") {
		t.Errorf("help of a one-frame, one-layer document %q", h)
	}
}
