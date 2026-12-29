package ops

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/lint"
)

// run runs lines on d as one step and returns the number of changed pixels.
func run(t *testing.T, d *doc.Doc, lines ...string) int {
	t.Helper()
	ctx := NewCtx(d, 0, 0)
	for _, line := range lines {
		c, err := call(t, line)
		if err != nil {
			t.Fatal(err)
		}
		if err := Run(ctx, c); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}
	return len(ctx.Finish().Pixels)
}

// effectShapes are flat coral shapes of the sizes sprites have, drawn on a
// document with the default palette.
func effectShapes() map[string]string {
	shapes := map[string]string{}
	for _, r := range []int{4, 6, 9, 13, 20, 28} {
		shapes[fmt.Sprintf("circle r%d", r)] = fmt.Sprintf("circle 32,32 %d coral", r)
	}
	for _, s := range [][2]int{{6, 6}, {10, 8}, {22, 18}, {40, 10}, {8, 30}, {48, 48}} {
		shapes[fmt.Sprintf("rect %dx%d", s[0], s[1])] = fmt.Sprintf("rect 8,8 %d,%d coral", s[0], s[1])
	}
	for _, s := range [][2]int{{14, 9}, {7, 20}, {24, 6}} {
		shapes[fmt.Sprintf("ellipse %dx%d", s[0], s[1])] = fmt.Sprintf("ellipse 32,32 %d,%d coral", s[0], s[1])
	}
	return shapes
}

func effectDoc(t *testing.T) *doc.Doc {
	t.Helper()
	d := fixture(t, "default")
	big, err := doc.New(64, 64)
	if err != nil {
		t.Fatal(err)
	}
	big.Palette, big.Ramps = d.Palette, d.Ramps
	return big
}

func lintDoc(d *doc.Doc, rules ...string) []lint.Finding {
	return lint.Run(&lint.Input{Doc: d, Pix: d.Pixels(0, 0)}, rules)
}

// TestShadePassesTheShadingRules: shade lights a shape from one side, so it
// must not look like the pillow-shaded or banded art lint flags, nor
// put its light pixels on the far side, in any style or direction. With or
// without a selective outline, and with highlights on top.
func TestShadePassesTheShadingRules(t *testing.T) {
	rules := []string{"pillow-shading", "banding", "light-inconsistency", "outline-gap"}
	for name, draw := range effectShapes() {
		for _, style := range []string{"hard", "soft", "rim"} {
			for _, light := range []string{"top-left", "top", "right", "bottom-right", "30"} {
				for _, outline := range []bool{false, true} {
					d := effectDoc(t)
					run(t, d, draw)
					if outline {
						run(t, d, "outline --selective --light "+light)
					}
					run(t, d, "shade --style "+style+" --light "+light, "highlight")
					if fs := lintDoc(d, rules...); len(fs) != 0 {
						t.Errorf("%s, %s, light %s, outline %t: %+v", name, style, light, outline, fs[0])
					}
				}
			}
		}
	}
}

// TestShadeIsDirectional: the side facing the light ends up lighter than the
// far side.
func TestShadeIsDirectional(t *testing.T) {
	for _, tt := range []struct{ light, lit, far string }{
		{"top-left", "22,22", "41,41"},
		{"bottom-right", "41,41", "22,22"},
		{"left", "18,32", "45,32"},
		{"top", "32,18", "32,45"},
	} {
		d := effectDoc(t)
		run(t, d, "circle 32,32 16 coral", "shade --light "+tt.light)
		step := func(at string) int {
			var x, y int
			if _, err := fmt.Sscanf(at, "%d,%d", &x, &y); err != nil {
				t.Fatal(err)
			}
			return d.RampPositions()[d.Pixel(0, 0, x, y)].Step
		}
		if lit, far := step(tt.lit), step(tt.far); lit <= far {
			t.Errorf("light %s: step %d at %s and %d at %s", tt.light, lit, tt.lit, far, tt.far)
		}
		if d.Meta.Light != tt.light {
			t.Errorf("the document's light is %q, want %q", d.Meta.Light, tt.light)
		}
	}
}

