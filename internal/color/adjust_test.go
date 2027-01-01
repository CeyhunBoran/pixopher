package color

import (
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

func TestAdjust(t *testing.T) {
	hex := func(s string) doc.RGBA {
		c, err := ParseHex(s)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	night := hex("#2a3f7a")
	for _, tt := range []struct {
		name     string
		a        Adjustment
		in, want string
	}{
		{"nothing", Adjustment{Tint: night}, "#38b764", "#38b764"},
		{"all of the tint", Adjustment{Tint: night, Amount: 1}, "#38b764", "#2a3f7a"},
		{"all black", Adjustment{Darken: 1}, "#38b764", "#000000"},
		{"half black of white", Adjustment{Darken: 0.5}, "#ffffff", "#636363"},
		{"alpha stays", Adjustment{Tint: night, Amount: 1}, "#38b76480", "#2a3f7a80"},
		{"gray has no hue", Adjustment{Hue: 90}, "#808080", "#808080"},
	} {
		if got := Hex(tt.a.Apply(hex(tt.in))); got != tt.want {
			t.Errorf("%s: %s became %s, want %s", tt.name, tt.in, got, tt.want)
		}
	}
	// Up goes from red to dark yellow to blue-green and on.
	c := hex("#b04040")
	for _, want := range []string{"olive", "teal", "blue"} {
		c = Adjustment{Hue: 85}.Apply(c)
		if got := Hue(c); got != want {
			t.Errorf("%s is %s, want %s", Hex(c), got, want)
		}
	}
}
