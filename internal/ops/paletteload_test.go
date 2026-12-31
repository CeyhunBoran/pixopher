package ops

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/lint"
	"github.com/CeyhunBoran/pixopher/palettes"
)

func hexes(n int) string {
	var parts []string
	for i := range n {
		parts = append(parts, fmt.Sprintf("#%02x%02x40", i%256, i/256))
	}
	return strings.Join(parts, ",")
}

// create runs the new op with --palette.
func create(t *testing.T, palette string) (*doc.Doc, error) {
	t.Helper()
	c, err := call(t, "new big.pxo --size 4x4 --palette "+palette)
	if err != nil {
		t.Fatal(err)
	}
	d, _, err := c.Op.(Creator).Create(c.Args)
	return d, err
}

// TestNewKeyWidth: a new document starts with one-character keys as long as
// they are enough, and with two-character ones beyond that.
func TestNewKeyWidth(t *testing.T) {
	for _, tt := range []struct{ colors, width int }{{82, 1}, {83, 2}, {300, 2}} {
		d, err := create(t, hexes(tt.colors))
		if err != nil {
			t.Fatal(err)
		}
		if d.KeyWidth != tt.width || d.Palette.Len() != tt.colors+1 {
			t.Fatalf("%d colors: key width %d with %d entries, want width %d", tt.colors, d.KeyWidth, d.Palette.Len()-1, tt.width)
		}
		if err := d.Validate(); err != nil {
			t.Fatal(err)
		}
		d.SetPixel(0, 0, 1, 1, doc.Index(tt.colors))
		roundTrip(t, serialize(t, d))
	}
	_, err := create(t, hexes(82*82+1))
	if e, ok := errors.AsType[*errs.Error](err); !ok || e.Code != errs.PaletteFull || e.Arg != "palette" {
		t.Fatalf("too many colors: %v", err)
	}
}

// TestLoadPaletteFull: an existing document never switches to two-character
// keys on its own; the error names the command that does.
func TestLoadPaletteFull(t *testing.T) {
	d := fixture(t, "potion")
	c, err := call(t, "palette load "+hexes(83))
	if err != nil {
		t.Fatal(err)
	}
	err = c.Op.Apply(NewCtx(d, 0, 0), c.Args)
	e, ok := errors.AsType[*errs.Error](err)
	if !ok || e.Code != errs.PaletteFull || !strings.Contains(e.Hint, "palette widen") {
		t.Fatalf("got %v", err)
	}
	d.Widen()
	if err := c.Op.Apply(NewCtx(d, 0, 0), c.Args); err != nil {
		t.Fatal(err)
	}
}

// TestLoadLooksTheSame: without --remap no pixel changes color, in the
// document's palette and in its variants; with it every pixel has a color of
// the list.
func TestLoadLooksTheSame(t *testing.T) {
	const list = "#000000,#ff0000,#38b764,#ffffff"
	for _, name := range []string{"potion", "flat", "hat", "variants", "clash", "lintfix-frames", "twins", "wide"} {
		for _, line := range []string{"palette load " + list, "palette load default", "palette tidy", "palette tidy --unused", "palette widen"} {
			before, d := fixture(t, name), fixture(t, name)
			c, err := call(t, line)
			if err != nil {
				t.Fatal(err)
			}
			if err := c.Op.Apply(NewCtx(d, 0, 0), c.Args); err != nil {
				t.Fatalf("%s on %s: %v", line, name, err)
			}
			if err := d.Validate(); err != nil {
				t.Fatalf("%s on %s: %v", line, name, err)
			}
			looks := func(d *doc.Doc) string {
				var b strings.Builder
				views := []*doc.Doc{d}
				for _, v := range doc.SortedKeys(d.Variants) {
					views = append(views, d.WithVariant(d.Variants[v]))
				}
				for _, v := range views {
					for l := range v.Layers {
						for f := range v.Frames {
							for i := range v.W * v.H {
								fmt.Fprint(&b, v.Palette.Entries[v.Pixel(l, f, i%v.W, i/v.W)].Color)
							}
						}
					}
				}
				return b.String()
			}
			if looks(before) != looks(d) {
				t.Errorf("%s on %s changes how it looks", line, name)
			}
		}
	}
	d := fixture(t, "flat")
	c, _ := call(t, "palette load "+list+" --remap")
	if err := c.Op.Apply(NewCtx(d, 0, 0), c.Args); err != nil {
		t.Fatal(err)
	}
	if d.Palette.Len() != 5 {
		t.Fatalf("%d colors after --remap, want 4", d.Palette.Len()-1)
	}
}

