package color

import (
	"math"
	"slices"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// TestEncodeInvertsToLab: every gray and a spread of colors come back from
// OKLab unchanged.
func TestEncodeInvertsToLab(t *testing.T) {
	for r := 0; r < 256; r += 5 {
		for g := 0; g < 256; g += 15 {
			for b := 0; b < 256; b += 15 {
				in := doc.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}
				v := linearRGB(ToLab(in))
				if got := (doc.RGBA{R: encode(v[0]), G: encode(v[1]), B: encode(v[2]), A: 255}); got != in {
					t.Fatalf("%s came back as %s", Hex(in), Hex(got))
				}
			}
		}
	}
}

// TestRampProperties: whatever the base, a ramp keeps it, gets lighter step
// by step and has neighbors at least minDE apart.
func TestRampProperties(t *testing.T) {
	const minDE = 8.0
	for r := 0; r < 256; r += 51 {
		for g := 0; g < 256; g += 51 {
			for b := 0; b < 256; b += 51 {
				base := doc.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}
				for n := 2; n <= 8; n++ {
					for _, shift := range []float64{0, 10, 45} {
						got, at, ok := Ramp(base, n, shift, minDE)
						if !ok {
							t.Fatalf("%s: no ramp of %d", Hex(base), n)
						}
						if len(got) != n || got[at] != base {
							t.Fatalf("%s: step %d of %d is not the base: %v", Hex(base), at, n, got)
						}
						for i := 1; i < n; i++ {
							if ToLab(got[i]).L <= ToLab(got[i-1]).L {
								t.Fatalf("%s, %d steps, shift %v: step %d is not lighter: %v", Hex(base), n, shift, i, got)
							}
							if de := DeltaE(got[i-1], got[i]); de < minDE {
								t.Fatalf("%s, %d steps, shift %v: steps %d and %d are %.2f apart", Hex(base), n, shift, i-1, i, de)
							}
						}
					}
				}
			}
		}
	}
}

// TestRampShiftsHue: darker steps turn toward blue-purple and lighter ones
// toward yellow, by the shorter way and never past the target.
func TestRampShiftsHue(t *testing.T) {
	hue := func(c doc.RGBA) float64 {
		l := ToLab(c)
		return math.Atan2(l.B, l.A) * 180 / math.Pi
	}
	for _, base := range []string{"#e0a070", "#38b764", "#3b5dc9", "#b13e53", "#8a4fb0"} {
		c, err := ParseHex(base)
		if err != nil {
			t.Fatal(err)
		}
		got, at, ok := Ramp(c, 3, 15, 8)
		if !ok || at != 1 {
			t.Fatalf("%s: ok %t, base step %d", base, ok, at)
		}
		for _, side := range []struct {
			step   int
			target float64
		}{{0, coolHue}, {2, warmHue}} {
			before := math.Abs(math.Remainder(side.target-hue(c), 360))
			after := math.Abs(math.Remainder(side.target-hue(got[side.step]), 360))
			// 8-bit rounding moves a hue a little.
			if moved := before - after; moved < min(before, 15)-3 || moved > 18 {
				t.Errorf("%s step %d: turned %.1f degrees toward %v", base, side.step, moved, side.target)
			}
		}
	}
}

// TestRampEnds: a base at an end of the lightness range moves to that end
// of the ramp, and too many steps don't fit.
func TestRampEnds(t *testing.T) {
	black, white := doc.RGBA{A: 255}, doc.RGBA{R: 255, G: 255, B: 255, A: 255}
	if _, at, ok := Ramp(black, 4, 10, 8); !ok || at != 0 {
		t.Errorf("black: ok %t, base step %d", ok, at)
	}
	if _, at, ok := Ramp(white, 4, 10, 8); !ok || at != 3 {
		t.Errorf("white: ok %t, base step %d", ok, at)
	}
	gray, _ := ParseHex("#808080")
	got, _, ok := Ramp(gray, 4, 40, 8)
	for _, c := range got {
		if c.R != c.G || c.G != c.B {
			t.Errorf("a gray ramp took a color: %s", Hex(c))
		}
	}
	if _, _, tooMany := Ramp(gray, 16, 10, 8); !ok || tooMany {
		t.Errorf("gray: 4 steps %t, 16 steps %t", ok, tooMany)
	}
}

// TestRampBytes freezes the colors of one ramp, so that they are the same
// on every platform.
func TestRampBytes(t *testing.T) {
	c, _ := ParseHex("#e0a070")
	got, at, ok := Ramp(c, 4, 12, 8)
	var hex []string
	for _, x := range got {
		hex = append(hex, Hex(x))
	}
	want := []string{"#965c4f", "#bc7d60", "#e0a070", "#fac993"}
	if !ok || at != 2 || !slices.Equal(hex, want) {
		t.Errorf("ok %t, base step %d, colors %v, want %v", ok, at, hex, want)
	}
}
