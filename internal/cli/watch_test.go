package cli

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/tui"
)

// watchRun runs `watch` with a stubbed terminal. shown is the model it hands
// to the viewer, or nil when it never got that far.
func watchRun(t *testing.T, env map[string]string, isTTY bool, args ...string) (code int, shown *tui.Model, stderr string) {
	t.Helper()
	cfg := testConfig(env)
	cfg.isTerminal = func(io.Writer) bool { return isTTY }
	cfg.watch = func(m tui.Model, _ string, _ engine.Backend) error { shown = &m; return nil }
	var out, errOut bytes.Buffer
	code = execute(BuildInfo{}, cfg, append([]string{"watch"}, args...), &out, &errOut)
	return code, shown, errOut.String()
}

// header is the first line the model draws in an 80x24 window.
func header(t *testing.T, m *tui.Model) string {
	t.Helper()
	next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	frame := next.(tui.Model).Frame()
	return strings.SplitN(frame, "\n", 2)[0]
}

func TestWatchShowsTheDocument(t *testing.T) {
	t.Chdir(t.TempDir())
	writeDoc(t, "hero.pxo")
	for _, c := range []struct {
		name string
		env  map[string]string
		args []string
		want string
	}{
		{"positional, auto is halfblock", nil, []string{"hero.pxo"}, "hero.pxo  8x8  rev 0  zoom 4 half-cells  checker"},
		{"the only file in the directory", nil, nil, "hero.pxo  8x8  rev 0  zoom 4 half-cells  checker"},
		{"-f", nil, []string{"-f", "hero.pxo", "--mode", "halfblock"}, "hero.pxo  8x8  rev 0  zoom 4 half-cells  checker"},
		{"PIXOPHER_FILE", map[string]string{"PIXOPHER_FILE": "hero.pxo"}, nil, "hero.pxo  8x8  rev 0  zoom 4 half-cells  checker"},
		{"ascii", nil, []string{"--mode", "ascii"}, "hero.pxo  8x8  rev 0  zoom 2 keys  ascii"},
		{"auto under NO_COLOR", map[string]string{"NO_COLOR": "1"}, nil, "hero.pxo  8x8  rev 0  zoom 2 keys  ascii"},
		{"auto on a dumb terminal", map[string]string{"TERM": "dumb"}, nil, "hero.pxo  8x8  rev 0  zoom 2 keys  ascii"},
		{"an explicit mode beats NO_COLOR", map[string]string{"NO_COLOR": "1"}, []string{"--mode", "halfblock"}, "hero.pxo  8x8  rev 0  zoom 4 half-cells  checker"},
	} {
		code, shown, stderr := watchRun(t, c.env, true, c.args...)
		if code != 0 || shown == nil {
			t.Errorf("%s: exit %d, stderr %q", c.name, code, stderr)
			continue
		}
		if got := header(t, shown); got != c.want {
			t.Errorf("%s: header %q, want %q", c.name, got, c.want)
		}
	}
}

func TestWatchModeChoice(t *testing.T) {
	t.Chdir(t.TempDir())
	writeDoc(t, "hero.pxo")
	kitty := map[string]string{"TERM": "xterm-kitty"}
	for _, c := range []struct {
		name string
		env  map[string]string
		args []string
		mode tui.Mode
		gfx  tui.Graphics
	}{
		{"auto asks the terminal", nil, nil, tui.Halfblock, tui.Graphics{Probe: true}},
		{"auto knows kitty by TERM", kitty, nil, tui.Halfblock, tui.Graphics{Probe: true, Hint: true}},
		{"auto knows kitty by its window id", map[string]string{"KITTY_WINDOW_ID": "3"}, nil, tui.Halfblock, tui.Graphics{Probe: true, Hint: true}},
		{"auto knows Ghostty by TERM_PROGRAM", map[string]string{"TERM_PROGRAM": "ghostty"}, nil, tui.Halfblock, tui.Graphics{Probe: true, Hint: true}},
		{"auto in tmux is halfblock and sends no query", map[string]string{"TERM": "xterm-kitty", "TMUX": "/tmp/tmux-1/default,1,0"}, nil, tui.Halfblock, tui.Graphics{}},
		{"auto beats the hint under NO_COLOR", map[string]string{"TERM": "xterm-kitty", "NO_COLOR": "1"}, nil, tui.ASCII, tui.Graphics{}},
		{"kitty forced", nil, []string{"--mode", "kitty"}, tui.Kitty, tui.Graphics{}},
		{"kitty forced in tmux wraps for passthrough", map[string]string{"TMUX": "x"}, []string{"--mode", "kitty"}, tui.Kitty, tui.Graphics{Tmux: true}},
		{"kitty forced beats NO_COLOR", map[string]string{"NO_COLOR": "1"}, []string{"--mode", "kitty"}, tui.Kitty, tui.Graphics{}},
		{"halfblock forced does not ask", kitty, []string{"--mode", "halfblock"}, tui.Halfblock, tui.Graphics{}},
	} {
		code, shown, stderr := watchRun(t, c.env, true, c.args...)
		if code != 0 || shown == nil {
			t.Errorf("%s: exit %d, stderr %q", c.name, code, stderr)
			continue
		}
		if shown.Mode() != c.mode || shown.Graphics() != c.gfx {
			t.Errorf("%s: mode %v graphics %+v, want %v %+v", c.name, shown.Mode(), shown.Graphics(), c.mode, c.gfx)
		}
	}
}

