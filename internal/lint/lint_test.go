package lint

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	_ "github.com/CeyhunBoran/pixopher/internal/golden" // registers -update
)

// Fixtures are drawn from scratch as letter grids: . is transparent, and
// the letters are the entries of fixturePalette, in order.
const fixtureLetters = ".abcdefg"

func fixturePalette() []doc.Entry {
	col := func(r, g, b byte) doc.RGBA { return doc.RGBA{R: r, G: g, B: b, A: 0xff} }
	return []doc.Entry{
		{Key: "a", Name: "skin", Color: col(0xe0, 0xa0, 0x80)},
		{Key: "b", Name: "skin_dark", Color: col(0x90, 0x50, 0x40)},
		{Key: "c", Name: "ink", Color: col(0x20, 0x20, 0x30)},
		{Key: "d", Name: "sky", Color: col(0x60, 0xa0, 0xe0)},
		{Key: "e", Name: "auto_00ff00", Color: col(0x00, 0xff, 0x00)},
		{Key: "f", Name: "moss", Color: col(0x40, 0x80, 0x40)},
		{Key: "g", Name: "gold", Color: col(0xf0, 0xc0, 0x40)},
	}
}

// grid builds a document from rows of letters, with the pixels on layer 0,
// frame 0, and returns the input to lint them.
func grid(t *testing.T, rows ...string) (*doc.Doc, *Input) {
	t.Helper()
	d, err := doc.New(len(rows[0]), len(rows))
	if err != nil {
		t.Fatal(err)
	}
	d.Palette.Entries = append(d.Palette.Entries, fixturePalette()...)
	for y, row := range rows {
		for x, r := range row {
			if i := strings.IndexRune(fixtureLetters, r); i > 0 {
				d.SetPixel(0, 0, x, y, doc.Index(i))
			}
		}
	}
	pix := d.Pixels(0, 0)
	if len(pix) == 0 {
		pix = make([]doc.Index, d.W*d.H) // nothing drawn: all transparent
	}
	return d, &Input{Doc: d, Pix: pix}
}

// ids returns the rule ids and positions of fs, such as "orphan-pixel@2,1".
func ids(fs []Finding) []string {
	var out []string
	for _, f := range fs {
		s := f.Rule
		if f.At != nil {
			s += "@" + itoa(f.At[0]) + "," + itoa(f.At[1])
		}
		out = append(out, s)
	}
	return out
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestRulesAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range Rules() {
		if seen[r.ID] || r.Summary == "" || r.check == nil || r.Severity.Rank() > 2 {
			t.Errorf("rule %q is a duplicate, has no summary or check, or has a bad severity", r.ID)
		}
		seen[r.ID] = true
		if got, ok := Lookup(r.ID); !ok || got.ID != r.ID {
			t.Errorf("Lookup(%q) = %v, %v", r.ID, got.ID, ok)
		}
	}
	if _, ok := Lookup("nope"); ok {
		t.Error("Lookup found a rule that does not exist")
	}
	if !slices.Equal(IDs(), []string{"palette-overflow", "many-colors", "off-palette", "near-duplicate-color", "low-contrast-ramp", "unused-color", "orphan-pixel", "jaggy-line", "doubled-line", "outline-gap", "banding", "pillow-shading", "light-inconsistency", "stray-alpha", "silhouette-noise", "symmetry-break", "seam", "empty-layer", "empty-frame", "frame-jitter"}) {
		t.Errorf("IDs() = %v", IDs())
	}
}

func TestSeverity(t *testing.T) {
	if !Error.AtLeast(Warn) || !Warn.AtLeast(Warn) || Info.AtLeast(Warn) || !Info.AtLeast(Info) || Severity("x").AtLeast(Info) {
		t.Error("AtLeast ranks severities wrongly")
	}
}

// only runs one rule on in, so a test is about that rule alone.
func only(in *Input, rule string) []Finding { return Run(in, []string{rule}) }

