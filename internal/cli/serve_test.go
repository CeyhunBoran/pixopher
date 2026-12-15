package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/script"
)

// serveEnv is one working directory of TestServedOutputIsTheSame.
type serveEnv struct {
	dir string
	cfg config
}

// newServeEnv keeps sockets in a short temp directory: t.TempDir is too long
// for them on macOS.
func newServeEnv(t *testing.T) serveEnv {
	t.Helper()
	rt, err := os.MkdirTemp("", "px")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(rt) })
	env := map[string]string{"XDG_RUNTIME_DIR": rt}
	return serveEnv{dir: t.TempDir(), cfg: config{
		ops: ops.Default, getenv: func(k string) string { return env[k] },
		now: func() time.Time { return time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC) },
	}}
}

// run runs one command in e's directory and returns everything it printed.
func (e serveEnv) run(t *testing.T, stdin string, args ...string) string {
	t.Helper()
	t.Chdir(e.dir)
	var out, errOut bytes.Buffer
	cfg := e.cfg
	cfg.stdin = strings.NewReader(stdin)
	code := execute(BuildInfo{}, cfg, args, &out, &errOut)
	return "exit " + string(rune('0'+code)) + "\n" + out.String() + "--- stderr\n" + errOut.String()
}

// serve starts `pxo serve` on files in e's directory and returns what stops
// it.
func (e serveEnv) serve(t *testing.T, files ...string) (stop func() string) {
	t.Helper()
	_, stop = e.serveStarted(t, files...)
	return stop
}

// serveStarted is serve that also returns what serve printed on starting.
func (e serveEnv) serveStarted(t *testing.T, files ...string) (started string, stop func() string) {
	t.Helper()
	t.Chdir(e.dir)
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	done := make(chan int)
	var out, errOut bytes.Buffer
	cfg := e.cfg
	cfg.ctx, cfg.serving = ctx, func() { close(ready) }
	go func() { done <- execute(BuildInfo{}, cfg, append([]string{"serve"}, files...), &out, &errOut) }()
	select {
	case <-ready:
	case code := <-done:
		t.Fatalf("serve exited with %d: %s", code, errOut.String())
	}
	stopped := false
	stop = func() string {
		if !stopped {
			stopped = true
			cancel()
			if code := <-done; code != 0 {
				t.Errorf("serve exited with %d: %s", code, errOut.String())
			}
		}
		return out.String()
	}
	t.Cleanup(func() { stop() })
	// serve has printed and now waits to be stopped.
	return out.String(), stop
}

// watchEvents subscribes to the events that serve named on starting, and counts them
// by type until the server stops.
func watchEvents(t *testing.T, started string) (counts func() map[string]int) {
	t.Helper()
	_, url, ok := strings.Cut(strings.TrimSpace(started), "events on ")
	if !ok {
		t.Fatalf("serve named no events: %q", started)
	}
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	type tally struct {
		n   map[string]int
		err error
	}
	seen := make(chan tally, 1)
	go func() {
		defer func() { _ = resp.Body.Close() }()
		n := map[string]int{}
		lines := bufio.NewScanner(resp.Body)
		for lines.Scan() {
			if rest, ok := strings.CutPrefix(lines.Text(), `data: {"type":"`); ok {
				kind, _, _ := strings.Cut(rest, `"`)
				n[kind]++
			}
		}
		seen <- tally{n, lines.Err()}
	}()
	return func() map[string]int {
		got := <-seen
		// Stopping the server drops the connection, which ends the stream.
		if got.err != nil && !errors.Is(got.err, io.ErrUnexpectedEOF) && !errors.Is(got.err, net.ErrClosed) {
			t.Errorf("reading the events: %v", got.err)
		}
		return got.n
	}
}

