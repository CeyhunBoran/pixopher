package engine

import (
	"bytes"
	"slices"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// calls is a step of script lines.
func calls(t *testing.T, lines ...string) Step {
	t.Helper()
	var s Step
	for _, l := range lines {
		s.Calls = append(s.Calls, builtinCall(t, l))
	}
	return s
}

// TestCanvasSizeHistory: undo, redo and rebuilding an earlier rev work
// across steps that change the canvas size (D123).
func TestCanvasSizeHistory(t *testing.T) {
	path := newFile(t) // 8x8
	var revs [][]byte
	do := func(lines ...string) {
		revs = append(revs, read(t, path))
		apply(t, path, "cli", calls(t, lines...))
	}
	do("px 7,7 o 1,1 o")
	do("resize 16,12")
	do("px 15,11 o")
	do("crop 1,1 4,3") // loses 7,7 and 15,11
	do("resize 10,10 --anchor c")
	do("rotate 90 --all", "resize 3,20", "scale 2 --all")
	final := read(t, path)

	d, chain, err := Direct{}.History(path)
	if err != nil {
		t.Fatal(err)
	}
	for rev, want := range revs {
		at, err := history.At(d, chain, rev)
		if err != nil {
			t.Fatalf("At(%d): %v", rev, err)
		}
		got, err := pxofile.Serialize(at)
		if err != nil {
			t.Fatal(err)
		}
		sameDoc(t, got, want)
	}

	for _, want := range slices.Backward(revs) {
		undo(t, path, "cli", history.Request{})
		sameDoc(t, read(t, path), want)
	}
	undo(t, path, "cli", history.Request{Redo: true, N: len(revs)})
	sameDoc(t, read(t, path), final)
}

// TestUndoResizeConflict: a resize isn't undone over what was drawn on the
// canvas it added, unless forced, and a forced undo can itself be undone
// with the entry's redo.
func TestUndoResizeConflict(t *testing.T) {
	path := newFile(t)
	small := read(t, path)
	apply(t, path, "ann", calls(t, "resize 16,16"))
	apply(t, path, "bob", calls(t, "px 12,12 o"))
	drawn := read(t, path)

	e := undoErr(t, path, "ann", history.Request{}, errs.UndoConflict)
	conf, ok := e.Details.(history.Conflict)
	if !ok || conf.Count != 1 || len(conf.Pixels) != 1 || conf.Pixels[0] != [4]int{0, 0, 12, 12} {
		t.Fatalf("details = %#v", e.Details)
	}
	if !bytes.Equal(read(t, path), drawn) {
		t.Fatal("the refused undo changed the document")
	}
	undo(t, path, "ann", history.Request{Force: true})
	sameDoc(t, read(t, path), small)
	undo(t, path, "ann", history.Request{Redo: true})
	d, err := pxofile.Parse(read(t, path))
	if err != nil {
		t.Fatal(err)
	}
	if d.W != 16 || d.H != 16 {
		t.Fatalf("size %dx%d after redo", d.W, d.H)
	}
}

// TestUndoAcrossResize: an entry written for another canvas size can't be
// undone, forced or not.
func TestUndoAcrossResize(t *testing.T) {
	path := newFile(t)
	apply(t, path, "ann", calls(t, "px 1,1 o"))
	apply(t, path, "bob", calls(t, "resize 16,16"))
	_ = undoErr(t, path, "ann", history.Request{}, errs.UndoConflict)
	_ = undoErr(t, path, "ann", history.Request{Force: true}, errs.UndoConflict)
}

// TestUnchangedCanvas: a resize to the same size and a crop of the whole
// canvas write nothing, and a skipped call that failed leaves a resize
// before it as it was.
func TestUnchangedCanvas(t *testing.T) {
	path := newFile(t)
	orig := read(t, path)
	apply(t, path, "cli", calls(t, "resize 8,8", "crop 0,0 8,8", "scale 1 --all", "shift 0,0"))
	if !bytes.Equal(read(t, path), orig) {
		t.Fatalf("document changed:\n%s", read(t, path))
	}

	s := calls(t, "px 7,7 o", "resize 4,4", "crop 0,0 9,9", "px 3,3 o")
	o := opts()
	o.ContinueOnError = true
	res, err := Direct{}.Apply(path, []Step{s}, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 1 {
		t.Fatalf("warnings = %v", res.Warnings)
	}
	d, err := pxofile.Parse(read(t, path))
	if err != nil {
		t.Fatal(err)
	}
	if d.W != 4 || d.H != 4 || d.Pixel(0, 0, 3, 3) != 1 {
		t.Fatalf("size %dx%d, pixel %d", d.W, d.H, d.Pixel(0, 0, 3, 3))
	}
	undo(t, path, "cli", history.Request{})
	sameDoc(t, read(t, path), orig)
}