// TestShadeKeepsLines: shade and highlight leave an outline and ink details
// as they are, and a flat dark shape has no outline to keep.
func TestShadeKeepsLines(t *testing.T) {
	d := effectDoc(t)
	run(t, d, "rect 20,20 16,16 coral", "px 26,26 ink 30,26 ink", "outline --selective")
	before := bytes.Clone(serialize(t, d))
	outline := map[doc.Point]doc.Index{{X: 19, Y: 25}: d.Pixel(0, 0, 19, 25), {X: 36, Y: 25}: d.Pixel(0, 0, 36, 25), {X: 25, Y: 19}: d.Pixel(0, 0, 25, 19)}
	if n := run(t, d, "shade", "highlight"); n == 0 || bytes.Equal(before, serialize(t, d)) {
		t.Fatal("nothing was shaded")
	}
	for p, v := range outline {
		if got := d.Pixel(0, 0, p.X, p.Y); got != v {
			t.Errorf("outline pixel %v changed from %d to %d", p, v, got)
		}
	}
	ink, _ := d.Palette.ByName("ink")
	if d.Pixel(0, 0, 26, 26) != ink || d.Pixel(0, 0, 30, 26) != ink {
		t.Error("an ink detail was repainted")
	}

	// A flat shape in a ramp's darkest color has no outline to keep, so its
	// lit edge can take a highlight.
	d = effectDoc(t)
	run(t, d, "circle 32,32 12 navy")
	if n := run(t, d, "highlight"); n == 0 {
		t.Error("the edge of a flat navy circle took no highlight")
	}
}

// TestShadowFallsAwayFromTheLight: an occluder darkens what lies behind it,
// seen from the light, as far as --shadow reaches, and nothing else.
func TestShadowFallsAwayFromTheLight(t *testing.T) {
	d := effectDoc(t)
	run(t, d, "rect 10,10 40,40 coral", "region set brim 20,20 20,3", "rect %brim blue")
	plain := d.Clone()
	run(t, plain, "shade --light top")
	run(t, d, "shade --light top --occluder %brim --shadow 4")
	var rows []string
	for y := range d.H {
		for x := range d.W {
			if d.Pixel(0, 0, x, y) != plain.Pixel(0, 0, x, y) {
				if x < 20 || x >= 40 || y < 23 || y >= 27 {
					t.Fatalf("a pixel outside the shadow changed at %d,%d", x, y)
				}
				if row := fmt.Sprint(y); len(rows) == 0 || rows[len(rows)-1] != row {
					rows = append(rows, row)
				}
			}
		}
	}
	if got := strings.Join(rows, " "); got != "23 24 25 26" {
		t.Errorf("shadow rows %q, want 23 24 25 26", got)
	}
}

// TestRegionLightIsStored: a shape lit from its own side is judged by that
// light, by the lint rule and by a later shade, and still flagged when it is
// lit from the wrong side.
func TestRegionLightIsStored(t *testing.T) {
	d := effectDoc(t)
	run(t, d, "circle 16,32 8 coral", "circle 48,32 8 coral", "region set other 38,22 20,20",
		"shade --light left --region-light %other=right")
	if d.Meta.Light != "left" || regionLightsText(d) != "%other=right" {
		t.Fatalf("lights %q, %q", d.Meta.Light, regionLightsText(d))
	}
	if fs := lintDoc(d, "light-inconsistency"); len(fs) != 0 {
		t.Errorf("findings %+v", fs)
	}
	run(t, d, "flip h --region %other")
	fs := lintDoc(d, "light-inconsistency")
	if len(fs) != 1 || fs[0].At[0] < 38 || !strings.Contains(fs[0].Message, "the light of region other (right)") {
		t.Errorf("findings %+v, want one on the shape turned from its light", fs)
	}

	// Two calls light a sprite as one does: the second remembers the lights.
	one, two := effectDoc(t), effectDoc(t)
	run(t, one, "circle 48,32 8 coral", "region set other 38,22 20,20", "shade --light left --region-light %other=right")
	run(t, two, "region set other 38,22 20,20", "shade --light left --region-light %other=right", "circle 48,32 8 coral", "shade")
	if !bytes.Equal(serialize(t, one), serialize(t, two)) {
		t.Error("a later shade did not light the region from its own side")
	}
}