func TestOrphanPixel(t *testing.T) {
	t.Run("positive: a speck inside a patch", func(t *testing.T) {
		_, in := grid(t,
			"aaaaa",
			"aabaa",
			"aaaaa",
		)
		fs := only(in, "orphan-pixel")
		if got := ids(fs); !slices.Equal(got, []string{"orphan-pixel@2,1"}) {
			t.Fatalf("findings %v", got)
		}
		if fs[0].Message != `single pixel of "skin_dark" surrounded by "skin"` || fs[0].Severity != Warn || fs[0].Hint == "" {
			t.Errorf("finding %+v", fs[0])
		}
	})
	t.Run("positive: two specks, in reading order", func(t *testing.T) {
		_, in := grid(t,
			"aaaaaaa",
			"aabaaaa",
			"aaaaaca",
			"aaaaaaa",
		)
		if got := ids(only(in, "orphan-pixel")); !slices.Equal(got, []string{"orphan-pixel@2,1", "orphan-pixel@5,2"}) {
			t.Fatalf("findings %v", got)
		}
	})
	for _, tt := range []struct {
		name string
		rows []string
	}{
		{"negative: a pair is a detail, not a speck", []string{"aaaaa", "aabba", "aaaaa"}},
		{"negative: a lone pixel in transparent space", []string{".....", "..b..", "....."}},
		{"negative: a pixel on the edge has no full ring", []string{"aaaaa", "baaaa", "aaaaa"}},
		{"negative: a ring of two colors", []string{"aadaa", "aabaa", "aaaaa"}},
		{"negative: a transparent hole is not a pixel", []string{"aaaaa", "aa.aa", "aaaaa"}},
		{"negative: a ring with a transparent cell", []string{"aa.aa", "aabaa", "aaaaa"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, in := grid(t, tt.rows...)
			if got := ids(only(in, "orphan-pixel")); len(got) != 0 {
				t.Errorf("findings %v", got)
			}
		})
	}
	for _, tt := range []struct {
		name string
		rows []string
		want []string
	}{
		{"a row of a dither pattern", []string{"aaaaaaaaaaa", "abaaabaaaba", "aaaaaaaaaaa"}, nil},
		{"a column of one", []string{"aaa", "aba", "aaa", "aba", "aaa", "aba", "aaa"}, nil},
		{"a square of one", []string{"aaaaa", "ababa", "aaaaa", "ababa", "aaaaa"}, nil},
		{"one that starts at the edge", []string{"aaaaaaaaaa", "baaabaaaba", "aaaaaaaaaa"}, nil},
		{"one that something is drawn over", []string{"aaaaaaaaaac", "abaaabaaabc", "aaaaaaaaaac"}, nil},
		{"a pair, such as eyes", []string{"aaaaaaa", "abaaaba", "aaaaaaa"}, []string{"orphan-pixel@1,1", "orphan-pixel@5,1"}},
		{"three unevenly apart", []string{"aaaaaaaaaaa", "ababaaaaaba", "aaaaaaaaaaa"}, []string{"orphan-pixel@1,1", "orphan-pixel@3,1", "orphan-pixel@9,1"}},
		{"three of different colors", []string{"aaaaaaa", "abacada", "aaaaaaa"}, []string{"orphan-pixel@1,1", "orphan-pixel@3,1", "orphan-pixel@5,1"}},
		{"a speck next to a pattern", []string{"aaaaaaaaaaaaaa", "abaaabaaabaaca", "aaaaaaaaaaaaaa"}, []string{"orphan-pixel@12,1"}},
	} {
		t.Run("dither: "+tt.name, func(t *testing.T) {
			_, in := grid(t, tt.rows...)
			if got := ids(only(in, "orphan-pixel")); !slices.Equal(got, tt.want) {
				t.Errorf("findings %v, want %v", got, tt.want)
			}
		})
	}
	t.Run("blended pixels are skipped, never read as a palette index", func(t *testing.T) {
		_, in := grid(t,
			"aaaaa",
			"aabaa",
			"aaaaa",
		)
		in.Pix[1*5+2] = Blended
		if got := ids(only(in, "orphan-pixel")); len(got) != 0 {
			t.Errorf("a blended pixel was flagged: %v", got)
		}
		in.Pix[1*5+2] = doc.Index(2)
		in.Pix[0*5+1] = Blended // a blended neighbor can't be compared
		if got := ids(only(in, "orphan-pixel")); len(got) != 0 {
			t.Errorf("a blended neighbor was compared: %v", got)
		}
	})
}

func TestPaletteOverflow(t *testing.T) {
	d, in := grid(t, "abcd")
	if got := ids(only(in, "palette-overflow")); len(got) != 0 {
		t.Errorf("no limit set: %v", got)
	}
	d.Lint.MaxColors = 4
	if got := ids(only(in, "palette-overflow")); len(got) != 0 {
		t.Errorf("4 colors at limit 4: %v", got)
	}
	d.Lint.MaxColors = 3
	fs := only(in, "palette-overflow")
	if len(fs) != 1 || fs[0].Severity != Error || fs[0].At != nil || fs[0].Message != "4 colors used, limit is 3" {
		t.Errorf("findings %+v", fs)
	}
}

