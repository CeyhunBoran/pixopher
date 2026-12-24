package ops

import (
	"fmt"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/lint"
	"github.com/CeyhunBoran/pixopher/palettes"
)

// rampColors is the colors of r's steps.
func rampColors(d *doc.Doc, r doc.Ramp) []doc.RGBA {
	var out []doc.RGBA
	for _, s := range r.Steps {
		out = append(out, d.Palette.Entries[s].Color)
	}
	return out
}

// TestLoadEveryBuiltIn loads each built-in palette onto drawings that have other
// colors, some with the same keys, names and ramps. Without --remap nothing
// looks different; with it only colors of the palette are left. Both ways the
// palette's ramps are there, with its colors: under their own names, or called
// after the palette where the drawing keeps a ramp of that name.
func TestLoadEveryBuiltIn(t *testing.T) {
	colorsAt := func(d *doc.Doc) []doc.RGBA {
		var out []doc.RGBA
		for l := range d.Layers {
			for f := range d.Frames {
				for i := range d.W * d.H {
					out = append(out, d.Palette.Entries[d.Pixel(l, f, i%d.W, i/d.W)].Color)
				}
			}
		}
		return out
	}
	for _, name := range palettes.Names() {
		pal, _ := palettes.Load(name)
		own := map[doc.RGBA]bool{{}: true}
		for _, e := range pal.Palette.Entries {
			own[e.Color] = true
		}
		for _, file := range []string{"potion", "flat", "hat", "wide"} {
			for _, flags := range []string{"", " --remap"} {
				line := "palette load " + name + flags
				before, d := fixture(t, file), fixture(t, file)
				c, err := call(t, line)
				if err != nil {
					t.Fatal(err)
				}
				if err := c.Op.Apply(NewCtx(d, 0, 0), c.Args); err != nil {
					t.Fatalf("%s on %s: %v", line, file, err)
				}
				if err := d.Validate(); err != nil {
					t.Fatalf("%s on %s: %v", line, file, err)
				}
				was, is := colorsAt(before), colorsAt(d)
				for i := range is {
					if flags == "" && was[i] != is[i] {
						t.Fatalf("%s on %s changes how it looks", line, file)
					}
					if flags != "" && !own[is[i]] {
						t.Fatalf("%s on %s leaves the color %v", line, file, is[i])
					}
				}
				for ramp, r := range pal.Ramps {
					got := d.Ramps[ramp]
					if other, ok := d.Ramps[ramp+"_"+name]; ok {
						if flags == "" && fmt.Sprint(rampColors(d, got)) != fmt.Sprint(rampColors(before, before.Ramps[ramp])) {
							t.Fatalf("%s on %s: the drawing's ramp %s has changed", line, file, ramp)
						}
						got = other
					}
					if len(got.Steps) != len(r.Steps) || got.Base != r.Base {
						t.Fatalf("%s on %s: ramp %s is %+v", line, file, ramp, got)
					}
					for i, s := range r.Steps {
						if d.Palette.Entries[got.Steps[i]].Color != pal.Palette.Entries[s].Color {
							t.Fatalf("%s on %s: ramp %s has another color at step %d", line, file, ramp, i)
						}
					}
				}
			}
		}
	}
}