func TestWatchErrors(t *testing.T) {
	t.Chdir(t.TempDir())
	writeDoc(t, "hero.pxo")
	for _, c := range []struct {
		name  string
		isTTY bool
		args  []string
		code  string
	}{
		{"not a terminal", false, []string{"hero.pxo"}, "usage"},
		{"sixel is not built yet", true, []string{"--mode", "sixel"}, "usage"},
		{"unknown mode", true, []string{"--mode", "braille"}, "usage"},
		{"missing file", true, []string{"nope.pxo"}, "no_file"},
		{"two files", true, []string{"hero.pxo", "other.pxo"}, "usage"},
		{"the file twice", true, []string{"-f", "hero.pxo", "hero.pxo"}, "usage"},
		{"poll is not a duration", true, []string{"--poll", "often", "hero.pxo"}, "usage"},
		{"negative poll", true, []string{"--poll", "-1s", "hero.pxo"}, "usage"},
		{"poll too fast", true, []string{"--poll", "10ms", "hero.pxo"}, "usage"},
		{"poll too slow", true, []string{"--poll", "2m", "hero.pxo"}, "usage"},
	} {
		code, shown, stderr := watchRun(t, nil, c.isTTY, c.args...)
		if code == 0 || shown != nil {
			t.Errorf("%s: exit %d and viewer shown %v", c.name, code, shown != nil)
		}
		if !strings.HasPrefix(stderr, "error["+c.code+"]") {
			t.Errorf("%s: stderr %q, want code %s", c.name, stderr, c.code)
		}
	}
}

// watchAfterADraw runs `watch` on a document where the author "agent" has
// drawn one transaction, and returns the viewer it shows.
func watchAfterADraw(t *testing.T, args ...string) *tui.Model {
	t.Helper()
	t.Chdir(t.TempDir())
	writeDoc(t, "hero.pxo")
	var out, errOut bytes.Buffer
	if code := execute(BuildInfo{}, testConfig(nil), []string{"mark", "1,1", "o", "--as", "agent", "-f", "hero.pxo"}, &out, &errOut); code != 0 {
		t.Fatalf("mark: exit %d, %s", code, errOut.String())
	}
	// The shell's author is the agent's, as it can be in a real session.
	code, shown, stderr := watchRun(t, map[string]string{"PIXOPHER_AUTHOR": "agent"}, true, append(args, "hero.pxo")...)
	if code != 0 || shown == nil {
		t.Fatalf("watch: exit %d, stderr %q", code, stderr)
	}
	return shown
}

// --poll is off unless asked, and 0 is off too.
func TestWatchPoll(t *testing.T) {
	for _, c := range []struct {
		args []string
		want time.Duration
	}{
		{nil, 0},
		{[]string{"--poll", "0"}, 0},
		{[]string{"--poll", "2s"}, 2 * time.Second},
		{[]string{"--poll", "100ms"}, 100 * time.Millisecond},
		{[]string{"--poll", "1m"}, time.Minute},
	} {
		if got := watchAfterADraw(t, c.args...).Poll(); got != c.want {
			t.Errorf("%v: poll %v, want %v", c.args, got, c.want)
		}
	}
}