// TestPaletteWarnings: what a palette command takes away without being asked
// is in its warnings, and what it was asked for is not.
func TestPaletteWarnings(t *testing.T) {
	for _, tc := range []struct{ fixture, line, want string }{
		{"potion", "palette load #38b764", "ramps that are gone though the drawing uses their colors: liquid;"},
		{"potion", "palette load #000000,#ffffff --remap", "colors that became one: "},
		{"used", "palette load default", "1 color has another key here than in palette library: blue is e, not b; run palette list"},
		{"default", "palette load #38b764", ""},
		{"default", "palette load default", ""},
		{"default", "palette tidy", ""},
		{"default", "palette tidy --unused", "the palette is empty now"},
		{"default", "ramp add up ink dusk white", ""},
		{"default", "ramp add down white dusk ink", "the steps of ramp down don't go from dark to light, so shade would light the wrong side; that order is o d w"},
		{"default", "ramp gen gem #c02840", ""},
		{"default", "ramp gen blue #c02840 --steps 4 --if-missing", ""},
		{"default", "ramp gen blue #c02840 --steps 4 --keys 'n b s i' --if-missing", ""},
		{"default", "ramp gen blue #c02840 --if-missing", "ramp blue was there already and is kept: it has 4 steps, not 5"},
		{"default", "ramp gen blue #c02840 --keys '1 2 3' --if-missing", "is kept: it has 4 steps, not 3, and the keys n b s i, not 1 2 3"},
		{"default", "palette load db16", "14 colors have another key here than in palette library: plum is e, not p; "},
		{"default", "ramp add aqua navy blue sky", "blue has the same base as aqua, blue; shade and highlight use aqua for that color, the first by name"},
		{"default", "ramp add fur plum coral yellow", "warm has the same base as fur, coral; shade and highlight use fur"},
		{"default", "ramp add wool plum coral yellow", "warm has the same base as wool, coral; shade and highlight use warm"},
		{"default", "ramp add wool plum coral yellow --base plum", ""},
		{"default", "palette load db16 --remap --match-ramps", "no ramp of the drawing has the name of one of the palette's, so --match-ramps changes nothing: db16 has bone, "},
		{"default", "ramp gen moss green", "palette entry green (key g) already has the base color, which is now moss_2 too; both stay"},
		{"potion", "palette load #123456", "ramps that are gone though the drawing uses their colors: liquid;"},
		{"used", "palette tidy --unused", ""},
	} {
		d := fixture(t, tc.fixture)
		c, err := call(t, tc.line)
		if err != nil {
			t.Fatal(err)
		}
		ctx := NewCtx(d, 0, 0)
		if err := c.Op.Apply(ctx, c.Args); err != nil {
			t.Fatal(err)
		}
		got := strings.Join(ctx.Warnings(), "\n")
		if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
			t.Errorf("%s on %s warns %q, want %q", tc.line, tc.fixture, got, tc.want)
		}
	}
	d, _ := doc.New(4, 4)
	d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: "a", Name: "red", Color: doc.RGBA{R: 255, A: 255}})
	c, _ := call(t, "palette tidy --unused")
	ctx := NewCtx(d, 0, 0)
	if err := c.Op.Apply(ctx, c.Args); err != nil || len(ctx.Warnings()) != 1 {
		t.Errorf("emptying the palette warns %q (%v)", ctx.Warnings(), err)
	}
}

