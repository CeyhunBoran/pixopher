package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeyhunBoran/pixopher/internal/pxofile"
	"github.com/CeyhunBoran/pixopher/internal/render"
)

// caption is what the bar under the canvas says about the newest step of
// the history log.
type caption struct {
	rev    int       // rev of the entry it describes; 0 when there is none
	author string    // who drew it
	steps  int       // how many steps its run has; the newest is the last of them
	text   string    // its message, or what it did
	px     int       // pixels it changed
	at     time.Time // the entry's time; zero when it can't be read
}

// arrive takes in a revision of the document: it shows it, flashes the
// pixels of steps the viewer has not shown yet, and updates the caption.
// The returned command ends the flash.
func (m *Model) arrive(msg DocMsg) tea.Cmd {
	if !msg.At.IsZero() {
		m.now = msg.At
	}
	m.err, m.logErr = "", msg.LogErr
	if (m.live || m.drawing != "") && !m.settled && msg.Doc.Rev == m.d.Rev {
		return nil // a read in the middle of a run: its strokes stay
	}
	m.live, m.drawing, m.settled = false, "", false
	if m.flash != nil && (m.d.W != msg.Doc.W || m.d.H != msg.Doc.H) {
		m.flash = nil
	}
	m.setDoc(msg.Doc)
	if msg.Doc.Rev < m.shownRev {
		// A rollback or a new document: there is nothing new to flash,
		// and a caption of a rev that is gone would be wrong.
		m.shownRev, m.flash = msg.Doc.Rev, nil
		if m.caption.rev > msg.Doc.Rev {
			m.caption = caption{}
		}
	}
	n := len(msg.Log)
	if n == 0 {
		return nil
	}
	newest := msg.Log[n-1]
	if newest.Rev != m.caption.rev {
		m.caption = captionOf(msg.Log)
	}
	if newest.Rev <= m.shownRev {
		return nil
	}
	// One document write can carry several steps (a `run` with step
	// markers), so flash everything since the last rev shown, not just the
	// newest entry.
	frame := m.frame
	fl := render.NewFlash(msg.Doc.W, msg.Doc.H)
	room := msg.Doc.W * msg.Doc.H * len(msg.Doc.Layers) * len(msg.Doc.Frames)
	for _, e := range msg.Log {
		if e.Rev <= m.shownRev {
			continue
		}
		deltas, err := pxofile.DecodePixels(e.Undo.Pixels, room)
		if err != nil {
			continue
		}
		for _, p := range deltas {
			if p.Frame == frame {
				fl.Add(p.X, p.Y)
			}
		}
	}
	m.shownRev = newest.Rev
	if fl.Len() == 0 {
		return nil
	}
	m.flash, m.flashUntil = fl, m.now.Add(FlashFor)
	return tea.Tick(FlashFor, func(t time.Time) tea.Msg { return flashEnd(t) })
}

// captionOf describes the last entry of log, an effective history. Its run
// is the entries before it that share its transaction.
func captionOf(log []pxofile.Entry) caption {
	e := log[len(log)-1]
	first := len(log) - 1
	for first > 0 && log[first-1].Tx == e.Tx {
		first--
	}
	// A run's entries are appended together, so the newest entry is always
	// the last step of its run.
	c := caption{rev: e.Rev, author: e.Author, steps: len(log) - first, text: describe(e)}
	if n, err := pxofile.CountPixels(e.Undo.Pixels); err == nil {
		c.px = n
	}
	c.at, _ = time.Parse(time.RFC3339, e.TS)
	return c
}

// describe is what a step says about itself: its message, or its first op.
func describe(e pxofile.Entry) string {
	switch {
	case e.Kind == pxofile.KindUndo || e.Kind == pxofile.KindRedo:
		return fmt.Sprintf("%s of rev %d", e.Kind, e.Target)
	case e.Kind == pxofile.KindCheckpoint:
		return fmt.Sprintf("checkpoint %q", e.Name)
	case e.Msg != "":
		return fmt.Sprintf("%q", e.Msg)
	case len(e.Ops) == 1:
		return e.Ops[0]
	case len(e.Ops) > 1:
		return fmt.Sprintf("%s (+%d more)", e.Ops[0], len(e.Ops)-1)
	}
	return "no ops"
}

// age is how long ago t was, as "just now", "9s ago", "4m ago" or "2h ago".
func age(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < 2*time.Second:
		return "just now"
	case d < time.Minute:
		return fmt.Sprintf("%ds ago", int(d/time.Second))
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	}
	return fmt.Sprintf("%dh ago", int(d/time.Hour))
}

// captionBar is the row under the canvas: who drew the newest step and
// what they said on the left, and how much it changed and when on the
// right. A document or a log that can't be read shows why instead.
func (m Model) captionBar() string {
	if m.err != "" {
		return clip("! "+m.err, m.width)
	}
	if m.busy {
		if m.redoing {
			return "redoing…"
		}
		return "undoing…"
	}
	if m.status.text != "" && m.now.Before(m.status.until) {
		return clip("! "+m.status.text, m.width)
	}
	if m.drawing != "" {
		return clip("drawing ▸ "+m.drawing, m.width)
	}
	if m.logErr != "" {
		return clip("! can't read the history: "+m.logErr, m.width)
	}
	c := m.caption
	if c.rev == 0 {
		return ""
	}
	left := c.author + " ▸ "
	if c.steps > 1 {
		left += fmt.Sprintf("step %d/%d: ", c.steps, c.steps)
	}
	left += c.text
	var right []string
	if c.px > 0 {
		right = append(right, fmt.Sprintf("%d px", c.px))
	}
	if !c.at.IsZero() && !m.now.IsZero() {
		right = append(right, age(m.now, c.at))
	}
	r := strings.Join(right, "  ")
	if r == "" {
		return clip(left, m.width)
	}
	room := m.width - len([]rune(r)) - 2
	if room < 10 {
		return clip(left, m.width)
	}
	if len([]rune(left)) > room {
		left = clip(left, room-1) + "…"
	}
	return left + strings.Repeat(" ", m.width-len([]rune(left))-len([]rune(r))) + r
}
