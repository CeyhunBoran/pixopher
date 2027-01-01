package ops

import (
	"maps"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// TestVariantAdjustSelects: which entries --only and --keep let change, and
// that --set and --ramp are exact.
func TestVariantAdjustSelects(t *testing.T) {
	for _, tt := range []struct{ flags, want string }{
		{"", "b1 b2 r0 r1 s x"},
		{"--keep red", "b1 b2 x"},
		{"--keep x,blue", "r0 r1"}, // s is in both ramps
		{"--only red", "r0 r1 s"},
		{"--only red,x --keep s", "r0 r1 x"},
		{"--only name:blue_dark", "b1"},
		{"--only key:b", "b1"},
	} {
		d := adjustDoc(t)
		runLines(t, NewCtx(d, 0, 0), strings.TrimSpace("variant add v --darken 0.3 "+tt.flags))
		got := map[string]bool{}
		for name := range d.Variants["v"].Entries {
			got[short[name]] = true
		}
		want := map[string]bool{}
		for n := range strings.FieldsSeq(tt.want) {
			want[n] = true
		}
		if !maps.Equal(got, want) {
			t.Errorf("%q changes %v, want %v", tt.flags, got, want)
		}
	}

	d := adjustDoc(t)
	runLines(t, NewCtx(d, 0, 0), "variant add v --darken 0.3 --set lamp=#ffee00 --ramp red=#111111,#222222,#333333")
	v := d.Variants["v"]
	for name, want := range map[string]string{"lamp": "#ffee00", "red_dark": "#111111", "red_light": "#222222", "shared": "#333333"} {
		if got := color.Hex(v.Entries[name]); got != want {
			t.Errorf("%s is %s, want the exact %s", name, got, want)
		}
	}
	if len(v.Ramps) != 0 {
		t.Errorf("the variant has ramps too: %v", v.Ramps)
	}
}

// TestVariantFrom: a variant on top of another is the rule applied to its
// colors, and it doesn't follow the other one later.
func TestVariantFrom(t *testing.T) {
	d := adjustDoc(t)
	ctx := NewCtx(d, 0, 0)
	runLines(t, ctx, "variant add first --ramp red=#402010,#804020,#c06030", "variant add both --from first --darken 0.5 --keep lamp", "variant add copy --from first")
	first, both := d.WithVariant(d.Variants["first"]), d.WithVariant(d.Variants["both"])
	for i, e := range d.Palette.Entries {
		want := first.Palette.Entries[i].Color
		if i > 0 && e.Name != "lamp" {
			want = color.Adjustment{Darken: 0.5}.Apply(want)
		}
		if got := both.Palette.Entries[i].Color; got != want {
			t.Errorf("%s is %s, want %s", e.Name, color.Hex(got), color.Hex(want))
		}
		if d.WithVariant(d.Variants["copy"]).Palette.Entries[i] != first.Palette.Entries[i] {
			t.Errorf("the copy has another %s", e.Name)
		}
	}
	runLines(t, ctx, "variant rm first")
	// A swap takes the colors of the variant it starts from, and is adjusted.
	runLines(t, ctx, "variant add base --set 'blue_dark=#000080 blue_light=#0000ff'", "variant add swap --from base --swap red=blue --darken 0.5 --only red")
	swap := d.WithVariant(d.Variants["swap"])
	i, _ := d.Palette.ByName("red_dark")
	if got, want := swap.Palette.Entries[i].Color, (color.Adjustment{Darken: 0.5}).Apply(doc.RGBA{B: 128, A: 255}); got != want {
		t.Errorf("red_dark is %s, want %s", color.Hex(got), color.Hex(want))
	}
}

// TestVariantAdjustWarnings: shared steps, and steps that can't be told apart.
func TestVariantAdjustWarnings(t *testing.T) {
	for _, tt := range []struct{ flags, want string }{
		{"--darken 0.3 --keep red", "--keep: other ramps share steps that keep their color too: blue (s)"},
		{"--darken 0.3 --only blue", "--only: other ramps share steps that change too: red (s)"},
		{"--darken 0.3 --keep red,blue", ""},
		{"--darken 0.3 --keep shared", ""},
		{"--tint #2a3f7a --amount 0.9", "in v, neighboring ramp steps look the same (ΔE under 3): blue 0-1"},
	} {
		d := adjustDoc(t)
		ctx := NewCtx(d, 0, 0)
		runLines(t, ctx, "variant add v "+tt.flags)
		got := strings.Join(ctx.Warnings(), "\n")
		if tt.want == "" && got != "" || !strings.HasPrefix(got, tt.want) {
			t.Errorf("%q warns %q, want %q", tt.flags, got, tt.want)
		}
	}
}

// short is the test's word for each entry of adjustDoc.
var short = map[string]string{"red_dark": "r0", "red_light": "r1", "shared": "s", "blue_dark": "b1", "blue_light": "b2", "lamp": "x"}

// adjustDoc has the ramps red and blue, which share their lightest step, and a
// color in neither.
func adjustDoc(t *testing.T) *doc.Doc {
	t.Helper()
	d, err := doc.New(4, 4)
	if err != nil {
		t.Fatal(err)
	}
	runLines(t, NewCtx(d, 0, 0),
		"palette add r #802020 red_dark", "palette add R #c04040 red_light", "palette add s #f0e0d0 shared",
		"palette add b #203080 blue_dark", "palette add B #4060c0 blue_light", "palette add x #ffaa33 lamp",
		"ramp add red r R s", "ramp add blue b B s")
	return d
}
