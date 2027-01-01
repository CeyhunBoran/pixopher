package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestSourceGone: once a part is copied or stamped, undo, redo and restore
// don't need the other document.
func TestSourceGone(t *testing.T) {
	house := filepath.Join(t.TempDir(), "house.pxo")
	if err := os.WriteFile(house, read(t, "../../testdata/house.pxo"), 0o644); err != nil {
		t.Fatal(err)
	}
	from := func(name string, args ops.Args) Step {
		op, _ := ops.Default.Lookup(name)
		c := ops.Call{Op: op.(ops.Mutator), Args: args}
		if err := ops.Inline(&c, func(path, _ string) ([]byte, error) { return os.ReadFile(path) }); err != nil {
			t.Fatal(err)
		}
		return Step{Calls: []ops.Call{c}}
	}
	path := potionFile(t)
	states := []string{string(read(t, path))}
	for _, s := range []Step{
		from("part import", ops.Args{"part": house + ":lamp", "add-colors": true}),
		from("stamp", ops.Args{"part": house + ":door", "at": ops.Args{}.Point("at")}),
		from("palette sync", ops.Args{"source": &ops.File{Path: house}}),
	} {
		apply(t, path, "cli", s)
		states = append(states, string(read(t, path)))
	}
	if err := os.Remove(house); err != nil {
		t.Fatal(err)
	}
	for i := len(states) - 2; i >= 0; i-- {
		undo(t, path, "cli", history.Request{})
		sameDoc(t, read(t, path), []byte(states[i]))
	}
	for _, want := range states[1:] {
		undo(t, path, "cli", history.Request{Redo: true})
		sameDoc(t, read(t, path), []byte(want))
	}
	if _, err := (Direct{}).Restore(path, "13", opts()); err != nil {
		t.Fatal(err)
	}
	sameDoc(t, read(t, path), []byte(states[1]))
}

// TestUndoImport: an import can't be undone under data that was set on the
// copy since, and an undo of a sync brings the old copy back with its data.
func TestUndoImport(t *testing.T) {
	path := potionFile(t)
	apply(t, path, "a", lines(t, "part import house.pxo:window"))
	apply(t, path, "b", lines(t, "data set part:window n=1"))
	if _, err := (Direct{}).Undo(path, history.Request{N: 1, Author: "a"}, opts()); errs.CodeOf(err) != errs.UndoConflict {
		t.Errorf("an undo of the import: %v", err)
	}
	before := read(t, path)
	apply(t, path, "a", lines(t, "part sync house.pxo"))
	if d := load(t, path); len(d.Data) != 0 {
		t.Errorf("the synced copy has the data %v", d.Data)
	}
	undo(t, path, "a", history.Request{})
	sameDoc(t, read(t, path), before)
}
