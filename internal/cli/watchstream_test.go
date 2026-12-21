package cli

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/server"
	"github.com/CeyhunBoran/pixopher/internal/tui"
)

// streamed runs the live stream of watch on path until the test ends and
// returns what it sends the viewer, and how often it asked for a read.
func streamed(t *testing.T, e serveEnv, build, path string) (<-chan tea.Msg, *atomic.Int32) {
	t.Helper()
	c := &server.Client{Getenv: e.cfg.getenv, Build: build}
	ctx, cancel := context.WithCancel(context.Background())
	msgs, done := make(chan tea.Msg, 1000), make(chan struct{})
	var kicks atomic.Int32
	go func() {
		defer close(done)
		liveStream(c, path)(ctx, func(m tea.Msg) { msgs <- m }, func() { kicks.Add(1) })
	}()
	t.Cleanup(func() { cancel(); <-done })
	return msgs, &kicks
}

func nextMsg(t *testing.T, msgs <-chan tea.Msg) tea.Msg {
	t.Helper()
	select {
	case m := <-msgs:
		return m
	case <-time.After(5 * time.Second):
		t.Fatal("the stream sent nothing")
		return nil
	}
}

// strokesUntilSettled reads the messages up to the next SettleMsg and
// returns the op lines of the strokes before it.
func strokesUntilSettled(t *testing.T, msgs <-chan tea.Msg) []string {
	t.Helper()
	var ops []string
	for {
		switch m := nextMsg(t, msgs).(type) {
		case tui.StrokesMsg:
			for _, s := range m {
				ops = append(ops, s.Op)
			}
		case tui.SettleMsg:
			return ops
		default:
			t.Fatalf("unexpected %T %+v", m, m)
		}
	}
}

func TestWatchStreamsThePacedStrokesOfAServedDocument(t *testing.T) {
	e := newServeEnv(t)
	e.run(t, "", "new", "s.pxo", "--size", "8x8")
	stop := e.serve(t, "s.pxo")
	msgs, kicks := streamed(t, e, BuildInfo{}.String(), filepath.Join(e.dir, "s.pxo"))
	if m := nextMsg(t, msgs); m != (tui.LinkMsg{Served: true}) {
		t.Fatalf("first message %+v, want served", m)
	}
	// The stream starts with a reload, which settles nothing on screen.
	if ops := strokesUntilSettled(t, msgs); len(ops) != 0 {
		t.Fatalf("strokes before any run: %v", ops)
	}
	if got := e.run(t, "px 1,1 ink\npx 2,2 ink\n", "run", "-", "--pace", "20ms"); got[:6] != "exit 0" {
		t.Fatal(got)
	}
	ops := strokesUntilSettled(t, msgs)
	if len(ops) != 2 || ops[0] != "px 1,1 ink" || ops[1] != "px 2,2 ink" {
		t.Fatalf("strokes %q, want both pixels before the run settled", ops)
	}
	if kicks.Load() < 2 {
		t.Errorf("%d reads asked for, want one per settle", kicks.Load())
	}

	// A run that fails after its first call writes nothing; its stroke is
	// settled all the same, so the read takes it back.
	if got := e.run(t, "px 3,3 ink\npx 9,9 ink\n", "run", "-", "--pace", "20ms"); got[:6] == "exit 0" {
		t.Fatalf("a run off the canvas passed:\n%s", got)
	}
	if ops := strokesUntilSettled(t, msgs); len(ops) != 1 || ops[0] != "px 3,3 ink" {
		t.Fatalf("strokes of the failed run %q", ops)
	}

	// The server stops: the strokes settle and the header loses served.
	stop()
	for m := nextMsg(t, msgs); m != (tui.LinkMsg{}); m = nextMsg(t, msgs) {
		if _, ok := m.(tui.SettleMsg); !ok {
			t.Fatalf("after the server stopped: %T %+v", m, m)
		}
	}
}

func TestWatchFindsAServerStartedLater(t *testing.T) {
	e := newServeEnv(t)
	e.run(t, "", "new", "s.pxo", "--size", "8x8")
	msgs, _ := streamed(t, e, BuildInfo{}.String(), filepath.Join(e.dir, "s.pxo"))
	select {
	case m := <-msgs:
		t.Fatalf("without a server the stream sent %T %+v", m, m)
	case <-time.After(1500 * time.Millisecond):
	}
	e.serve(t, "s.pxo")
	if m := nextMsg(t, msgs); m != (tui.LinkMsg{Served: true}) {
		t.Fatalf("%+v, want served", m)
	}
}

func TestWatchSaysWhenTheServerIsAnotherBuild(t *testing.T) {
	e := newServeEnv(t)
	e.run(t, "", "new", "s.pxo", "--size", "8x8")
	e.serve(t, "s.pxo")
	msgs, _ := streamed(t, e, "another build", filepath.Join(e.dir, "s.pxo"))
	if m := nextMsg(t, msgs); m != (tui.LinkMsg{Stale: true}) {
		t.Fatalf("%+v, want stale", m)
	}
}

// --no-stream stops only the event stream: undo still goes through the server.
func TestWatchNoStream(t *testing.T) {
	e := newServeEnv(t)
	e.run(t, "", "new", "s.pxo", "--size", "8x8")
	for _, c := range []struct {
		args    []string
		streams bool
	}{
		{nil, true},
		{[]string{"--no-stream"}, false},
	} {
		cfg := e.cfg
		cfg.isTerminal = func(io.Writer) bool { return true }
		var shown *tui.Model
		var backend engine.Backend
		cfg.watch = func(m tui.Model, _ string, b engine.Backend) error { shown, backend = &m, b; return nil }
		var out, errOut bytes.Buffer
		t.Chdir(e.dir)
		if code := execute(BuildInfo{}, cfg, append([]string{"watch", "s.pxo"}, c.args...), &out, &errOut); code != 0 || shown == nil {
			t.Fatalf("watch %v: exit %d, %s", c.args, code, errOut.String())
		}
		if shown.Streams() != c.streams {
			t.Errorf("watch %v: streams %v, want %v", c.args, shown.Streams(), c.streams)
		}
		if _, served := backend.(*server.Client); !served {
			t.Errorf("watch %v: backend %T, want the server", c.args, backend)
		}
	}
}
