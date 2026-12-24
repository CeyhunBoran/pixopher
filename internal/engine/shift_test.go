package engine

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// threeFrames and threeLayers give every slot pixels of its own.
var (
	threeFrames = []string{"frame add", "frame add", "px 1,1 o --frame 0", "px 2,2 o --frame 1", "px 3,3 o --frame 2"}
	threeLayers = []string{"layer add mid", "layer add top", "px 1,1 o --layer main", "px 2,2 o --layer mid", "px 3,3 o --layer top"}
)

// TestUndoMovedCels: an undo or redo that moves cels to other frames or
// layers is an undo_conflict while another author has drawn or linked on
// them, since the drawing would stay behind on another one. A forced one
// goes through, and cels that don't move don't count.
func TestUndoMovedCels(t *testing.T) {
	identical := []string{"px 2,2 o", "frame add --dup"}
	tests := []struct {
		name  string
		setup []string // by "cli", before the step
		step  string   // alice's
		later []string // bob's
		redo  bool     // alice undoes the step before bob draws, then redoes
		moved bool     // whether bob's work is on a cel the step moves
	}{
		{"frame add inside, new frame", threeFrames, "frame add --after 0", []string{"px 5,5 o --frame 1"}, false, true},
		{"frame add inside, shifted frame", threeFrames, "frame add --after 0", []string{"px 5,5 o --frame 2"}, false, true},
		{"frame add inside, below it", threeFrames, "frame add --after 0", []string{"px 5,5 o --frame 0"}, false, false},
		{"frame add dup inside", threeFrames, "frame add --after 0 --dup", []string{"px 5,5 o --frame 2"}, false, true},
		{"frame rm first", threeFrames, "frame rm 0", []string{"px 5,5 o --frame 0"}, false, true},
		{"frame rm of identical frames", identical, "frame rm 0", []string{"px 5,5 o --frame 0"}, false, true},
		{"frame mv", threeFrames, "frame mv 0 1", []string{"px 5,5 o --frame 0"}, false, true},
		{"frame mv, past it", threeFrames, "frame mv 0 1", []string{"px 5,5 o --frame 2"}, false, false},
		{"frame mv, link into it", threeFrames, "frame mv 0 1", []string{"clear --frame 2", "cel link main 2 0"}, false, true},
		{"layer add below", []string{"px 2,2 o"}, "layer add under --below main", []string{"px 5,5 o --layer under"}, false, true},
		{"layer mv", threeLayers, "layer mv top 0", []string{"px 5,5 o --layer mid"}, false, true},
		{"layer mv, past it", threeLayers, "layer mv mid 0", []string{"px 5,5 o --layer top"}, false, false},
		{"layer rm in the middle", threeLayers, "layer rm mid", []string{"px 5,5 o --layer top"}, false, true},
		{"layer dup in the middle", threeLayers, "layer dup main", []string{"px 5,5 o --layer top"}, false, true},
		{"layer merge in the middle", threeLayers, "layer merge mid", []string{"px 5,5 o --layer top"}, false, true},
		{"redo frame rm", threeFrames, "frame rm 0", []string{"px 5,5 o --frame 1"}, true, true},
		{"redo frame mv", threeFrames, "frame mv 0 1", []string{"px 5,5 o --frame 0"}, true, true},
		{"redo layer mv, past it", threeLayers, "layer mv mid 0", []string{"px 5,5 o --layer top"}, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := newFile(t)
			for _, l := range tt.setup {
				apply(t, path, "cli", calls(t, l))
			}
			apply(t, path, "alice", calls(t, tt.step))
			if tt.redo {
				undo(t, path, "alice", history.Request{})
			}
			for _, l := range tt.later {
				apply(t, path, "bob", calls(t, l))
			}
			before := read(t, path)

			req := history.Request{Redo: tt.redo}
			if !tt.moved {
				undo(t, path, "alice", req)
				return
			}
			e := undoErr(t, path, "alice", req, errs.UndoConflict)
			conf, ok := e.Details.(history.Conflict)
			if !ok || conf.Count == 0 || len(conf.Txs) == 0 {
				t.Fatalf("%v, details = %#v", e, e.Details)
			}
			sameDoc(t, read(t, path), before)

			req.Force = true
			undo(t, path, "alice", req)
			d, chain, err := Direct{}.History(path)
			if err != nil {
				t.Fatal(err)
			}
			got, err := history.At(d, chain, d.Rev-1)
			if err != nil {
				t.Fatal(err)
			}
			data, err := pxofile.Serialize(got)
			if err != nil {
				t.Fatal(err)
			}
			sameDoc(t, data, before)
		})
	}
}

