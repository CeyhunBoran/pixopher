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
		{"positional, auto is halfblock", nil, []string{"hero.pxo"}, "hero.pxo  8x8  rev 0  zoom 5x  checker"},
		{"the only file in the directory", nil, nil, "hero.pxo  8x8  rev 0  zoom 5x  checker"},
		{"-f", nil, []string{"-f", "hero.pxo", "--mode", "halfblock"}, "hero.pxo  8x8  rev 0  zoom 5x  checker"},
		{"PIXOPHER_FILE", map[string]string{"PIXOPHER_FILE": "hero.pxo"}, nil, "hero.pxo  8x8  rev 0  zoom 5x  checker"},
		{"ascii", nil, []string{"--mode", "ascii"}, "hero.pxo  8x8  rev 0  zoom 2x  ascii"},
		{"auto under NO_COLOR", map[string]string{"NO_COLOR": "1"}, nil, "hero.pxo  8x8  rev 0  zoom 2x  ascii"},
		{"auto on a dumb terminal", map[string]string{"TERM": "dumb"}, nil, "hero.pxo  8x8  rev 0  zoom 2x  ascii"},
		{"an explicit mode beats NO_COLOR", map[string]string{"NO_COLOR": "1"}, []string{"--mode", "halfblock"}, "hero.pxo  8x8  rev 0  zoom 5x  checker"},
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
		{"kitty is not built yet", true, []string{"--mode", "kitty"}, "usage"},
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
