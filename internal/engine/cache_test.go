package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// writeBlank writes an empty w x w document at path.
func writeBlank(t *testing.T, path string, w int) []byte {
	t.Helper()
	d, err := doc.New(w, w)
	if err != nil {
		t.Fatal(err)
	}
	data, err := pxofile.Serialize(d)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCacheHandsOutOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.pxo")
	data := writeBlank(t, path, 4)
	var c Cache
	c.Warm(path)
	if d := c.take(path, data); d == nil || d.W != 4 {
		t.Fatalf("take = %v, want the warmed document", d)
	}
	if d := c.take(path, data); d != nil {
		t.Fatal("the document was handed out twice: a transaction changes it in place")
	}
}

func TestCacheDropsAnOutdatedDocument(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.pxo")
	writeBlank(t, path, 4)
	var c Cache
	c.Warm(path)
	edited := writeBlank(t, path, 5)
	if d := c.take(path, edited); d != nil {
		t.Fatal("take returned the document from before an outside edit")
	}
	c.Warm(path)
	d, err := Direct{Cache: &c}.Load(path)
	if err != nil || d.W != 5 {
		t.Fatalf("Load = %v, %v, want the edited document", d, err)
	}
}

// A held lock is not taken again: flock would block this process on itself.
func TestHeldLockIsNotTakenAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.pxo")
	writeBlank(t, path, 4)
	lock, err := Lock(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	if _, err := os.Stat(LockPath(path)); err != nil {
		t.Fatal(err)
	}
	var opt Options
	held, err := Direct{Held: true}.begin(path, &opt)
	if err != nil {
		t.Fatal(err)
	}
	held.release()
}
