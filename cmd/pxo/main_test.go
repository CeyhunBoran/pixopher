package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

// TestMainsMatch checks that cmd/pxo and cmd/pixopher stay the same main (D73).
func TestMainsMatch(t *testing.T) {
	pxo := body(t, "main.go")
	pixopher := body(t, filepath.Join("..", "pixopher", "main.go"))
	if pxo != pixopher {
		t.Fatalf("cmd/pxo/main.go differs from cmd/pixopher/main.go below the doc comment:\n--- pxo\n%s\n--- pixopher\n%s", pxo, pixopher)
	}
}

// TestBothBuild builds both binaries without cgo and checks they print the
// same version line (D73).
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
	if want := "pixopher dev (commit none, built unknown)\n"; string(outs[1]) != want {
		t.Fatalf("pxo version = %q, want %q", outs[1], want)
	}
}