// TestTidyHint: lint only sends you to palette tidy for a pair that it
// merges.
func TestTidyHint(t *testing.T) {
	hints := func(d *doc.Doc) (n int) {
		for _, f := range lint.Run(&lint.Input{Doc: d}, []string{"near-duplicate-color"}) {
			if strings.Contains(f.Hint, "palette tidy") {
				n++
			}
		}
		return n
	}
	d := fixture(t, "twins")
	if hints(d) == 0 {
		t.Error("no pair of equal colors is sent to palette tidy")
	}
	c, _ := call(t, "palette tidy")
	if err := c.Op.Apply(NewCtx(d, 0, 0), c.Args); err != nil {
		t.Fatal(err)
	}
	if n := hints(d); n != 0 {
		t.Errorf("%d hints for palette tidy are left after it ran", n)
	}
}

// TestDiffRamps: a ramp or part whose colors only moved in the palette is not
// a change.
func TestDiffRamps(t *testing.T) {
	for _, name := range []string{"potion", "linked"} {
		before, d := fixture(t, name), fixture(t, name)
		c, _ := call(t, "palette load #010203=new,#f4f4f4")
		if err := c.Op.Apply(NewCtx(d, 0, 0), c.Args); err != nil {
			t.Fatal(err)
		}
		c, _ = call(t, "palette widen")
		if err := c.Op.Apply(NewCtx(d, 0, 0), c.Args); err != nil {
			t.Fatal(err)
		}
		for _, l := range headerChanges(before, d) {
			if strings.HasSuffix(l, " changed") {
				t.Errorf("%s: %s", name, l)
			}
		}
	}
}

// TestInline: the file is read once, and the line then holds its colors.
func TestInline(t *testing.T) {
	read := func(path, arg string) ([]byte, error) {
		if path != "my.gpl" || arg != "palette" {
			t.Fatalf("read %q for %q", path, arg)
		}
		return []byte("GIMP Palette\nName: x\n#\n26 28 44\tInk Black\n177 62 83\tUntitled\n"), nil
	}
	for line, want := range map[string]string{
		"palette load my.gpl --remap":           "palette load #1a1c2c=ink_black,#b13e53 --remap",
		"palette load default":                  "palette load default",
		"palette load #1a1c2c":                  "palette load #1a1c2c",
		"new a.pxo --palette my.gpl":            "new a.pxo --palette #1a1c2c=ink_black,#b13e53",
		"palette rename o my.gpl":               "palette rename o my.gpl",
		"new a.pxo --size 4x4 --palette 'none'": "new a.pxo --size 4,4 --palette none",
	} {
		c, err := call(t, line)
		if err != nil {
			t.Fatal(err)
		}
		if err := Inline(&c, read); err != nil {
			t.Fatal(err)
		}
		if c.Line != want {
			t.Errorf("%s became %s, want %s", line, c.Line, want)
		}
	}
}

// shades is a document with ramp gem (four steps) and ramp sky (two), drawn
// with the named entries.
func shades(t *testing.T, drawn ...string) *doc.Doc {
	t.Helper()
	d, err := create(t, "none")
	if err != nil {
		t.Fatal(err)
	}
	apply(t, d, "ramp gen gem #3b5dc9 --steps 4")
	apply(t, d, "ramp gen sky #e0a070 --steps 2")
	for i, name := range drawn {
		v, ok := d.Palette.ByName(name)
		if !ok {
			t.Fatalf("no entry %s", name)
		}
		d.SetPixel(0, 0, i, 0, v)
	}
	return d
}

