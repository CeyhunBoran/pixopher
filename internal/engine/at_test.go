package engine

import (
	"bytes"
	"errors"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// TestHistoryAtRebuildsEveryRev: after a long run of steps that change
// pixels, the palette, layers, frames and links, with undo and redo among
// them, history.At gives back, for every rev, exactly the bytes the document
// had when it was at that rev (D115).
func TestHistoryAtRebuildsEveryRev(t *testing.T) {
	path := newFile(t)
	snap := map[int][]byte{0: read(t, path)}
	rev := func() int {
		d, err := Direct{}.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		return d.Rev
	}
	save := func() { snap[rev()] = read(t, path) }

	for _, line := range richHistory {
		apply(t, path, "cli", bstep(t, "", line))
		save()
	}
	// One transaction of two steps: only its last rev is a snapshot.
	apply(t, path, "cli", bstep(t, "a", "px 0,0 b"), bstep(t, "b", "px 1,0 b"))
	save()
	undo(t, path, "cli", history.Request{N: 3})
	save()
	undo(t, path, "cli", history.Request{Redo: true, N: 2})
	save()
	undo(t, path, "cli", history.Request{Step: true})
	save()
	apply(t, path, "cli", bstep(t, "", "px 2,0 b"))
	save()

	d, chain, err := Direct{}.History(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap) < 25 {
		t.Fatalf("only %d snapshots", len(snap))
	}
	for r, want := range snap {
		got, err := history.At(d, chain, r)
		if err != nil {
			t.Fatalf("At(%d): %v", r, err)
		}
		data, err := pxofile.Serialize(got)
		if err != nil {
			t.Fatalf("At(%d): %v", r, err)
		}
		if !bytes.Equal(data, want) {
			t.Fatalf("At(%d) is not the document at rev %d:\n%s\nwant:\n%s", r, r, data, want)
		}
	}
	// The document passed in is left alone.
	if data, _ := pxofile.Serialize(d); !bytes.Equal(data, read(t, path)) {
		t.Fatal("At changed the document it was given")
	}
}

// richHistory is a run of single-op steps that change pixels, the palette,
// layers, frames and links.
var richHistory = []string{
	"palette add k #ffcc99 skin",
	"px 0,0 o 1,1 k 2,2 o",
	"layer add shine",
	"layer use shine",
	"px 3,3 o 4,3 k",
	"frame add",
	"frame add",
	"frame add",
	"cel link shine 1-3 0",
	"px 5,5 o --layer shine --frame 2",
	"cel unlink shine 2",
	"layer dup shine",
	"layer add under --below shine",
	"layer mv shine 0",
	"frame mv 0 2",
	"frame rm 0",
	"frame add --after 1 --dup",
	"palette set o #333333",
	"palette rename o outline",
	"palette add b #3b5dc9 blue",
	"px 6,6 b 7,7 b",
	"palette rm k --replace outline",
	"layer rm under",
	"layer merge shine --into main",
	"clear",
}

// bstep is a step of real ops (builtinCall) with a caption.
func bstep(t testing.TB, msg string, lines ...string) Step {
	s := Step{Msg: msg}
	for _, l := range lines {
		s.Calls = append(s.Calls, builtinCall(t, l))
	}
	return s
}

func TestHistoryAtErrors(t *testing.T) {
	path := newFile(t)
	apply(t, path, "cli", bstep(t, "", "px 0,0 o"))
	apply(t, path, "cli", bstep(t, "", "px 1,0 o"))
	d, chain, err := Direct{}.History(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := history.At(d, chain, 3); !isCode(err, errs.OutOfBounds) {
		t.Errorf("rev above the document: %v", err)
	}
	if _, err := history.At(d, chain, -1); !isCode(err, errs.OutOfBounds) {
		t.Errorf("negative rev: %v", err)
	}
	// A document whose log is gone can't go back.
	if _, err := history.At(d, history.Build(nil, d.Rev), 1); !isCode(err, errs.NoHistory) {
		t.Errorf("no log: %v", err)
	}
	// A log that starts late can't reach the revs before it.
	late := history.Build(chain.Entries[1:], d.Rev)
	if _, err := history.At(d, late, 0); !isCode(err, errs.NoHistory) {
		t.Errorf("late log: %v", err)
	}
	if _, err := history.At(d, late, 1); err != nil {
		t.Errorf("rev 1 is reachable: %v", err)
	}
	// The document's own rev needs no history.
	if _, err := history.At(d, history.Build(nil, d.Rev), d.Rev); err != nil {
		t.Errorf("own rev: %v", err)
	}
}

func isCode(err error, code errs.Code) bool {
	e, ok := errors.AsType[*errs.Error](err)
	return ok && e.Code == code
}
