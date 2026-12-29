package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// follow starts a follower on path. It returns the channel its messages
// arrive on, and stops the follower when the test ends.
func follow(t *testing.T, path string) <-chan tea.Msg {
	t.Helper()
	return followDeaf(t, path, 0, false)
}

// followDeaf is follow with a poll interval. When deaf, it takes the watch
// off the directory before it starts, so no change event arrives: a mount
// that delivers none.
func followDeaf(t *testing.T, path string, poll time.Duration, deaf bool) <-chan tea.Msg {
	t.Helper()
	f, err := Follow(path, engine.Direct{}, poll)
	if err != nil {
		t.Fatal(err)
	}
	if deaf {
		abs, err := filepath.Abs(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.w.Remove(filepath.Dir(abs)); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	msgs := make(chan tea.Msg, 64)
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.Run(ctx, func(m tea.Msg) { msgs <- m })
	}()
	t.Cleanup(func() {
		cancel()
		_ = f.Close()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("the follower did not stop")
		}
	})
	return msgs
}

// next waits for a message that satisfies ok, dropping the ones before it.
func next(t *testing.T, msgs <-chan tea.Msg, what string, ok func(tea.Msg) bool) tea.Msg {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case m := <-msgs:
			if ok(m) {
				return m
			}
		case <-timeout:
			t.Fatalf("no message for %s", what)
		}
	}
}

func isDoc(m tea.Msg) bool { _, ok := m.(DocMsg); return ok }

func TestFollowerSendsTheStateThenEachChange(t *testing.T) {
	path := newDoc(t)
	msgs := follow(t, path)
	first := next(t, msgs, "the first read", isDoc).(DocMsg)
	if first.Doc.Rev != 0 || first.Log != nil || first.At.IsZero() {
		t.Errorf("first read: rev %d, log %v, at %v", first.Doc.Rev, first.Log, first.At)
	}
	// Each write reaches the viewer, with its log entry, and fast: the
	// roadmap asks for 100 ms from the command to the viewer.
	for rev := 1; rev <= 3; rev++ {
		start := time.Now()
		draw(t, path, fmt.Sprintf("--- step\nrect %d,0 1,1 o", rev))
		got := next(t, msgs, "the log entry", func(m tea.Msg) bool {
			d, ok := m.(DocMsg)
			return ok && len(d.Log) > 0 && d.Log[len(d.Log)-1].Rev == rev
		}).(DocMsg)
		lat := time.Since(start)
		t.Logf("rev %d reached the viewer, with its log entry, %v after the command started", rev, lat)
		if got.Doc.Rev != rev {
			t.Errorf("rev %d: the message has rev %d", rev, got.Doc.Rev)
		}
		if lat > time.Second {
			t.Errorf("rev %d took %v", rev, lat)
		}
	}
}

// TestFollowerSurvivesAnAtomicReplace: writers rename a temp file over the
// document, so a watch on the file itself would go quiet after the first.
func TestFollowerSurvivesAnAtomicReplace(t *testing.T) {
	path := newDoc(t)
	msgs := follow(t, path)
	next(t, msgs, "the first read", isDoc)
	for i := 1; i <= 5; i++ {
		draw(t, path, fmt.Sprintf("rect %d,0 1,1 o", i)) // each run replaces the file
		rev := i
		next(t, msgs, "a replaced document", func(m tea.Msg) bool {
			d, ok := m.(DocMsg)
			return ok && d.Doc.Rev == rev
		})
	}
}

func TestFollowerIgnoresOtherFilesAndCatchesUpAfterABurst(t *testing.T) {
	path := newDoc(t)
	dir := filepath.Dir(path)
	msgs := follow(t, path)
	next(t, msgs, "the first read", isDoc)
	for _, name := range []string{"notes.txt", "other.pxo", "hero.pxo.lock", ".hero.pxo.tmp123"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case m := <-msgs:
		t.Errorf("a file that is not the document sent %T", m)
	case <-time.After(15 * Debounce):
	}
	// After a burst of writes, the last message is the last rev.
	for i := range 5 {
		draw(t, path, fmt.Sprintf("rect %d,1 1,1 o", i))
	}
	next(t, msgs, "the burst", func(m tea.Msg) bool { d, ok := m.(DocMsg); return ok && d.Doc.Rev == 5 })
}

