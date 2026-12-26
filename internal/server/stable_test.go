package server

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
)

// TestStableEvents holds the events of /events to docs/stability.md.
func TestStableEvents(t *testing.T) {
	frame := 1
	var facts []string
	for _, e := range []any{
		reloadEvent{Type: typeReload, File: "a.pxo", Rev: 1},
		opEvent{
			Type: typeOp, File: "a.pxo", Rev: 1, Op: "px 1,2 ink", Size: [2]int{8, 8}, Layer: "main", Frame: &frame,
			Pixels: [][3]any{{1, 2, "o"}}, Colors: map[string]string{"o": "#1a1c2c"},
		},
		txEvent{
			Type: typeTx, File: "a.pxo", Rev: 1, Author: "cli", Kind: "undo", Target: 1, Name: "one", Msg: "m",
			Ops: []string{"px 1,2 ink"}, BBox: []int{1, 2, 1, 1}, Step: 1, Steps: 1,
		},
	} {
		data, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		var typ struct{ Type string }
		if err := json.Unmarshal(data, &typ); err != nil {
			t.Fatal(err)
		}
		got, err := golden.Shape("event "+typ.Type, data, ".colors")
		if err != nil {
			t.Fatal(err)
		}
		facts = append(facts, got...)
	}
	golden.Stable(t, filepath.Join("testdata", "stable.txt"), facts)
}
