package tui

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/fsnotify/fsnotify"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// Debounce is how long the follower waits after a file event before it
// reads, so the events of one write (and of the log append that follows
// it) cost one read. It is far below the 100 ms the viewer has to catch up
// in.
const Debounce = 10 * time.Millisecond

// readRetries and readRetryWait are how often, and how far apart, the
// follower tries again before it says that the document can't be read.
const (
	readRetries   = 3
	readRetryWait = 20 * time.Millisecond
)

// Follower watches a document and its history log and turns every change
// into a DocMsg. With a poll interval it also reads on that timer,
// for file systems that deliver no change events.
//
// It watches the directory, not the file: writers replace the document by
// renaming a temp file over it, which leaves a watch on the old file
// pointing at nothing. Events for any other file in the directory are
// ignored. A document that is a link can change under both of its names, so both
// directories are watched.
type Follower struct {
	path string
	b    engine.Backend
	w    *fsnotify.Watcher
	base map[string]bool // the file names of the document and its log
	poll time.Duration   // 0: read on events only
	kick chan struct{}   // Kick's requests to read
}

// Follow starts watching the document at path. It returns before the
// terminal is taken over, so a watch that can't be set up is a plain error.
// A poll above 0 also re-reads the document on that interval, in addition
// to the events.
func Follow(path string, b engine.Backend, poll time.Duration) (*Follower, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, &errs.Error{Code: errs.IO, Message: "can't watch " + path + ": " + err.Error()}
	}
	base := map[string]bool{}
	w, err := fsnotify.NewWatcher()
	for _, name := range []string{abs, pxofile.RealPath(abs)} {
		base[filepath.Base(name)] = true
		base[filepath.Base(pxofile.LogPath(name))] = true
		if err == nil {
			err = w.Add(filepath.Dir(name))
		}
	}
	if err != nil {
		if w != nil {
			_ = w.Close()
		}
		return nil, engine.WatchErr(filepath.Dir(abs), err)
	}
	return &Follower{path: path, b: b, w: w, base: base, poll: poll, kick: make(chan struct{}, 1)}, nil
}

// Kick asks Run to read the document again, as a change event does. The
// server's stream kicks on tx and reload: a run that fails writes nothing,
// so no file event takes its strokes off the screen.
func (f *Follower) Kick() {
	select {
	case f.kick <- struct{}{}:
	default: // a read is already asked for
	}
}

// Close stops watching. Run returns afterwards.
func (f *Follower) Close() error { return f.w.Close() }

// relevant reports whether the event is about the document or its log.
func (f *Follower) relevant(ev fsnotify.Event) bool {
	if ev.Op == fsnotify.Chmod {
		return false
	}
	return f.base[filepath.Base(ev.Name)]
}

// Run sends the current state, then one message after each change, until
// ctx is done or the follower is closed. It reads once right away because a
// change can land between the viewer's first load and the watch starting.
// A poll tick reads the way an event does, so a tick during a burst of
// events costs no extra read, and a rev that has not changed changes nothing
// on screen.
func (f *Follower) Run(ctx context.Context, send func(tea.Msg)) {
	send(f.read(ctx))
	var timer, tick <-chan time.Time // a nil channel never fires
	if f.poll > 0 {
		t := time.NewTicker(f.poll)
		defer t.Stop()
		tick = t.C
	}
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-f.w.Events:
			if !ok {
				return
			}
			if f.relevant(ev) && timer == nil {
				timer = time.After(Debounce)
			}
		case _, ok := <-f.w.Errors:
			if !ok {
				return
			}
			// Events may have been lost: read again to catch up.
			if timer == nil {
				timer = time.After(Debounce)
			}
		case <-f.kick:
			if timer == nil {
				timer = time.After(Debounce)
			}
		case <-tick:
			if timer == nil {
				timer = time.After(Debounce)
			}
		case <-timer:
			timer = nil
			send(f.read(ctx))
		}
	}
}

// read loads the document and its history. They are read separately: a log
// that can't be read still lets the new document show, with the reason in
// place of the caption. The log is read after the document, and a log that is behind it
// (the document is written first) is caught up by the next event.
func (f *Follower) read(ctx context.Context) tea.Msg {
	var msg DocMsg
	for try := 0; ; try++ {
		var err error
		if msg.Doc, err = f.b.Load(f.path); err == nil {
			break
		}
		if try == readRetries {
			return ErrMsg{Err: err}
		}
		select {
		case <-ctx.Done():
			return ErrMsg{Err: err}
		case <-time.After(readRetryWait):
		}
	}
	path := pxofile.LogPath(pxofile.RealPath(f.path))
	if log, err := pxofile.ReadLog(path); err == nil {
		msg.Log = history.Build(log, msg.Doc.Rev).Entries
	} else {
		// The bar is short, and the viewer shows one document: the name will do.
		msg.LogErr = strings.ReplaceAll(err.Error(), path, filepath.Base(path))
	}
	msg.At = time.Now()
	return msg
}

// WithPoll makes Run re-read the document every d as well as on change
// events, for file systems that deliver none. 0 turns it off.
func (m Model) WithPoll(d time.Duration) Model {
	m.poll = d
	return m
}

// Poll is how often Run re-reads the document without an event; 0 is never.
func (m Model) Poll() time.Duration { return m.poll }