// TestUndoMovedCelsUntouched: moving steps undo and redo without a conflict
// while nothing was drawn on the cels they moved, also several at once, after
// work that has been undone since, and after another author's palette change
// renumbered the colors.
func TestUndoMovedCelsUntouched(t *testing.T) {
	path := newFile(t)
	for _, l := range []string{"palette add k #ffcc99 skin", "frame add", "frame add", "px 1,1 k --frame 0", "px 2,2 k --frame 2"} {
		apply(t, path, "cli", calls(t, l))
	}
	before := read(t, path)
	apply(t, path, "alice", calls(t, "frame add --after 0 --dup"))
	apply(t, path, "alice", calls(t, "frame mv 0 3"))
	after := read(t, path)

	apply(t, path, "bob", calls(t, "px 5,5 k --frame 1"))
	undo(t, path, "bob", history.Request{})
	undo(t, path, "alice", history.Request{N: 2})
	sameDoc(t, read(t, path), before)
	undo(t, path, "alice", history.Request{Redo: true, N: 2})
	sameDoc(t, read(t, path), after)
	undo(t, path, "alice", history.Request{})
	undo(t, path, "alice", history.Request{Redo: true})
	if !bytes.Contains(read(t, path), []byte("skin")) {
		t.Fatal("no skin color")
	}
	sameDoc(t, read(t, path), after)

	// "o" is unused and comes before "k", whose index changes.
	apply(t, path, "bob", calls(t, "palette rm o"))
	undo(t, path, "alice", history.Request{N: 2})
	undo(t, path, "alice", history.Request{Redo: true, N: 2})
}

// TestUndoFrameStepsInOneRun: the check of a step counts the entries the same
// undo or redo reverted or applied before it, so a run of several does what
// the same ones do one at a time.
func TestUndoFrameStepsInOneRun(t *testing.T) {
	t.Run("one transaction", func(t *testing.T) {
		path := newFile(t)
		for _, l := range threeFrames {
			apply(t, path, "cli", calls(t, l))
		}
		before := read(t, path)
		apply(t, path, "alice", calls(t, "frame add --after 0 --dup"), calls(t, "frame mv 0 3"))
		after := read(t, path)

		for _, req := range []history.Request{{}, {Step: true, N: 2}} {
			undo(t, path, "alice", req)
			sameDoc(t, read(t, path), before)
			req.Redo = true
			undo(t, path, "alice", req)
			sameDoc(t, read(t, path), after)
		}
	})

	// The redo stack holds bob's frame step on top of alice's older pixel:
	// applying the first renumbers the frames under the second.
	t.Run("redo of a later step first", func(t *testing.T) {
		path := newFile(t)
		for _, l := range []string{"frame add", "frame add", "px 7,7 o --frame 2"} {
			apply(t, path, "cli", calls(t, l))
		}
		apply(t, path, "alice", calls(t, "px 1,1 o --frame 0"))
		apply(t, path, "bob", calls(t, "frame mv 0 1"))
		undo(t, path, "bob", history.Request{})
		undo(t, path, "alice", history.Request{})
		undo(t, path, "bob", history.Request{Redo: true, Force: true})
		undo(t, path, "alice", history.Request{Any: true})
		before := read(t, path)

		_ = undoErr(t, path, "alice", history.Request{Redo: true, N: 2}, errs.UndoConflict)
		sameDoc(t, read(t, path), before)
		undo(t, path, "alice", history.Request{Redo: true})
		_ = undoErr(t, path, "alice", history.Request{Redo: true}, errs.UndoConflict)
	})

	// An entry this run already reverted is not what changed a pixel since.
	t.Run("blame", func(t *testing.T) {
		path := newFile(t)
		apply(t, path, "alice", calls(t, "px 1,1 o"))
		apply(t, path, "bob", calls(t, "clear"))
		apply(t, path, "alice", calls(t, "px 1,1 o"))
		e := undoErr(t, path, "alice", history.Request{N: 2}, errs.UndoConflict)
		conf, ok := e.Details.(history.Conflict)
		if !ok || !slices.Equal(conf.Txs, []string{"t_0002"}) {
			t.Fatalf("%v, details = %#v", e, e.Details)
		}
	})
}

// TestUndoImportedFrames: an import that added frames is a frame step for the
// undo of what came before it, and is undone like one.
func TestUndoImportedFrames(t *testing.T) {
	path := newFile(t)
	apply(t, path, "alice", calls(t, "frame add"))
	apply(t, path, "alice", calls(t, "px 1,1 o --frame 1"))
	before := read(t, path)
	apply(t, path, "bob", calls(t, "layer import roll.gif ref --reference --frames"))
	_ = undoErr(t, path, "alice", history.Request{}, errs.UndoConflict)

	apply(t, path, "alice", calls(t, "px 2,2 o --frame 2"))
	_ = undoErr(t, path, "bob", history.Request{}, errs.UndoConflict) // a frame it added is drawn on
	undo(t, path, "alice", history.Request{})
	undo(t, path, "bob", history.Request{})
	sameDoc(t, read(t, path), before)
}

// TestUndoUnderImportedFrames: with the layer of an import gone again, only the
// frames it added stand in the way of a step before it.
func TestUndoUnderImportedFrames(t *testing.T) {
	for frames, blocked := range map[int]bool{1: true, 2: true, 3: false, 4: false} { // roll.gif has 3
		path := newFile(t)
		for range frames - 1 {
			apply(t, path, "cli", calls(t, "frame add"))
		}
		before := read(t, path)
		apply(t, path, "alice", calls(t, "px 1,1 o"))
		apply(t, path, "bob", calls(t, "layer import roll.gif roll --frames"))
		apply(t, path, "bob", calls(t, "layer rm roll"))
		if !blocked {
			undo(t, path, "alice", history.Request{})
			sameDoc(t, read(t, path), before)
			continue
		}
		if e := undoErr(t, path, "alice", history.Request{}, errs.UndoConflict); !strings.Contains(e.Error(), "added, removed or moved frames") {
			t.Errorf("%d frames: %v", frames, e)
		}
	}
}
