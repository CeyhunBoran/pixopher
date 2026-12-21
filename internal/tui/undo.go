package tui

import (
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// StatusFor is how long a failed undo or redo stays on the caption bar. A
// failure writes nothing, so no new revision arrives to replace the message.
const StatusFor = 3 * time.Second

// Undoer reverts (redo false) or re-applies (redo true) history of the
// document, the one write action of the viewer. It returns the time
// it finished, which the failure message expires against. It runs off the UI
// goroutine, and the follower shows the result like any other change, so the
// viewer never applies it itself.
type Undoer func(redo bool) (at time.Time, err error)

// WithUndo lets the user undo with u and redo with U. A model without one is
// read-only, and `watch --read-only` leaves it out.
func (m Model) WithUndo(u Undoer) Model {
	m.undo = u
	return m
}

// CanUndo reports whether u and U do anything.
func (m Model) CanUndo() bool { return m.undo != nil }

// undoneMsg is the end of an undo or redo.
type undoneMsg struct {
	redo bool
	at   time.Time
	err  error
}

// status is a failure shown in place of the caption until its time is up.
type status struct {
	text  string
	until time.Time
}

// WithNotice shows text in the caption bar until the viewer's clock
// passes until, as the start-up note of why it draws otherwise than asked.
func (m Model) WithNotice(text string, until time.Time) Model {
	m.status = status{text: text, until: until}
	return m
}

// undoKey starts an undo or redo, unless the viewer is read-only or one is
// already running, which keeps a held key from queueing many.
func (m Model) undoKey(redo bool) (Model, tea.Cmd) {
	if m.undo == nil || m.busy {
		return m, nil
	}
	m.busy, m.redoing, m.status = true, redo, status{}
	undo := m.undo
	return m, func() tea.Msg {
		at, err := undo(redo)
		return undoneMsg{redo: redo, at: at, err: err}
	}
}

// undone takes in the end of an undo or redo. Success needs nothing: the
// follower sends the new revision, and the caption bar then names the undo.
func (m *Model) undone(msg undoneMsg) {
	m.busy = false
	if !msg.at.IsZero() {
		m.now = msg.at
	}
	if msg.err == nil {
		return
	}
	text := msg.err.Error()
	var e *errs.Error
	if errors.As(msg.err, &e) && e.Hint != "" {
		text += " (" + e.Hint + ")"
	}
	m.status = status{text: text, until: m.now.Add(StatusFor)}
}
