package tui

import (
	"context"
	"path/filepath"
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
// into a DocMsg (D92).
//
// It watches the directory, not the file: writers replace the document by
// renaming a temp file over it, which leaves a watch on the old file
// pointing at nothing. Events for any other file in the directory are
// ignored.
type Follower struct {
	path string
	b    engine.Backend
	w    *fsnotify.Watcher
	base string
}

// Follow starts watching the document at path. It returns before the
// terminal is taken over, so a watch that can't be set up is a plain error.
func Follow(path string, b engine.Backend) (*Follower, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, &errs.Error{Code: errs.IO, Message: "can't watch " + path + ": " + err.Error()}
	}
	w, err := fsnotify.NewWatcher()
	if err == nil {
		err = w.Add(filepath.Dir(abs))
	}
	if err != nil {
		if w != nil {
			_ = w.Close()
		}
		return nil, (&errs.Error{Code: errs.IO, Message: "can't watch " + filepath.Dir(abs) + " for changes: " + err.Error()}).
			WithHint("the system may be out of file watches (on Linux, raise fs.inotify.max_user_watches)")
	}
	return &Follower{path: path, b: b, w: w, base: filepath.Base(abs)}, nil
}

// Close stops watching. Run returns afterwards.
func (f *Follower) Close() error { return f.w.Close() }

// relevant reports whether the event is about the document or its log.
func (f *Follower) relevant(ev fsnotify.Event) bool {
	if ev.Op == fsnotify.Chmod {
		return false
	}
	name := filepath.Base(ev.Name)
	return name == f.base || name == f.base+".log"
}

// Run sends the current state, then one message after each change, until
// ctx is done or the follower is closed. It reads once right away because a
// change can land between the viewer's first load and the watch starting.
func (f *Follower) Run(ctx context.Context, send func(tea.Msg)) {
	send(f.read(ctx))
	var timer <-chan time.Time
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
		case <-timer:
			timer = nil
			send(f.read(ctx))
		}
	}
}

// read loads the document and its history. They are read separately: a log
// that can't be read still lets the new document show, with the old
// caption. The log is read after the document, and a log that is behind it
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
	if log, err := pxofile.ReadLog(pxofile.LogPath(f.path)); err == nil {
		msg.Log = history.Build(log, msg.Doc.Rev).Entries
	}
	msg.At = time.Now()
	return msg
}
