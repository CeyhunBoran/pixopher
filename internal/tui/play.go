package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// playTick fires when the frame being played has been shown for its
// duration. gen says which run of playback it belongs to, so the tick of a
// run that was paused and started again is ignored.
type playTick struct{ gen int }

// playOrder is the frames playback goes through, and where frame is in
// them (D109). Inside a tag it plays that tag in its direction (the first
// tag that holds the frame): forward, reverse, or pingpong, which goes up
// and back without showing the end frames twice. Outside any tag it plays
// every frame forward.
func playOrder(d *doc.Doc, frame int) (seq []int, pos int) {
	from, to, dir := 0, len(d.Frames)-1, doc.DirForward
	for _, t := range d.Tags {
		if t.From <= frame && frame <= t.To {
			from, to, dir = t.From, t.To, t.Direction
			break
		}
	}
	switch dir {
	case doc.DirReverse:
		for f := to; f >= from; f-- {
			seq = append(seq, f)
		}
	case doc.DirPingpong:
		for f := from; f <= to; f++ {
			seq = append(seq, f)
		}
		for f := to - 1; f > from; f-- {
			seq = append(seq, f)
		}
	default:
		for f := from; f <= to; f++ {
			seq = append(seq, f)
		}
	}
	for i, f := range seq {
		if f == frame {
			return seq, i
		}
	}
	return seq, 0
}

// tickPlay waits for the duration of frame f.
func tickPlay(d *doc.Doc, f, gen int) tea.Cmd {
	ms := 100
	if f >= 0 && f < len(d.Frames) {
		ms = d.Frames[f].DurationMS
	}
	return tea.Tick(time.Duration(ms)*time.Millisecond, func(time.Time) tea.Msg { return playTick{gen} })
}

// togglePlay starts playback from the active frame, or stops it and goes
// back to showing the active frame. A document with one frame has nothing
// to play.
func (m *Model) togglePlay() tea.Cmd {
	if m.playing {
		m.playing = false
		m.redraw()
		return nil
	}
	if len(m.d.Frames) < 2 {
		return nil
	}
	_, active := m.target()
	m.seq, m.pos = playOrder(m.d, active)
	m.playing = true
	m.playGen++
	m.redraw()
	return tickPlay(m.d, m.seq[m.pos], m.playGen)
}

// advance steps playback to the next frame of the sequence.
func (m *Model) advance(msg playTick) tea.Cmd {
	if !m.playing || msg.gen != m.playGen {
		return nil
	}
	m.pos = (m.pos + 1) % len(m.seq)
	m.redraw()
	return tickPlay(m.d, m.seq[m.pos], m.playGen)
}

// cycleSolo shows the layers alone, one after the other: none, the bottom
// layer, ..., the top one, none. It changes this viewer only; `layer solo`
// is what everyone sees (D109).
func (m *Model) cycleSolo() {
	next := 0
	if i := m.d.LayerIndex(m.solo); m.solo != "" && i >= 0 {
		next = i + 2 // the one above, counting "none" as 0
	} else {
		next = 1
	}
	if next > len(m.d.Layers) {
		m.solo = ""
	} else {
		m.solo = m.d.Layers[next-1].Name
	}
	m.redraw()
}

// toggleOnion turns this viewer's onion skin off, or on with the document's
// setting or one frame each side.
func (m *Model) toggleOnion() {
	switch {
	case m.onionB+m.onionA > 0:
		m.onionB, m.onionA = 0, 0
	case m.d.Meta.OnionBefore+m.d.Meta.OnionAfter > 0:
		m.onionB, m.onionA = m.d.Meta.OnionBefore, m.d.Meta.OnionAfter
	default:
		m.onionB, m.onionA = 1, 1
	}
	m.redraw()
}
