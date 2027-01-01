package engine

import (
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
)

// TestUndoData: data on one thing doesn't stand in the way of an undo of
// another's, and a step that made what has data since can't be undone, as the
// document would have data on nothing.
func TestUndoData(t *testing.T) {
	path := potionFile(t)
	apply(t, path, "a", lines(t, "data set anchor:cork radius=24"))
	apply(t, path, "b", lines(t, "data set part:bubble solid=true", "region set lip 6,0 4,1"))
	undo(t, path, "a", history.Request{})
	d := load(t, path)
	if len(d.Data) != 1 || d.Data["part:bubble"]["solid"] != true {
		t.Fatalf("after a's undo the data is %v", d.Data)
	}

	apply(t, path, "a", lines(t, "data set doc id=24"))
	apply(t, path, "b", lines(t, `data set doc id="24"`))
	if _, err := (Direct{}).Undo(path, history.Request{N: 1, Author: "a"}, opts()); errs.CodeOf(err) != errs.UndoConflict {
		t.Errorf("an undo of data that another author changed: %v", err)
	}

	for made, on := range map[string]string{
		"part add dot o": "part:dot", "anchor set tip 1,1": "anchor:tip", "region set head 1,1 2,2": "region:head",
		"anchor set foot 1,5 --part bubble": "part:bubble/foot",
	} {
		t.Run(on, func(t *testing.T) {
			path := potionFile(t)
			apply(t, path, "a", lines(t, made))
			apply(t, path, "b", lines(t, "data set "+on+" n=1"))
			before := string(read(t, path))
			for _, force := range []bool{false, true} {
				_, err := (Direct{}).Undo(path, history.Request{N: 1, Author: "a", Force: force}, opts())
				if errs.CodeOf(err) != errs.UndoConflict || !strings.Contains(err.Error(), on) {
					t.Errorf("force %v: %v", force, err)
				}
			}
			if string(read(t, path)) != before {
				t.Error("a refused undo changed the file")
			}
		})
	}
}
