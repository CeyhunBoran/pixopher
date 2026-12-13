package engine

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// TestLayerStructureUndo: layer ops that renumber cels undo and redo through
// the history log, with pixels on several layers, a following edit, and
// the active layer moving with its layer (D104).
func TestLayerStructureUndo(t *testing.T) {
	steps := []struct{ name, lines string }{
		{"rm a layer that is not the top", "layer rm shine"},
		{"rm the bottom layer", "layer rm body"},
		{"mv up", "layer mv body 2"},
		{"mv down", "layer mv glow 0"},
		{"dup", "layer dup shine"},
		{"add below", "layer add mid --below body"},
		{"add above", "layer add mid --above shine"},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			path := potionFile(t)
			// Content on three layers, with "shine" active.
			setup := Step{}
			for _, l := range []string{
				"layer add glow", "layer use shine", "px 3,3 o 4,3 o", "layer use glow", "px 0,15 o", "layer use shine",
			} {
				setup.Calls = append(setup.Calls, builtinCall(t, l))
			}
			apply(t, path, "cli", setup)
			before := read(t, path)

			apply(t, path, "cli", Step{Calls: []ops.Call{builtinCall(t, tt.lines)}})
			after := read(t, path)
			if string(after) == string(before) {
				t.Fatal("the step changed nothing")
			}
			if _, err := pxofile.Parse(after); err != nil {
				t.Fatalf("result does not parse: %v", err)
			}

			undo(t, path, "cli", history.Request{})
			sameDoc(t, read(t, path), before)
			undo(t, path, "cli", history.Request{Redo: true})
			sameDoc(t, read(t, path), after)
			undo(t, path, "cli", history.Request{})
			sameDoc(t, read(t, path), before)
		})
	}
}

// TestLayerRmThenDraw: after layer rm, drawing in the same script goes to
// the layer that is active then, and undoing the whole run restores
// everything.
func TestLayerRmThenDraw(t *testing.T) {
	path := newFile(t)
	setup := Step{}
	for _, l := range []string{"layer add a", "layer add b", "layer use a", "px 0,0 o", "layer use b", "px 1,1 o"} {
		setup.Calls = append(setup.Calls, builtinCall(t, l))
	}
	apply(t, path, "cli", setup)
	before := read(t, path)

	run := Step{}
	// b is active (index 2). Removing a moves b to index 1; the px must
	// land on b, not on the new top layer or on main.
	for _, l := range []string{"layer rm a", "px 2,2 o"} {
		run.Calls = append(run.Calls, builtinCall(t, l))
	}
	apply(t, path, "cli", run)
	d, err := pxofile.Parse(read(t, path))
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Layers[d.ActiveLayer()].Name; got != "b" {
		t.Fatalf("active layer is %q, want b", got)
	}
	if d.Pixel(1, 0, 2, 2) == 0 || d.Pixel(1, 0, 1, 1) == 0 || d.Pixel(0, 0, 2, 2) != 0 {
		t.Fatal("the pixel did not land on layer b")
	}
	undo(t, path, "cli", history.Request{})
	sameDoc(t, read(t, path), before)
}

// TestUndoAfterOtherAuthorRestack: plain undo skips other authors' later
// steps, so an older step's pixel deltas may index layers that another
// author has since moved. Undoing it must be a conflict --force can't
// override, never a write onto another layer (D49, D104).
func TestUndoAfterOtherAuthorRestack(t *testing.T) {
	for _, force := range []bool{false, true} {
		path := potionFile(t)
		setup := Step{}
		for _, l := range []string{"layer use shine", "px 3,3 o"} {
			setup.Calls = append(setup.Calls, builtinCall(t, l))
		}
		apply(t, path, "alice", setup)
		// Same color on both layers' pixel, so the value check alone
		// would not notice the move.
		apply(t, path, "bob", Step{Calls: []ops.Call{builtinCall(t, "layer mv shine 0")}})
		before := read(t, path)
		e := undoErr(t, path, "alice", history.Request{Force: force}, errs.UndoConflict)
		_ = e
		sameDoc(t, read(t, path), before)
	}
}

