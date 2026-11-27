package fx

import (
	"slices"
	"testing"

	_ "github.com/CeyhunBoran/pixopher/internal/golden" // registers -update
)

func TestPatterns(t *testing.T) {
	want4 := []int{0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5}
	if got := Patterns["bayer4"].m; !slices.Equal(got, want4) {
		t.Fatalf("bayer4 = %v", got)
	}
	for _, name := range PatternNames {
		p := Patterns[name]
		if len(p.m) != p.size*p.size {
			t.Fatalf("%s: %d values for size %d", name, len(p.m), p.size)
		}
		for level := int64(0); level <= 16; level++ {
			second := 0
			for y := range p.size {
				for x := range p.size {
					if p.Second(x, y, level, 16) {
						second++
					}
				}
			}
			switch {
			case level == 0 && second != 0, level == 16 && second != len(p.m):
				t.Fatalf("%s at %d/16: %d of %d second", name, level, second, len(p.m))
			case level == 8 && second*2 != len(p.m):
				t.Fatalf("%s at 0.5: %d of %d second", name, second, len(p.m))
			}
		}
	}
	// Every pattern at 0.5 is a checkerboard, anchored at the canvas.
	for _, name := range PatternNames {
		for y := range 8 {
			for x := range 8 {
				if got := Patterns[name].Second(x, y, 1, 2); got != ((x+y)%2 == 0) {
					t.Fatalf("%s at 0.5: (%d,%d) = %t", name, x, y, got)
				}
			}
		}
	}
	// A Bayer matrix holds each threshold once.
	for _, name := range []string{"bayer2", "bayer4", "bayer8"} {
		m := slices.Clone(Patterns[name].m)
		slices.Sort(m)
		for i, v := range m {
			if v != i {
				t.Fatalf("%s is not a permutation: %v", name, m)
			}
		}
	}
}

func TestGradientStep(t *testing.T) {
	steps := func(length, n int, p *Pattern, y int) []int {
		var out []int
		for i := range length {
			out = append(out, GradientStep(i, length, n, p, i, y))
		}
		return out
	}
	tests := []struct {
		length, n int
		want      []int
	}{
		{8, 3, []int{0, 0, 0, 1, 1, 2, 2, 2}},
		{3, 3, []int{0, 1, 2}},
		{2, 3, []int{0, 2}},
		{1, 3, []int{1}},
		{5, 1, []int{0, 0, 0, 0, 0}},
	}
	for _, tt := range tests {
		if got := steps(tt.length, tt.n, nil, 0); !slices.Equal(got, tt.want) {
			t.Errorf("bands %d over %d: %v, want %v", tt.n, tt.length, got, tt.want)
		}
	}
	// Dithered: the ends are the first and last steps, every pixel is one
	// of its band's neighbors, and over a full tile of rows the share of
	// each step grows and shrinks steadily.
	p := Patterns["bayer4"]
	for y := range 4 {
		got := steps(16, 4, &p, y)
		if got[0] != 0 || got[15] != 3 {
			t.Fatalf("row %d: %v", y, got)
		}
		bands := steps(16, 4, nil, y)
		for i := range got {
			if d := got[i] - bands[i]; d < -1 || d > 1 {
				t.Fatalf("row %d: %v strays from %v", y, got, bands)
			}
		}
	}
	for i := 1; i < 32; i++ {
		sum := func(i int) int {
			s := 0
			for y := range 4 {
				for x := range 4 {
					s += GradientStep(i, 32, 4, &p, x, y)
				}
			}
			return s
		}
		if sum(i) < sum(i-1) {
			t.Fatalf("dithered gradient goes back at %d", i)
		}
	}
}
