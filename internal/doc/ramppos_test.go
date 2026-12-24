package doc

import "testing"

// TestRampPositionsShared: a color in several ramps is a step of the one whose base it
// is, whatever the names, and else of the first by name.
func TestRampPositionsShared(t *testing.T) {
	d, _ := New(1, 1)
	d.Ramps = map[string]Ramp{
		"a": {Steps: []Index{1, 2, 4}, Base: 1},
		"b": {Steps: []Index{1, 3, 4}, Base: 1},
		"c": {Steps: []Index{3, 4}, Base: 1},
		"d": {Steps: []Index{5, 4}, Base: 1},
	}
	got := d.RampPositions()
	for v, want := range map[Index]RampPos{1: {Name: "a", Step: 0}, 2: {Name: "a", Step: 1}, 3: {Name: "b", Step: 1}, 4: {Name: "c", Step: 1}, 5: {Name: "d", Step: 0}} {
		if got[v].Name != want.Name || got[v].Step != want.Step {
			t.Errorf("entry %d is step %d of %q, want step %d of %q", v, got[v].Step, got[v].Name, want.Step, want.Name)
		}
	}
}