// TestUndoAfterOtherAuthorLayerProperty: a later step by another author that
// doesn't change which layers exist or their order leaves an older step
// undoable.
func TestUndoAfterOtherAuthorLayerProperty(t *testing.T) {
	path := potionFile(t)
	apply(t, path, "alice", Step{Calls: []ops.Call{builtinCall(t, "px 0,15 o")}})
	apply(t, path, "bob", Step{Calls: []ops.Call{builtinCall(t, "layer opacity shine 128")}})
	undo(t, path, "alice", history.Request{})
	d, err := pxofile.Parse(read(t, path))
	if err != nil {
		t.Fatal(err)
	}
	if d.Pixel(0, 0, 0, 15) != 0 || d.Layers[1].Opacity != 128 {
		t.Fatal("alice's pixel should be gone and bob's opacity kept")
	}
}

// TestFrameStructureUndo: frame ops that renumber cels undo and redo through
// the log with pixels on several frames and layers, and the tags and the
// active frame move with their frames (D105).
func TestFrameStructureUndo(t *testing.T) {
	steps := []struct{ name, line string }{
		{"rm", "frame rm 1"},
		{"rm first", "frame rm 0"},
		{"rm last", "frame rm 2"},
		{"mv up", "frame mv 0 2"},
		{"mv down", "frame mv 2 0"},
		{"add", "frame add"},
		{"add after first", "frame add --after 0"},
		{"dup", "frame add --after 1 --dup"},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			path := potionFile(t)
			setup := Step{}
			for _, l := range []string{
				"frame add", "frame add", "tag add rest 1-2",
				"px 3,3 o --layer shine --frame 1", "px 4,3 o --layer shine --frame 2", "px 0,15 o --frame 2", "frame use 1",
			} {
				setup.Calls = append(setup.Calls, builtinCall(t, l))
			}
			apply(t, path, "cli", setup)
			before := read(t, path)

			apply(t, path, "cli", Step{Calls: []ops.Call{builtinCall(t, tt.line)}})
			after := read(t, path)
			if string(after) == string(before) {
				t.Fatal("the step changed nothing")
			}
			undo(t, path, "cli", history.Request{})
			sameDoc(t, read(t, path), before)
			undo(t, path, "cli", history.Request{Redo: true})
			sameDoc(t, read(t, path), after)
			undo(t, path, "cli", history.Request{})
			sameDoc(t, read(t, path), before)
		})
	}
}

// TestUndoAfterOtherAuthorFrameRestack: another author's later frame step
// blocks undoing an older pixel step, even with --force, until it is
// undone itself.
func TestUndoAfterOtherAuthorFrameRestack(t *testing.T) {
	path := potionFile(t)
	apply(t, path, "alice", Step{Calls: []ops.Call{builtinCall(t, "frame add")}})
	apply(t, path, "alice", Step{Calls: []ops.Call{builtinCall(t, "px 3,3 o --frame 1")}})
	apply(t, path, "bob", Step{Calls: []ops.Call{builtinCall(t, "frame mv 1 0")}})
	before := read(t, path)
	for _, force := range []bool{false, true} {
		_ = undoErr(t, path, "alice", history.Request{Force: force}, errs.UndoConflict)
		sameDoc(t, read(t, path), before)
	}
	// Once bob's step is undone, alice's can be.
	undo(t, path, "bob", history.Request{})
	undo(t, path, "alice", history.Request{})
}

// TestLinkedCelsUndo: link changes undo and redo through the log, and so
// do layer and frame steps that move linked cels, which give them pixels of
// their own and bring the links back on undo (D106).
func TestLinkedCelsUndo(t *testing.T) {
	steps := []struct{ name, line string }{
		{"unlink", "cel unlink body 1-3"},
		{"relink", "cel link shine 0-1 2"},
		{"draw through a link", "px 0,0 o --layer body --frame 2"},
		{"layer mv", "layer mv body 1"},
		{"layer rm", "layer rm body"},
		{"layer merge", "layer merge shine"},
		{"layer merge into owner", "layer merge shine --into body"},
		{"layer dup", "layer dup body"},
		{"layer add below", "layer add under --below body"},
		{"frame rm owner", "frame rm 0"},
		{"frame rm linked", "frame rm 2"},
		{"frame mv owner", "frame mv 0 3"},
		{"frame add inside", "frame add --after 1 --dup"},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			path := potionFile(t)
			setup := Step{}
			for _, l := range []string{"frame add", "frame add", "frame add", "cel link body 1-3 0", "px 3,3 o --layer shine --frame 2"} {
				setup.Calls = append(setup.Calls, builtinCall(t, l))
			}
			apply(t, path, "cli", setup)
			before := read(t, path)

			apply(t, path, "cli", Step{Calls: []ops.Call{builtinCall(t, tt.line)}})
			after := read(t, path)
			if string(after) == string(before) {
				t.Fatal("the step changed nothing")
			}
			if _, err := pxofile.Parse(after); err != nil {
				t.Fatalf("result does not parse: %v", err)
			}
			undo(t, path, "cli", history.Request{})
			sameDoc(t, read(t, path), before)
			undo(t, path, "cli", history.Request{Redo: true})
			sameDoc(t, read(t, path), after)
			undo(t, path, "cli", history.Request{})
			sameDoc(t, read(t, path), before)
		})
	}
}

