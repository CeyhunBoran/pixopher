package engine

import (
	"errors"
	"os"
	"strconv"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// withoutView is the document in data with rev 0 and the default view
// settings, which restore leaves alone (D150, D154).
func withoutView(t *testing.T, data []byte) string {
	t.Helper()
	d, err := pxofile.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	d.Rev = 0
	d.SetView(doc.View{})
	out, err := pxofile.Serialize(d)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func restore(t *testing.T, path, to string) Result {
	t.Helper()
	res, err := Direct{}.Restore(path, to, opts())
	if err != nil {
		t.Fatalf("restore %s: %v", to, err)
	}
	return res
}

// TestRestoreEveryRev: restoring any rev of a history that changes pixels,
// the palette, layers, frames and links gives that rev's document apart from
// rev and view settings, and undoing the restore gives the document before
// it back byte for byte apart from rev (the apply-then-undo identity, D154).
func TestRestoreEveryRev(t *testing.T) {
	path := newFile(t)
	snap := map[int][]byte{0: read(t, path)}
	for _, line := range richHistory {
		apply(t, path, "cli", bstep(t, "", line))
		d, err := Direct{}.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		snap[d.Rev] = read(t, path)
	}
	for r := range len(richHistory) + 1 {
		before := read(t, path)
		d, err := Direct{}.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		res := restore(t, path, strconv.Itoa(r))
		if res.Restored == nil || *res.Restored != r {
			t.Fatalf("restore %d: restored = %v", r, res.Restored)
		}
		if got, want := withoutView(t, read(t, path)), withoutView(t, snap[r]); got != want {
			t.Fatalf("restore %d:\n%s\nwant:\n%s", r, got, want)
		}
		if res.Rev == d.Rev {
			continue // the restore changed nothing and wrote nothing
		}
		undo(t, path, "cli", history.Request{N: 1})
		if got, want := withoutRev(read(t, path)), withoutRev(before); got != want {
			t.Fatalf("restore %d, then undo:\n%s\nwant:\n%s", r, got, want)
		}
	}
}

// TestRestoreNothingWritesNothing: restoring the rev the document is at
// writes no entry (D32).
func TestRestoreNothingWritesNothing(t *testing.T) {
	path := newFile(t)
	apply(t, path, "cli", bstep(t, "", "px 0,0 o"))
	res := restore(t, path, "1")
	if res.Rev != 1 || res.Changed != 0 {
		t.Fatalf("res = %+v", res)
	}
	log, _ := pxofile.ReadLog(pxofile.LogPath(path))
	if len(log) != 1 {
		t.Fatalf("%d entries", len(log))
	}
}

// TestCheckpoint: a checkpoint takes a rev of its own and changes nothing
// else; undo skips it, so it reverts the drawing before it, and it doesn't
// clear the redo stack. restore takes its name, a name used again moves,
// and the newest one wins.
func TestCheckpoint(t *testing.T) {
	path := newFile(t)
	apply(t, path, "cli", bstep(t, "", "px 0,0 o"))
	drawn := read(t, path)
	res, err := Direct{}.Checkpoint(path, "dot", opts())
	if err != nil || res.Rev != 2 || res.Checkpoint != "dot" || res.Changed != 0 {
		t.Fatalf("checkpoint: %+v, %v", res, err)
	}
	sameDoc(t, read(t, path), drawn)
	log, _ := pxofile.ReadLog(pxofile.LogPath(path))
	if e := log[len(log)-1]; e.Kind != pxofile.KindCheckpoint || e.Name != "dot" || e.Rev != 2 {
		t.Fatalf("entry = %+v", e)
	}

	apply(t, path, "cli", bstep(t, "", "px 1,1 o"))
	undo(t, path, "cli", history.Request{N: 1})
	if _, err := (Direct{}).Checkpoint(path, "after", opts()); err != nil {
		t.Fatal(err)
	}
	undo(t, path, "cli", history.Request{Redo: true, N: 1}) // the stack survived the checkpoint
	undo(t, path, "cli", history.Request{N: 2})             // the second dot, then the first
	if res := restore(t, path, "dot"); res.Changed != 1 || *res.Restored != 2 {
		t.Fatalf("restore dot: %+v", res)
	}
	sameDoc(t, read(t, path), drawn)

	res, err = Direct{}.Checkpoint(path, "dot", opts())
	if err != nil || len(res.Warnings) != 1 {
		t.Fatalf("moved checkpoint: %+v, %v", res, err)
	}
	_, chain, _ := Direct{}.History(path)
	if rev, _ := chain.Checkpoint("dot"); rev != res.Rev {
		t.Fatalf("dot at %d, want %d", rev, res.Rev)
	}
}

// TestCheckpointRestoreErrors covers the names and revs that are refused.
func TestCheckpointRestoreErrors(t *testing.T) {
	path := newFile(t)
	apply(t, path, "cli", bstep(t, "", "px 0,0 o"))
	for _, c := range []struct {
		name string
		code errs.Code
	}{
		{"", errs.Usage}, {"12", errs.Usage}, {" pad", errs.Usage}, {"a\tb", errs.Usage},
		{string(make([]byte, history.MaxCheckpointName+1)), errs.Usage},
	} {
		_, err := Direct{}.Checkpoint(path, c.name, opts())
		if e, ok := errors.AsType[*errs.Error](err); !ok || e.Code != c.code || e.Arg != "name" {
			t.Errorf("checkpoint %q: %v", c.name, err)
		}
	}
	for _, c := range []struct {
		to   string
		code errs.Code
	}{
		{"2", errs.OutOfBounds}, {"99999999999999999999", errs.OutOfBounds}, {"nope", errs.NoHistory},
	} {
		_, err := Direct{}.Restore(path, c.to, opts())
		if e, ok := errors.AsType[*errs.Error](err); !ok || e.Code != c.code || e.Arg != "to" {
			t.Errorf("restore %q: %v", c.to, err)
		}
	}
	// A rev the log can't reach.
	if err := os.Remove(pxofile.LogPath(path)); err != nil {
		t.Fatal(err)
	}
	_, err := Direct{}.Restore(path, "0", opts())
	if e, ok := errors.AsType[*errs.Error](err); !ok || e.Code != errs.NoHistory || e.Arg != "to" {
		t.Errorf("restore without a log: %v", err)
	}
}
