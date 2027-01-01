package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// pipe runs a command with in on stdin and returns what came out.
func pipe(t *testing.T, in []byte, tty bool, env map[string]string, line string) (code int, stdout []byte, stderr string) {
	t.Helper()
	cfg := testConfig(env)
	cfg.ops = ops.Default
	cfg.stdin = bytes.NewReader(in)
	cfg.isTerminal = func(io.Writer) bool { return tty }
	var out, errOut bytes.Buffer
	code = execute(BuildInfo{Version: "v0.0.0-test"}, cfg, strings.Fields(line), &out, &errOut)
	return code, out.Bytes(), errOut.String()
}

// pipeDocs makes a.pxo and b.pxo, with a few pixels, in a new directory.
func pipeDocs(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	for _, l := range []string{"new a.pxo --size 8x8", "rect 1,1 3,4 red -f a.pxo", "frame add -f a.pxo", "new b.pxo --size 8x8"} {
		if code, _, e := pipe(t, nil, false, nil, l); code != 0 {
			t.Fatalf("%s: %s", l, e)
		}
	}
}

// TestExportStdout: - gives the bytes that a file would have, and nothing else.
func TestExportStdout(t *testing.T) {
	pipeDocs(t)
	for _, c := range []struct{ name, line, stderr string }{
		{"f.png", "export a.pxo %s --format png --scale 2", ""},
		{"f.svg", "export a.pxo %s --format svg", ""},
		{"f.json", "export a.pxo %s --format json", ""},
		{"f.gif", "export a.pxo %s --format gif", ""},
		{"f.jpg", "export a.pxo %s --format jpg", "warning: "},
		{"s.png", "export a.pxo %s --format png --sheet row", ""},
		{"p.png", "export a.pxo b.pxo --out %s --format png --sheet packed", "warning: "},
		{"t.gif", "export a.pxo --timelapse %s --format gif", ""},
	} {
		if code, _, e := pipe(t, nil, false, nil, strings.Replace(c.line, "%s", c.name, 1)); code != 0 {
			t.Fatalf("%s: %s", c.name, e)
		}
		code, out, e := pipe(t, nil, false, nil, strings.Replace(c.line, "%s", "-", 1))
		if code != 0 || c.stderr == "" && e != "" || !strings.HasPrefix(e, c.stderr) {
			t.Errorf("%s to stdout: exit %d, stderr %q", c.name, code, e)
		}
		if want := readFile(t, c.name); !bytes.Equal(out, want) {
			t.Errorf("%s: stdout has %d bytes, the file %d, or they differ", c.name, len(out), len(want))
		}
	}
	if _, err := os.Stat("-"); err == nil {
		t.Error("a file called - was written")
	}
	// ./- is still a file.
	if code, out, e := pipe(t, nil, false, nil, "export a.pxo ./- --format png"); code != 0 || string(out) != "./-\n" {
		t.Errorf("./-: exit %d, stdout %q, stderr %q", code, out, e)
	}
}

func TestExportStdoutRefused(t *testing.T) {
	pipeDocs(t)
	for _, c := range []struct {
		line string
		tty  bool
		env  map[string]string
		want string
	}{
		{line: "export a.pxo -", want: "needs --format"},
		{line: "export a.pxo - --format png --json", want: "can't both go to stdout"},
		{line: "export a.pxo - --format png", env: map[string]string{"PIXOPHER_JSON": "1"}, want: "can't both go to stdout"},
		{line: "export a.pxo - --format png --all-frames", want: "stdout takes one file"},
		{line: "export a.pxo b.pxo --out - --format png", want: "stdout takes one file"},
		{line: "export a.pxo - --format png --sheet row --atlas s.json", want: "atlas"},
		{line: "export a.pxo s.png --sheet row --atlas -", want: "the atlas can't go to stdout"},
		{line: "export a.pxo - --format png", tty: true, want: "a terminal can't show a png file"},
	} {
		code, out, e := pipe(t, nil, c.tty, c.env, c.line)
		if code != 1 || !strings.Contains(e+string(out), c.want) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, want %q", c.line, code, out, e, c.want)
		}
		if strings.HasPrefix(e, "error") && len(out) > 0 {
			t.Errorf("%s: %q on stdout of a refused export", c.line, out)
		}
	}
	if code, out, e := pipe(t, nil, true, nil, "export a.pxo - --format svg"); code != 0 || !bytes.HasPrefix(out, []byte("<svg")) {
		t.Errorf("svg in a terminal: exit %d, stdout %.20q, stderr %q", code, out, e)
	}
	for _, f := range []string{"-", "s.png"} {
		if _, err := os.Stat(f); err == nil {
			t.Errorf("a refused export wrote %s", f)
		}
	}
}

// TestImportStdin: an image on stdin gives the document that its file gives.
func TestImportStdin(t *testing.T) {
	pipeDocs(t)
	gem := readFile(t, filepath.Join(imagesDir, "gem.png"))
	copyImages(t, ".", "gem.png")
	if code, _, e := pipe(t, nil, false, nil, "import gem.png file.pxo"); code != 0 {
		t.Fatal(e)
	}
	code, out, e := pipe(t, gem, false, nil, "import - piped.pxo --json")
	if code != 0 || !json.Valid(out) {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, e)
	}
	if !bytes.Equal(readFile(t, "file.pxo"), readFile(t, "piped.pxo")) {
		t.Error("the image on stdin made another document than the file")
	}

	before := readFile(t, "a.pxo")
	if code, _, e := pipe(t, gem, false, nil, "layer import - gem -f a.pxo --palette keep"); code != 0 {
		t.Fatal(e)
	}
	if bytes.Equal(before, readFile(t, "a.pxo")) {
		t.Error("layer import - changed nothing")
	}
	for _, l := range []string{"undo -f a.pxo", "redo -f a.pxo", "undo -f a.pxo"} {
		if code, _, e := pipe(t, nil, false, nil, l); code != 0 {
			t.Fatalf("%s: %s", l, e)
		}
	}
	_, shown, _ := pipe(t, nil, false, nil, "info -f a.pxo")
	if strings.Contains(string(shown), "gem") {
		t.Errorf("undo left the layer:\n%s", shown)
	}

	for _, c := range []struct{ in, line, want string }{
		{"", "import - empty.pxo", "stdin is empty"},
		{"not an image", "import - bad.pxo", "error["},
		{"layer import - gem", "run -f a.pxo", "can't be read from stdin here"},
	} {
		if code, _, e := pipe(t, []byte(c.in), false, nil, c.line); code == 0 || !strings.Contains(e, c.want) {
			t.Errorf("%s: exit %d, stderr %q, want %q", c.line, code, e, c.want)
		}
	}
}