// TestLoadRampNames: a palette's ramp whose name the drawing uses for other
// colors.
func TestLoadRampNames(t *testing.T) {
	do := func(d *doc.Doc, line string) string {
		t.Helper()
		c, err := call(t, line)
		if err != nil {
			t.Fatal(err)
		}
		ctx := NewCtx(d, 0, 0)
		if err := c.Op.Apply(ctx, c.Args); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		return strings.Join(ctx.Warnings(), "\n")
	}
	names := func(d *doc.Doc) string { return strings.Join(doc.SortedKeys(d.Ramps), " ") }
	start := func(remapped bool) *doc.Doc {
		d, _ := palettes.Load("db16")
		d.W, d.H = 4, 1
		do(d, "px 0,0 fire:0 1,0 fire:1 2,0 fire:2")
		if remapped {
			do(d, "variant add night --ramp fire=#000000,#111111,#222222,#333333")
		}
		return d
	}

	d := start(false)
	if w := do(d, "palette load ember"); !strings.Contains(w, "the palette's are called: fire_ember") || names(d) != "ash bone fire fire_ember" {
		t.Errorf("ramps %s, warning %q", names(d), w)
	}
	if w := do(d, "palette load ember"); strings.Contains(w, "ramp") || names(d) != "ash bone fire fire_ember" {
		t.Errorf("a second time: ramps %s, warning %q", names(d), w)
	}

	// --remap keeps it too, in the new colors, so that what was one material can
	// still be shaded as one.
	d = start(true)
	if w := do(d, "palette load ember --remap"); !strings.Contains(w, "called: ") || !strings.Contains(w, "fire_ember") || len(d.Ramps["fire"].Steps) != 4 || d.Validate() != nil {
		t.Errorf("--remap with a variant: ramps %s, warning %q, %v", names(d), w, d.Validate())
	}

	// A flat drawing loses its ramp, whatever the palette's own is called.
	d, _ = palettes.Load("na16")
	d.W, d.H = 4, 1
	do(d, "px 0,0 orange")
	if w := do(d, "palette load db16"); !strings.Contains(w, "that are gone though the drawing uses their colors: fire;") {
		t.Errorf("a flat drawing: ramps %s, warning %q", names(d), w)
	}

	d = start(false)
	do(d, "ramp add mono r b")
	do(d, "px 3,0 b")
	if do(d, "palette load 1bit"); !strings.Contains(names(d), "mono_1bit") || d.Validate() != nil {
		t.Errorf("1bit: ramps %s, %v", names(d), d.Validate())
	}
}

// TestLintLeavesBuiltInPalettes: two colors that an author put into one palette
// are no duplicates, for lint and for lint fix, until one of them is changed.
func TestLintLeavesBuiltInPalettes(t *testing.T) {
	d, ok := palettes.Load("resurrect64")
	if !ok {
		t.Fatal("no resurrect64")
	}
	d.W, d.H = d.Palette.Len(), 1
	for i := 1; i < d.W; i++ {
		d.SetPixel(0, 0, i, 0, doc.Index(i))
	}
	if n := len(lint.NearDuplicates(d, nil)); n == 0 {
		t.Fatal("the palette has no close pair, so this tests nothing")
	}
	if ps := lint.NearDuplicates(d, palettes.Entries()); len(ps) != 0 {
		t.Errorf("pairs %v", ps)
	}
	colors := d.Palette.Len()
	fix := func() {
		t.Helper()
		c, err := call(t, "lint fix --rule near-duplicate-color")
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Op.Apply(NewCtx(d, 0, 0), c.Args); err != nil {
			t.Fatal(err)
		}
	}
	fix()
	if d.Palette.Len() != colors {
		t.Errorf("lint fix merged %d colors", colors-d.Palette.Len())
	}
	twin := d.Palette.Entries[1]
	twin.Key, twin.Name = "+", "twin"
	d.Palette.Entries = append(d.Palette.Entries, twin)
	d.SetPixel(0, 0, 0, 0, doc.Index(colors))
	fix()
	if d.Palette.Len() != colors {
		t.Error("lint fix left a color that someone added")
	}
}

// TestUnusedBuiltIn: a new document on any built-in palette has no finding.
func TestUnusedBuiltIn(t *testing.T) {
	for _, name := range palettes.Names() {
		d, _ := palettes.Load(name)
		if fs := lint.Run(&lint.Input{Doc: d, Pix: make([]doc.Index, 1), BuiltIn: palettes.Entries()}, nil); len(fs) != 0 {
			t.Errorf("%s: %s: %s", name, fs[0].Rule, fs[0].Message)
		}
	}
	d, _ := palettes.Load("ember")
	d.Palette.Entries[2].Name = "mine"
	fs := lint.Run(&lint.Input{Doc: d, Pix: make([]doc.Index, 1), BuiltIn: palettes.Entries()}, nil)
	if len(fs) != 1 || !strings.Contains(fs[0].Message, "no pixels: mine") {
		t.Errorf("a renamed color: %+v", fs)
	}
}