// TestRegionLightPassesTheRule: whatever part of a shape a region covers,
// what shade --region-light draws is not flagged.
func TestRegionLightPassesTheRule(t *testing.T) {
	regions := map[string][]string{
		"whole":   {"region set r 2,2 60,60"},
		"left":    {"region set r 0,0 32,64"},
		"bottom":  {"region set r 0,34 64,30"},
		"middle":  {"region set r 24,24 16,16"},
		"overlap": {"region set r 0,0 40,40", "region set s 20,20 40,40"},
	}
	lights := []string{"top-left", "right", "bottom", "30"}
	for name, draw := range effectShapes() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for rname, set := range regions {
				for _, style := range []string{"hard", "soft", "rim"} {
					for _, light := range lights {
						for _, other := range lights {
							d := effectDoc(t)
							run(t, d, append([]string{draw}, set...)...)
							rl := "%r=" + other
							if len(set) > 1 {
								rl += ",%s=left"
							}
							run(t, d, "shade --style "+style+" --light "+light+" --region-light "+rl)
							if fs := lintDoc(d, "light-inconsistency"); len(fs) != 0 {
								t.Errorf("region %s, %s, light %s and %s: %+v", rname, style, light, other, fs[0])
							}
						}
					}
				}
			}
		})
	}
}

// TestRegionLightsOnEdges: highlight and outline --selective light the pixels of
// a region as if its light were the only one, and the rest as if there were no
// region. --no-region-lights is that everywhere, and keeps the lights stored.
func TestRegionLightsOnEdges(t *testing.T) {
	// The region is as tight around the shape as it can be, so that the outer
	// outline lies outside it.
	const region = "region set part 40,24 16,16"
	draw := []string{"circle 16,32 8 coral", "circle 48,32 8 coral", region}
	for _, op := range []string{"highlight", "outline --selective", "outline --selective --inner", "outline --selective --corners"} {
		t.Run(op, func(t *testing.T) {
			after := func(lines ...string) *doc.Doc {
				d := effectDoc(t)
				run(t, d, append(slices.Clone(draw), lines...)...)
				return d
			}
			lit := func(light string) *doc.Doc { return after(op + " --light " + light) }
			// shade on an empty layer only stores the lights.
			store := []string{"layer add empty", "shade --light left --region-light %part=right --layer empty", "layer rm empty"}
			got, left, right := after(append(store, op)...), lit("left"), lit("right")
			differ := 0
			for y := range got.H {
				for x := range got.W {
					want := left.Pixel(0, 0, x, y)
					if x >= 32 {
						want = right.Pixel(0, 0, x, y)
					}
					if v := got.Pixel(0, 0, x, y); v != want {
						t.Errorf("pixel %d,%d is %d, want %d", x, y, v, want)
					}
					if left.Pixel(0, 0, x, y) != right.Pixel(0, 0, x, y) {
						differ++
					}
				}
			}
			if differ == 0 {
				t.Error("the two lights draw the same, so this checks nothing")
			}
			off := after(append(store, op+" --no-region-lights")...)
			if !slices.Equal(off.Pixels(0, 0), left.Pixels(0, 0)) {
				t.Error("--no-region-lights differs from a document without region lights")
			}
			if regionLightsText(off) != "%part=right" {
				t.Errorf("region lights %q after --no-region-lights", regionLightsText(off))
			}
		})
	}
	d := effectDoc(t)
	run(t, d, append(slices.Clone(draw), "shade --light left --region-light %part=right", "shade --no-region-lights")...)
	if regionLightsText(d) != "%part=right" {
		t.Errorf("region lights %q after shade --no-region-lights", regionLightsText(d))
	}
}

// TestHighlightRegionAwayFromLight: a region that has only edges facing away
// from its light gets no glint, and takes none from the rest of the shape.
func TestHighlightRegionAwayFromLight(t *testing.T) {
	glints := func(lines ...string) (out []doc.Point) {
		d := effectDoc(t)
		run(t, d, append([]string{"circle 32,32 12 coral", "region set side 20,24 6,16"}, lines...)...)
		plain := effectDoc(t)
		run(t, plain, "circle 32,32 12 coral")
		for y := range d.H {
			for x := range d.W {
				if d.Pixel(0, 0, x, y) != plain.Pixel(0, 0, x, y) {
					out = append(out, doc.Point{X: x, Y: y})
				}
			}
		}
		return out
	}
	store := []string{"layer add empty", "shade --light bottom --region-light %side=right --layer empty", "layer rm empty", "highlight"}
	if got, want := glints(store...), glints("highlight --light bottom"); len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("glints %v, want those of the light from the bottom, %v", got, want)
	}
}

