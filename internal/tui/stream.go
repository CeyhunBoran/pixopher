package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// Stroke is what one call of a running command wrote to one cel, before
// the file is written: an op event of the server's stream.
type Stroke struct {
	Rev    int    // the rev its step becomes once the run is written
	Op     string // the canonical line
	Size   [2]int // the canvas the call drew on
	Layer  string // "" when the call wrote no pixel, such as a palette change
	Frame  int
	Pixels []StrokePixel
	Colors map[string]doc.RGBA // the color of each key in Pixels
}

// StrokePixel is one pixel a stroke wrote, by palette key.
type StrokePixel struct {
	X, Y int
	Key  string
}

// StrokesMsg carries the strokes that arrived since the last one, oldest
// first. The viewer paints them over the canvas until the next DocMsg,
// which shows the file as written: a run that fails or cancels out has its
// strokes taken back that way. A run can start before the read of the one
// before it lands; its strokes since the last SettleMsg that are newer than
// that read are painted again over it.
type StrokesMsg []Stroke

// SettleMsg says the strokes shown are over: the command was written, or
// failed and wrote nothing. The next DocMsg replaces them, and none of them
// is painted again. Until then a read
// of the same rev, such as a --poll tick during a paced run, keeps them.
type SettleMsg struct{}

// LinkMsg says whether the viewer follows the server's event stream.
type LinkMsg struct {
	Served bool
	// Stale is a server that answers for the document but can't be
	// streamed from, such as one of another build of pxo.
	Stale bool
}

// Stream is a second source of messages next to the file: it sends
// StrokesMsg, SettleMsg and LinkMsg, and calls kick for the follower to read the
// document again. It returns when ctx is done.
type Stream func(ctx context.Context, send func(tea.Msg), kick func())

// WithStream makes Run follow s as well as the file.
func (m Model) WithStream(s Stream) Model {
	m.stream = s
	return m
}

// paint shows strokes over the canvas. The first one after a read paints on
// a copy, so the document read from the file is never changed. A stroke
// for a canvas of another size, or a layer or frame the copy doesn't have
// yet, is left out: the read after the run shows it.
func (m *Model) paint(strokes StrokesMsg) {
	painted := false
	for _, s := range strokes {
		m.drawing = s.Op
		li := m.d.LayerIndex(s.Layer)
		if s.Layer == "" || li < 0 || s.Frame < 0 || s.Frame >= len(m.d.Frames) || s.Size != [2]int{m.d.W, m.d.H} {
			continue
		}
		if !m.live {
			m.d, m.live = m.d.Clone(), true
		}
		for _, p := range s.Pixels {
			i, ok := m.d.Palette.ByKey(p.Key)
			c, known := s.Colors[p.Key]
			switch {
			case !ok && !known:
				continue
			case !ok:
				// A key the run added: it is in the file only once the run
				// is written.
				m.d.Palette.Entries = append(m.d.Palette.Entries, doc.Entry{Key: p.Key, Color: c})
				i = doc.Index(len(m.d.Palette.Entries) - 1)
			case known && i != doc.Transparent:
				m.d.Palette.Entries[i].Color = c
			}
			m.d.SetPixel(li, s.Frame, p.X, p.Y, i)
		}
		painted = true
	}
	if painted {
		m.redraw()
	}
}

// repaint paints again, over a document just read, the strokes since the
// last settle that it does not have yet: those of a run that started
// before the read of the one before it landed. A read that kept the
// strokes on the canvas needs none.
func (m *Model) repaint() {
	if m.live {
		return
	}
	var keep StrokesMsg
	for _, s := range m.strokes {
		if s.Rev > m.d.Rev {
			keep = append(keep, s)
		}
	}
	m.strokes = keep
	m.paint(keep)
}

// Streams reports whether Run follows a server's event stream as well as
// the file.
func (m Model) Streams() bool { return m.stream != nil }
