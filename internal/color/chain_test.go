package color

import (
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

func hexList(t *testing.T, text string) []doc.RGBA {
	t.Helper()
	var out []doc.RGBA
	for h := range strings.FieldsSeq(text) {
		c, err := ParseHex("#" + h)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, c)
	}
	return out
}

// With the full weight of lightness the closest to blue would be a purple
// gray. Hue counts more than that to the eye.
func TestMatchDistance(t *testing.T) {
	blue := hexList(t, "3b5dc9")[0]
	best, at := 0.0, ""
	for h := range strings.FieldsSeq("1d2b53 83769c 29adff c2c3c7 5f574f") {
		c := hexList(t, h)[0]
		if d := MatchDistance(ToLab(blue), ToLab(c), blue.A, c.A); at == "" || d < best {
			best, at = d, h
		}
	}
	if at != "29adff" {
		t.Errorf("closest to blue is %s, want 29adff", at)
	}
	lab := ToLab(blue)
	if d := MatchDistance(lab, lab, 255, 255); d != 0 {
		t.Errorf("a color is %v from itself", d)
	}
	if MatchDistance(lab, lab, 255, 128) == 0 {
		t.Error("alpha doesn't count")
	}
}

func TestChains(t *testing.T) {
	for _, tt := range []struct{ name, colors, want string }{
		{"two hues, mixed up", "41a6f6 b13e53 29366f ef7d57 3b5dc9", "b13e53 ef7d57 | 29366f 3b5dc9 41a6f6"},
		{"grays and a color", "333c57 1a1a1a 555555 999999 38b764", "1a1a1a 555555 999999"},
		{"one color", "ff0000", ""},
		{"none", "", ""},
		{"opposite hues", "8b1a1a 1ab0b0", ""},
	} {
		list := hexList(t, tt.colors)
		var got []string
		for _, chain := range Chains(list, 0.02) {
			var hs []string
			for _, i := range chain {
				hs = append(hs, strings.TrimPrefix(Hex(list[i]), "#"))
			}
			got = append(got, strings.Join(hs, " "))
		}
		if s := strings.Join(got, " | "); s != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, s, tt.want)
		}
	}
	// Every color is in one ramp at most, dark to light, in any order given.
	list := hexList(t, "1a1c2c 5d275d b13e53 ef7d57 ffcd75 a7f070 38b764 257179 29366f 3b5dc9 41a6f6 73eff7 f4f4f4 94b0c2 566c86 333c57")
	want := Chains(list, 0.02)
	seen := map[int]bool{}
	for _, chain := range want {
		for k, i := range chain {
			if seen[i] || k > 0 && ToLab(list[chain[k-1]]).L >= ToLab(list[i]).L {
				t.Errorf("chain %v", chain)
			}
			seen[i] = true
		}
	}
	back := slices.Clone(list)
	slices.Reverse(back)
	if got := Chains(back, 0.02); len(got) != len(want) {
		t.Errorf("another order gives %d ramps, want %d", len(got), len(want))
	}
}