func apply(t *testing.T, d *doc.Doc, line string) *Ctx {
	t.Helper()
	c, err := call(t, line)
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewCtx(d, 0, 0)
	if err := Run(ctx, c); err != nil {
		t.Fatalf("%s: %v", line, err)
	}
	if err := d.Validate(); err != nil {
		t.Fatalf("%s: %v", line, err)
	}
	return ctx
}

// TestLoadKeepsRamps: without --remap a ramp stays whole when two of its steps
// are drawn, and goes with a warning when one is.
func TestLoadKeepsRamps(t *testing.T) {
	for _, tc := range []struct {
		drawn  []string
		stays  bool
		colors int
		warns  bool
	}{
		{[]string{"gem_0", "gem_3"}, true, 1 + 4, false},
		{[]string{"gem_1"}, false, 1 + 1, true},
		{nil, false, 1, false},
	} {
		d := shades(t, tc.drawn...)
		ctx := apply(t, d, "palette load #ff00ff")
		r, ok := d.Ramps["gem"]
		if ok != tc.stays || ok && len(r.Steps) != 4 || d.Palette.Len()-1 != tc.colors || (len(ctx.Warnings()) > 0) != tc.warns {
			t.Errorf("drawn with %v: ramps %v, %d colors, warnings %q", tc.drawn, d.Ramps, d.Palette.Len()-1, ctx.Warnings())
		}
	}
	// A palette without room for the steps nobody drew with loads without them.
	d := shades(t, "gem_0", "gem_3")
	apply(t, d, "palette load "+hexes(80))
	if _, ok := d.Ramps["gem"]; ok || d.Palette.Len()-1 != 82 {
		t.Errorf("full palette: ramps %v, %d colors", d.Ramps, d.Palette.Len()-1)
	}
}

// TestRemapRamp: with --remap the steps of a ramp stay apart where the new
// palette has shades for them, though the closest color of two is the same one,
// and share a color rather than take one of another hue.
func TestRemapRamp(t *testing.T) {
	for _, tc := range []struct {
		palette string
		want    string // the colors of gem_0 to gem_3
		ramp    bool
	}{
		{"#000000,#2030a0,#3448b0,#4058c0,#4860d0,#ffffff", "#2030a0 #3448b0 #4058c0 #4860d0", true},
		{"#ff0000,#3b5dc9,#00ff00", "#3b5dc9 #3b5dc9 #3b5dc9 #3b5dc9", false},
	} {
		d := shades(t, "gem_0", "gem_1", "gem_2", "gem_3")
		apply(t, d, "palette load "+tc.palette+" --remap")
		var got []string
		for x := range 4 {
			got = append(got, color.Hex(d.Palette.Entries[d.Pixel(0, 0, x, 0)].Color))
		}
		if _, ok := d.Ramps["gem"]; strings.Join(got, " ") != tc.want || ok != tc.ramp {
			t.Errorf("%s: %v, ramps %v; want %s", tc.palette, got, d.Ramps, tc.want)
		}
	}
}

// TestRemapDrawnFirst: a drawn color goes to its closest one, whatever the steps
// of its ramp that nobody drew with would need.
func TestRemapDrawnFirst(t *testing.T) {
	d := shades(t)
	apply(t, d, "palette load default --remap")
	apply(t, d, "px 0,0 sky")
	apply(t, d, "palette load #140c1c,#442434,#30346d,#4e4a4e,#854c30,#346524,#d04648,#757161,#597dce,#d27d2c,#8595a1,#6daa2c,#d2aa99,#6dc2ca,#dad45e,#deeed6 --remap")
	if got := color.Hex(d.Palette.Entries[d.Pixel(0, 0, 0, 0)].Color); got != "#597dce" {
		t.Errorf("sky went to %s, want #597dce", got)
	}
}

