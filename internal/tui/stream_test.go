package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/golden"
)

var (
	ink  = doc.RGBA{R: 0x1a, G: 0x1c, B: 0x2c, A: 255}
	cork = doc.RGBA{R: 0xa0, G: 0x67, B: 0x3c, A: 255}
)

// stroke is an op event of the 8x8 document of newDoc on its main layer.
func stroke(op string, colors map[string]doc.RGBA, px ...StrokePixel) Stroke {
	return Stroke{Op: op, Size: [2]int{8, 8}, Layer: "main", Pixels: px, Colors: colors}
}

func TestStrokesPaintOverTheCanvasGolden(t *testing.T) {
	var b strings.Builder
	for _, mode := range []Mode{Halfblock, ASCII} {
		path := newDoc(t)
		m := viewer(t, path, mode)
		m, _ = send(m, tea.WindowSizeMsg{Width: 36, Height: 12})
		m, _ = send(m, LinkMsg{Served: true})
		m, _ = send(m, StrokesMsg{
			stroke("rect 0,0,3,1 ink", map[string]doc.RGBA{"o": ink}, StrokePixel{0, 0, "o"}, StrokePixel{1, 0, "o"}, StrokePixel{2, 0, "o"}),
			// A key the run added, which the file does not have yet.
			stroke("px 1,2 cork", map[string]doc.RGBA{"c": cork}, StrokePixel{1, 2, "c"}),
		})
		b.WriteString("# " + mode.String() + ", two strokes\n" + strings.ReplaceAll(m.Frame(), "\x1b", `\e`) + "\n\n")
	}
	golden.Check(t, "testdata/strokes.golden", []byte(b.String()))
}

func TestStrokesLeaveTheDocumentReadAlone(t *testing.T) {
	path := newDoc(t)
	m := viewer(t, path, ASCII)
	read := m.d
	m, _ = send(m, StrokesMsg{stroke("px 1,1 ink", map[string]doc.RGBA{"o": ink}, StrokePixel{1, 1, "o"})})
	if read.Pixel(0, 0, 1, 1) != doc.Transparent {
		t.Error("a stroke changed the document as read")
	}
	if m.d.Pixel(0, 0, 1, 1) == doc.Transparent || !m.live {
		t.Error("the stroke is not on the canvas")
	}
	if got := bar(m); got != "drawing ▸ px 1,1 ink" {
		t.Errorf("caption bar = %q", got)
	}
}

// A read of the same rev in the middle of a run, as a poll tick makes,
// keeps the strokes; once the run settles the next read takes them back.
func TestStrokesStayUntilTheRunSettles(t *testing.T) {
	path := newDoc(t)
	m := viewer(t, path, ASCII)
	s := stroke("px 1,1 ink", map[string]doc.RGBA{"o": ink}, StrokePixel{1, 1, "o"})
	s.Rev = 1 // newer than the read, so only the settle keeps it off
	m, _ = send(m, StrokesMsg{s})
	m, _ = send(m, msgAt(t, path, t0))
	if !m.live || m.d.Pixel(0, 0, 1, 1) == doc.Transparent {
		t.Fatal("a read in the middle of the run took the stroke away")
	}
	// The run failed: nothing was written, and the read shows the file.
	m, _ = send(m, SettleMsg{})
	m, _ = send(m, msgAt(t, path, t0))
	if m.live || m.d.Pixel(0, 0, 1, 1) != doc.Transparent || bar(m) != "" {
		t.Errorf("the strokes of a failed run stayed: live %v, caption %q", m.live, bar(m))
	}
}

// A run that starts as soon as the one before it is written can send its
// first strokes before the viewer reads that write. The read must not take
// them away: they are painted again over it, until their own run settles.
func TestTheNextRunsStrokesOutliveTheReadOfTheLast(t *testing.T) {
	path := newDoc(t)
	m := viewer(t, path, ASCII)
	first := stroke("px 0,0 ink", map[string]doc.RGBA{"o": ink}, StrokePixel{0, 0, "o"})
	first.Rev = 1
	m, _ = send(m, StrokesMsg{first})
	draw(t, path, "--- first\npx 0,0 o")
	m, _ = send(m, SettleMsg{})
	next := stroke("px 1,1 ink", map[string]doc.RGBA{"o": ink}, StrokePixel{1, 1, "o"})
	next.Rev = 2
	m, _ = send(m, StrokesMsg{next})
	m, _ = send(m, msgAt(t, path, t0)) // the read of rev 1 lands late
	if m.d.Rev != 1 || m.d.Pixel(0, 0, 0, 0) == doc.Transparent {
		t.Fatalf("the read of rev 1 did not show: rev %d", m.d.Rev)
	}
	if !m.live || m.d.Pixel(0, 0, 1, 1) == doc.Transparent {
		t.Fatal("the read took away the next run's stroke")
	}
	if got := bar(m); got != "drawing ▸ px 1,1 ink" {
		t.Errorf("caption bar = %q", got)
	}
	// A read of the next run's own write ends its strokes.
	draw(t, path, "--- next\npx 1,1 o")
	m, _ = send(m, SettleMsg{})
	m, _ = send(m, msgAt(t, path, t0))
	if m.live || m.d.Rev != 2 || len(m.strokes) != 0 {
		t.Errorf("live %v at rev %d with %d strokes kept", m.live, m.d.Rev, len(m.strokes))
	}
	// A read that lands before its run's settle drops the strokes it has.
	late := stroke("px 2,2 ink", map[string]doc.RGBA{"o": ink}, StrokePixel{2, 2, "o"})
	late.Rev = 3
	m, _ = send(m, StrokesMsg{late})
	draw(t, path, "--- late\npx 2,2 o")
	m, _ = send(m, msgAt(t, path, t0))
	if m.live || m.d.Rev != 3 || bar(m) == "drawing ▸ px 2,2 ink" {
		t.Errorf("a written stroke was painted again: live %v at rev %d, caption %q", m.live, m.d.Rev, bar(m))
	}
}

