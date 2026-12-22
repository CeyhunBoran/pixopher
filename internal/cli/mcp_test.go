package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// mcpClient runs `pxo mcp` with args in e's directory and connects to it
// over its stdin and stdout. stop closes stdin and returns the exit code.
func (e serveEnv) mcpClient(t *testing.T, args ...string) (ses *sdk.ClientSession, stop func() int) {
	t.Helper()
	t.Chdir(e.dir)
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	cfg := e.cfg
	cfg.stdin = inR
	var errOut strings.Builder
	done := make(chan int, 1)
	go func() {
		code := execute(BuildInfo{}, cfg, append([]string{"mcp"}, args...), outW, &errOut)
		_ = outW.Close()
		done <- code
	}()
	ses, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).
		Connect(t.Context(), &sdk.IOTransport{Reader: outR, Writer: inW}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return ses, func() int {
		_ = ses.Close()
		code := <-done
		if errOut.Len() > 0 {
			t.Errorf("mcp printed %q on stderr", errOut.String())
		}
		return code
	}
}

func callTool(t *testing.T, ses *sdk.ClientSession, name string, args map[string]any) *sdk.CallToolResult {
	t.Helper()
	res, err := ses.CallTool(t.Context(), &sdk.CallToolParams{Name: "pixopher_" + name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("%s failed: %s", name, res.Content[0].(*sdk.TextContent).Text)
	}
	return res
}

// TestMCPIsLive draws and exports a sprite through `pxo mcp` while `serve`
// serves it, and checks that a viewer hears of every change. serve holds
// the document's lock, so the changes can only come through it.
func TestMCPIsLive(t *testing.T) {
	e := newServeEnv(t)
	ses, stop := e.mcpClient(t, "--root", e.dir)
	callTool(t, ses, "new", map[string]any{"file": "live.pxo", "size": "16x16"})
	started, stopServe := e.serveStarted(t, "live.pxo")
	counts := watchEvents(t, started)
	callTool(t, ses, "run", map[string]any{"file": "live.pxo", "message": "body", "script": "circle 8,8 5 red\n--- edge\noutline"})
	if n := len(callTool(t, ses, "look", map[string]any{"file": "live.pxo"}).Content); n != 2 {
		t.Errorf("look returned %d contents, want the image and its line", n)
	}
	callTool(t, ses, "lint", map[string]any{"file": "live.pxo"})
	callTool(t, ses, "export", map[string]any{"file": "live.pxo", "out": "live.png"})
	callTool(t, ses, "history", map[string]any{"file": "live.pxo", "action": "undo"})
	if code := stop(); code != 0 {
		t.Errorf("mcp exited with %d after its client left", code)
	}
	stopServe()
	// Two ops, and each step written, drawn and then undone.
	if got := counts(); got["op"] != 2 || got["tx"] != 4 {
		t.Errorf("the viewer got %v, want 2 op and 4 tx events", got)
	}
	if _, err := os.Stat("live.png"); err != nil {
		t.Error("export wrote nothing")
	}
}

// TestMCPRoot checks --root and what happens without it.
func TestMCPRoot(t *testing.T) {
	e := newServeEnv(t)
	if err := os.Mkdir(filepath.Join(e.dir, "art"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Relative to where it starts, while the paths are relative to it.
	ses, stop := e.mcpClient(t, "--root", "art")
	callTool(t, ses, "new", map[string]any{"file": "a.pxo"})
	callTool(t, ses, "look", map[string]any{"file": "a.pxo"})
	stop()
	for _, f := range []string{"art/a.pxo", "art/.pixopher/state"} {
		if _, err := os.Stat(filepath.Join(e.dir, f)); err != nil {
			t.Errorf("%s is missing", f)
		}
	}
	for _, args := range [][]string{{"mcp", "--root", "missing"}, {"mcp", "--root", ""}, {"mcp", "extra"}} {
		if out := e.run(t, "", args...); strings.HasPrefix(out, "exit 0") {
			t.Errorf("%v works: %s", args, out)
		}
	}
	t.Chdir(filepath.VolumeName(e.dir) + string(filepath.Separator))
	if code := execute(BuildInfo{}, e.cfg, []string{"mcp"}, io.Discard, io.Discard); code != 1 {
		t.Errorf("mcp in the root of the file system exits with %d, want 1", code)
	}
}

// TestMCPStops checks that an interrupt ends the server while it waits for
// its client.
func TestMCPStops(t *testing.T) {
	e := newServeEnv(t)
	t.Chdir(e.dir)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	cfg := e.cfg
	cfg.ctx = ctx
	r, w := io.Pipe()
	defer func() { _ = w.Close() }()
	cfg.stdin = r
	if code := execute(BuildInfo{}, cfg, []string{"mcp"}, io.Discard, io.Discard); code != 0 {
		t.Errorf("an interrupted mcp exits with %d", code)
	}
}