func TestFollowerReportsAMissingDocumentAndRecovers(t *testing.T) {
	path := newDoc(t)
	msgs := follow(t, path)
	next(t, msgs, "the first read", isDoc)
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	m := next(t, msgs, "an error", func(m tea.Msg) bool { _, ok := m.(ErrMsg); return ok }).(ErrMsg)
	if e, _ := errors.AsType[*errs.Error](m.Err); e == nil || e.Code != errs.NoFile {
		t.Errorf("error = %v, want no_file", m.Err)
	}
	if err := os.WriteFile(path, saved, 0o644); err != nil {
		t.Fatal(err)
	}
	next(t, msgs, "the document back", isDoc)
}

func TestFollowNeedsADirectory(t *testing.T) {
	_, err := Follow(filepath.Join(t.TempDir(), "nope", "hero.pxo"), engine.Direct{}, 0)
	if e, _ := errors.AsType[*errs.Error](err); e == nil || e.Code != errs.IO {
		t.Errorf("error = %v, want io", err)
	}
}

// On a file system without change events, only --poll sees a change.
// The control run shows that the setup really gets no events.
func TestPollReadsWithoutEvents(t *testing.T) {
	const poll = 50 * time.Millisecond
	for _, c := range []struct {
		name string
		poll time.Duration
	}{{"no poll", 0}, {"poll", poll}} {
		t.Run(c.name, func(t *testing.T) {
			path := newDoc(t)
			msgs := followDeaf(t, path, c.poll, true)
			next(t, msgs, "the first read", isDoc)
			draw(t, path, "rect 1,1 1,1 o")
			if c.poll == 0 {
				select {
				case m := <-msgs:
					t.Fatalf("a follower without events or a poll sent %T", m)
				case <-time.After(8 * poll):
				}
				return
			}
			start := time.Now()
			next(t, msgs, "rev 1 from the poll", func(m tea.Msg) bool {
				d, ok := m.(DocMsg)
				return ok && d.Doc.Rev == 1 && len(d.Log) == 1
			})
			t.Logf("rev 1 arrived %v after the draw", time.Since(start))
		})
	}
}

// TestFollowerOfALink hears of a write to the file the link leads to, which is
// in another directory.
func TestFollowerOfALink(t *testing.T) {
	path := newDoc(t)
	link := filepath.Join(t.TempDir(), "link.pxo")
	if err := os.Symlink(path, link); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	msgs := follow(t, link)
	next(t, msgs, "the first read", isDoc)
	draw(t, path, "rect 1,0 1,1 o")
	next(t, msgs, "the write, with its log entry", func(m tea.Msg) bool {
		d, ok := m.(DocMsg)
		return ok && d.Doc.Rev == 1 && len(d.Log) == 1
	})
}

// TestAnUnreadableLogShowsWhy: the document still shows, the caption bar has the
// reason, and the caption comes back with the log.
func TestAnUnreadableLogShowsWhy(t *testing.T) {
	path := newDoc(t)
	draw(t, path, "rect 0,0 2,2 o")
	log := pxofile.LogPath(path)
	good, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	m := viewer(t, path, Halfblock)
	msgs := follow(t, path)
	m, _ = send(m, next(t, msgs, "the first read", isDoc))
	caption := m.captionBar()

	for name, line := range map[string]string{"damaged": "not json\n", "newer": "{\"rev\":2,\"from_the_future\":1}\n"} {
		if err := os.WriteFile(log, append(slices.Clone(good), line...), 0o644); err != nil {
			t.Fatal(err)
		}
		msg := next(t, msgs, "a log error", func(m tea.Msg) bool { d, ok := m.(DocMsg); return ok && d.LogErr != "" })
		m, _ = send(m, msg)
		if got := m.captionBar(); !strings.HasPrefix(got, "! can't read the history: "+filepath.Base(log)+" line 2") {
			t.Errorf("%s: caption bar = %q", name, got)
		}
		if err := os.WriteFile(log, good, 0o644); err != nil {
			t.Fatal(err)
		}
		m, _ = send(m, next(t, msgs, "the log again", func(m tea.Msg) bool { d, ok := m.(DocMsg); return ok && d.LogErr == "" && len(d.Log) > 0 }))
		if got := m.captionBar(); !strings.HasPrefix(got, caption[:6]) {
			t.Errorf("%s: the caption didn't come back: %q", name, got)
		}
	}
}
