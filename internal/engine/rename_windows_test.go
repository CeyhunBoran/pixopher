//go:build windows

package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/errs"
	"golang.org/x/sys/windows"
)

// holdOpen opens path the way a scanner or viewer might: for reading,
// without letting anyone delete or replace it, so a rename over it fails.
func holdOpen(t *testing.T, path string) windows.Handle {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil,
		windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestWriteAtomicWaitsForAHolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.pxo")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := holdOpen(t, path)
	done := make(chan struct{})
	go func() {
		defer close(done)
		time.Sleep(150 * time.Millisecond)
		_ = windows.CloseHandle(h)
	}()
	err := writeAtomic(path, []byte("new"))
	<-done
	if err != nil {
		t.Fatalf("write while held briefly: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "new" {
		t.Fatalf("file holds %q (%v), want new", got, err)
	}
}

func TestWriteAtomicGivesUpOnALongHolder(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.pxo")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := holdOpen(t, path)
	defer func() { _ = windows.CloseHandle(h) }()
	err := writeAtomic(path, []byte("new"))
	if errs.CodeOf(err) != errs.IO {
		t.Fatalf("err %v, want code %s", err, errs.IO)
	}
	tmps, _ := filepath.Glob(filepath.Join(dir, ".a.pxo.tmp*"))
	if len(tmps) != 0 {
		t.Fatalf("temp files left behind: %v", tmps)
	}
}