func TestTheWrittenRunReplacesItsStrokes(t *testing.T) {
	path := newDoc(t)
	m := viewer(t, path, ASCII)
	m, _ = send(m, StrokesMsg{stroke("rect 1,1,2,1 ink", map[string]doc.RGBA{"o": ink}, StrokePixel{1, 1, "o"}, StrokePixel{2, 1, "o"})})
	draw(t, path, "--- a line\nrect 1,1 2,1 o")
	// A newer rev replaces the strokes even before the run settles.
	m, cmd := send(m, msgAt(t, path, t0))
	if m.live || m.d.Rev != 1 {
		t.Fatalf("live %v at rev %d", m.live, m.d.Rev)
	}
	if m.flash == nil || cmd == nil {
		t.Error("the written step did not flash")
	}
	if got := bar(m); !strings.HasPrefix(got, `agent ▸ "a line"`) {
		t.Errorf("caption bar = %q", got)
	}
}

// A stroke the copy can't place is left for the read after the run.
func TestStrokesThatDoNotFitAreLeftOut(t *testing.T) {
	path := newDoc(t)
	colors := map[string]doc.RGBA{"o": ink}
	for name, s := range map[string]Stroke{
		"another size":   {Op: "canvas", Size: [2]int{16, 16}, Layer: "main", Pixels: []StrokePixel{{1, 1, "o"}}, Colors: colors},
		"a new layer":    {Op: "px", Size: [2]int{8, 8}, Layer: "shine", Pixels: []StrokePixel{{1, 1, "o"}}, Colors: colors},
		"a new frame":    {Op: "px", Size: [2]int{8, 8}, Layer: "main", Frame: 1, Pixels: []StrokePixel{{1, 1, "o"}}, Colors: colors},
		"no pixel":       {Op: "palette add k #ffcc99 skin", Size: [2]int{8, 8}},
		"an unknown key": {Op: "px", Size: [2]int{8, 8}, Layer: "main", Pixels: []StrokePixel{{1, 1, "z"}}},
	} {
		t.Run(name, func(t *testing.T) {
			m := viewer(t, path, ASCII)
			before := m.Frame()
			m, _ = send(m, StrokesMsg{s})
			if m.d.Pixel(0, 0, 1, 1) != doc.Transparent {
				t.Error("the stroke was painted")
			}
			if got := bar(m); got != "drawing ▸ "+s.Op {
				t.Errorf("caption bar = %q", got)
			}
			// Only the caption bar, the row before the key help, may differ.
			got, want := strings.Split(m.Frame(), "\n"), strings.Split(before, "\n")
			for i := range got[:len(got)-2] {
				if got[i] != want[i] {
					t.Errorf("row %d changed:\n%s\n%s", i, want[i], got[i])
				}
			}
		})
	}
}

func TestTheHeaderSaysWhetherTheViewerIsServed(t *testing.T) {
	path := newDoc(t)
	m := viewer(t, path, ASCII)
	for _, c := range []struct {
		link LinkMsg
		want string
		not  []string
	}{
		{LinkMsg{Served: true}, "served", nil},
		{LinkMsg{Stale: true}, "restart serve to stream", []string{"served"}},
		{LinkMsg{}, "", []string{"served", "restart"}},
	} {
		m, _ = send(m, c.link)
		h := m.header()
		if !strings.Contains(h, c.want) {
			t.Errorf("%+v: header %q, want %q", c.link, h, c.want)
		}
		for _, n := range c.not {
			if strings.Contains(h, n) {
				t.Errorf("%+v: header %q has %q", c.link, h, n)
			}
		}
	}
}

func TestKickReadsAgain(t *testing.T) {
	path := newDoc(t)
	f, err := Follow(path, engine.Direct{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	msgs := make(chan tea.Msg, 10)
	go f.Run(ctx, func(m tea.Msg) { msgs <- m })
	<-msgs // the first read
	f.Kick()
	f.Kick() // a second kick before the read costs nothing more
	select {
	case msg := <-msgs:
		if _, ok := msg.(DocMsg); !ok {
			t.Fatalf("got %T", msg)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a kick read nothing")
	}
	select {
	case msg := <-msgs:
		t.Fatalf("two kicks read twice: %T", msg)
	case <-time.After(100 * time.Millisecond):
	}
}
