package engine

import (
	"os"
	"testing"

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