// TestManyColors: the rule starts above one and a half colors per pixel of the
// side, never under 17, and leaves a document with a limit to palette-overflow.
func TestManyColors(t *testing.T) {
	for _, tc := range []struct{ w, h, want int }{{1, 1, 16}, {8, 8, 16}, {11, 11, 16}, {16, 16, 24}, {32, 32, 48}, {64, 64, 96}, {64, 16, 48}, {24, 24, 36}, {1024, 1024, 1536}} {
		if got := ManyColors(tc.w, tc.h); got != tc.want {
			t.Errorf("%dx%d accepts %d colors, want %d", tc.w, tc.h, got, tc.want)
		}
	}
	d, _ := doc.New(16, 16)
	draw := func(n int) {
		for i := d.Palette.Len(); i <= n; i++ {
			d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: "k" + itoa(i), Name: "n" + itoa(i), Color: doc.RGBA{R: uint8(i), A: 255}})
			d.SetPixel(0, 0, i%16, i/16, doc.Index(i))
		}
	}
	in := &Input{Doc: d}
	draw(24)
	if fs := only(in, "many-colors"); len(fs) != 0 {
		t.Errorf("24 colors: %+v", fs)
	}
	draw(25)
	fs := only(in, "many-colors")
	if len(fs) != 1 || fs[0].Severity != Info || fs[0].At != nil || fs[0].Message != "25 colors used, and 16x16 has room for about 24 that can be told apart" {
		t.Errorf("25 colors: %+v", fs)
	}
	d.Lint.MaxColors = 64
	if fs := only(in, "many-colors"); len(fs) != 0 {
		t.Errorf("with a limit: %+v", fs)
	}
	d.Lint.MaxColors, d.Layers[0].Reference = 0, true
	if fs := only(in, "many-colors"); len(fs) != 0 {
		t.Errorf("on a reference layer: %+v", fs)
	}
}

// The palette rules read the whole document: a color used only on a hidden
// layer, on another frame or in a part is used, and what is linted is only
// the pixels in Input.Pix.
func TestPaletteRulesReadTheWholeDocument(t *testing.T) {
	d, in := grid(t, "a...", "....")
	d.Layers = append(d.Layers, doc.NewLayer("hidden"))
	d.Layers[1].Visible = false
	d.Frames = append(d.Frames, doc.Frame{DurationMS: 100})
	d.SetPixel(1, 0, 1, 0, 2)                                // b, on the hidden layer
	d.SetPixel(0, 1, 2, 0, 3)                                // c, on frame 1
	d.Parts["p"] = doc.Part{W: 1, H: 1, Pix: []doc.Index{4}} // d, in a part
	d.Lint.MaxColors = 3
	fs := only(in, "palette-overflow")
	if len(fs) != 1 || fs[0].Message != "4 colors used, limit is 3" {
		t.Errorf("overflow findings %+v", fs)
	}
	fs = only(in, "unused-color")
	if len(fs) != 1 || !strings.Contains(fs[0].Message, "3 palette colors have no pixels: auto_00ff00, moss, gold") {
		t.Errorf("unused findings %+v", fs)
	}
}

func TestOffPalette(t *testing.T) {
	_, in := grid(t, "aea.")
	fs := only(in, "off-palette")
	if len(fs) != 1 || fs[0].Severity != Warn || fs[0].At != nil ||
		fs[0].Message != `"auto_00ff00" (key e) was added for a raw color and has no real name` ||
		!strings.Contains(fs[0].Hint, "palette rename e <name>") {
		t.Errorf("findings %+v", fs)
	}
	// Negative: a named color, and an auto color nobody uses (that one is
	// unused-color's).
	_, in = grid(t, "aaca")
	if got := ids(only(in, "off-palette")); len(got) != 0 {
		t.Errorf("findings %v", got)
	}
}

func TestUnusedColor(t *testing.T) {
	_, in := grid(t, "abcdefg")
	if got := ids(only(in, "unused-color")); len(got) != 0 {
		t.Errorf("every color is used: %v", got)
	}
	_, in = grid(t, "abcdef.")
	fs := only(in, "unused-color")
	if len(fs) != 1 || fs[0].Severity != Info || fs[0].Message != `1 palette color has no pixels: gold` {
		t.Errorf("findings %+v", fs)
	}
	// Many unused colors are one finding that lists the first few.
	_, in = grid(t, "a......")
	fs = only(in, "unused-color")
	if len(fs) != 1 || fs[0].Message != "6 palette colors have no pixels: skin_dark, ink, sky, auto_00ff00, moss, gold" {
		t.Errorf("findings %+v", fs)
	}
	in.Doc.Palette.Entries = append(in.Doc.Palette.Entries, doc.Entry{Key: "h", Name: "h", Color: doc.RGBA{A: 0xff}})
	fs = only(in, "unused-color")
	if len(fs) != 1 || !strings.HasSuffix(fs[0].Message, "gold, and 1 more") {
		t.Errorf("findings %+v", fs)
	}
}

