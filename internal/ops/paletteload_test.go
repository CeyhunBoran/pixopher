package ops

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/lint"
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
		{"used", "palette load default", ""},
		{"default", "palette load #38b764", ""},
		{"default", "palette load default", ""},
		{"default", "palette tidy", ""},
		{"default", "palette tidy --unused", ""},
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
