package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// body returns a main.go from `package main` on, with the build path
// normalized, so that only the doc comment may differ between the mains.
func body(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	i := strings.Index(s, "\npackage main\n")
	if i < 0 {
		t.Fatalf("%s: no package clause", path)
	}
	return strings.ReplaceAll(s[i:], "./cmd/pxo\n", "./cmd/pixopher\n")
}

// TestMainsMatch checks that cmd/pxo and cmd/pixopher stay the same main.
func TestMainsMatch(t *testing.T) {
	pxo := body(t, "main.go")
	pixopher := body(t, filepath.Join("..", "pixopher", "main.go"))
	if pxo != pixopher {
		t.Fatalf("cmd/pxo/main.go differs from cmd/pixopher/main.go below the doc comment:\n--- pxo\n%s\n--- pixopher\n%s", pxo, pixopher)
	}
}

// TestBothBuild builds both binaries without cgo and checks they print the
// same version line.
func TestBothBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("builds binaries")
	}
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go not on PATH")
	}
	dir := t.TempDir()
	build := exec.Command(gobin, "build", "-buildvcs=false", "-o", dir, "./cmd/pixopher", "./cmd/pxo")
	build.Dir = filepath.Join("..", "..")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	var outs [2][]byte
	for i, name := range []string{"pixopher", "pxo"} {
		out, err := exec.Command(filepath.Join(dir, name+exe), "version").Output()
		if err != nil {
			t.Fatalf("%s version: %v", name, err)
		}
		outs[i] = out
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Fatalf("version differs: pixopher %q, pxo %q", outs[0], outs[1])
	}
	if want := "pixopher dev\n"; string(outs[1]) != want {
		t.Fatalf("pxo version = %q, want %q", outs[1], want)
	}
	checkStreams(t, filepath.Join(dir, "pxo"+exe))
}

// checkStreams runs the built program as a shell would: results are on stdout,
// errors on stderr or, with --json, on stdout, and the exit code tells them apart.
func checkStreams(t *testing.T, bin string) {
	dir := t.TempDir()
	pxo := func(stdin []byte, args ...string) (code int, stdout []byte, stderr string) {
		t.Helper()
		cmd := exec.Command(bin, args...)
		cmd.Dir = dir
		// Settings of the person who runs the test would change the output.
		cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "PIXOPHER_") })
		cmd.Stdin = bytes.NewReader(stdin)
		var out, errOut bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errOut
		if err := cmd.Run(); err != nil {
			if _, ok := errors.AsType[*exec.ExitError](err); !ok {
				t.Fatalf("pxo %v: %v", args, err)
			}
		}
		return cmd.ProcessState.ExitCode(), out.Bytes(), errOut.String()
	}

	if code, out, e := pxo(nil, "new", "a.pxo", "--size", "8x8"); code != 0 || string(out) != "ok rev 0  +0px\n" || e != "" {
		t.Errorf("new: exit %d, stdout %q, stderr %q", code, out, e)
	}
	if code, out, e := pxo(nil, "show", "--nope"); code != 1 || len(out) > 0 || !strings.HasPrefix(e, "error[usage]: ") {
		t.Errorf("usage error: exit %d, stdout %q, stderr %q", code, out, e)
	}
	if code, out, e := pxo(nil, "info", "none.pxo", "--json"); code != 4 || e != "" || !strings.HasPrefix(string(out), `{"ok":false,"error":{"code":"no_file"`) {
		t.Errorf("error with --json: exit %d, stdout %q, stderr %q", code, out, e)
	}

	// An image goes out through one pipe and in through another unharmed.
	if code, _, e := pxo(nil, "rect", "1,1", "3,4", "red"); code != 0 {
		t.Fatalf("rect: %s", e)
	}
	_, want, _ := pxo(nil, "show", "a.pxo")
	code, png, e := pxo(nil, "export", "a.pxo", "-", "--format", "png")
	if code != 0 || e != "" || !bytes.HasPrefix(png, []byte("\x89PNG\r\n")) {
		t.Fatalf("export -: exit %d, stdout %.10q, stderr %q", code, png, e)
	}
	if code, _, e := pxo(png, "import", "-", "b.pxo", "--palette", "default"); code != 0 {
		t.Fatalf("import -: exit %d, stderr %q", code, e)
	}
	if _, got, _ := pxo(nil, "show", "b.pxo"); !bytes.Equal(got, want) {
		t.Errorf("after two pipes:\n%s\nwant:\n%s", got, want)
	}
}
