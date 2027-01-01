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
	"slices"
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
	args := append([]string{"serve"}, files...)
	if !slices.Contains(files, "--port") {
		args = append(args, "--port", "0") // a test never takes the user's 7777
	}
	go func() { done <- execute(BuildInfo{}, cfg, args, &out, &errOut) }()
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
	_, rest, ok := strings.Cut(started, "events on ")
	if !ok {
		t.Fatalf("serve named no events: %q", started)
	}
	url, _, _ := strings.Cut(rest, "\n")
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
	{"", "palette load my.gpl"},
	{"", "palette load missing.gpl"},
	{"palette load my.gpl --remap\npx 0,0 blood_red\n", "run -"},
	{"palette load missing.gpl\npx 0,0 blood_red\n", "run - --continue-on-error"},
	{"", "undo -n 3"},
	{"", "ramp gen gem #c02840"},
	{"", "ramp gen moss green --json"},
	{"", "log --limit 3"},
	{"", "layer import gem.png gem --palette quantize:4"},
	{"", "layer import nope.png gem2"},
	{"", "layer import pics/gem.png gem2"},
	{"", "layer import pics/bad.png gem3 --json"},
	{"", "import pics/gem.png deep.pxo --detect-scale --json"},
	{"", "import pics/bad.png s.pxo --force"},
	{"layer import roll.gif ref --reference\npx 0,0 #123456\n", "run -"},
	{"", "import gem.png s.pxo --force --palette strip.png --ramps auto"},
	{"", "import roll.gif rolled.pxo --frames --json"},
	{"", "import gem.png s.pxo"},
	{"", "new s.pxo --size 8x8 --force"},
	{"", "new made.pxo --palette my.gpl"},
	{"", "stamp shared/house.pxo:door 1,1"},
	{"", "stamp shared/house.pxo:lamp 1,1 --add-colors --json"},
	{"", "stamp shared/house.pxo:dor 1,1"},
	{"", "stamp shared/barn.pxo:door 1,1 --json"},
	{"", "part import shared/house.pxo:lamp --json"},
	{"", "part import shared/house.pxo:lamp"},
	{"", "part sync shared/house.pxo --json"},
	{"", "palette sync shared/house.pxo"},
	{"part import shared/house.pxo:door --name gate\nstamp gate 2,2\nstamp shared/house.pxo:window 0,0\nstamp shared/house.pxo:roof 0,0\n", "run - --continue-on-error"},
	{"", "part list --json"},
	{"", "log --limit 8"},
	{"", "undo -n 7"},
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
	{"", "checkpoint 'before red'"},
	{"", "checkpoint 12"},
	{"", "px 3,3 red"},
	{"", "restore 'before red' --json"},
	{"", "restore nope"},
	{"", "undo"},
	{"", "restore 2 --dry-run"},
	{"", "restore 2"},
	{"", "checkpoint 'before red' --json"},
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
		if err := os.WriteFile(filepath.Join(e.dir, "my.gpl"), []byte("GIMP Palette\n#\n150 20 30\tBlood Red\n0 0 0\tUntitled\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		copyImages(t, e.dir, "gem.png", "roll.gif", "strip.png")
		if err := os.Mkdir(filepath.Join(e.dir, "pics"), 0o755); err != nil {
			t.Fatal(err)
		}
		copyImages(t, filepath.Join(e.dir, "pics"), "gem.png")
		if err := os.Mkdir(filepath.Join(e.dir, "shared"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(e.dir, "shared", "house.pxo"), readFile(t, filepath.Join(imagesDir, "..", "house.pxo")), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(e.dir, "pics", "bad.png"), []byte("\x89PNG\r\n\x1a\nbroken"), 0o644); err != nil {
			t.Fatal(err)
		}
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
		`],"events":"http://127.0.0.1:`, `/events?token=`, `,"viewer":"http://127.0.0.1:`, `/?token=`,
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

// viewerOf is the address that serve printed for the web viewer.
func viewerOf(t *testing.T, started string) string {
	t.Helper()
	_, rest, ok := strings.Cut(started, "viewer on ")
	if !ok {
		t.Fatalf("serve named no viewer: %q", started)
	}
	addr, _, _ := strings.Cut(rest, "\n")
	return addr
}

func TestServeViewerFlags(t *testing.T) {
	e := newServeEnv(t)
	e.run(t, "", "new", "a.pxo", "--size", "4x4")

	for _, port := range []string{"-1", "65536", "x"} {
		if got := e.run(t, "", "serve", "a.pxo", "--port", port); !strings.HasPrefix(got, "exit 1\n") || !strings.Contains(got, "error[usage]") {
			t.Errorf("serve --port %s: %s", port, got)
		}
	}

	// --open shows the printed address, and a browser that fails to start
	// only warns.
	var opened []string
	e.cfg.open = func(url string) error { opened = append(opened, url); return errors.New("no browser here") }
	started, stop := e.serveStarted(t, "a.pxo", "--open", "--port", "0")
	if want := viewerOf(t, started); len(opened) != 1 || opened[0] != want {
		t.Errorf("--open opened %v, the viewer is at %s", opened, want)
	}
	resp, err := http.Get(viewerOf(t, started))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "<title>pixopher</title>") {
		t.Errorf("the viewer: %d %.80s", resp.StatusCode, body)
	}
	stop()

	// Without --open nothing is opened, and a busy port named with --port is
	// an error, where the default is replaced by a free one.
	opened = nil
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = busy.Close() })
	port := fmt.Sprint(busy.Addr().(*net.TCPAddr).Port)
	if got := e.run(t, "", "serve", "a.pxo", "--port", port); !strings.HasPrefix(got, "exit 4\n") || !strings.Contains(got, "error[io]") {
		t.Errorf("serve --port %s while it is busy: %s", port, got)
	}
	if len(opened) != 0 {
		t.Errorf("opened %v without --open", opened)
	}
}

func TestServeReadOnlyTurnsOffUndo(t *testing.T) {
	e := newServeEnv(t)
	e.run(t, "", "new", "a.pxo", "--size", "4x4")
	started, _ := e.serveStarted(t, "a.pxo", "--read-only", "--port", "0")
	e.run(t, "", "px", "1,1", "ink")
	viewer := viewerOf(t, started)
	resp, err := http.Post(strings.Replace(viewer, "/?token=", "/api/undo?token=", 1), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 400 || !strings.Contains(string(body), "read-only") {
		t.Errorf("undo on a read-only server: %d %s", resp.StatusCode, body)
	}
	if got := e.run(t, "", "log", "--json"); strings.Contains(got, `"kind":"undo"`) {
		t.Errorf("the viewer wrote:\n%s", got)
	}
}