// TestUnusedColorDefault: the colors that are as a built-in palette has them
// are not reported, and a renamed or recolored one is.
func TestUnusedColorDefault(t *testing.T) {
	_, in := grid(t, "a......")
	in.BuiltIn = [][]doc.Entry{nil, slices.Clone(in.Doc.Palette.Entries)}
	if fs := only(in, "unused-color"); len(fs) != 0 {
		t.Errorf("an untouched default palette: %+v", fs)
	}
	in.Doc.Widen()
	if fs := only(in, "unused-color"); len(fs) != 0 {
		t.Errorf("with doubled keys: %+v", fs)
	}
	in.Doc.Palette.Entries[3].Color.R++
	in.Doc.Palette.Entries[4].Name = "air"
	fs := only(in, "unused-color")
	if len(fs) != 1 || fs[0].Message != "2 palette colors have no pixels: ink, air" || !strings.Contains(fs[0].Hint, "`lint fix --rule unused-color` removes") {
		t.Errorf("a recolored and a renamed one: %+v", fs)
	}
	// Steps of a ramp in use stay, so the hint doesn't promise otherwise. Those of
	// a ramp that nothing uses go with it.
	in.Doc.Ramps["used"] = doc.Ramp{Steps: []doc.Index{1, 3, 4}}
	if fs := only(in, "unused-color"); len(fs) != 1 || !strings.Contains(fs[0].Hint, "leaves them") {
		t.Errorf("steps of a ramp in use: %+v", fs)
	}
	in.Doc.Ramps["used"] = doc.Ramp{Steps: []doc.Index{3, 4}}
	if fs := only(in, "unused-color"); len(fs) != 1 || !strings.Contains(fs[0].Hint, "removes") {
		t.Errorf("steps of an unused ramp: %+v", fs)
	}
}

func TestRunSelectsAndOrders(t *testing.T) {
	d, in := grid(t,
		"aaaaa",
		"aabaa",
		"aaaae",
	)
	d.Lint.MaxColors = 1
	all := ids(Run(in, nil))
	want := []string{"palette-overflow", "off-palette", "orphan-pixel@2,1", "unused-color"}
	if !slices.Equal(all, want) {
		t.Errorf("order %v, want %v (error, warn by rule, info)", all, want)
	}
	// [lint] disable silences a rule, an explicit rule list overrides it.
	d.Lint.Disable = []string{"off-palette", "unused-color"}
	if got := ids(Run(in, nil)); !slices.Equal(got, []string{"palette-overflow", "orphan-pixel@2,1"}) {
		t.Errorf("disabled: %v", got)
	}
	if got := ids(Run(in, []string{"off-palette"})); !slices.Equal(got, []string{"off-palette"}) {
		t.Errorf("named: %v", got)
	}
	// Findings of one rule are in y, x order, positionless ones first.
	c := Count(Run(in, nil))
	if c[Error] != 1 || c[Warn] != 1 || c[Info] != 0 {
		t.Errorf("counts %v", c)
	}
}

func TestFindingJSON(t *testing.T) {
	b, _ := json.Marshal(Finding{Rule: "orphan-pixel", Severity: Warn, At: &[2]int{2, 1}, Message: "m", Hint: "h"})
	if string(b) != `{"rule":"orphan-pixel","severity":"warn","at":[2,1],"message":"m","hint":"h"}` {
		t.Error(string(b))
	}
	b, _ = json.Marshal(Finding{Rule: "unused-color", Severity: Info, Message: "m", Hint: "h"})
	if string(b) != `{"rule":"unused-color","severity":"info","message":"m","hint":"h"}` {
		t.Error(string(b))
	}
}

// TestEmptyCel: an empty cel has no pixels at all, and every rule takes it.
func TestEmptyCel(t *testing.T) {
	d, in := grid(t, "...", "...", "...")
	d.Meta.Tile = doc.TileXY
	want := ids(Run(in, nil))
	if got := ids(Run(&Input{Doc: d}, nil)); !slices.Equal(got, want) {
		t.Errorf("without pixels %v, all transparent %v", got, want)
	}
	for _, r := range rules {
		_ = only(&Input{Doc: d}, r.ID)
	}
}