// TestEmptiedLinkUndo: emptying the cel that others link to takes their
// links away, and undo and redo bring both back exactly, whether the link
// was made in an earlier transaction or in the same one.
func TestEmptiedLinkUndo(t *testing.T) {
	const link = "cel link main 1 0"
	tests := []struct {
		name  string
		setup []Step // transactions before the one under test
		steps []Step // the transaction under test
	}{
		{"clear", []Step{calls(t, link)}, []Step{calls(t, "clear")}},
		{"clear through the link", []Step{calls(t, link)}, []Step{calls(t, "clear --frame 1")}},
		{"erase", []Step{calls(t, link)}, []Step{calls(t, "erase 0,0 8,8")}},
		{"shift", []Step{calls(t, link)}, []Step{calls(t, "shift 8,0")}},
		{"crop", []Step{calls(t, link)}, []Step{calls(t, "crop 0,0 2,2")}},
		{"resize", []Step{calls(t, link)}, []Step{calls(t, "resize 2,2")}},
		{"retarget then clear", []Step{
			calls(t, "frame add", "px 4,4 o --frame 2", "cel link main 1 2"),
		}, []Step{calls(t, link, "clear")}},
		{"one step", nil, []Step{calls(t, link, "clear")}},
		{"two steps", nil, []Step{calls(t, link), calls(t, "clear")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := newFile(t) // 8x8
			apply(t, path, "cli", calls(t, "px 3,3 o", "frame add"))
			for _, s := range tt.setup {
				apply(t, path, "cli", s)
			}
			before := read(t, path)

			apply(t, path, "cli", tt.steps...)
			after := read(t, path)
			if strings.Contains(string(after), "link = ") {
				t.Fatalf("a link to an emptied cel is left:\n%s", after)
			}
			undo(t, path, "cli", history.Request{})
			sameDoc(t, read(t, path), before)
			undo(t, path, "cli", history.Request{Redo: true})
			sameDoc(t, read(t, path), after)
			undo(t, path, "cli", history.Request{})
			sameDoc(t, read(t, path), before)

			// An earlier rev rebuilt from the log has the links too (D50).
			undo(t, path, "cli", history.Request{Redo: true})
			d, chain, err := Direct{}.History(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range chain.Entries {
				if _, err := history.At(d, chain, e.Rev); err != nil {
					t.Fatalf("At(%d): %v", e.Rev, err)
				}
			}
		})
	}
}

// TestUndoLinkOverNewPixels: undo and redo don't link a cel again over
// pixels drawn on it since, unless forced, and a forced one records them.
func TestUndoLinkOverNewPixels(t *testing.T) {
	for _, redo := range []bool{false, true} {
		name := "undo"
		if redo {
			name = "redo"
		}
		t.Run(name, func(t *testing.T) {
			path := newFile(t) // 8x8
			apply(t, path, "alice", calls(t, "px 3,3 o", "frame add"))
			if redo {
				apply(t, path, "alice", calls(t, "cel link main 1 0"))
				undo(t, path, "alice", history.Request{})
			} else {
				apply(t, path, "alice", calls(t, "cel link main 1 0"))
				apply(t, path, "alice", calls(t, "clear"))
			}
			apply(t, path, "bob", calls(t, "px 1,1 o --frame 1"))
			before := read(t, path)

			req := history.Request{Redo: redo}
			_ = undoErr(t, path, "alice", req, errs.UndoConflict)
			sameDoc(t, read(t, path), before)

			req.Force = true
			undo(t, path, "alice", req)
			if !strings.Contains(string(read(t, path)), "link = { frame = 0 }") {
				t.Fatalf("the link is not back:\n%s", read(t, path))
			}
			d, chain, err := Direct{}.History(path)
			if err != nil {
				t.Fatal(err)
			}
			at, err := history.At(d, chain, d.Rev-1)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pxofile.Serialize(at)
			if err != nil {
				t.Fatal(err)
			}
			sameDoc(t, got, before)
		})
	}
}

// TestUndoEmptiesLinkedCel: an undo or redo that would empty a cel another
// author has linked to since is refused, even forced, and goes through once
// the link is undone (D128).
func TestUndoEmptiesLinkedCel(t *testing.T) {
	for _, redo := range []bool{false, true} {
		name := "undo"
		if redo {
			name = "redo"
		}
		t.Run(name, func(t *testing.T) {
			path := newFile(t) // 8x8
			apply(t, path, "cli", calls(t, "frame add"))
			apply(t, path, "alice", calls(t, "px 3,3 o"))
			if redo {
				apply(t, path, "alice", calls(t, "clear"))
				undo(t, path, "alice", history.Request{})
			}
			apply(t, path, "bob", calls(t, "cel link main 1 0"))
			before := read(t, path)

			req := history.Request{Redo: redo}
			for _, force := range []bool{false, true} {
				req.Force = force
				_ = undoErr(t, path, "alice", req, errs.UndoConflict)
				sameDoc(t, read(t, path), before)
			}

			undo(t, path, "bob", history.Request{})
			req.Force = false
			undo(t, path, "alice", req)
			if got := string(read(t, path)); strings.Contains(got, "link = ") {
				t.Fatalf("a link is left:\n%s", got)
			}
		})
	}
}

// TestUndoDropsLaterCels: an undo or redo that restores a header with fewer
// layers or frames is an undo_conflict while another author has drawn or
// linked on the ones it removes, rather than losing that without a trace. A
// forced one records it, so earlier revs can still be rebuilt (D129).
func TestUndoDropsLaterCels(t *testing.T) {
	tests := []struct {
		name  string
		setup []string // by "cli", before the step
		step  string   // alice's
		later []string // bob's, on what the step added (undo) or brought back (redo)
		redo  bool
	}{
		{"frame add, drawn", nil, "frame add", []string{"px 1,1 o --frame 1"}, false},
		{"frame add, linked", []string{"px 2,2 o"}, "frame add", []string{"cel link main 1 0"}, false},
		{"frame add dup, drawn", []string{"px 2,2 o"}, "frame add --dup", []string{"px 1,1 o --frame 1"}, false},
		{"frame add dup, linked", []string{"px 2,2 o"}, "frame add --dup", []string{"cel link main 1 0"}, false},
		{"layer add, drawn", nil, "layer add shine", []string{"px 1,1 o --layer shine"}, false},
		{"layer dup, drawn", []string{"px 2,2 o"}, "layer dup main", []string{"px 1,1 o --layer 1"}, false},
		{"frame rm, drawn", []string{"frame add", "px 2,2 o --frame 1"}, "frame rm 1", []string{"px 1,1 o --frame 1"}, true},
		{"frame rm, linked", []string{"frame add", "px 2,2 o"}, "frame rm 1", []string{"cel link main 1 0"}, true},
		{"layer rm, drawn", []string{"layer add shine", "px 2,2 o --layer shine"}, "layer rm shine", []string{"px 1,1 o --layer shine"}, true},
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
			e := undoErr(t, path, "alice", req, errs.UndoConflict)
			conf, ok := e.Details.(history.Conflict)
			if !ok || conf.Count == 0 || len(conf.Txs) == 0 {
				t.Fatalf("details = %#v", e.Details)
			}
			sameDoc(t, read(t, path), before)

			// Forced, it goes through and the history still adds up.
			req.Force = true
			undo(t, path, "alice", req)
			if bytes.Equal(read(t, path), before) {
				t.Fatal("the forced undo or redo changed nothing")
			}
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

// TestUndoDropsOwnCels: what the step itself put on the layer or frame it
// adds goes with it, with no conflict.
func TestUndoDropsOwnCels(t *testing.T) {
	for _, line := range []string{"frame add --dup", "layer dup main", "layer add shine"} {
		path := newFile(t)
		apply(t, path, "cli", calls(t, "px 2,2 o"))
		before := read(t, path)
		apply(t, path, "alice", calls(t, line))
		undo(t, path, "alice", history.Request{})
		sameDoc(t, read(t, path), before)
		undo(t, path, "alice", history.Request{Redo: true})
		undo(t, path, "alice", history.Request{})
		sameDoc(t, read(t, path), before)
	}
}
