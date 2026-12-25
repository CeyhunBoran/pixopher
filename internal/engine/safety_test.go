package engine

import (
	"os"
	"path/filepath"
	"strconv"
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
	pixels, err := pxofile.DecodePixels(entries[1].Undo.Pixels, 1<<24)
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

	lock, err := Lock(link, opts().LockTimeout)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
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

// TestRestoreWritesOnlyTheDifference: a change of one pixel is restored as one,
// and links and emptied cels come back too.
func TestRestoreWritesOnlyTheDifference(t *testing.T) {
	path := newFile(t)
	var revs []string
	do := func(lines ...string) {
		revs = append(revs, withoutRev(read(t, path)))
		apply(t, path, "cli", calls(t, lines...))
	}
	do("rect 0,0 8,8 o")
	do("px 3,3 #ff0000")
	do("frame add", "frame use 1", "rect 1,1 3,3 #0000ff")
	do("layer add top", "layer use top", "px 0,0 #ff0000", "px 1,0 #0000ff")
	do("clear")
	do("frame add", "cel link main 2 1", "frame use 2", "px 5,5 #ff0000 --layer main")
	do("palette add z #123456 zed", "px 6,6 zed --layer main")
	do("frame rm 0")
	revs = append(revs, withoutRev(read(t, path)))
	last := len(revs) - 1
	for _, to := range []int{2, 1, last, 6, 5, 4, 7, 3, 0, last} {
		if _, err := (Direct{}).Restore(path, strconv.Itoa(to), as("cli")); err != nil {
			t.Fatalf("restore %d: %v", to, err)
		}
		d, err := Direct{}.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		then, chain, err := Direct{}.History(path)
		if err != nil {
			t.Fatal(err)
		}
		at, err := history.At(then, chain, to)
		if err != nil {
			t.Fatal(err)
		}
		at.SetView(d.View()) // restore leaves the view alone
		if got, want := withoutRev(serialize(t, d)), withoutRev(serialize(t, at)); got != want {
			t.Errorf("restore %d:\n%s\nwant\n%s", to, got, want)
		}
	}
}

func TestRestoreOfOnePixelLogsOne(t *testing.T) {
	path := newFile(t)
	apply(t, path, "cli", calls(t, "rect 0,0 8,8 o"))
	apply(t, path, "cli", calls(t, "px 3,3 ."))
	if _, err := (Direct{}).Restore(path, "1", as("cli")); err != nil {
		t.Fatal(err)
	}
	log, err := pxofile.ReadLog(pxofile.LogPath(path))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := pxofile.CountPixels(log[2].Undo.Pixels); err != nil || n != 1 {
		t.Errorf("%d pixels, %v", n, err)
	}
}

// TestReplaceKeepsEverythingWhenItFails: new --force puts the old log back.
func TestReplaceKeepsEverythingWhenItFails(t *testing.T) {
	path := newFile(t)
	apply(t, path, "cli", calls(t, "px 0,0 o"))
	doc0, log0 := read(t, path), read(t, pxofile.LogPath(path))
	if err := os.MkdirAll(filepath.Join(pxofile.LogPath(path)+".old", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	o := opts()
	o.Force = true
	if _, err := (Direct{}).Create(path, newCall(t, path, "--size", "4x4"), o); err == nil {
		t.Fatal("no error")
	}
	if string(read(t, path)) != string(doc0) || string(read(t, pxofile.LogPath(path))) != string(log0) {
		t.Error("the document or its log changed")
	}
	if err := os.RemoveAll(pxofile.LogPath(path) + ".old"); err != nil {
		t.Fatal(err)
	}
	if _, err := (Direct{}).Create(path, newCall(t, path, "--size", "4x4"), o); err != nil {
		t.Fatal(err)
	}
	if exists(pxofile.LogPath(path)) || exists(pxofile.LogPath(path)+".old") {
		t.Error("the old log is still there")
	}
}

// TestNamesThatAreNotUTF8 are refused, because the log can't keep them.
func TestNamesThatAreNotUTF8(t *testing.T) {
	path := newFile(t)
	if _, err := (Direct{}).Checkpoint(path, "caf\xe9", opts()); errs.CodeOf(err) != errs.Usage {
		t.Errorf("checkpoint: %v", err)
	}
	if _, err := (Direct{}).Apply(path, []Step{calls(t, "px 0,0 o")}, as("b\xe9")); errs.CodeOf(err) != errs.Usage {
		t.Errorf("author: %v", err)
	}
}