func TestWatchUndoIsOnUnlessReadOnly(t *testing.T) {
	if !watchAfterADraw(t).CanUndo() {
		t.Error("watch cannot undo by default")
	}
	if watchAfterADraw(t, "--read-only").CanUndo() {
		t.Error("--read-only can still undo")
	}
}

// The viewer's u undoes what another author drew and writes as "viewer",
// whatever PIXOPHER_AUTHOR says, then U redoes it.
func TestWatchUndoWritesAsTheViewer(t *testing.T) {
	shown := watchAfterADraw(t)
	logOf := func() string {
		var out, errOut bytes.Buffer
		if code := execute(BuildInfo{}, testConfig(nil), []string{"log", "--json", "-f", "hero.pxo"}, &out, &errOut); code != 0 {
			t.Fatalf("log: exit %d, %s", code, errOut.String())
		}
		return out.String()
	}
	m := *shown
	for _, c := range []struct {
		key  tea.KeyPressMsg
		want string
	}{
		{tea.KeyPressMsg{Code: 'u', Text: "u"}, `"author":"viewer","kind":"undo","target":1`},
		{tea.KeyPressMsg{Code: 'U', Text: "U"}, `"author":"viewer","kind":"redo","target":1`},
	} {
		next, cmd := m.Update(c.key)
		if cmd == nil {
			t.Fatalf("%q started nothing", c.key.String())
		}
		next, _ = next.Update(cmd())
		m = next.(tui.Model)
		if got := logOf(); !strings.Contains(got, c.want) || !strings.Contains(got, `"ts":"2026-11-25T09:00:00Z"`) {
			t.Errorf("after %q the log is %s, want %s", c.key.String(), got, c.want)
		}
	}
}

// In tmux, --mode kitty sends its images through tmux's passthrough. A tmux
// that keeps them back gets halfblock and a note that says why; one that
// can't be asked is trusted.
func TestWatchKittyInTmuxNeedsPassthrough(t *testing.T) {
	t.Chdir(t.TempDir())
	writeDoc(t, "hero.pxo")
	for _, c := range []struct {
		name  string
		value string
		err   error
		mode  tui.Mode
		note  string
	}{
		{"on", "on\n", nil, tui.Kitty, ""},
		{"all", "all\n", nil, tui.Kitty, ""},
		{"off", "off\n", nil, tui.Halfblock, "! tmux allow-passthrough is off: using halfblock"},
		{"a tmux without the option", "", errNoTmuxOption, tui.Halfblock, "! this tmux has no allow-passthrough (3.3 and later have it): using halfblock"},
		{"a tmux that can't be asked", "", errors.New("exec: tmux: not found"), tui.Kitty, ""},
	} {
		cfg := testConfig(map[string]string{"TMUX": "x"})
		cfg.isTerminal = func(io.Writer) bool { return true }
		var shown *tui.Model
		cfg.watch = func(m tui.Model, _ string, _ engine.Backend) error { shown = &m; return nil }
		var asked string
		cfg.tmuxOption = func(name string) (string, error) { asked = name; return c.value, c.err }
		var out, errOut bytes.Buffer
		if code := execute(BuildInfo{}, cfg, []string{"watch", "--mode", "kitty"}, &out, &errOut); code != 0 || shown == nil {
			t.Fatalf("%s: exit %d, stderr %q", c.name, code, errOut.String())
		}
		if asked != "allow-passthrough" {
			t.Errorf("%s: asked tmux for %q", c.name, asked)
		}
		if shown.Mode() != c.mode {
			t.Errorf("%s: mode %v, want %v", c.name, shown.Mode(), c.mode)
		}
		next, _ := shown.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		lines := strings.Split(next.(tui.Model).Frame(), "\n")
		if got := strings.TrimRight(lines[len(lines)-2], " "); got != c.note {
			t.Errorf("%s: caption bar %q, want %q", c.name, got, c.note)
		}
	}
	// Outside tmux nothing is asked.
	cfg := testConfig(nil)
	cfg.isTerminal = func(io.Writer) bool { return true }
	cfg.watch = func(tui.Model, string, engine.Backend) error { return nil }
	cfg.tmuxOption = func(string) (string, error) { t.Error("tmux was asked outside tmux"); return "", nil }
	var out, errOut bytes.Buffer
	execute(BuildInfo{}, cfg, []string{"watch", "--mode", "kitty"}, &out, &errOut)
}