// TestHighlightWarnsOfNoGlint: when the region lights leave no highlight, the
// result says so.
func TestHighlightWarnsOfNoGlint(t *testing.T) {
	for _, tt := range []struct {
		line string
		want int
	}{{"highlight", 1}, {"highlight --no-region-lights", 0}} {
		d := effectDoc(t)
		run(t, d, "circle 12,12 9 coral", "region set eye 3,3 9,9", "layer add empty",
			"shade --light top-left --region-light %eye=right --layer empty", "layer rm empty")
		ctx := NewCtx(d, 0, 0)
		c, err := call(t, tt.line)
		if err != nil {
			t.Fatal(err)
		}
		if err := Run(ctx, c); err != nil {
			t.Fatal(err)
		}
		if got := ctx.Warnings(); len(got) != tt.want {
			t.Errorf("%s: warnings %q, want %d", tt.line, got, tt.want)
		}
	}

	// A glint that is there already is one: the second call paints nothing.
	d := effectDoc(t)
	run(t, d, "circle 12,12 9 coral", "region set side 3,3 19,19", "layer add empty",
		"shade --light top-left --region-light %side=right --layer empty", "layer rm empty")
	ctx := NewCtx(d, 0, 0)
	for range 2 {
		c, err := call(t, "highlight")
		if err != nil {
			t.Fatal(err)
		}
		if err := Run(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	if got := ctx.Warnings(); len(got) > 0 || len(ctx.Finish().Pixels) == 0 {
		t.Errorf("highlight twice: warnings %q", got)
	}
}

// A drawing whose colors are in no ramp can't be lit, and shade and highlight
// say how to change that. What they say works.
func TestNothingToLight(t *testing.T) {
	const warning = "nothing was lit: auto_cc6633 is in no ramp; to make one, run ramp gen <name> auto_cc6633 and then palette tidy"
	warns := func(d *doc.Doc, line string) string {
		ctx := NewCtx(d, 0, 0)
		runLines(t, ctx, line)
		return strings.Join(ctx.Warnings(), "\n")
	}
	d := fixture(t, "default")
	for _, line := range []string{"shade", "highlight", "aa", "outline", "outline --to-layer line"} {
		const empty = "nothing was drawn: layer main has no pixels; --layer names another one"
		if w := warns(d.Clone(), line); w != empty {
			t.Errorf("%s on an empty layer: %q", line, w)
		}
	}
	runLines(t, NewCtx(d, 0, 0), "rect 0,0 6,6 #cc6633", "rect 0,0 6,6 ink --outline")
	for _, line := range []string{"shade", "highlight", "shade --style rim"} {
		if w := warns(d, line); !strings.HasPrefix(w, warning) {
			t.Errorf("%s: %q", line, w)
		}
	}
	runLines(t, NewCtx(d, 0, 0), "px 3,3 white", "region set box 0,0 6,6")
	if w := warns(d, "shade"); !strings.HasPrefix(w, warning) {
		t.Errorf("an eye in a color of a ramp: %q", w)
	}
	other := d.Clone()
	runLines(t, NewCtx(other, 0, 0), "variant add ice --set auto_cc6633=#3b5dc9")
	if w := warns(other, "shade"); !strings.Contains(w, "ramp add <name> <darker> auto_cc6633 <lighter>") {
		t.Errorf("a variant has the color: %q", w)
	}
	if w := warns(d, "shade --mask %box"); !strings.HasPrefix(w, warning) {
		t.Errorf("none inside the mask: %q", w)
	}
	runLines(t, NewCtx(d, 0, 0), "ramp gen cloth auto_cc6633", "palette tidy")
	before := rows(d, 0, 0)
	if w := warns(d, "shade"); w != "" || rows(d, 0, 0) == before {
		t.Errorf("after ramp gen and palette tidy: %q\n%s", w, rows(d, 0, 0))
	}
}