// TestTidyRamps: --unused takes the ramps along that nothing uses, and keeps
// those a pixel, a part or a variant uses.
func TestTidyRamps(t *testing.T) {
	for _, tc := range []struct {
		drawn []string
		lines []string
		want  string // the ramps left
	}{
		{nil, nil, ""},
		{[]string{"gem_2"}, nil, "gem"},
		{[]string{"gem_2"}, []string{"variant add dusk --ramp sky=#111111,#222222"}, "gem sky"},
		{[]string{"gem_2"}, []string{"variant add dusk --set sky_0=#111111"}, "gem sky"},
		{[]string{"gem_2"}, []string{"part add dot e"}, "gem sky"},
		// Merging a color into a step would make its ramp look used.
		{nil, []string{"palette add 1 #3b5dc9 ruby", "px 0,0 ruby"}, ""},
	} {
		d := shades(t, tc.drawn...)
		for _, l := range tc.lines {
			apply(t, d, l)
		}
		apply(t, d, "palette tidy --unused")
		if got := strings.Join(doc.SortedKeys(d.Ramps), " "); got != tc.want {
			t.Errorf("drawn with %v, %v: ramps %q, want %q", tc.drawn, tc.lines, got, tc.want)
		}
	}
}

// TestTidyChosenName: a step that ramp gen named takes the name of the equal
// color that goes, and keeps one that someone chose or that it can't take.
func TestTidyChosenName(t *testing.T) {
	for _, tc := range []struct {
		lines []string
		want  string // the name of the step
	}{
		{nil, "ruby"},
		{[]string{"palette rename gem_1 deep"}, "deep"},
		{[]string{"palette rename ruby auto_3b5dc9"}, "gem_1"},
		{[]string{"palette rename gem_1 auto_3b5dc9"}, "ruby"},
		// The variant can't hold a color and a ramp called ruby.
		{[]string{"ramp gen ruby #c02840 --steps 2", "variant add dusk --ramp ruby=#111111,#222222 --set gem_1=#3b5dc9"}, "gem_1"},
	} {
		d := shades(t)
		apply(t, d, "palette add 1 #3b5dc9 ruby")
		apply(t, d, "px 0,0 ruby")
		for _, l := range tc.lines {
			apply(t, d, l)
		}
		apply(t, d, "palette tidy")
		if d.Pixel(0, 0, 0, 0) != d.Ramps["gem"].Steps[1] {
			t.Fatalf("%v: the pixel is not on the step", tc.lines)
		}
		if got := d.Palette.Entries[d.Ramps["gem"].Steps[1]].Name; got != tc.want {
			t.Errorf("%v: the step is called %s, want %s", tc.lines, got, tc.want)
		}
	}
}

// TestUnknownPaletteHint: only new takes none.
func TestUnknownPaletteHint(t *testing.T) {
	_, err := create(t, "nosuch")
	if e, ok := errors.AsType[*errs.Error](err); !ok || !strings.HasPrefix(e.Hint, "use default, 1bit, ") || !strings.Contains(e.Hint, "none for an empty palette, a file ending in") {
		t.Errorf("new: %+v", err)
	}
	c, _ := call(t, "palette load nosuch")
	err = c.Op.Apply(NewCtx(fixture(t, "potion"), 0, 0), c.Args)
	if e, ok := errors.AsType[*errs.Error](err); !ok || strings.Contains(e.Hint, "none") {
		t.Errorf("palette load: %+v", err)
	}
}

