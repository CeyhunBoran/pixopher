package raster

import (
	"slices"
	"testing"
)

func TestDistanceSquared(t *testing.T) {
	of := func(rows ...string) []int {
		return DistanceSquared(len(rows[0]), len(rows), func(x, y int) bool { return rows[y][x] == '.' })
	}
	// A 3x3 square in a margin: its center is two steps from the empty ring.
	want := []int{0, 0, 0, 0, 0, 0, 1, 1, 1, 0, 0, 1, 4, 1, 0, 0, 1, 1, 1, 0, 0, 0, 0, 0, 0}
	if d := of(".....", ".aaa.", ".aaa.", ".aaa.", "....."); !slices.Equal(d, want) {
		t.Errorf("distances %v", d)
	}
	if d := of("aa", "aa"); d != nil {
		t.Errorf("a grid with nothing empty has distances %v", d)
	}
	if d := of("a...", "aa..", "...."); d[0] != 1 || d[4] != 1 || d[5] != 1 {
		t.Errorf("distances %v", d)
	}
}
