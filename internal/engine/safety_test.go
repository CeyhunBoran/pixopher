package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// TestUndoAcrossWidthsKeepsTheLogRight: one undo or redo of several steps
// that change the canvas width writes entries that every earlier rev can
// still be rebuilt from.
func TestUndoAcrossWidthsKeepsTheLogRight(t *testing.T) {
	path := newFile(t) // 8x8
	revs := map[int]string{0: withoutRev(read(t, path))}
	for i, line := range []string{"px 7,7 o", "resize 16,8", "rect 9,1 7,6 o", "crop 8,0 5,8", "px 4,7 o", "rotate 90 --all", "px 7,4 o"} {
		apply(t, path, "cli", calls(t, line))
		revs[i+1] = withoutRev(read(t, path))
	}
	last := len(revs) - 1
	check := func(when string) {
		t.Helper()
		d, chain, err := Direct{}.History(path)
		if err != nil {
			t.Fatal(err)
		}
		for rev := range d.Rev {
			// Undo walks back through the states and redo forward again.
			state := rev % (2 * last)
			if state > last {
				state = 2*last - state
			}
			at, err := history.At(d, chain, rev)
			if err != nil {
				t.Fatalf("after %s: At(%d): %v", when, rev, err)
			}
			if got := withoutRev(serialize(t, at)); got != revs[state] {
				t.Errorf("after %s: rev %d is\n%s\nwant\n%s", when, rev, got, revs[state])
			}
		}
	}
	for range 2 {
		undo(t, path, "cli", history.Request{N: last})
		check("undo")
		undo(t, path, "cli", history.Request{Redo: true, N: last})
		check("redo")
	}
	if got := withoutRev(read(t, path)); got != revs[last] {
		t.Errorf("ends at\n%s\nwant\n%s", got, revs[last])
	}
}

// TestEntryOfAnotherWidthIsRefused: an entry packed for the wrong width is
// no_history, never a picture with its pixels in the wrong places.
func TestEntryOfAnotherWidthIsRefused(t *testing.T) {
	path := newFile(t)
	apply(t, path, "cli", calls(t, "px 5,0 o"))
	apply(t, path, "cli", calls(t, "px 6,0 o"))
	log := pxofile.LogPath(path)
	entries, err := pxofile.ReadLog(log)
	if err != nil {
		t.Fatal(err)
	}
	pixels, err := pxofile.DecodePixels(entries[1].Undo.Pixels)
	if err != nil {
		t.Fatal(err)
	}
	entries[1].Undo.Pixels = pxofile.EncodePixels(pixels, 7)
	data, err := pxofile.MarshalEntries(entries)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(log, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (Direct{}).Restore(path, "1", as("cli")); errs.CodeOf(err) != errs.NoHistory {
		t.Errorf("restore: %v, want no_history", err)
	}
}

func symlink(t *testing.T, to, link string) {
	t.Helper()
	if err := os.Symlink(to, link); err != nil {
		t.Skip("no symbolic links here:", err)
	}
}

// TestLinkedDocument: a write through a link changes the file it leads to,
// with one lock and one log for both names.
func TestLinkedDocument(t *testing.T) {
	target := newFile(t)
	dir := t.TempDir()
	symlink(t, target, filepath.Join(dir, "far.pxo"))
	link := filepath.Join(dir, "near.pxo")
	symlink(t, "far.pxo", link) // relative, and a link to a link

	apply(t, target, "cli", calls(t, "px 0,0 o"))
	apply(t, link, "cli", calls(t, "px 1,1 o"))
	d, err := Direct{}.Load(target)
	if err != nil {
		t.Fatal(err)
	}
	if d.Rev != 2 || d.Pixels(0, 0)[1*d.W+1] == doc.Transparent {
		t.Errorf("the linked file is at rev %d and lacks the change", d.Rev)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link is gone: %v, %v", fi, err)
	}
	if exists(pxofile.LogPath(link)) || exists(LockPath(link)) {
		t.Error("a log or lock was made next to the link")
	}
	if _, chain, err := (Direct{}).History(link); err != nil || len(chain.Entries) != 2 {
		t.Errorf("history through the link: %d entries, %v", len(chain.Entries), err)
	}
	undo(t, link, "cli", history.Request{N: 2})

	release, err := Lock(link, opts().LockTimeout)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := (Direct{}).Apply(target, []Step{calls(t, "px 2,2 o")}, opts()); errs.CodeOf(err) != errs.Locked {
		t.Errorf("a lock through the link doesn't hold the file: %v", err)
	}
}

// TestCreateThroughADanglingLink makes the file that the link names.
func TestCreateThroughADanglingLink(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "link.pxo")
	symlink(t, "real.pxo", link)
	if _, err := (Direct{}).Create(link, newCall(t, link, "--size", "4x4"), opts()); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(filepath.Join(dir, "real.pxo")); err != nil || !fi.Mode().IsRegular() {
		t.Errorf("real.pxo: %v, %v", fi, err)
	}
}

// TestUnwritableLogChangesNothing: an error must mean that a retry is safe.
func TestUnwritableLogChangesNothing(t *testing.T) {
	path := newFile(t)
	if err := os.Mkdir(pxofile.LogPath(path), 0o755); err != nil {
		t.Fatal(err)
	}
	before := read(t, path)
	_, err := Direct{}.Apply(path, []Step{calls(t, "px 0,0 o")}, opts())
	if errs.CodeOf(err) != errs.IO {
		t.Errorf("err = %v, want io", err)
	}
	if string(read(t, path)) != string(before) {
		t.Error("the document changed")
	}
}

// TestLogFailsAfterTheWrite: once the document is written the command has
// worked, and a warning says what is lost.
func TestLogFailsAfterTheWrite(t *testing.T) {
	const full = "/dev/full" // opens, and fails every write as a full disk does
	if !exists(full) {
		t.Skip("no " + full)
	}
	path := newFile(t)
	symlink(t, full, pxofile.LogPath(path))
	committed := false
	o := opts()
	o.OnCommit = func(Commit) { committed = true }
	res, err := Direct{}.Apply(path, []Step{calls(t, "px 0,0 o")}, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "can't be undone") {
		t.Errorf("warnings %q", res.Warnings)
	}
	if d, err := (Direct{}).Load(path); err != nil || d.Rev != 1 || !committed {
		t.Errorf("document %v, %v, committed %v", d, err, committed)
	}
}

// TestOutsideEditDuringARun: a file that changed since the command read it is
// kept, and the command fails.
func TestOutsideEditDuringARun(t *testing.T) {
	path := newFile(t)
	edited := strings.Replace(string(read(t, path)), "rev = 0", "rev = 7", 1)
	o := opts()
	o.OnOp = func(OpEvent) {
		if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
			t.Error(err)
		}
	}
	_, err := Direct{}.Apply(path, []Step{calls(t, "px 0,0 o")}, o)
	if errs.CodeOf(err) != errs.RevConflict {
		t.Errorf("err = %v, want rev_conflict", err)
	}
	if string(read(t, path)) != edited || exists(pxofile.LogPath(path)) {
		t.Error("the outside edit was overwritten, or a log was written")
	}
}
