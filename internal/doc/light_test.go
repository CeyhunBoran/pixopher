package doc

import (
	"math"
	"testing"
)

func TestParseLight(t *testing.T) {
	for _, tt := range []struct {
		in, want string
		x, y     int
	}{
		{"top", "top", 0, -1024},
		{"right", "right", 1024, 0},
		{"top-left", "top-left", -724, -724},
		{"315", "top-left", -724, -724},
		{"0", "top", 0, -1024},
		{"180", "bottom", 0, 1024},
		{"30", "30", 512, -887},
	} {
		got, ok := ParseLight(tt.in)
		if !ok || got != tt.want {
			t.Errorf("ParseLight(%q) = %q, %t, want %q", tt.in, got, ok, tt.want)
			continue
		}
		if x, y := LightVector(got); x != tt.x || y != tt.y {
			t.Errorf("LightVector(%q) = %d,%d, want %d,%d", got, x, y, tt.x, tt.y)
		}
	}
	for _, in := range []string{"", "up", "360", "-45", "+45", "4.5", "Top"} {
		if got, ok := ParseLight(in); ok {
			t.Errorf("ParseLight(%q) = %q, want no light", in, got)
		}
	}
}

func TestRampPositions(t *testing.T) {
	d, err := New(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	d.Ramps["b"] = Ramp{Steps: []Index{1, 2}}
	d.Ramps["a"] = Ramp{Steps: []Index{3, 2, 2}}
	pos := d.RampPositions()
	for v, want := range map[Index]RampPos{1: {Name: "b", Step: 0}, 2: {Name: "a", Step: 1}, 3: {Name: "a", Step: 0}} {
		if got := pos[v]; got.Name != want.Name || got.Step != want.Step {
			t.Errorf("entry %d: %s step %d, want %s step %d", v, got.Name, got.Step, want.Name, want.Step)
		}
	}
}

// TestLightVectorIsFarFromATie: LightVector rounds floating point sines, which
// may differ in their last bits between platforms. That is harmless as long as
// none of them lies next to a half.
func TestLightVectorIsFarFromATie(t *testing.T) {
	for deg := range 360 {
		s, c := math.Sincos(float64(deg) * math.Pi / 180)
		for _, v := range []float64{s * 1024, c * 1024} {
			if frac := math.Abs(v - math.Floor(v)); math.Abs(frac-0.5) < 1e-6 {
				t.Errorf("%d degrees: %v is next to a tie", deg, v)
			}
		}
	}
}
