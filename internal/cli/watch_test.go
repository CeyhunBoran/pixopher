package cli

import (
	"bytes"
	"io"
	"strings"
	"testing"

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
		{"positional, auto is halfblock", nil, []string{"hero.pxo"}, "hero.pxo  8x8  rev 0  zoom 4x  checker"},
		{"the only file in the directory", nil, nil, "hero.pxo  8x8  rev 0  zoom 4x  checker"},
		{"-f", nil, []string{"-f", "hero.pxo", "--mode", "halfblock"}, "hero.pxo  8x8  rev 0  zoom 4x  checker"},
		{"PIXOPHER_FILE", map[string]string{"PIXOPHER_FILE": "hero.pxo"}, nil, "hero.pxo  8x8  rev 0  zoom 4x  checker"},
		{"ascii", nil, []string{"--mode", "ascii"}, "hero.pxo  8x8  rev 0  zoom 2x  ascii"},
		{"auto under NO_COLOR", map[string]string{"NO_COLOR": "1"}, nil, "hero.pxo  8x8  rev 0  zoom 2x  ascii"},
		{"auto on a dumb terminal", map[string]string{"TERM": "dumb"}, nil, "hero.pxo  8x8  rev 0  zoom 2x  ascii"},
		{"an explicit mode beats NO_COLOR", map[string]string{"NO_COLOR": "1"}, []string{"--mode", "halfblock"}, "hero.pxo  8x8  rev 0  zoom 4x  checker"},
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
		{"auto in tmux is halfblock and sends no query (D74)", map[string]string{"TERM": "xterm-kitty", "TMUX": "/tmp/tmux-1/default,1,0"}, nil, tui.Halfblock, tui.Graphics{}},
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