// servedScript draws with most of what a command can carry to the server:
// repeated arguments, quoted names and messages, grids from stdin and in a
// script, layers, refs, skipped lines, dry runs, undo and redo, and errors
// with hints and details.
var servedScript = []struct{ stdin, line string }{
	{"", "px 1,1 ink 2,2 #ff0000 -m first"},
	{"", "px 1,1 ink 2,2 red --json"},
	{"", "rect 0,4 4,3 blue --as agent --expect-rev 2"},
	{"", "rect 0,4 4,3 blue --expect-rev 1"},
	{"", "rect 0,4 4,3 blue --expect-rev 1 --json"},
	{"", "px 99,99 ink"},
	{"", "px 0,0 inc --json"},
	{"", "px 0,0 ink --mask %nowhere"},
	{"..a\naa.\n", "grid 3,3 --legend a=ink"},
	{"", "layer add shine"},
	{"", "region set 'the face' 1,1 5x5"},
	{"", "region set face 1,1 5x5"},
	{"", "anchor set eye 3,3"},
	{"", "line @eye 7,7 ink --dry-run"},
	{"", "line @eye 7,7 ink"},
	{"px 0,0 ink\n--- the second step\n@set layer=0\nfill 7,0 red\ngrid 4,4 << \n..\n>>\n", "run - -m 'block in'"},
	{"px 6,6 ink\n", "run - --pace 1ms"},
	{"px 0,1 ink\nbogus 1\npx 40,40 ink\npx 'open\n", "run - --continue-on-error"},
	{"px 0,2 ink\nbogus 1\n", "run - --continue-on-error --json"},
	{"px 0,3 ink\nbogus 1\n", "run -"},
	{"px 0,3 ink\npx 40,40 ink\n", "run - --json"},
	{"", "undo --dry-run"},
	{"", "undo"},
	{"", "undo 2 --step --json"},
	{"", "redo"},
	{"", "redo 9"},
	{"", "undo --any --as other"},
	{"", "px 5,0 ink --as a"},
	{"", "px 5,0 red --as b"},
	{"", "undo --as a"},
	{"", "undo --as a --json"},
	{"", "undo --as nobody"},
	{"", "undo --as a --force"},
	{"", "palette add k #123456 'deep sea'"},
	{"", "palette add k #123456"},
	{"", "show --grid"},
	{"", "log --limit 0"},
	{"", "diff --json"},
	{"", "stats"},
	{"", "new s.pxo --size 8x8"},
	{"", "new s.pxo --size 6x6 --force --bg ink"},
	{"", "px 1,1 red"},
}

// The M7 criterion: a command prints and writes the same with and without
// a server, whether or not a viewer follows its events.
func TestServedOutputIsTheSame(t *testing.T) {
	for _, watched := range []bool{false, true} {
		t.Run(fmt.Sprintf("watched=%v", watched), func(t *testing.T) { servedOutputIsTheSame(t, watched) })
	}
}

func servedOutputIsTheSame(t *testing.T, watched bool) {
	direct, served := newServeEnv(t), newServeEnv(t)
	for _, e := range []serveEnv{direct, served} {
		e.run(t, "", "new", "s.pxo", "--size", "8x8")
	}
	started, stop := served.serveStarted(t, "s.pxo")
	var counts func() map[string]int
	if watched {
		counts = watchEvents(t, started)
	}
	// The server holds the lock, so whatever succeeds from here on was
	// forwarded to it.
	if got := served.run(t, "", "px", "0,0", "ink", "--no-server"); !strings.Contains(got, "error[locked]") {
		t.Fatalf("--no-server on a served file:\n%s", got)
	}
	for _, c := range servedScript {
		args, err := script.Tokens(c.line)
		if err != nil {
			t.Fatal(err)
		}
		want := direct.run(t, c.stdin, args...)
		if got := served.run(t, c.stdin, args...); got != want {
			t.Errorf("pxo %s\ndirect:\n%s\nserved:\n%s", c.line, want, got)
		}
		for _, name := range []string{"s.pxo", "s.pxo.log"} {
			want, _ := os.ReadFile(filepath.Join(direct.dir, name))
			got, _ := os.ReadFile(filepath.Join(served.dir, name))
			if !bytes.Equal(got, want) {
				t.Fatalf("pxo %s: %s differs\ndirect:\n%s\nserved:\n%s", c.line, name, want, got)
			}
		}
	}
	if watched {
		stop()
		if n := counts(); n["op"] == 0 || n["tx"] == 0 || n["reload"] == 0 {
			t.Errorf("the viewer got %v", n)
		}
	}
}

func TestServeCommand(t *testing.T) {
	e := newServeEnv(t)
	e.run(t, "", "new", "a.pxo", "--size", "4x4")
	e.run(t, "", "new", "b.pxo", "--size", "4x4")
	out := e.serve(t, "a.pxo", "b.pxo", "--json")()
	for _, want := range []string{
		`{"ok":true,"serving":[{"file":"a.pxo","network":"unix",`, `"file":"b.pxo"`,
		`],"events":"http://127.0.0.1:`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("serve --json printed %q, without %q", out, want)
		}
	}
	// With one document, serve needs no name.
	if err := os.Remove("b.pxo"); err != nil {
		t.Fatal(err)
	}
	if out := e.serve(t)(); !strings.HasPrefix(out, "serving a.pxo on unix:") {
		t.Errorf("serve printed %q", out)
	}
	if got := e.run(t, "", "serve", "none.pxo"); !strings.HasPrefix(got, "exit 4\n") {
		t.Errorf("serve of a missing file: %s", got)
	}
}