// TestMatchRamps: with --match-ramps every drawn color of a ramp whose name both
// palettes have goes into the new palette's ramp, in the same order, and no two
// become one while that ramp has room.
func TestMatchRamps(t *testing.T) {
	for _, from := range palettes.Names() {
		for _, to := range palettes.Names() {
			old, _ := palettes.Load(from)
			pal, _ := palettes.Load(to)
			for name, r := range old.Ramps {
				want, ok := pal.Ramps[name]
				if !ok || from == to {
					continue
				}
				d, _ := palettes.Load(from)
				d.W, d.H = len(r.Steps), 1
				ctx := NewCtx(d, 0, 0)
				for x := range r.Steps {
					runLines(t, ctx, fmt.Sprintf("px %d,0 %s:%d", x, name, x))
				}
				ctx = NewCtx(d, 0, 0)
				runLines(t, ctx, "palette load "+to+" --remap --match-ramps")
				if err := d.Validate(); err != nil {
					t.Fatal(err)
				}
				if got := rampColors(d, d.Ramps[name]); fmt.Sprint(got) != fmt.Sprint(rampColors(pal, want)) {
					t.Errorf("%s to %s: ramp %s is %v", from, to, name, got)
				}
				seen, last := map[int]bool{}, -1
				for x, s := range r.Steps {
					if old.Palette.Entries[s].Name == "ink" {
						continue
					}
					at := slices.Index(d.Ramps[name].Steps, d.Pixel(0, 0, x, 0))
					if at < last || at < 0 {
						t.Errorf("%s to %s: step %d of %s is step %d after %d", from, to, x, name, at, last)
					}
					seen[at], last = true, at
				}
				inks := func(d *doc.Doc, r doc.Ramp) int {
					v, _ := d.Palette.ByName("ink")
					if slices.Contains(r.Steps, v) {
						return 1
					}
					return 0
				}
				n := len(r.Steps) - inks(old, r)
				if room := len(want.Steps) - inks(old, r)*inks(pal, want); len(seen) != min(n, room) {
					t.Errorf("%s to %s: %d shades of %s have %d colors, with room for %d", from, to, n, name, len(seen), room)
				}
				for _, w := range ctx.Warnings() {
					if strings.Contains(w, name+"_"+to) || strings.Contains(w, "gone though") && strings.Contains(w, " "+name+";") {
						t.Errorf("%s to %s: %s", from, to, w)
					}
				}
			}
		}
	}
}

// A color that two ramps share goes with the one that more is drawn of, and a
// variant of a ramp that would be replaced stops the load.
func TestMatchRampsShared(t *testing.T) {
	d, _ := palettes.Load("db16")
	d.W, d.H = 4, 1
	runLines(t, NewCtx(d, 0, 0), "px 0,0 skin:0 1,0 skin:1 2,0 skin:2", "palette load aap64 --remap --match-ramps")
	if at := slices.Index(d.Ramps["skin"].Steps, d.Pixel(0, 0, 0, 0)); at != 0 {
		t.Errorf("the shadow of the skin, which fire has too, is step %d of skin", at)
	}

	// Two ramps that share their lightest step: the fill of the second doesn't
	// have to make room for it.
	d, _ = palettes.Load("pico8")
	d.W, d.H = 8, 1
	runLines(t, NewCtx(d, 0, 0), "px 0,0 fire:0 1,0 fire:1 2,0 fire:2 3,0 fire:-1 4,0 leaf 5,0 leaf:0 6,0 leaf:1 7,0 leaf:-1",
		"palette load db16 --remap --match-ramps")
	if got := d.Palette.Entries[d.Pixel(0, 0, 4, 0)].Name; got != "green" {
		t.Errorf("the leaf is %s", got)
	}

	d, _ = palettes.Load("db16")
	d.W, d.H = 4, 1
	runLines(t, NewCtx(d, 0, 0), "px 0,0 fire", "variant add night --ramp fire=#000000,#111111,#222222,#333333")
	c, _ := call(t, "palette load aap64 --remap --match-ramps")
	if err := c.Op.Apply(NewCtx(d, 0, 0), c.Args); errs.CodeOf(err) != errs.InUse {
		t.Errorf("a variant recolors fire: %v", err)
	}
	// The palette it has already changes nothing.
	c, _ = call(t, "palette load db16 --remap --match-ramps")
	if err := c.Op.Apply(NewCtx(d, 0, 0), c.Args); err != nil || len(d.Ramps) != 6 {
		t.Errorf("loading the same palette: %v, ramps %v", err, doc.SortedKeys(d.Ramps))
	}
}
