package ops

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
	"github.com/CeyhunBoran/pixopher/palettes"
)

// readFixture parses a document of the repository's testdata.
func readFixture(t testing.TB, name string) *doc.Doc {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	d, err := pxofile.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// fixture returns a test document: "potion" is testdata/potion.pxo (16x16,
// palette and ramps, drawn on layer "body", with the part "bubble"), "parts"
// is potion with a second, non-square part "tag", "blank" is an empty 8x8
// document, and "full" is an 8x8 document whose palette has no free key.
func fixture(t testing.TB, name string) *doc.Doc {
	t.Helper()
	switch name {
	case "flat":
		// A 16x16 mushroom in flat colors on the default palette: a coral
		// cap (region "cap") over a fog stem with two ink eyes (region
		// "stem"), not outlined and not shaded.
		return readFixture(t, "flat.pxo")
	case "hat":
		// flat with its cap cut at row 8 as the region "brim", a second
		// layer "gem" with a coral square over the cap, and a second frame.
		d := fixture(t, "flat")
		d.Regions["brim"] = doc.Rect{X: 2, Y: 6, W: 12, H: 3}
		d.Layers = append(d.Layers, doc.NewLayer("gem"))
		coral, ok := d.Palette.ByName("coral")
		if !ok {
			t.Fatal("no coral")
		}
		for y := 4; y <= 8; y++ {
			for x := 7; x <= 12; x++ {
				d.SetPixel(1, 0, x, y, coral)
			}
		}
		d.Frames = append(d.Frames, doc.Frame{DurationMS: 100})
		d.Cels[doc.CelKey{Layer: 0, Frame: 1}] = &doc.Cel{Linked: true}
		return d
	case "potion":
		data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "potion.pxo"))
		if err != nil {
			t.Fatal(err)
		}
		d, err := pxofile.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		return d
	case "data":
		// potion with data of every kind of value, on each kind of thing.
		d := fixture(t, "potion")
		d.Data = map[string]map[string]any{
			"doc":              {"title": "Old \"mill\" <b>", "name": "potion"},
			"anchor:cork":      {"radius": int64(24), "glow": 0.5, "anim": "flicker"},
			"part:bubble":      {"solid": true, "id": "24"},
			"part:bubble/foot": {"step": 0.25},
			"region:neck":      {"hp": int64(-3)},
		}
		bubble := d.Parts["bubble"]
		bubble.Anchors = map[string]doc.Point{"foot": {X: 1, Y: 5}, "top": {X: 1, Y: -2}}
		d.Parts["bubble"] = bubble
		return d
	case "default":
		d, _ := doc.New(8, 8)
		pal, _ := palettes.Load(palettes.Default)
		d.Palette, d.Ramps = pal.Palette, pal.Ramps
		return d
	case "linked":
		// potion with a second frame whose body cel links to frame 0, and
		// pixels on the shine layer.
		d := fixture(t, "potion")
		d.Frames = append(d.Frames, doc.Frame{DurationMS: 120})
		d.Cels[doc.CelKey{Layer: 0, Frame: 1}] = &doc.Cel{Linked: true}
		d.SetPixel(1, 0, 5, 5, 6)  // w
		d.SetPixel(1, 0, 6, 5, 3)  // G
		d.SetPixel(1, 1, 0, 15, 5) // R on frame 1
		return d
	case "stacked":
		// potion with a third layer "glow" (hidden and locked), pixels on
		// all three layers, and the layer "shine" active.
		d := fixture(t, "potion")
		d.Layers = append(d.Layers, doc.NewLayer("glow"))
		d.Layers[2].Visible, d.Layers[2].Locked = false, true
		d.SetPixel(1, 0, 5, 5, 6)
		d.SetPixel(1, 0, 6, 5, 3)
		d.SetPixel(2, 0, 0, 15, 5)
		d.SetPixel(2, 0, 1, 15, 5)
		d.SetActiveLayer(1)
		return d
	case "blended":
		// stacked with every layer visible and unlocked, "shine" half
		// transparent over a multiply blend, and its pixels over body's.
		d := fixture(t, "stacked")
		d.Layers[2].Visible, d.Layers[2].Locked = true, false
		d.Layers[1].Opacity, d.Layers[1].Blend = 128, "multiply"
		d.SetPixel(1, 0, 6, 0, 3) // over the body's ink
		d.SetPixel(1, 0, 7, 1, 4) // over the body's ramp
		return d
	case "anim":
		// potion with four frames: body on frame 0 (from the file), shine
		// pixels on frames 1 and 2, a locked-free glow layer on frame 3, the
		// tags idle 0-1 and walk 2-3 (pingpong), and frame 1 active.
		d := fixture(t, "potion")
		d.Frames = []doc.Frame{{DurationMS: 120}, {DurationMS: 80}, {DurationMS: 80}, {DurationMS: 200}}
		d.Tags = []doc.Tag{
			{Name: "idle", From: 0, To: 1, Direction: doc.DirForward},
			{Name: "walk", From: 2, To: 3, Direction: doc.DirPingpong},
		}
		d.SetPixel(1, 1, 5, 5, 6)
		d.SetPixel(1, 2, 6, 5, 3)
		d.SetPixel(1, 2, 6, 6, 3)
		d.SetPixel(0, 3, 0, 0, 1)
		d.SetActiveFrame(1)
		return d
	case "glyph":
		// An 8x6 document for the transforms, on the default palette: an
		// ink L with a coral dot on layer "main", a green pixel on layer
		// "over", a second frame linked to the first on "main", the region
		// "box" around the L, the anchor "tip" on its top, lit top-left.
		d := fixture(t, "default")
		d.Resize(8, 6)
		d.Symmetry = doc.DefaultSymmetry(8, 6)
		d.Meta.Light = "top-left"
		d.Layers = append(d.Layers, doc.NewLayer("over"))
		d.Frames = append(d.Frames, doc.Frame{DurationMS: 100})
		entry := func(name string) doc.Index {
			v, ok := d.Palette.ByName(name)
			if !ok {
				t.Fatalf("no entry %q", name)
			}
			return v
		}
		for _, p := range []doc.Point{{X: 1, Y: 1}, {X: 1, Y: 2}, {X: 1, Y: 3}, {X: 1, Y: 4}, {X: 2, Y: 4}, {X: 3, Y: 4}} {
			d.SetPixel(0, 0, p.X, p.Y, entry("ink"))
		}
		d.SetPixel(0, 0, 2, 1, entry("coral"))
		d.SetPixel(1, 0, 5, 2, entry("green"))
		d.Cels[doc.CelKey{Layer: 0, Frame: 1}] = &doc.Cel{Linked: true}
		d.Regions["box"] = doc.Rect{X: 1, Y: 1, W: 3, H: 4}
		d.Anchors["tip"] = doc.Point{X: 1, Y: 1}
		return d
	case "parts":
		// potion with a 3x2 part "tag" of six distinct pixels, ogG over
		// rR. (the last one transparent).
		d := fixture(t, "potion")
		d.Parts["tag"] = doc.Part{W: 3, H: 2, Pix: []doc.Index{1, 2, 3, 4, 5, 0}}
		return d
	case "copies":
		// potion with two copies from house.pxo that were changed since, one
		// under another name, one whose part is gone there, and a part that only
		// looks like one of them.
		d := fixture(t, "potion")
		dot := doc.Part{W: 1, H: 1, Pix: []doc.Index{1}}
		for name, from := range map[string]string{"gate": "house.pxo:door", "lamp": "house.pxo:lamp", "roof": "house.pxo:roof", "window": "", "door": "barn.pxo:door"} {
			p := dot
			p.Pix, p.From = slices.Clone(dot.Pix), from
			d.Parts[name] = p
		}
		lamp := d.Parts["lamp"]
		lamp.Anchors = map[string]doc.Point{"light": {}, "hook": {X: 1}}
		d.Parts["lamp"] = lamp
		d.Data = map[string]map[string]any{"part:lamp": {"mine": true}, "part:lamp/light": {"radius": int64(1), "own": "x"}}
		return d
	case "styled":
		// 2x1, with a color that house.pxo has by name, a ramp glass of five
		// steps around the same base, and a color named for its raw value.
		d, err := doc.New(2, 1)
		if err != nil {
			t.Fatal(err)
		}
		for i, name := range []string{"wood", "g0", "g1", "g2", "g3", "g4", "auto_010101"} {
			d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: string(rune('a' + i)), Name: name, Color: doc.RGBA{R: 1, G: 1, B: uint8(i), A: 255}})
		}
		d.Ramps["glass"] = doc.Ramp{Steps: []doc.Index{2, 3, 4, 5, 6}, Base: 2}
		d.SetPixel(0, 0, 0, 0, 1)
		d.SetPixel(0, 0, 1, 0, 3)
		return d
	case "lintfix":
		// a 10x7 document drawn for lint fix: a patch of skin with a speck
		// of skin_dark in it (an orphan at 4,2), a corner of ink that makes
		// a line two pixels thick (8,4), a glass line at alpha 128 that has an
		// opaque twin "sky" (1,5 to 3,5), a haze pixel at alpha 40 (1,6), a
		// pixel of ink2, which is a shade off ink (6,6), and a color nothing
		// uses. A second, empty layer "top" is above "main".
		d, err := doc.New(10, 7)
		if err != nil {
			t.Fatal(err)
		}
		col := func(r, g, b, a uint8) doc.RGBA { return doc.RGBA{R: r, G: g, B: b, A: a} }
		d.Palette.Entries = append(d.Palette.Entries,
			doc.Entry{Key: "s", Name: "skin", Color: col(0xe0, 0xa0, 0x80, 255)},
			doc.Entry{Key: "k", Name: "skin_dark", Color: col(0x90, 0x50, 0x40, 255)},
			doc.Entry{Key: "i", Name: "ink", Color: col(0x20, 0x20, 0x30, 255)},
			doc.Entry{Key: "j", Name: "ink2", Color: col(0x22, 0x22, 0x32, 255)},
			doc.Entry{Key: "g", Name: "glass", Color: col(0x60, 0xa0, 0xe0, 128)},
			doc.Entry{Key: "h", Name: "haze", Color: col(0xff, 0xff, 0xff, 40)},
			doc.Entry{Key: "t", Name: "sky", Color: col(0x60, 0xa0, 0xe0, 255)},
			doc.Entry{Key: "u", Name: "unused", Color: col(1, 2, 3, 255)})
		for y := 1; y <= 3; y++ {
			for x := 1; x <= 6; x++ {
				d.SetPixel(0, 0, x, y, 1)
			}
		}
		for _, p := range []struct{ x, y, v int }{
			{4, 2, 2}, {7, 4, 3}, {8, 4, 3}, {8, 5, 3}, {1, 5, 5}, {2, 5, 5}, {3, 5, 5}, {1, 6, 6}, {6, 6, 4},
		} {
			d.SetPixel(0, 0, p.x, p.y, doc.Index(p.v))
		}
		d.Layers = append(d.Layers, doc.NewLayer("top"))
		d.Regions["head"] = doc.Rect{X: 0, Y: 0, W: 5, H: 4}
		return d
	case "lintfix-disabled":
		d := fixture(t, "lintfix")
		d.Lint.Disable = []string{"orphan-pixel", "stray-alpha"}
		return d
	case "lintfix-frames":
		// lintfix with "glass" allowed by [lint] allow_alpha, and three more
		// frames of the layer "main": 1 has the skin with a speck at 2,3, a
		// glass and a haze pixel, 2 is linked to it, and 3 is empty.
		d := fixture(t, "lintfix")
		d.Lint.AllowAlpha = []doc.Index{5}
		for range 3 {
			d.Frames = append(d.Frames, doc.Frame{DurationMS: 100})
		}
		for y := 1; y <= 4; y++ {
			for x := 1; x <= 6; x++ {
				d.SetPixel(0, 1, x, y, 1)
			}
		}
		d.SetPixel(0, 1, 2, 3, 2)
		d.SetPixel(0, 1, 8, 1, 5)
		d.SetPixel(0, 1, 9, 1, 6)
		d.SetLink(0, 2, 1)
		return d
	case "lit":
		// flat with its cap lit from the right and its stem from 30 degrees.
		d := fixture(t, "flat")
		d.Meta.Light = "top-left"
		d.Meta.RegionLights = []doc.RegionLight{{Region: "cap", Light: "right"}, {Region: "stem", Light: "30"}}
		return d
	case "variants":
		// potion with an entry outside every ramp, and a variant that
		// overrides it and the glass ramp.
		d := fixture(t, "potion")
		d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: "x", Name: "extra", Color: doc.RGBA{R: 0x12, G: 0x34, B: 0x56, A: 0xff}})
		d.Variants["night"] = doc.Variant{
			Entries: map[string]doc.RGBA{"extra": {A: 0xff}},
			Ramps:   map[string][]doc.RGBA{"glass": {{A: 0xff}, {R: 1, A: 0xff}, {R: 2, A: 0xff}}},
		}
		return d
	case "clash":
		// potion with a variant that overrides the ramp "liquid" and an
		// entry outside every ramp, "extra".
		d := fixture(t, "variants")
		d.Palette.Entries[5].Name = "liquid_mid" // frees the name "liquid"
		d.Variants["night"].Ramps["liquid"] = d.Variants["night"].Ramps["glass"]
		return d
	case "twins":
		// An 8x8 document with pairs of equal colors: an auto entry and a
		// named one, a ramp step and a plain entry before it, two ramp steps,
		// and two that the variant "night" tells apart. The last entry is
		// unused.
		d, _ := doc.New(8, 8)
		c := func(r, g, b uint8) doc.RGBA { return doc.RGBA{R: r, G: g, B: b, A: 0xff} }
		for i, e := range []doc.Entry{
			{Key: "a", Name: "auto_102030", Color: c(16, 32, 48)},
			{Key: "b", Name: "slate", Color: c(16, 32, 48)},
			{Key: "c", Name: "gold", Color: c(255, 205, 117)},
			{Key: "d", Name: "cloth", Color: c(255, 205, 117)},
			{Key: "e", Name: "rust", Color: c(130, 40, 20)},
			{Key: "f", Name: "rust_too", Color: c(130, 40, 20)},
			{Key: "g", Name: "eye", Color: c(0, 0, 0)},
			{Key: "h", Name: "boot", Color: c(0, 0, 0)},
			{Key: "i", Name: "auto_00ff00", Color: c(0, 255, 0)},
		} {
			d.Palette.Entries = append(d.Palette.Entries, e)
			if i < 8 {
				d.SetPixel(0, 0, i, 0, doc.Index(i+1))
			}
		}
		d.Ramps["warm"] = doc.Ramp{Steps: []doc.Index{5, 4}, Base: 0}
		d.Ramps["cold"] = doc.Ramp{Steps: []doc.Index{6, 2}, Base: 0}
		d.Variants["night"] = doc.Variant{Entries: map[string]doc.RGBA{"eye": c(255, 0, 0)}}
		return d
	case "used":
		// An 8x8 document on a locked layer, with one pixel of entry red.
		d, _ := doc.New(8, 8)
		d.Palette.Entries = append(d.Palette.Entries,
			doc.Entry{Key: "k", Name: "red", Color: doc.RGBA{R: 0xff, A: 0xff}},
			doc.Entry{Key: "b", Name: "blue", Color: doc.RGBA{B: 0xff, A: 0xff}})
		d.SetPixel(0, 0, 0, 0, 1)
		d.SetPixel(0, 0, 1, 0, 2)
		d.Layers[0].Locked = true
		return d
	case "wide":
		// An 8x8 document at key width 2 with two entries, and a pixel
		// of each at (1,1) and (3,1).
		d, _ := doc.New(8, 8)
		d.KeyWidth = 2
		d.Palette.Entries[0].Key = ".."
		d.Palette.Entries = append(d.Palette.Entries,
			doc.Entry{Key: "aa", Name: "red", Color: doc.RGBA{R: 0xff, A: 0xff}},
			doc.Entry{Key: "bb", Name: "blue", Color: doc.RGBA{B: 0xff, A: 0xff}})
		d.SetPixel(0, 0, 1, 1, 2)
		d.SetPixel(0, 0, 3, 1, 1)
		return d
	case "blank", "full", "locked":
		d, err := doc.New(8, 8)
		if err != nil {
			t.Fatal(err)
		}
		if name == "locked" {
			d.Layers[0].Locked = true
		}
		for i := 0; name == "full"; i++ {
			e, err := d.Palette.AutoEntry(doc.RGBA{R: uint8(i), G: uint8(i >> 8), A: 0xff}, d.KeyWidth)
			if err != nil {
				break
			}
			d.Palette.Entries = append(d.Palette.Entries, e)
		}
		return d
	}
	t.Fatalf("no fixture %q", name)
	return nil
}

func serialize(t testing.TB, d *doc.Doc) []byte {
	t.Helper()
	data, err := pxofile.Serialize(d)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// call parses a script line for a built-in op. Single quotes group words
// and are dropped, as a shell does.
func call(t testing.TB, line string) (Call, error) {
	t.Helper()
	f := quoteFields(line)
	op, ok := Default.Lookup(f[0])
	if len(f) > 1 {
		// Two-word ops: palette add, ramp rm, ...
		if op2, ok2 := Default.Lookup(f[0] + " " + f[1]); ok2 {
			op, ok, f = op2, true, f[1:]
		}
	}
	if !ok {
		t.Fatalf("no op %q", f[0])
	}
	args, err := Parse(op.Spec().Args, f[1:])
	if err != nil {
		return Call{}, err
	}
	c := Call{Op: op.(Mutator), Args: args, Line: Format(op.Spec(), args)}
	// A document of the testdata is read as the program reads it.
	in := NewInliner(func(path, _ string) ([]byte, error) { return os.ReadFile(filepath.Join("..", "..", "testdata", path)) })
	if done, err := in.source(&c); done || err != nil {
		return c, err
	}
	if f, _ := fileOf(c); f != nil {
		f.Data = readImage(t, f.Path)
	}
	return c, nil
}

// readImage reads a picture of the repository's testdata.
func readImage(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "images", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// quoteFields splits line on spaces outside single quotes and drops the
// quotes.
func quoteFields(line string) []string {
	var (
		out []string
		tok strings.Builder
		in  bool // inside a token
		q   bool // inside quotes
	)
	for _, c := range line {
		switch {
		case c == '\'':
			q, in = !q, true
		case c == ' ' && !q:
			if in {
				out = append(out, tok.String())
				tok.Reset()
				in = false
			}
		default:
			tok.WriteRune(c)
			in = true
		}
	}
	if in {
		out = append(out, tok.String())
	}
	return out
}

// builtinCases are TestBuiltinGolden's cases. A case covers the op of its
// last line; earlier lines set it up (TestEveryOpHasGolden).
var builtinCases = []struct {
	name, fixture string
	lines         []string
}{
	{"clear", "potion", []string{"clear"}},
	{"clear-color", "potion", []string{"clear glass_light"}},
	{"clear-hex", "blank", []string{"clear '#123456'"}},
	{"px", "potion", []string{"px 0,0 ink"}},
	{"px-group", "potion", []string{"px 0,15 ink 1,15 glass:-1 6,0 . 0,15 liquid+1"}},
	{"px-hex-twice", "blank", []string{"px 1,1 #ff0000 2,2 #ff0000 3,3 #ff000080"}},
	{"line", "potion", []string{"line 0,15 15,9 ink"}},
	{"line-steep", "potion", []string{"line 3,15 5,0 glass"}},
	{"line-clipped", "potion", []string{"line -4,-2 20,10 ink"}},
	{"line-width2", "potion", []string{"line 2,12 12,8 liquid --width 2"}},
	{"line-width3-hex", "blank", []string{"line 1,1 6,4 #00ff00 --width 3"}},
	{"line-off-canvas-hex", "blank", []string{"line -5,-5 -1,-9 #ff0000"}},
	{"rect", "potion", []string{"rect 2,9 5,4 glass"}},
	{"rect-outline", "potion", []string{"rect 1,1,14,14 ink --outline"}},
	{"rect-clipped-outline", "potion", []string{"rect -2,-2 6,6 liquid --outline"}},
	{"rect-fill-false", "potion", []string{"rect 0,0 16,16 shine --outline=false"}},
	{"fill", "potion", []string{"fill 7,3 shine"}},
	{"fill-8", "potion", []string{"fill 7,3 shine --8"}},
	{"fill-ring", "potion", []string{"fill 6,1 liquid"}},
	{"fill-same", "potion", []string{"fill 6,1 o"}},
	{"fill-composite", "blended", []string{"layer use body", "fill 6,0 r --sample composite"}},
	{"fill-composite-hidden", "stacked", []string{"layer use body", "fill 0,0 g --sample composite --8"}},
	{"fill-global", "potion", []string{"fill 0,0 G --contiguous=false"}},
	{"fill-hex", "blank", []string{"px 2,0 #111111 2,1 #111111 1,2 #111111 0,2 #111111", "fill 0,0 '#0000ff'"}},
	{"erase", "potion", []string{"erase 6,1"}},
	{"erase-rect", "potion", []string{"erase 4,0 8,2"}},
	{"erase-clipped", "potion", []string{"erase -3,-3,10,5"}},
	{"replace", "potion", []string{"replace o liquid"}},
	{"replace-transparent", "potion", []string{"replace . '#202020'"}},
	{"replace-unknown-hex", "potion", []string{"replace #abcdef ink"}},
	{"replace-same", "potion", []string{"replace ink o"}},
	{"default-draw", "default", []string{"px 0,0 ink 1,0 warm 2,0 green+1 3,0 gray:0 4,0 #ffcd75"}},
	{"lint-fix", "lintfix", []string{"lint fix"}},
	{"lint-fix-near-duplicate", "lintfix", []string{"lint fix --rule near-duplicate-color"}},
	{"lint-fix-orphan", "lintfix", []string{"lint fix --rule orphan-pixel"}},
	{"lint-fix-doubled", "lintfix", []string{"lint fix --rule doubled-line"}},
	{"lint-fix-alpha", "lintfix", []string{"lint fix --rule stray-alpha"}},
	{"lint-fix-unused", "lintfix", []string{"lint fix --rule unused-color"}},
	{"lint-fix-unused-ramps", "default", []string{"px 0,0 red", "lint fix --rule unused-color"}},
	{"lint-fix-two-rules", "lintfix", []string{"lint fix --rule orphan-pixel,stray-alpha"}},
	{"lint-fix-mask", "lintfix", []string{"lint fix --mask %head"}},
	{"lint-fix-layer", "lintfix", []string{"layer use top", "lint fix --layer main"}},
	{"lint-fix-empty-layer", "lintfix", []string{"layer use top", "lint fix --rule orphan-pixel"}},
	{"lint-fix-disabled", "lintfix-disabled", []string{"lint fix"}},
	{"lint-fix-all-frames", "lintfix-frames", []string{"lint fix --all-frames"}},
	{"lint-fix-all-frames-mask", "lintfix-frames", []string{"lint fix --all-frames --mask %head"}},
	{"lint-config-set", "lintfix", []string{"lint config set max_colors 12", "lint config set near_duplicate_delta_e 2.5", "lint config set low_contrast_delta_e 6", "lint config set jaggy_tolerance 2", "lint config set frame_jitter_px 4"}},
	{"lint-config-allow", "lintfix", []string{"lint config set allow_alpha 'h, glass,glass'"}},
	{"lint-config-allow-replaces", "lintfix-frames", []string{"lint config set allow_alpha haze"}},
	{"lint-config-reset", "lintfix-frames", []string{"lint config set max_colors 12", "lint config set jaggy_tolerance 2", "lint config reset max_colors", "lint config reset allow_alpha"}},
	{"lint-config-disable", "lintfix-disabled", []string{"lint config disable jaggy-line,banding,stray-alpha"}},
	{"lint-config-enable", "lintfix-disabled", []string{"lint config enable stray-alpha,orphan-pixel"}},
	{"palette-rm-allowed", "lintfix-frames", []string{"palette rm glass --replace haze"}},
	{"palette-rm-allowed-solid", "lintfix-frames", []string{"palette rm glass --replace sky"}},
	{"palette-rm-before-allowed", "lintfix-frames", []string{"palette rm skin_dark --replace skin", "palette rename glass pane"}},
	{"palette-add", "potion", []string{"palette add k #ffcc99 skin"}},
	{"palette-add-alpha", "blank", []string{"palette add k #ff000080 glow"}},
	{"palette-set", "potion", []string{"palette set glass #00ff00"}},
	{"palette-set-key", "potion", []string{"palette set key:w #ffffff"}},
	{"palette-set-same", "potion", []string{"palette set ink #1a1c2c"}},
	{"palette-rename", "potion", []string{"palette rename ink outline"}},
	{"palette-rename-same", "potion", []string{"palette rename o ink"}},
	{"palette-rename-variant", "variants", []string{"palette rename extra spare"}},
	{"palette-rm-unused", "potion", []string{"ramp rm liquid", "palette rm r"}},
	{"palette-rm-replace", "potion", []string{"ramp rm glass", "palette rm g --replace G"}},
	{"palette-rm-transparent", "potion", []string{"ramp rm glass", "palette rm G --replace ."}},
	{"palette-rm-linked", "linked", []string{"ramp rm glass", "palette rm o --replace R"}},
	{"palette-rm-locked", "used", []string{"palette rm red --replace blue"}},
	{"palette-widen", "variants", []string{"palette widen"}},
	{"palette-widen-allowed", "lintfix-frames", []string{"palette widen"}},
	{"palette-widen-wide", "wide", []string{"palette widen"}},
	{"palette-widen-draw", "potion", []string{"px 0,0 g", "palette widen", "px 1,0 gg 0,0 gg", "palette widen"}},
	{"palette-tidy", "potion", []string{"px 0,0 #7a1f33 1,0 #7d2438 2,0 #38b765 3,0 #7a1f3380", "palette tidy"}},
	{"palette-tidy-nothing", "potion", []string{"palette tidy"}},
	{"palette-tidy-merge", "twins", []string{"palette tidy"}},
	{"palette-tidy-unused", "twins", []string{"palette tidy --unused"}},
	{"palette-load", "potion", []string{"palette load #38b764,#000000=night,#123456,#38b764=again,#00000000"}},
	{"palette-load-drawn", "used", []string{"palette load #00ff00=red,#0000ff=sea"}},
	{"palette-load-variants", "variants", []string{"palette load #ffffff,#000000"}},
	{"palette-load-names", "variants", []string{"palette load #123456=shine,#f4f4f4=extra,#1a1c2c,#ff00ff=glass_light"}},
	{"palette-load-names-variant", "clash", []string{"palette load #123456=liquid,#1a1c2c=outline"}},
	{"palette-load-allowed", "lintfix-frames", []string{"palette load #ffffff,#000000"}},
	{"palette-load-remap", "potion", []string{"palette load #000000,#204060,#33cc55,#aaffaa,#ff0000,#ffffff --remap"}},
	{"palette-load-remap-few", "linked", []string{"palette load #000000,#ffffff --remap"}},
	{"palette-load-remap-allowed", "lintfix-frames", []string{"palette load #ffcc99,#38b76480,#1a1c2c --remap"}},
	{"palette-load-remap-locked", "used", []string{"palette load #000080,#800000 --remap"}},
	{"palette-load-match-ramps", "default", []string{"palette load db16", "px 0,0 fire:0 1,0 fire:1 2,0 fire:2 3,0 fire:3 4,0 leaf 5,0 ink", "palette load aap64 --remap --match-ramps"}},
	{"palette-load-match-ramps-short", "default", []string{"palette load aap64", "px 0,0 fire:0 1,0 fire:2 2,0 fire:4 3,0 fire:5 4,0 fire:6 5,0 fire:7", "palette load db16 --remap --match-ramps"}},
	{"palette-load-builtin", "used", []string{"palette load default"}},
	{"palette-load-wide", "wide", []string{"palette load default --remap"}},
	{"palette-load-full", "full", []string{"palette load #fedcba,#fedcbb"}},
	{"ramp-add", "potion", []string{"ramp add dark o r g"}},
	{"ramp-add-base", "potion", []string{"ramp add hot o r R w --base name:liquid"}},
	{"ramp-rm", "potion", []string{"ramp rm glass"}},
	{"grid", "potion", []string{"grid 5,1 oG.g,_RRo,.ww."}},
	{"grid-opaque", "potion", []string{"grid 5,1 oG.g,_RRo,.ww. --opaque"}},
	{"grid-clipped", "potion", []string{"grid -1,14 oooo,gggg,GGGG"}},
	{"grid-legend", "potion", []string{"grid 0,0 aab.,a_bo --legend 'a=glass_light  b=liquid+1 o=liquid:0'"}},
	{"grid-legend-transparent", "potion", []string{"grid 5,1 tot --legend t=."}},
	{"grid-legend-hex", "blank", []string{"grid 0,0 ab.c,cba. --legend 'a=#ff0000 b=#00ff00 c=#ff0000'"}},
	{"grid-legend-hex-clipped", "blank", []string{"grid 7,7 ab,ba --legend 'a=#ff0000 b=#0000ff'"}},
	{"grid-wide", "wide", []string{"grid 1,1 aabb..,__bbaa --opaque"}},
	{"ellipse", "potion", []string{"ellipse 8,10 6,4 glass"}},
	{"ellipse-outline-odd", "potion", []string{"ellipse 8.5,8.5 5,3 ink --outline"}},
	{"ellipse-clipped", "potion", []string{"ellipse 0,16 5,4 liquid --outline"}},
	{"ellipse-off-canvas-hex", "blank", []string{"ellipse -10,-10 2,2 #ff0000"}},
	{"circle", "potion", []string{"circle 8,8 4 shine"}},
	{"circle-outline-odd", "blank", []string{"circle 3.5,3.5 3 #00ff00 --outline"}},
	{"circle-plus", "blank", []string{"circle 1.5,1.5 1 #00ff00"}},
	{"poly", "potion", []string{"poly 2,14 8,2 14,14 glass"}},
	{"poly-centers", "blank", []string{"poly 0.5,0.5 7.5,0.5 4,6.5 #0000ff"}},
	{"poly-bowtie-clipped", "potion", []string{"poly -2,0 10,0 -2,12 10,12 liquid"}},
	{"polyline", "potion", []string{"polyline 1,3 5,4 7,10 13,13 ink"}},
	{"polyline-raw", "potion", []string{"polyline 1,3 5,4 7,10 13,13 ink --raw"}},
	{"polyline-closed", "blank", []string{"polyline 1,1 6,1 6,6 1,6 #ff0000 --closed"}},
	{"polyline-closed-diagonal", "blank", []string{"polyline 0,0 6,1 1,6 #ff0000 --closed"}},
	{"gradient", "potion", []string{"gradient 0,0 16,8 liquid"}},
	{"gradient-up", "potion", []string{"gradient 2,2 4,12 glass --dir up"}},
	{"gradient-right-bayer4", "potion", []string{"gradient 0,0,16,16 glass --dir right --dither bayer4"}},
	{"gradient-left-checker-clipped", "potion", []string{"gradient -4,10 24,6 liquid --dir left --dither checker"}},
	{"dither", "potion", []string{"dither 0,0 16,4 glass glass_light"}},
	{"dither-bayer8-transparent", "potion", []string{"dither 2,2,12,12 ink . --pattern bayer8 --level 0.25"}},
	{"dither-same-hex", "blank", []string{"dither 0,0 4,4 #ff0000 #ff0000 --level 0.75"}},
	{"dither-hex-checker", "blank", []string{"dither 1,1 6,6 #ff0000 #0000ff --pattern checker"}},
	{"dither-level-one", "potion", []string{"dither 0,0 4,4 ink shine --level 1"}},
	{"sym", "potion", []string{"sym x --axis-x 8.5"}},
	{"sym-xy-axes", "blank", []string{"sym xy --axis-x 0 --axis-y 3.5"}},
	{"sym-px", "blank", []string{"sym x", "px 1,1 #ff0000"}},
	{"sym-line-odd", "blank", []string{"sym x --axis-x 3.5", "line 0,0 3,3 #ff0000"}},
	{"sym-y-grid", "potion", []string{"sym y --axis-y 3", "grid 0,0 oG.g,_RRo"}},
	{"sym-xy-rect", "blank", []string{"sym xy", "rect 0,0 2,3 #00ff00"}},
	{"sym-xy-overlap", "blank", []string{"sym xy", "px 1,1 #ff0000 6,6 #0000ff"}},
	{"sym-own-wins", "blank", []string{"sym x", "px 2,0 #ff0000 5,0 #0000ff 3,1 #00ff00"}},
	{"sym-clipped", "blank", []string{"sym x --axis-x 6", "px 1,1 #ff0000 5,1 #00ff00"}},
	{"sym-no-sym", "blank", []string{"sym x", "px 1,1 #ff0000 --no-sym"}},
	{"sym-fill", "potion", []string{"sym x", "fill 7,3 shine"}},
	{"sym-fill-global", "potion", []string{"sym x", "fill 0,0 G --contiguous=false"}},
	{"sym-erase", "potion", []string{"sym x", "erase 4,4 2,3"}},
	{"sym-gradient", "potion", []string{"sym x", "gradient 0,0 8,8 liquid --dir right"}},
	{"sym-dither", "blank", []string{"sym x", "dither 0,0 4,4 #ff0000 #0000ff --pattern bayer4 --level 0.25"}},
	{"sym-circle", "blank", []string{"sym x --axis-x 3", "circle 6,4 2 #ff0000 --outline"}},
	{"tile", "potion", []string{"tile xy"}},
	{"tile-off", "potion", []string{"tile x", "tile off"}},
	{"tile-rotate", "blank", []string{"tile x", "rect 0,0 2,1 #ff0000", "rotate 90 --all"}},
	{"tile-circle", "blank", []string{"tile xy", "circle 0,0 3 #ff0000 --outline"}},
	{"tile-x-only", "blank", []string{"tile x", "circle 0,0 3 #ff0000"}},
	{"tile-line-wide", "blank", []string{"tile xy", "line 5,2 11,5 #ff0000 --width 2"}},
	{"tile-fill", "blank", []string{"tile x", "rect 3,0 2,8 #ff0000", "rect 0,4 8,1 #ff0000", "fill 0,0 #00ff00"}},
	{"tile-sym", "blank", []string{"tile xy", "sym x --axis-x 1", "px 3,3 #ff0000"}},
	{"tile-gradient-overlap", "potion", []string{"tile x", "gradient -4,0 24,2 liquid --dir right"}},
	{"tile-stamp", "parts", []string{"tile xy", "stamp tag -1,-1"}},
	{"tile-shade", "potion", []string{"tile xy", "rect 0,0 16,16 glass", "circle 0,8 4 liquid", "shade"}},
	{"sym-off", "blank", []string{"sym x", "px 1,1 #ff0000", "sym off", "px 2,2 #00ff00"}},
	{"mirror-h", "potion", []string{"mirror h"}},
	{"mirror-h-right", "potion", []string{"mirror h --from right"}},
	{"mirror-v-region", "potion", []string{"mirror v --region 3,4,10,11 --from bottom"}},
	{"mirror-v-top", "potion", []string{"mirror v"}},
	{"mirror-axis-odd", "potion", []string{"sym x --axis-x 7.5", "mirror h"}},
	{"mirror-region-clipped", "potion", []string{"mirror h --region -2,0,12,16"}},
	{"part-save", "potion", []string{"part save cap 6,0 4,3"}},
	{"part-save-layer", "linked", []string{"part save glint 4,4,3,2 --layer shine"}},
	{"part-save-layer-index", "linked", []string{"part save glint 5,5 --layer 1"}},
	{"part-save-transparent", "blank", []string{"part save empty 0,0"}},
	{"part-add", "potion", []string{"part add arrow oG.,.Rw"}},
	{"part-add-wide", "wide", []string{"part add pair aa..,..bb"}},
	{"part-import", "potion", []string{"part import house.pxo:door"}},
	{"part-import-add-colors", "potion", []string{"part import house.pxo:lamp --name torch --add-colors"}},
	{"part-import-replace", "data", []string{"part import house.pxo:lamp --name bubble --replace"}},
	{"part-import-wide", "wide", []string{"part import house.pxo:window --add-colors"}},
	{"part-import-raw-palette", "blank", []string{"part import house.pxo:door --add-colors"}},
	{"part-sync", "copies", []string{"part sync house.pxo"}},
	{"part-sync-add-colors", "copies", []string{"part sync house.pxo --add-colors"}},
	{"part-rm", "potion", []string{"part rm bubble"}},
	{"part-rm-stamped", "potion", []string{"stamp bubble 0,0", "part rm bubble"}},
	// tag is 3x2 with six distinct pixels (ogG over rR.), so every flip,
	// rotation and alignment shows in the golden.
	{"stamp", "parts", []string{"stamp tag 1,10"}},
	{"stamp-other", "potion", []string{"stamp house.pxo:door 1,10 --flip h", "stamp house.pxo:door 9,10"}},
	{"stamp-other-add-colors", "potion", []string{"stamp house.pxo:lamp 1,10 --add-colors", "stamp house.pxo:door 9,10 --add-colors"}},
	{"palette-sync", "potion", []string{"palette sync house.pxo"}},
	{"palette-sync-ramps", "styled", []string{"palette sync house.pxo"}},
	{"stamp-flip-h", "parts", []string{"stamp tag 1,10 --flip h"}},
	{"stamp-flip-v", "parts", []string{"stamp tag 1,10 --flip v"}},
	{"stamp-rot90", "parts", []string{"stamp tag 1,10 --rot 90"}},
	{"stamp-rot180", "parts", []string{"stamp tag 1,10 --rot 180"}},
	{"stamp-rot270", "parts", []string{"stamp tag 1,10 --rot 270"}},
	{"stamp-flip-h-rot90", "parts", []string{"stamp tag 1,10 --flip h --rot 90"}},
	{"stamp-align-c", "parts", []string{"stamp tag 4,12 --align c"}},
	{"stamp-align-c-rot90", "parts", []string{"stamp tag 4,12 --rot 90 --align c"}},
	{"stamp-align-bc", "parts", []string{"stamp tag 4,15 --align bc"}},
	{"stamp-align-bc-rot270", "parts", []string{"stamp tag 4,15 --rot 270 --align bc"}},
	{"stamp-transparent", "parts", []string{"stamp tag 6,2"}},
	{"stamp-opaque", "parts", []string{"stamp tag 6,2 --opaque"}},
	{"stamp-clipped", "parts", []string{"stamp tag -1,15 --rot 90"}},
	{"stamp-off-canvas", "parts", []string{"stamp tag 20,20"}},
	{"stamp-sym", "parts", []string{"sym x", "stamp tag 1,10"}},
	{"stamp-sym-flip", "parts", []string{"sym x", "stamp tag 1,10 --flip h"}},
	{"stamp-sym-opaque", "parts", []string{"sym x", "stamp tag 6,2 --opaque"}},
	{"stamp-no-sym", "parts", []string{"sym x", "stamp tag 1,10 --no-sym"}},
	{"stamp-saved", "potion", []string{"part save cap 6,0 4,3", "stamp cap 6,12 --flip v"}},
	// potion has the regions flask (3,4 10,11) and neck (6,1 4,3) and the
	// anchor cork (8,1); "linked" adds a second frame.
	// The style effects. "flat" is a flat-colored mushroom; "effects" is
	// the M6 pipeline on it.
	{"outline", "flat", []string{"outline"}},
	{"outline-inner", "flat", []string{"outline --inner"}},
	{"outline-corners", "flat", []string{"outline --corners --color name:plum"}},
	{"outline-hex", "flat", []string{"outline --color #ff0000"}},
	{"outline-mask", "flat", []string{"outline --mask %cap"}},
	{"outline-selective", "flat", []string{"outline --selective"}},
	{"outline-selective-inner", "flat", []string{"outline --selective --inner --light right"}},
	{"outline-to-layer", "flat", []string{"outline --to-layer line"}},
	{"outline-to-layer-again", "flat", []string{"outline --to-layer line", "outline --to-layer line --corners"}},
	{"outline-to-layer-existing", "hat", []string{"outline --to-layer main --layer gem"}},
	{"outline-to-layer-under-active", "hat", []string{"layer use gem", "outline --to-layer line --layer main", "px 0,0 ink"}},
	{"outline-each", "hat", []string{"outline --each"}},
	{"effects", "flat", []string{"outline --selective", "shade --light top-left"}},
	{"shade", "flat", []string{"shade"}},
	{"shade-soft", "flat", []string{"shade --style soft"}},
	{"shade-rim", "flat", []string{"shade --style rim --light top"}},
	{"shade-strength", "flat", []string{"shade --strength 2"}},
	{"shade-angle", "flat", []string{"shade --light 30"}},
	{"shade-mask", "flat", []string{"shade --mask %stem"}},
	{"shade-region-light", "flat", []string{"shade --region-light %stem=right"}},
	{"shade-region-light-kept", "lit", []string{"shade"}},
	{"shade-region-light-adds", "lit", []string{"shade --region-light %stem=left"}},
	{"shade-region-light-none", "lit", []string{"shade --region-light none"}},
	{"shade-no-region-lights", "lit", []string{"shade --no-region-lights"}},
	{"highlight-region-lights", "lit", []string{"highlight"}},
	{"highlight-no-region-lights", "lit", []string{"highlight --no-region-lights"}},
	{"outline-region-lights", "lit", []string{"outline --selective"}},
	{"outline-region-lights-inner", "lit", []string{"outline --selective --inner"}},
	{"outline-no-region-lights", "lit", []string{"outline --selective --no-region-lights"}},
	{"region-rm-lit", "lit", []string{"region rm cap"}},
	{"flip-all-lit", "lit", []string{"flip h --all --move-markers"}},
	{"rotate-all-lit", "lit", []string{"rotate 90 --all"}},
	{"shade-occluder", "hat", []string{"shade --occluder %brim --light top --shadow 3 --layer main"}},
	{"shade-document-light", "flat", []string{"highlight --light bottom-right", "shade"}},
	{"highlight", "flat", []string{"highlight"}},
	{"aa", "flat", []string{"outline --color ink", "aa"}},
	{"aa-mask", "flat", []string{"outline --color ink", "aa --mask %cap"}},
	{"highlight-light", "flat", []string{"highlight --light bottom"}},
	{"layer-add", "potion", []string{"layer add glow"}},
	{"layer-add-below", "stacked", []string{"layer add mid --below shine"}},
	{"layer-add-above", "stacked", []string{"layer add mid --above body"}},
	{"layer-rm", "stacked", []string{"layer rm body"}},
	{"layer-rm-active", "stacked", []string{"layer rm shine"}},
	{"layer-rename", "stacked", []string{"layer rename shine glint"}},
	{"layer-mv-up", "stacked", []string{"layer mv body 2"}},
	{"layer-mv-down", "stacked", []string{"layer mv glow 0"}},
	{"layer-dup", "stacked", []string{"layer dup shine"}},
	{"layer-dup-named", "stacked", []string{"layer dup body body_alt"}},
	{"layer-use", "stacked", []string{"layer use body"}},
	{"layer-hide", "stacked", []string{"layer hide shine"}},
	{"layer-show", "stacked", []string{"layer show glow"}},
	{"layer-lock", "stacked", []string{"layer lock shine"}},
	{"layer-unlock", "stacked", []string{"layer unlock glow"}},
	{"layer-opacity", "stacked", []string{"layer opacity shine 128"}},
	{"layer-blend", "stacked", []string{"layer blend shine multiply"}},
	{"frame-add", "anim", []string{"frame add"}},
	{"frame-add-after", "anim", []string{"frame add --after 0"}},
	{"frame-add-dup", "anim", []string{"frame add --after 2 --dup"}},
	{"frame-add-tag-start", "anim", []string{"frame add --after tag:walk --dup"}},
	{"frame-rm", "anim", []string{"frame rm 2"}},
	{"frame-rm-active", "anim", []string{"frame rm 1"}},
	{"frame-rm-tag-gone", "anim", []string{"frame rm 3", "frame rm 2"}},
	{"frame-mv-up", "anim", []string{"frame mv 0 3"}},
	{"frame-mv-down", "anim", []string{"frame mv 3 0"}},
	{"frame-use", "anim", []string{"frame use tag:walk"}},
	{"frame-duration", "anim", []string{"frame duration 1 250"}},
	{"tag-add", "anim", []string{"tag add all 0-3 --dir reverse"}},
	{"tag-add-one", "anim", []string{"tag add blink 2"}},
	{"tag-rm", "anim", []string{"tag rm walk"}},
	{"px-layer-frame", "anim", []string{"px 1,1 ink --layer shine --frame 3"}},
	{"px-frame-tag", "anim", []string{"px 2,2 ink --frame tag:walk"}},
	{"frame-shift-layer", "linked", []string{"frame shift-layer body shine 1,-1 --frames 1"}},
	{"frame-shift-layer-root", "linked", []string{"frame shift-layer body 0,1 --frames 0"}},
	{"frame-shift-layer-shared", "linked", []string{"frame shift-layer body 0,1"}},
	{"tween", "potion", []string{"frame add --dup", "frame add", "frame add", "tween body -4,2 --ease in-out"}},
	{"tween-replaces", "anim", []string{"tween shine 6,0 --frames 1-3 --ease in"}},
	{"anim-bob", "potion", []string{"frame add --dup", "frame add --dup", "frame add --dup", "anim bob body --by 0,2"}},
	{"anim-breathe", "potion", []string{"frame add --dup", "frame add", "frame add", "cel link body all 0", "anim breathe body shine"}},
	{"frame-shift-layer-markers", "glyph", []string{"frame shift-layer main 1,1 --frames 1 --move-markers"}},
	{"frame-shift-layer-markers-all", "glyph", []string{"frame shift-layer main 1,1 --move-markers"}},
	{"tween-markers", "glyph", []string{"frame add --dup", "anchor set tip 5,5 --frame 2", "tween main 0,2 --move-markers"}},
	{"anim-bob-markers", "glyph", []string{"frame add --dup", "frame add --dup", "anim bob main --by 1,0 --move-markers"}},
	{"anim-breathe-markers", "glyph", []string{"anchor set foot 2,4", "anim breathe main --move-markers"}},
	{"anim-breathe-row", "potion", []string{"frame add --dup", "anim breathe body --split-row 1"}},
	{"anim-blink", "anim", []string{"cel link body all 0", "anchor set cork 3,8 --frame 3", "anim blink bubble @cork 9,9 --frames tag:walk --layer body --align c"}},
	{"layer-mv-linked", "linked", []string{"layer mv body 1"}},
	{"layer-rm-linked", "linked", []string{"layer rm body"}},
	{"layer-dup-linked", "linked", []string{"layer dup body"}},
	{"layer-add-below-linked", "linked", []string{"layer add under --below body"}},
	{"frame-add-linked", "linked", []string{"frame add --after 0 --dup"}},
	{"frame-mv-linked", "linked", []string{"frame add", "frame mv 0 2"}},
	{"frame-rm-linked", "linked", []string{"frame rm 0"}},
	{"cel-link", "anim", []string{"cel link body 1-3 0"}},
	{"cel-link-all", "anim", []string{"cel link shine all 2"}},
	{"cel-link-tag", "anim", []string{"cel link body tag:walk 0"}},
	{"cel-unlink", "linked", []string{"cel unlink body 1"}},
	{"cel-unlink-all", "anim", []string{"cel link body all 0", "cel unlink body 2-3"}},
	{"px-through-link", "linked", []string{"px 0,0 ink --frame 1"}},
	{"layer-solo", "stacked", []string{"layer solo shine"}},
	{"layer-solo-rename", "stacked", []string{"layer solo shine", "layer rename shine gleam"}},
	{"layer-solo-rm", "stacked", []string{"layer solo shine", "layer rm shine"}},
	{"layer-unsolo", "stacked", []string{"layer solo shine", "layer unsolo"}},
	{"onion-on", "anim", []string{"onion on"}},
	{"onion-sides", "anim", []string{"onion on --before 2 --after 0"}},
	{"onion-off", "anim", []string{"onion on", "onion off"}},
	{"layer-reference", "stacked", []string{"layer reference shine"}},
	{"layer-reference-off", "stacked", []string{"layer reference shine", "layer unlock shine", "layer reference shine off"}},
	{"layer-import", "default", []string{"layer import gem.png gem"}},
	{"layer-import-doc", "potion", []string{"layer import gem.png gem --at 6,10 --above body"}},
	{"layer-import-keep", "potion", []string{"layer import soft.png gem --palette keep --opacity 200"}},
	{"layer-import-quantize", "potion", []string{"layer import ball.png ball --pixelate 16x16 --palette quantize:5"}},
	{"layer-import-palette", "potion", []string{"layer import gem4x.png gem --detect-scale --palette #1a1c2c=night,#41a6f6=day --below shine"}},
	{"layer-import-reference", "anim", []string{"layer import gem.png ref --reference"}},
	{"frame-add-reference", "anim", []string{"layer import gem.png ref --reference", "frame add --after 0", "frame add --dup"}},
	{"layer-import-frames", "potion", []string{"layer import gem.png old --reference", "layer import roll.gif ref --reference --frames"}},
	{"layer-import-frames-loop", "anim", []string{"layer import roll.gif ref --reference --frames"}},
	{"layer-import-frames-layer", "anim", []string{"frame use 2", "layer import roll.gif roll --frames --palette keep --at 2,2"}},
	{"layer-import-frame", "anim", []string{"frame use 2", "layer import gem.png gem"}},
	{"layer-flatten-reference", "blended", []string{"layer import gem.png ref --reference", "layer flatten"}},
	{"resize-reference", "glyph", []string{"layer import ball.png ref --reference --pixelate 8x8", "resize 5x5"}},
	{"flip-reference", "glyph", []string{"layer import roll.gif ref --reference", "flip h --all"}},
	{"recolor-reference", "potion", []string{"layer import gem.png ref --reference", "recolor ink=glass"}},
	{"frame-rm-reference", "anim", []string{"layer import gem.png ref --reference", "frame rm 0"}},
	{"palette-load-ramps", "blank", []string{"palette load #1a1c2c,#29366f,#3b5dc9,#41a6f6,#5d275d,#b13e53,#ef7d57 --ramps auto"}},
	{"palette-load-remap-ramp", "default", []string{"px 0,0 navy 1,0 blue 2,0 sky 3,0 ice", "palette load #1d2b53,#83769c,#29adff,#c2c3c7 --remap"}},
	{"palette-load-keeps-ramp", "default", []string{"px 0,0 navy 1,0 ice 2,0 coral", "palette load #1d2b53,#83769c"}},
	{"palette-tidy-ramps", "default", []string{"px 0,0 navy", "part add dot r", "variant add dusk --set ash=#111111", "palette tidy --unused"}},
	{"palette-tidy-chosen", "blank", []string{"ramp gen gem #c02840", "palette add 1 #c02840 ruby", "px 0,0 ruby", "palette tidy"}},
	{"palette-load-remap-hue", "default", []string{"ramp rm blue", "px 0,0 navy 1,0 blue 2,0 sky 3,0 ice", "palette load #1d2b53,#83769c,#29adff,#c2c3c7 --remap"}},
	{"layer-merge", "stacked", []string{"layer merge shine"}},
	{"layer-merge-into", "anim", []string{"layer merge shine --into body"}},
	{"layer-merge-down-into-top", "stacked", []string{"layer unlock glow", "layer show glow", "layer merge body --into glow"}},
	{"layer-merge-linked", "linked", []string{"layer merge shine"}},
	{"layer-merge-into-owner", "linked", []string{"layer merge shine --into body"}},
	{"layer-flatten", "blended", []string{"layer flatten"}},
	{"layer-flatten-anim", "anim", []string{"cel link body 1-2 0", "layer flatten"}},
	{"layer-flatten-linked", "linked", []string{"layer flatten"}},
	{"layer-flatten-single", "potion", []string{"layer rm shine", "layer opacity body 128", "layer flatten"}},
	{"region-set", "potion", []string{"region set head 2,2 4,3"}},
	{"region-set-move", "potion", []string{"region set neck 5,0 6,4"}},
	{"region-set-ref", "potion", []string{"region set lip %neck.bl+0,1 4,1"}},
	{"region-set-copy", "potion", []string{"region set body %flask"}},
	{"region-rm", "potion", []string{"region rm flask"}},
	{"region-rm-used", "potion", []string{"rect %neck ink", "region rm neck"}},
	{"anchor-set", "potion", []string{"anchor set tip 8,0"}},
	{"anchor-set-move", "potion", []string{"anchor set cork %neck.br"}},
	{"anchor-set-frame", "linked", []string{"anchor set cork 8,2 --frame 1"}},
	{"anchor-set-default-keeps-frame", "linked", []string{"anchor set cork 8,2 --frame 1", "anchor set cork 9,1"}},
	{"anchor-rm", "potion", []string{"anchor rm cork"}},
	{"anchor-rm-frame", "linked", []string{"anchor set cork 8,2 --frame 1", "anchor set cork 9,2 --frame 0", "anchor rm cork --frame 1"}},
	{"anchor-rm-frames", "linked", []string{"anchor set cork 8,2 --frame 1", "anchor rm cork"}},
	// References in the arguments of drawing ops.
	{"ref-px", "potion", []string{"px @cork ink @cork+1,-1 shine 0,0 ink"}},
	{"ref-rect", "potion", []string{"rect %neck shine --outline"}},
	{"ref-rect-point-size", "potion", []string{"rect @cork+-2,0 2,2 ink"}},
	{"ref-negative-offset", "potion", []string{"px @cork-3,1 shine %neck.br-1,-1 shine"}},
	{"ref-erase-region", "potion", []string{"erase %neck"}},
	{"data-set", "potion", []string{"data set anchor:cork radius=24 glow=0.50 anim=flicker big=1e3", "data set doc 'title=an old mill' name=true", `data set part:bubble 'id="24"' zip=007`, "data set anchor:cork radius=25"}},
	{"data-rm", "data", []string{"data rm anchor:cork anim glow"}},
	{"data-rm-last", "data", []string{"data rm region:neck hp"}},
	{"data-rm-all", "data", []string{"data rm part:bubble"}},
	{"anchor-set-part", "potion", []string{"anchor set foot 1,5 --part bubble", "anchor set light 0,-3 --part bubble", "anchor set foot 1,4 --part bubble", "data set part:bubble/light radius=13"}},
	{"anchor-rm-part", "data", []string{"anchor rm foot --part bubble"}},
	{"anchor-rm-part-last", "data", []string{"anchor rm foot --part bubble", "anchor rm top --part bubble"}},
	{"data-goes-with-part", "data", []string{"part rm bubble"}},
	{"data-goes-with-region", "data", []string{"region rm neck"}},
	{"data-goes-with-anchor", "data", []string{"anchor rm cork"}},
	{"ref-erase-anchor", "potion", []string{"erase @cork"}},
	{"ref-fill", "potion", []string{"fill %flask.center shine"}},
	{"ref-line", "potion", []string{"line %flask.tl %flask.br ink"}},
	{"ref-region-points-paint", "blank", []string{"region set r 1,1 5,4",
		"px %r.tl #ff0000 %r.tr #00ff00 %r.bl #0000ff %r.br #ffff00 %r.top #ff00ff %r.bottom #00ffff %r.left #800000 %r.right #008000 %r.center #000080"}},
	{"ref-ellipse-even", "blank", []string{"region set r 0,1 8,6", "ellipse %r.center 4,3 #ff0000"}},
	{"ref-ellipse-odd", "blank", []string{"region set r 0,0 7,5", "ellipse %r.center 3,2 #ff0000"}},
	{"ref-circle-anchor", "blank", []string{"anchor set eye 3,3", "circle @eye 2 #ff0000 --outline"}},
	{"ref-poly", "potion", []string{"poly %neck.tl %neck.tr %flask.bottom ink"}},
	{"ref-gradient", "potion", []string{"gradient %flask glass"}},
	{"ref-dither", "potion", []string{"dither %neck ink shine"}},
	{"ref-replace-region", "potion", []string{"replace glass liquid --region %neck"}},
	{"ref-replace-clipped", "potion", []string{"replace ink shine --region -2,-2,8,8"}},
	{"ref-mirror-region", "potion", []string{"mirror v --region %neck"}},
	{"ref-part-save", "potion", []string{"part save cap %neck"}},
	{"ref-stamp-anchor", "parts", []string{"stamp tag @cork --align c"}},
	{"ref-stamp-region", "parts", []string{"stamp tag %flask.bottom --align bc --opaque"}},
	{"ref-sym", "parts", []string{"sym x", "stamp tag %flask.tl+0,2"}},
	{"ref-set-then-use", "blank", []string{"region set head 2,1 4,3", "anchor set eye %head.tl+1,1", "rect %head #ff0000", "px @eye #ffffff"}},
	// --mask limits a call's writes to a %region, or to the pixels a layer
	// has in the target frame. potion has the regions flask and neck;
	// "linked" has the layer shine with pixels at 5,5 and 6,5.
	{"mask-px", "potion", []string{"px 0,0 ink 7,2 ink 8,5 ink --mask %neck"}},
	{"mask-line", "potion", []string{"line 0,2 15,2 ink --mask %neck"}},
	{"mask-rect", "potion", []string{"rect 0,0 16,16 shine --mask %neck"}},
	{"mask-rect-outline", "potion", []string{"rect 2,0 10,6 ink --outline --mask %neck"}},
	{"mask-erase", "potion", []string{"erase 0,0 16,16 --mask %neck"}},
	{"mask-clear", "potion", []string{"clear glass_light --mask %flask"}},
	{"mask-replace", "potion", []string{"replace glass liquid --mask %flask"}},
	{"mask-replace-region", "potion", []string{"replace glass liquid --region 0,0,16,8 --mask %flask"}},
	{"mask-gradient", "potion", []string{"gradient 0,0 16,16 liquid --dither bayer4 --mask %flask"}},
	{"mask-dither", "potion", []string{"dither 0,0 16,16 glass glass_light --mask %neck"}},
	{"mask-grid", "potion", []string{"grid 4,0 oG.g,_RRo,.ww. --mask %neck"}},
	{"mask-grid-legend-hex", "blank", []string{"region set r 0,0 2,2", "grid 0,0 abab,baba --legend 'a=#ff0000 b=#0000ff' --mask %r"}},
	{"mask-ellipse", "potion", []string{"ellipse 8,8 7,7 glass --mask %flask"}},
	{"mask-circle-outline", "potion", []string{"circle 8,8 6 ink --outline --mask %flask"}},
	{"mask-poly", "potion", []string{"poly 0,0 16,0 8,16 liquid --mask %neck"}},
	{"mask-polyline", "potion", []string{"polyline 0,0 15,5 0,10 ink --mask %flask"}},
	{"mask-mirror", "potion", []string{"mirror h --mask %flask"}},
	{"mask-stamp", "parts", []string{"stamp tag 2,3 --opaque --mask %flask"}},
	{"mask-hex-outside-adds-no-entry", "blank", []string{"region set r 0,0 2,2", "rect 4,4 3,3 #ff0000 --mask %r"}},
	{"mask-hex-inside-adds-entry", "blank", []string{"region set r 0,0 2,2", "rect 0,0 4,4 #ff0000 --mask %r"}},
	// A mask walls the flood in: only pixels connected inside it are
	// filled. The ink column splits the top rows, which the rows below
	// (outside the mask) join, so a plain write filter would fill both sides.
	{"mask-fill-wall", "blank", []string{"region set top 0,0 8,2", "px 3,0 #111111 3,1 #111111", "fill 0,0 #ff0000 --mask %top"}},
	{"mask-fill-seed-outside", "blank", []string{"region set top 0,0 8,2", "fill 0,5 #ff0000 --mask %top"}},
	{"mask-fill-global", "potion", []string{"fill 0,0 G --contiguous=false --mask %flask"}},
	{"mask-sym", "blank", []string{"region set half 0,0 4,8", "sym x", "rect 0,0 8,3 #ff0000 --mask %half"}},
	{"mask-sym-both", "blank", []string{"region set mid 2,0 4,8", "sym x", "rect 0,0 3,3 #ff0000 --mask %mid"}},
	{"mask-layer", "linked", []string{"rect 0,0 16,16 ink --mask shine"}},
	{"mask-layer-index", "linked", []string{"rect 0,0 16,16 ink --mask 1"}},
	{"ramp-gen", "default", []string{"ramp gen skin '#e0a070' --hue-shift 12 --keys 'S U T V'"}},
	{"ramp-gen-if-missing", "default", []string{"ramp gen skin '#e0a070' --if-missing", "ramp gen skin '#3b5dc9' --if-missing"}},
	{"ramp-gen-defaults", "blank", []string{"ramp gen skin #e0a070"}},
	{"ramp-gen-entry-base", "default", []string{"ramp gen moss green --steps 3"}},
	{"ramp-gen-dark-base", "blank", []string{"ramp gen coal #000000 --steps 5 --hue-shift 0"}},
	{"variant-add", "potion", []string{"variant add night --ramp 'glass=#29366f,#3b5dc9,#41a6f6' --set shine=#94b0c2"}},
	{"variant-add-swap", "potion", []string{"variant add red --swap glass=liquid --set 'G=#ffffff key:r=#000000'"}},
	{"variant-add-night", "potion", []string{"variant add night --tint #2a3f7a --amount 0.5 --darken 0.25 --keep liquid"}},
	{"variant-add-hue", "potion", []string{"variant add lime --hue-shift -60 --only glass,r"}},
	{"variant-add-from", "variants", []string{"variant add dusk --from night --tint #b13e53 --swap glass=liquid"}},
	{"variant-rm", "variants", []string{"variant rm night"}},
	// glass includes ink, so the outline moves too.
	{"recolor-ramp", "potion", []string{"recolor glass=liquid"}},
	{"recolor-swap", "potion", []string{"recolor ink=glass glass=ink"}},
	{"recolor-region", "potion", []string{"recolor G=r --region %flask"}},
	{"recolor-hex", "potion", []string{"recolor g=#ff0000 G=#ff0000"}},
	{"recolor-cels", "linked", []string{"recolor G=liquid_dark w=. R=ink"}},
	{"recolor-parts", "parts", []string{"recolor o=g g=G"}},
	// "green" and "blue" are entries and ramps; name: picks the entries.
	{"recolor-name", "default", []string{"rect 0,0 2,2 green", "recolor name:green=name:blue"}},
	{"recolor-absent", "potion", []string{"recolor #abcdef=ink ink=ink"}},
	{"recolor-variant", "variants", []string{"recolor --variant night"}},
	{"flip-h", "glyph", []string{"flip h"}},
	{"flip-v-region", "glyph", []string{"flip v --region %box --move-markers"}},
	{"flip-all-markers", "glyph", []string{"sym x --axis-x 3", "flip h --all --move-markers"}},
	{"flip-mask", "glyph", []string{"flip h --mask %box"}},
	{"rotate-90", "glyph", []string{"rotate 90"}},
	{"rotate-180-region", "glyph", []string{"rotate 180 --region %box"}},
	{"rotate-270-region", "glyph", []string{"rotate 270 --region %box --move-markers"}},
	{"rotate-all-square", "potion", []string{"rotate 90 --all"}},
	{"rotate-all-wide", "glyph", []string{"sym x --axis-x 3", "rotate 90 --all"}},
	{"shift", "glyph", []string{"shift 3,-2"}},
	{"shift-region", "glyph", []string{"shift 4,0 --region %box --move-markers"}},
	{"shift-wrap", "glyph", []string{"shift -2,3 --wrap"}},
	{"shift-wrap-region", "glyph", []string{"shift 1,1 --region 0,0,4,6 --wrap"}},
	// One frame of two: the anchor gets a position in that frame only.
	{"shift-frame-markers", "glyph", []string{"cel unlink main 1", "shift 1,0 --frame 1 --move-markers"}},
	{"shift-all", "glyph", []string{"shift 0,1 --all --move-markers"}},
	{"shear-h", "glyph", []string{"shear h 1 --step 2"}},
	{"shear-v-markers", "glyph", []string{"shear v -1 --region %box --move-markers"}},
	{"scale-region", "glyph", []string{"scale 2 --region %box --move-markers"}},
	{"scale-all", "glyph", []string{"sym x --axis-x 3", "scale 2 --all"}},
	{"resize-grow", "glyph", []string{"resize 12,10 --anchor c"}},
	{"resize-shrink", "glyph", []string{"resize 5x5"}},
	{"resize-between", "glyph", []string{"resize 12,6", "px 10,0 ink", "resize 4,6"}},
	{"crop-auto", "glyph", []string{"sym x --axis-x 3", "crop auto"}},
	{"crop-rect", "glyph", []string{"crop 1,0 6,5"}},
	{"crop-region", "glyph", []string{"anchor set mid 2,2", "region set big 0,0 8,6", "crop %box"}},
}

// TestBuiltinGolden applies each case's lines as one step, compares the
// canonical lines, the change and the resulting document with a golden
// file, and checks that undoing the change, decoded from its history log
// encoding, gives back the original document byte for byte, and that
// redoing it gives the result again. The result also round-trips:
// parse then serialize gives the same bytes and an equal model.
func TestBuiltinGolden(t *testing.T) {
	for _, tt := range builtinCases {
		t.Run(tt.name, func(t *testing.T) {
			d := fixture(t, tt.fixture)
			before := serialize(t, d)
			ctx := NewCtx(d, 0, 0)
			var out bytes.Buffer
			for _, line := range tt.lines {
				// The test lines use shell quotes; the parser gets the
				// unquoted words, as a shell would pass them.
				c, err := call(t, line)
				if err != nil {
					t.Fatal(err)
				}
				if err := Run(ctx, c); err != nil {
					t.Fatal(err)
				}
				fmt.Fprintf(&out, "$ %s\n", c.Line)
			}
			ch := ctx.Finish()
			after := serialize(t, d)
			if err := d.Validate(); err != nil {
				t.Fatalf("result is not a valid document: %v", err)
			}
			fmt.Fprintf(&out, "changed %d  bbox %d,%d %d,%d  meta %t\n--- document\n%s",
				len(ch.Pixels), ch.BBox.X, ch.BBox.Y, ch.BBox.W, ch.BBox.H, ch.Meta != nil, after)
			golden.Check(t, filepath.Join("testdata", "builtin", tt.name+".golden"), out.Bytes())
			roundTrip(t, after)

			width := d.W
			if ch.Meta != nil {
				width = max(ch.Meta.Before.W, ch.Meta.After.W)
			}
			undo := decode(t, ch, width)
			Revert(d, undo)
			if got := serialize(t, d); !bytes.Equal(got, before) {
				t.Fatalf("undo is not the identity\n--- got\n%s\n--- want\n%s", got, before)
			}
			Reapply(d, undo)
			if got := serialize(t, d); !bytes.Equal(got, after) {
				t.Fatalf("redo differs\n--- got\n%s\n--- want\n%s", got, after)
			}
		})
	}
}

// roundTrip checks that data, a serialized document, parses and serializes
// back to the same bytes, and that parsing those again gives an equal model.
func roundTrip(t testing.TB, data []byte) {
	t.Helper()
	d, err := pxofile.Parse(data)
	if err != nil {
		t.Fatalf("result does not parse: %v", err)
	}
	again := serialize(t, d)
	if !bytes.Equal(again, data) {
		t.Fatalf("serialize is not stable\n%s", golden.Diff(again, data))
	}
	d2, err := pxofile.Parse(again)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d, d2) {
		t.Fatalf("model changed after a round trip:\n%+v\n%+v", d, d2)
	}
}

// decode round-trips ch through the history log's undo encoding, as
// undo will read it.
func decode(t testing.TB, ch Change, width int) Change {
	t.Helper()
	meta, err := pxofile.EncodeMeta(ch.Meta)
	if err != nil {
		t.Fatal(err)
	}
	pix, err := pxofile.DecodePixels(pxofile.EncodePixels(ch.Pixels, width), 1<<24)
	if err != nil {
		t.Fatal(err)
	}
	m, err := pxofile.DecodeMeta(meta)
	if err != nil {
		t.Fatal(err)
	}
	return Change{Pixels: pix, Meta: m, Links: pxofile.DecodeLinks(pxofile.EncodeLinks(ch.Links))}
}

func TestBuiltinErrors(t *testing.T) {
	tests := []struct {
		fixture, line string
		code          errs.Code
		arg, msg      string
	}{
		{"anim", "tween shine", errs.Usage, "by", "missing argument <by>"},
		{"anim", "tween 3,0", errs.Usage, "layer", "missing argument <layer>"},
		{"anim", "cel link body tag:run 0", errs.UnknownFrame, "frames", `there is no tag "run"`},
		{"locked", "frame shift-layer main 0,1", errs.LayerLocked, "layer", `layer "main" is locked`},
		{"anim", "frame shift-layer body 0,1 --frames 2-5", errs.UnknownFrame, "frames", "there is no frame 5"},
		{"anim", "frame shift-layer nope 0,1", errs.UnknownLayer, "layer", `there is no layer "nope"`},
		{"anim", "tween body 0,1 --frames tag:run", errs.UnknownFrame, "frames", `there is no tag "run"`},
		{"anim", "tween shine 0,1", errs.Usage, "layer", `layer "shine" is empty in frame 0`},
		{"anim", "tween body 0,1 --frames 2", errs.Usage, "frames", "a motion needs at least 2 frames"},
		{"potion", "anim bob body", errs.Usage, "frames", "a motion needs at least 2 frames"},
		{"potion", "anim breathe body --frames 0-3", errs.UnknownFrame, "frames", "there is no frame 3"},
		{"anim", "anim breathe shine", errs.Usage, "layer", "the figure is 2 rows high"},
		{"glyph", "anim breathe main --split-row 0", errs.Usage, "split-row", "row 0 can't go: the figure has rows "},
		{"glyph", "anim breathe main --split-row 6", errs.Usage, "split-row", "row 6 can't go: the figure has rows "},
		{"glyph", "anim bob main --by 0,-6 --move-markers", errs.OutOfBounds, "move-markers", `anchor "tip" would end up off the canvas`},
		{"glyph", "tween main 9,0 --move-markers", errs.OutOfBounds, "move-markers", `anchor "tip" would end up off the canvas`},
		{"glyph", "frame shift-layer main 7,0 --move-markers", errs.OutOfBounds, "move-markers", `region "box" would end up off the canvas`},
		{"potion", "anim blink bubble 1,1", errs.Usage, "frames", "a blink needs a frame with open eyes too"},
		{"anim", "anim blink buble 1,1", errs.UnknownPart, "part", `no part "buble"`},
		{"anim", "anim blink bubble @eye", errs.UnknownAnchor, "at", `no anchor "eye"`},
		{"potion", "layer import gem.png g --frames", errs.Usage, "frames", "the image has one frame"},
		{"potion", "stamp house.pxo:dor 1,1", errs.UnknownPart, "part", `house.pxo: no part "dor"`},
		{"potion", "stamp house.pxo: 1,1", errs.UnknownPart, "part", `house.pxo: no part ""`},
		{"potion", "stamp bubble 1,1 --add-colors", errs.Usage, "add-colors", "--add-colors needs a part of another document"},
		{"blank", "stamp house.pxo:door 1,1", errs.UnknownColor, "part", "the palette is empty"},
		{"potion", "part import bubble", errs.Usage, "part", `"bubble" doesn't name a part of another document`},
		{"potion", "part import house.pxo:door --name bubble", errs.AlreadyExists, "part", `part "bubble" already exists`},
		{"potion", "part import house.pxo:door --name a-b", errs.Usage, "name", `invalid name "a-b"`},
		{"potion", "part sync house.gpl", errs.UnsupportedFormat, "source", `"house.gpl" is not a document`},
		{"potion", "palette sync house", errs.UnsupportedFormat, "source", `"house" is not a document`},
		{"potion", "px 16,0 ink", errs.OutOfBounds, "at", "x=16 is outside the canvas"},
		{"flat", "outline --inner --outer", errs.Usage, "inner", "--outer and --inner can't be used together"},
		{"flat", "outline --light top", errs.Usage, "light", "--light needs --selective"},
		{"flat", "outline --no-region-lights", errs.Usage, "no-region-lights", "--no-region-lights needs --selective"},
		{"lit", "shade --region-light %stem=top --no-region-lights", errs.Usage, "no-region-lights", "--region-light and --no-region-lights can't be used together"},
		{"flat", "outline --selective --light up", errs.Usage, "light", `bad light "up"`},
		{"flat", "outline --each --to-layer line", errs.Usage, "to-layer", "--each and --to-layer"},
		{"flat", "outline --each --layer main", errs.Usage, "layer", "--each and --layer"},
		{"flat", "outline --to-layer main", errs.Usage, "to-layer", "--to-layer is the layer being outlined"},
		{"flat", "outline --to-layer 3", errs.UnknownLayer, "to-layer", "there is no layer 3"},
		{"flat", "outline --to-layer 'a b'", errs.Usage, "to-layer", `invalid name "a b"`},
		{"flat", "outline --color inc", errs.UnknownColor, "color", `unknown color "inc"`},
		{"locked", "outline", errs.LayerLocked, "", `layer "main" is locked`},
		{"locked", "shade", errs.LayerLocked, "", `layer "main" is locked`},
		{"locked", "highlight", errs.LayerLocked, "", `layer "main" is locked`},
		{"flat", "shade --light 360", errs.Usage, "light", `bad light "360"`},
		{"flat", "shade --strength 0", errs.Usage, "strength", "bad strength 0"},
		{"flat", "shade --strength 4.5", errs.Usage, "strength", "bad strength 4.5"},
		{"flat", "shade --region-light %stem", errs.Usage, "region-light", `"%stem" is not %region=light`},
		{"lintfix", "lint fix --all-frames --frame 0", errs.Usage, "all-frames", "--all-frames and --frame can't be combined"},
		{"lintfix", "lint config set max_colors", errs.Usage, "value", "lint config set needs a value for max_colors"},
		{"lintfix", "lint config reset max_colors 3", errs.Usage, "value", "lint config reset takes no value"},
		{"lintfix", "lint config disable banding 3", errs.Usage, "value", "lint config disable takes no value"},
		{"lintfix", "lint config set max_color 3", errs.Usage, "name", `there is no lint setting "max_color"`},
		{"lintfix", "lint config set disable banding", errs.Usage, "name", `there is no lint setting "disable"`},
		{"lintfix", "lint config reset banding", errs.Usage, "name", `there is no lint setting "banding"`},
		{"lintfix", "lint config set max_colors 0", errs.Usage, "value", `bad max_colors "0"`},
		{"lintfix", "lint config set jaggy_tolerance 65", errs.Usage, "value", `bad jaggy_tolerance "65"`},
		{"lintfix", "lint config set jaggy_tolerance 1.5", errs.Usage, "value", `bad jaggy_tolerance "1.5"`},
		{"lintfix", "lint config set low_contrast_delta_e NaN", errs.Usage, "value", `bad low_contrast_delta_e "NaN"`},
		{"lintfix", "lint config set low_contrast_delta_e 100.1", errs.Usage, "value", `bad low_contrast_delta_e "100.1"`},
		{"lintfix", "lint config set low_contrast_delta_e 0", errs.Usage, "value", `bad low_contrast_delta_e "0"`},
		{"lintfix", "lint config set allow_alpha glas", errs.UnknownColor, "value", `no palette entry "glas"`},
		{"lintfix", "lint config set allow_alpha .", errs.InvalidColor, "value", "the transparent entry is reserved"},
		{"lintfix", "lint config disable bandng", errs.Usage, "name", `there is no lint rule "bandng"`},
		{"lintfix", "lint config set allow_alpha ''", errs.Usage, "value", "allow_alpha needs at least one palette entry"},
		{"lintfix", "lint config enable bandng", errs.Usage, "name", `there is no lint rule "bandng"`},
		{"flat", "shade --region-light stem=top", errs.Usage, "region-light", `"stem" is not a %region`},
		{"flat", "shade --region-light %stm=top", errs.UnknownRegion, "region-light", `no region "stm"`},
		{"flat", "shade --region-light %stem=up", errs.Usage, "region-light", `bad light "up"`},
		{"flat", "shade --occluder %nope", errs.UnknownRegion, "occluder", `no region "nope"`},
		{"flat", "shade --shadow 2", errs.Usage, "shadow", "--shadow needs --occluder"},
		{"flat", "shade --occluder %cap --shadow 0", errs.Usage, "shadow", "bad shadow length 0"},
		{"flat", "highlight --light up", errs.Usage, "light", `bad light "up"`},
		{"potion", "ramp gen glass #000000", errs.AlreadyExists, "name", `ramp "glass" already exists`},
		{"potion", "ramp gen glass #000000 --steps 1 --if-missing", errs.Usage, "steps", "a ramp has 2 to 16 steps, not 1"},
		{"potion", "ramp gen s #808080 --steps 1", errs.Usage, "steps", "a ramp has 2 to 16 steps, not 1"},
		{"potion", "ramp gen s #808080 --keys p", errs.Usage, "keys", "a ramp has 2 to 16 steps, not 1"},
		{"potion", "ramp gen s #808080 --steps 16", errs.Usage, "steps", "16 steps from #808080 can't be told apart"},
		{"potion", "ramp gen s . --steps 3", errs.InvalidColor, "base", "a ramp can't be built around a transparent color"},
		{"potion", "ramp gen s nosuch", errs.UnknownColor, "base", `unknown color "nosuch"`},
		{"potion", "ramp gen s #808080 --keys 'o p q r'", errs.AlreadyExists, "keys", `palette key "o" is taken`},
		{"potion", "ramp gen s #808080 --keys 'p p q r'", errs.AlreadyExists, "keys", `palette key "p" is taken`},
		{"potion", "ramp gen s #808080 --steps 3 --keys 'p q'", errs.Usage, "keys", "--keys has 2 keys for 3 steps"},
		{"potion", "ramp gen s #808080 --hue-shift 90", errs.Usage, "hue-shift", "--hue-shift is 0 to 60"},
		{"potion", "variant add all --set ink=#000000", errs.Usage, "name", `"all" is reserved`},
		{"potion", "variant add default --set ink=#000000", errs.Usage, "name", `"default" is reserved`},
		{"variants", "variant add night --set ink=#000000", errs.AlreadyExists, "name", `variant "night" already exists`},
		{"potion", "variant add n", errs.Usage, "ramp", "a variant needs --ramp, --set, --swap, --from,"},
		{"potion", "variant add n --keep glass", errs.Usage, "keep", "--keep says which colors to adjust"},
		{"potion", "variant add n --set ink=#000000 --only glass", errs.Usage, "only", "--only says which colors to adjust"},
		{"potion", "variant add n --amount 0.5", errs.Usage, "amount", "--amount says how much of --tint"},
		{"potion", "variant add n --tint #000000 --amount 1.01", errs.Usage, "amount", "--amount is 0 to 1"},
		{"potion", "variant add n --darken -0.1", errs.Usage, "darken", "--darken is 0 to 1"},
		{"potion", "variant add n --hue-shift 181", errs.Usage, "hue-shift", "--hue-shift is -180 to 180 degrees"},
		{"potion", "variant add n --tint #00000080", errs.Usage, "tint", `the tint "#00000080" is see-through`},
		{"potion", "variant add n --tint nosuch", errs.UnknownColor, "tint", `unknown color "nosuch"`},
		{"potion", "variant add n --darken 0", errs.Usage, "name", "the variant would have the document's own colors"},
		{"potion", "variant add n --darken 0.5 --keep glas", errs.UnknownColor, "keep", `no ramp or palette entry named "glas"`},
		{"potion", "variant add n --darken 0.5 --keep glass,,r", errs.Usage, "keep", "--keep has an empty name"},
		{"variants", "variant add n --from nigh", errs.UnknownVariant, "from", `no variant named "nigh"`},
		{"potion", "variant add n --set ' '", errs.Usage, "set", "--set is empty"},
		{"potion", "variant add n --set ink", errs.Usage, "set", `"ink" is not name=value`},
		{"potion", "variant add n --set ink=red", errs.InvalidColor, "set", "palette colors are #hex colors"},
		{"potion", "variant add n --set 'ink=#000000 o=#111111'", errs.Usage, "set", `palette entry "ink" is given twice`},
		{"potion", "variant add n --set nosuch=#000000", errs.UnknownColor, "set", `no palette entry "nosuch"`},
		{"potion", "variant add n --ramp glass=#000000", errs.InvalidColor, "ramp", `ramp "glass" has 3 steps, got 1 colors`},
		{"potion", "variant add n --ramp glas=#000000", errs.UnknownColor, "ramp", `no ramp named "glas"`},
		{"potion", "variant add n --swap glass=nosuch", errs.UnknownColor, "swap", `no ramp named "nosuch"`},
		{"potion", "variant add n --ramp glass=#000,#111,#222 --swap glass=liquid", errs.Usage, "swap", `ramp "glass" is given twice`},
		{"potion", "variant add n --ramp glass=#000,#111,#222 --set glass=#ffffff", errs.Usage, "set", `a variant can't override both a ramp and a palette entry named "glass"`},
		{"potion", "variant add n --swap glass=liquid --set g=#ffffff", errs.Usage, "set", `a variant can't override both`},
		{"variants", "palette rename extra glass", errs.AlreadyExists, "name", `palette entry "glass" already exists`},
		{"potion", "variant rm night", errs.UnknownVariant, "name", `no variant named "night"`},
		{"potion", "recolor", errs.Usage, "pair", "nothing to recolor"},
		{"potion", "recolor ink", errs.Usage, "pair", `"ink" is not name=value`},
		{"potion", "recolor .=ink", errs.InvalidColor, "pair", "recolor doesn't paint transparent pixels"},
		{"potion", "recolor ink=nosuch", errs.UnknownColor, "pair", `unknown color "nosuch"`},
		{"potion", "recolor ink=g o=G", errs.Usage, "pair", "ink is recolored two ways"},
		{"potion", "recolor ink=#000000 o=g", errs.Usage, "pair", "ink is recolored two ways"},
		{"potion", "recolor ink=g o=#000000", errs.Usage, "pair", "ink is recolored two ways"},
		{"default", "recolor warm=ink", errs.InvalidColor, "pair", `"warm" is a ramp`},
		{"default", "recolor warm=gray", errs.InvalidColor, "pair", `ramp "warm" has 4 steps`},
		{"default", "recolor green=blue", errs.InvalidColor, "pair", `ramp "green" has 3 steps`},
		{"used", "recolor red=blue", errs.LayerLocked, "", `layer "main" is locked`},
		{"variants", "recolor --variant nigh", errs.UnknownVariant, "variant", `no variant named "nigh"`},
		{"variants", "recolor o=g --variant night", errs.Usage, "variant", "--variant takes no from=to pairs"},
		{"variants", "recolor --variant night --region 0,0,2,2", errs.Usage, "region", "--variant changes the palette"},
		{"variants", "palette rm extra", errs.InUse, "entry", `palette entry "extra" is overridden`},
		{"clash", "palette rename extra liquid", errs.InUse, "name", `variant "night" overrides this entry and a ramp called "liquid"`},
		{"variants", "ramp rm glass", errs.InUse, "name", `ramp "glass" is overridden`},
		{"potion", "px 0,0 ink 3,-1 ink", errs.OutOfBounds, "at", "y=-1 is outside the canvas"},
		{"potion", "px 0,0 inc", errs.UnknownColor, "color", `unknown color "inc"`},
		{"potion", "px 0,0 glass:9", errs.InvalidColor, "color", `ramp step "glass:9" is out of range`},
		{"potion", "line 0,0 1,1 ink --width 0", errs.Usage, "width", "bad width 0"},
		{"potion", "line 0,0 1,1 ink --width 65", errs.Usage, "width", "bad width 65"},
		{"potion", "rect 0,0 2,2 #ggg", errs.InvalidColor, "color", `invalid hex color`},
		{"potion", "fill -1,0 ink", errs.OutOfBounds, "at", "x=-1 is outside the canvas"},
		{"potion", "fill 0,0 nosuch", errs.UnknownColor, "color", `unknown color "nosuch"`},
		{"potion", "replace nosuch ink", errs.UnknownColor, "from", `unknown color "nosuch"`},
		{"potion", "replace ink nosuch", errs.UnknownColor, "to", `unknown color "nosuch"`},
		{"potion", "clear nosuch", errs.UnknownColor, "color", `unknown color "nosuch"`},
		{"full", "px 0,0 #fedcba", errs.PaletteFull, "", "palette is full"},
		{"locked", "px 0,0 .", errs.LayerLocked, "", `layer "main" is locked`},
		{"locked", "erase 0,0", errs.LayerLocked, "", `layer "main" is locked`},
		{"potion", "palette add o #000000 black", errs.AlreadyExists, "key", `palette key "o" is taken by "ink"`},
		{"potion", "palette add k #000000 ink", errs.AlreadyExists, "name", `palette entry "ink" already exists`},
		{"potion", "palette add # #000000 black", errs.InvalidColor, "key", `invalid palette key "#"`},
		{"potion", "palette add kk #000000 black", errs.InvalidColor, "key", `invalid palette key "kk"`},
		{"potion", "palette add k ink black", errs.InvalidColor, "color", `palette colors are #hex colors`},
		{"potion", "palette add k #12 black", errs.InvalidColor, "color", `invalid hex color`},
		{"potion", "palette add k #000000 9lives", errs.Usage, "name", `invalid name "9lives"`},
		{"potion", "palette add k #000000 none", errs.Usage, "name", `invalid name "none"`},
		{"potion", "palette set nosuch #000000", errs.UnknownColor, "entry", `no palette entry "nosuch"`},
		{"potion", "palette set . #000000", errs.InvalidColor, "entry", "the transparent entry is reserved"},
		{"potion", "palette set transparent #000000", errs.InvalidColor, "entry", "the transparent entry is reserved"},
		{"potion", "palette set #1a1c2c #000000", errs.InvalidColor, "entry", `"#1a1c2c" is a color`},
		{"potion", "palette set glass:0 #000000", errs.UnknownColor, "entry", `no palette entry "glass:0"`},
		{"potion", "palette set key:ink #000000", errs.UnknownColor, "entry", `no palette entry "key:ink"`},
		{"potion", "palette rename ink glass", errs.AlreadyExists, "name", `palette entry "glass" already exists`},
		{"potion", "palette rename ink 1x", errs.Usage, "name", `invalid name "1x"`},
		{"potion", "palette rm ink", errs.InUse, "entry", `palette entry "ink" is a step of ramp "glass"`},
		{"variants", "palette rm extra", errs.InUse, "entry", `palette entry "extra" is overridden by variant "night"`},
		{"used", "palette rm red", errs.InUse, "entry", `palette entry "red" is used by 1 pixel`},
		{"used", "palette rm red --replace #00ff00", errs.UnknownColor, "replace", "#00ff00 is not in the palette"},
		{"used", "palette rm red --replace red", errs.InvalidColor, "replace", "--replace is the entry being removed"},
		{"used", "palette rm red --replace nosuch", errs.UnknownColor, "replace", `unknown color "nosuch"`},
		{"potion", "palette load db16 --match-ramps", errs.Usage, "match-ramps", "--match-ramps needs --remap"},
		{"potion", "palette load #112233 --remap --match-ramps", errs.Usage, "match-ramps", "--match-ramps needs a built-in palette"},
		{"potion", "palette load nosuch", errs.Usage, "palette", `no built-in palette "nosuch"`},
		{"potion", "palette load my.txt", errs.UnsupportedFormat, "palette", `can't read a palette from "my.txt": unknown format ".txt"`},
		{"potion", "palette load my.gpl", errs.Usage, "palette", `the palette file "my.gpl" was not read`},
		{"potion", "palette load #00000000", errs.Usage, "palette", "the palette has no visible color"},
		{"potion", "palette load #112233,ink", errs.InvalidColor, "palette", "palette colors are #hex colors"},
		{"potion", "palette load #112233=1x", errs.Usage, "palette", `invalid name "1x"`},
		{"variants", "palette load #112233 --remap", errs.InUse, "remap", `ramp "glass" would go`},
		{"twins", "palette load #112233 --remap", errs.InUse, "remap", `palette entry "eye" would go`},
		{"wide", "px 0,0 a", errs.UnknownColor, "color", `unknown color "a"`},
		{"potion", "ramp add glass o g", errs.AlreadyExists, "name", `ramp "glass" already exists`},
		{"potion", "ramp add hot o ink", errs.InvalidColor, "step", `palette entry "ink" is given twice`},
		{"potion", "ramp add hot o .", errs.InvalidColor, "step", "the transparent entry is reserved"},
		{"potion", "ramp add hot o glass:1", errs.UnknownColor, "step", `no palette entry "glass:1"`},
		{"potion", "ramp add hot o g --base w", errs.InvalidColor, "base", `base "w" is not a step of the ramp`},
		{"potion", "ramp add 1hot o", errs.Usage, "name", `invalid name "1hot"`},
		{"potion", "ramp rm glas", errs.UnknownColor, "name", `no ramp named "glas"`},
		{"variants", "ramp rm glass", errs.InUse, "name", `ramp "glass" is overridden by variant "night"`},
		{"potion", "ramp add hot", errs.Usage, "step", ""},
		{"potion", "grid 0,0 oo,ooo", errs.GridMismatch, "grid", "row 2 has 3 cells, but row 1 has 2"},
		{"potion", "grid 0,0 oo,,oo", errs.GridMismatch, "grid", "row 2 has 0 cells, but row 1 has 2"},
		{"wide", "grid 0,0 aab,aab", errs.GridMismatch, "grid", "row 1 is 3 characters, not a whole number of 2-character cells"},
		{"potion", "grid 0,0 oo,oq", errs.UnknownColor, "grid", `unknown key "q"`},
		{"potion", "grid 0,0 o+,oo", errs.InvalidColor, "grid", `"+" can't be a palette key`},
		{"potion", "grid 0,0 o#", errs.InvalidColor, "grid", `"#" can't be a palette key`},
		{"wide", "grid 0,0 aa_.", errs.InvalidColor, "grid", `"_." can't be a palette key`},
		{"potion", "grid 0,0 , ", errs.Usage, "grid", "empty grid"},
		{"potion", "grid 0,0 s --legend s=nosuch", errs.UnknownColor, "legend", `unknown color "nosuch"`},
		{"potion", "grid 0,0 o --legend s=nosuch", errs.UnknownColor, "legend", `unknown color "nosuch"`},
		{"potion", "grid 0,0 o --legend s", errs.Usage, "legend", `bad legend entry "s"`},
		{"potion", "grid 0,0 o --legend s=", errs.Usage, "legend", `bad legend entry "s="`},
		{"potion", "grid 0,0 o --legend .=ink", errs.Usage, "legend", `bad legend letter "."`},
		{"potion", "grid 0,0 o --legend _=ink", errs.Usage, "legend", `bad legend letter "_"`},
		{"potion", "grid 0,0 o --legend ss=ink", errs.Usage, "legend", `bad legend letter "ss"`},
		{"potion", "grid 0,0 o --legend ,=ink", errs.Usage, "legend", `bad legend letter ","`},
		{"potion", "grid 0,0 o --legend 's=ink s=glass'", errs.Usage, "legend", `legend letter "s" is given twice`},
		{"full", "grid 0,0 a --legend a=#fedcba", errs.PaletteFull, "", "palette is full"},
		{"locked", "grid 0,0 .", errs.LayerLocked, "", `layer "main" is locked`},
		{"potion", "ellipse 8,8 0,4 ink", errs.Usage, "radius", `bad size "0,4" for radius`},
		{"potion", "ellipse 8,8 16385,4 ink", errs.Usage, "radius", "bad radius 16385"},
		{"potion", "ellipse 8.25,8 4,4 ink", errs.Usage, "center", `bad halfpoint "8.25,8" for center`},
		{"potion", "ellipse 8,8 4,4 nosuch", errs.UnknownColor, "color", `unknown color "nosuch"`},
		{"locked", "ellipse 4,4 2,2 .", errs.LayerLocked, "", `layer "main" is locked`},
		{"potion", "sym diag", errs.Usage, "mode", `bad mode "diag"`},
		{"potion", "sym x --axis-x 3.25", errs.Usage, "axis-x", "axis-x 3.25 is not a whole number or .5"},
		{"potion", "sym x --axis-x 16.5", errs.OutOfBounds, "axis-x", "axis-x 16.5 is outside the canvas"},
		{"potion", "sym y --axis-y -1", errs.OutOfBounds, "axis-y", "axis-y -1 is outside the canvas"},
		{"potion", "mirror h --from top", errs.Usage, "from", "mirror h copies from left or right, not top"},
		{"potion", "mirror v --from right", errs.Usage, "from", "mirror v copies from top or bottom, not right"},
		{"locked", "mirror h", errs.LayerLocked, "", `layer "main" is locked`},
		{"potion", "circle 8,8 0 ink", errs.Usage, "radius", "bad radius 0"},
		{"potion", "circle 8,8 -3 ink", errs.Usage, "radius", "bad radius -3"},
		{"locked", "circle 4,4 2 .", errs.LayerLocked, "", `layer "main" is locked`},
		{"potion", "poly 0,0 4,4 ink", errs.Usage, "point", "need at least 3 <point>, got 2"},
		{"potion", "poly 0,0 4,4 4,0", errs.Usage, "point", "need at least 3 <point>, got 2"},
		{"potion", "poly 0,0 4,4 4,0 nosuch", errs.UnknownColor, "color", `unknown color "nosuch"`},
		{"locked", "poly 0,0 4,4 4,0 .", errs.LayerLocked, "", `layer "main" is locked`},
		{"potion", "polyline 0,0 ink", errs.Usage, "point", "need at least 2 <point>, got 1"},
		{"potion", "polyline ink", errs.Usage, "point", "missing argument <point>"},
		{"potion", "polyline 0,0 0.5,1 ink", errs.Usage, "point", `bad point "0.5,1" for point`},
		{"locked", "polyline 0,0 4,4 .", errs.LayerLocked, "", `layer "main" is locked`},
		{"potion", "gradient 0,0 4,4 glas", errs.UnknownColor, "ramp", `no ramp named "glas"`},
		{"potion", "gradient 0,0 4,4 glass --dir diagonal", errs.Usage, "dir", `bad dir "diagonal"`},
		{"potion", "gradient 0,0 4,4 glass --dither floyd", errs.Usage, "dither", `bad dither "floyd"`},
		{"locked", "gradient 0,0 4,4 x", errs.LayerLocked, "", `layer "main" is locked`},
		{"potion", "dither 0,0 4,4 ink shine --level 1.5", errs.Usage, "level", "bad level 1.5"},
		{"potion", "dither 0,0 4,4 ink shine --level -0.5", errs.Usage, "level", "bad level -0.5"},
		{"potion", "dither 0,0 4,4 ink shine --pattern bayer16", errs.Usage, "pattern", `bad pattern "bayer16"`},
		{"potion", "dither 0,0 4,4 nosuch shine", errs.UnknownColor, "a", `unknown color "nosuch"`},
		{"potion", "dither 0,0 4,4 ink nosuch", errs.UnknownColor, "b", `unknown color "nosuch"`},
		{"full", "dither 0,0 4,4 #fedcba #fedcbb", errs.PaletteFull, "", "palette is full"},
		{"locked", "dither 0,0 4,4 . .", errs.LayerLocked, "", `layer "main" is locked`},
		{"potion", "region set head 10,10 8,8", errs.OutOfBounds, "rect", "rect 10,10 8,8 reaches outside the canvas"},
		{"potion", "region set 9head 0,0 2,2", errs.Usage, "name", `invalid name "9head"`},
		{"potion", "data set cork a=1", errs.Usage, "on", `data can't be on "cork"`},
		{"potion", "data set layer:body a=1", errs.Usage, "on", `data can't be on "layer:body"`},
		{"potion", "data set anchor:crok a=1", errs.UnknownAnchor, "on", `no anchor "crok"`},
		{"potion", "data set region:x a=1", errs.UnknownRegion, "on", `no region "x"`},
		{"potion", "data set part:x a=1", errs.UnknownPart, "on", `no part "x"`},
		{"potion", "data set doc radius", errs.Usage, "value", `"radius" is not a key=value pair`},
		{"potion", "data set doc 9a=1", errs.Usage, "value", `invalid key "9a"`},
		{"potion", "data set doc a=1 a=2", errs.Usage, "value", `"a" is given twice`},
		{"potion", "data set doc a=[1,2]", errs.Usage, "value", "a value can't be a list or an object"},
		{"potion", `data set doc 'a="b'`, errs.Usage, "value", `"b starts with a quote but is not a text in JSON form`},
		{"potion", `data set doc 'a="b\nc"'`, errs.Usage, "value", "a: the text holds a line break or another control character"},
		{"potion", "data set doc a=9007199254740993", errs.Usage, "value", "a: 9007199254740993 is too large: a program that reads the JSON may round it"},
		{"potion", "data set doc a=1e999", errs.Usage, "value", "the number 1e999 doesn't fit"},
		{"potion", "data rm doc", errs.Usage, "on", "doc has no data"},
		{"data", "data rm anchor:cork radios", errs.Usage, "key", `anchor:cork has no value "radios"`},
		{"potion", "anchor set foot 1,1 --part bubbel", errs.UnknownPart, "part", `no part "bubbel"`},
		{"potion", "anchor set foot 1,1 --part bubble --frame 0", errs.Usage, "frame", "--frame doesn't go with --part"},
		{"potion", "anchor set foot 1025,0 --part bubble", errs.OutOfBounds, "at", "1025,0 is too far from the part"},
		{"potion", "anchor set none 1,1 --part bubble", errs.Usage, "name", `invalid name "none"`},
		{"potion", "anchor rm cork --part bubble", errs.UnknownAnchor, "name", `part "bubble" has no anchor "cork"`},
		{"data", "anchor rm foto --part bubble", errs.UnknownAnchor, "name", `part "bubble" has no anchor "foto"`},
		{"data", "data set part:bubble/foto a=1", errs.UnknownAnchor, "on", `part "bubble" has no anchor "foto"`},
		{"potion", "data set part:bubble/ a=1", errs.UnknownAnchor, "on", `part "bubble" has no anchor ""`},
		{"potion", "region rm nosuch", errs.UnknownRegion, "name", `no region "nosuch"`},
		{"potion", "anchor set tip 16,0", errs.OutOfBounds, "at", "x=16 is outside the canvas"},
		{"potion", "anchor set tip @cork+0,-2", errs.OutOfBounds, "at", "y=-1 is outside the canvas"},
		{"potion", "anchor set none 1,1", errs.Usage, "name", `invalid name "none"`},
		{"potion", "anchor set tip 1,1 --frame 0", errs.UnknownAnchor, "name", `no anchor "tip"`},
		{"potion", "anchor set cork 1,1 --frame 1", errs.UnknownFrame, "frame", "there is no frame 1"},
		{"potion", "anchor set cork 1,1 --frame tag:nope", errs.UnknownFrame, "frame", `there is no tag "nope"`},
		{"potion", "anchor set cork 1,1 --frame x", errs.Usage, "frame", `frame "x" is not a frame index or tag:<name>`},
		{"potion", "anchor rm cork --frame 0", errs.UnknownAnchor, "frame", `frame 0 has no position of its own for the anchor "cork"`},
		{"potion", "anchor rm cork --frame 9", errs.UnknownFrame, "frame", "there is no frame 9"},
		{"potion", "anchor rm nosuch", errs.UnknownAnchor, "name", `no anchor "nosuch"`},
		{"potion", "px @crok ink", errs.UnknownAnchor, "at", `no anchor "crok"`},
		{"potion", "rect %flsk ink", errs.UnknownRegion, "rect", `no region "flsk"`},
		{"potion", "replace ink glass --region %nek", errs.UnknownRegion, "region", `no region "nek"`},
		{"potion", "px %neck ink", errs.Usage, "at", "%neck is a region, and at needs a point"},
		{"potion", "px %nek ink", errs.Usage, "at", "%nek is a region, and at needs a point"},
		{"potion", "px %nek.center ink", errs.UnknownRegion, "at", `no region "nek"`},
		{"potion", "circle %neck 2 ink", errs.Usage, "center", "%neck is a region, and center needs a point"},
		{"potion", "rect @cork ink", errs.Usage, "rect", "@cork is a point, and rect needs a rect"},
		{"potion", "mirror h --region %neck.tl", errs.Usage, "region", "%neck.tl is a point, and region needs a rect"},
		{"potion", "px @cork.center ink", errs.Usage, "at", `bad reference "@cork.center" for at`},
		{"potion", "px %neck.middle ink", errs.Usage, "at", `bad reference "%neck.middle" for at`},
		{"potion", "erase %neck+1,0", errs.Usage, "area", `bad reference "%neck+1,0" for area`},
		{"potion", "px @ ink", errs.Usage, "at", `bad reference "@" for at`},
		{"potion", "px @cork+1 ink", errs.Usage, "at", `bad reference "@cork+1" for at`},
		{"potion", "px @cork--1,0 ink", errs.Usage, "at", `bad reference "@cork--1,0" for at`},
		{"potion", "px @cork+1,0+1,0 ink", errs.Usage, "at", `bad reference "@cork+1,0+1,0" for at`},
		{"potion", "px @cork+1048576,0 ink", errs.Usage, "at", "@cork+1048576,0 is at 1048584,1, beyond"},
		{"potion", "px @cork+1,0 ink @nosuch ink", errs.UnknownAnchor, "at", `no anchor "nosuch"`},
		{"locked", "erase @nosuch", errs.UnknownAnchor, "area", `no anchor "nosuch"`},
		{"glyph", "flip h --all --layer over", errs.Usage, "layer", "--all and --layer can't be used together"},
		{"glyph", "flip h --all --region %box", errs.Usage, "region", "--all and --region can't be used together"},
		{"glyph", "rotate 45", errs.Usage, "degrees", `bad degrees "45"`},
		{"glyph", "shift -2,0 --move-markers", errs.OutOfBounds, "move-markers", `anchor "tip" would end up off the canvas`},
		{"glyph", "shift 7,0 --move-markers --all", errs.OutOfBounds, "move-markers", `region "box" would end up off the canvas`},
		{"glyph", "shift 6,0 --move-markers --wrap", errs.OutOfBounds, "move-markers", `region "box" would wrap around the edge`},
		{"glyph", "shear h 1 --step 0", errs.Usage, "step", "--step 0 is not 1 or more"},
		{"glyph", "shear h 5000", errs.Usage, "k", "k 5000 is beyond"},
		{"glyph", "scale 0", errs.Usage, "n", "n 0 is not in 1..1024"},
		{"glyph", "scale 200 --all", errs.TooLarge, "size", "size 1600x1200 is too large"},
		{"glyph", "resize 2000,8", errs.TooLarge, "size", "size 2000x8 is too large"},
		{"glyph", "resize 4,4 --anchor br", errs.OutOfBounds, "size", `region "box" would end up off the canvas`},
		{"glyph", "crop 0,0 9,6", errs.OutOfBounds, "area", "rect 0,0 9,6 reaches outside the canvas"},
		{"glyph", "crop nothing", errs.Usage, "area", `bad rect "nothing" for area`},
		{"blank", "crop auto", errs.Usage, "area", "there is nothing to crop to"},
		{"stacked", "flip h --layer glow", errs.LayerLocked, "", `layer "glow" is locked`},
		{"stacked", "shift 1,0 --all", errs.LayerLocked, "", `layer "glow" is locked and has pixels`},
		{"stacked", "crop 0,0 8,8", errs.LayerLocked, "area", `layer "glow" is locked and would lose pixels`},
		{"stacked", "layer add body", errs.AlreadyExists, "name", `layer "body" already exists`},
		{"stacked", "layer add 9x", errs.Usage, "name", `invalid name "9x"`},
		{"stacked", "layer add mid --below nosuch", errs.UnknownLayer, "below", `there is no layer "nosuch"`},
		{"stacked", "layer add mid --below body --above shine", errs.Usage, "above", "--below and --above can't be used together"},
		{"stacked", "layer rm nosuch", errs.UnknownLayer, "layer", `there is no layer "nosuch"`},
		{"stacked", "layer rm 7", errs.UnknownLayer, "layer", "there is no layer 7"},
		{"locked", "layer rm main", errs.InUse, "layer", `layer "main" is the only layer`},
		{"stacked", "layer rm glow", errs.LayerLocked, "layer", `layer "glow" is locked`},
		{"stacked", "layer rename shine body", errs.AlreadyExists, "to", `layer "body" already exists`},
		{"stacked", "layer rename shine 1up", errs.Usage, "to", `invalid name "1up"`},
		{"stacked", "layer mv shine 3", errs.OutOfBounds, "index", "index 3 is not a layer position"},
		{"stacked", "layer mv shine -1", errs.OutOfBounds, "index", "index -1 is not a layer position"},
		{"stacked", "layer dup shine body", errs.AlreadyExists, "name", `layer "body" already exists`},
		{"stacked", "layer use nosuch", errs.UnknownLayer, "layer", `there is no layer "nosuch"`},
		{"stacked", "layer opacity shine 256", errs.Usage, "value", "opacity 256 is outside 0..255"},
		{"stacked", "layer opacity shine -1", errs.Usage, "value", "opacity -1 is outside 0..255"},
		{"anim", "cel link nope 1 0", errs.UnknownLayer, "layer", `there is no layer "nope"`},
		{"anim", "cel link body 1 9", errs.UnknownFrame, "from", "there is no frame 9"},
		{"anim", "cel link body 1-9 0", errs.UnknownFrame, "frames", "there is no frame 9"},
		{"anim", "cel link body 3-1 0", errs.Usage, "frames", `range "3-1" has from after to`},
		{"anim", "cel link shine 1 0", errs.Usage, "from", `layer "shine" has no pixels in frame 0 to share`},
		{"anim", "cel unlink body x", errs.Usage, "frames", `frames "x" is not a frame index or tag:<name>`},
		{"stacked", "layer merge body", errs.Usage, "layer", `layer "body" is the bottom layer`},
		{"stacked", "layer merge shine --into shine", errs.Usage, "into", `can't merge layer "shine" into itself`},
		{"stacked", "layer merge glow", errs.Usage, "layer", `layer "glow" is hidden, translucent or blended`},
		{"stacked", "layer merge shine --into glow", errs.LayerLocked, "into", `layer "glow" is locked`},
		{"stacked", "layer merge nope", errs.UnknownLayer, "layer", `there is no layer "nope"`},
		{"stacked", "layer solo nope", errs.UnknownLayer, "layer", `there is no layer "nope"`},
		{"anim", "onion on --before 9", errs.Usage, "before", "--before 9 is out of range"},
		{"anim", "onion on --before 0 --after 0", errs.Usage, "before", "--before and --after are both 0, so there is nothing to show"},
		{"anim", "onion off --after 2", errs.Usage, "state", "--before and --after only apply to onion on"},
		{"stacked", "layer flatten", errs.LayerLocked, "", `layer "glow" is locked`},
		{"blended", "fill 0,0 o --sample composite --layer nope", errs.UnknownLayer, "layer", `there is no layer "nope"`},
		{"anim", "frame add --after 9", errs.UnknownFrame, "after", "there is no frame 9"},
		{"anim", "frame add --after tag:nope", errs.UnknownFrame, "after", `there is no tag "nope"`},
		{"anim", "frame rm 4", errs.UnknownFrame, "frame", "there is no frame 4"},
		{"anim", "frame mv 0 4", errs.UnknownFrame, "to", "there is no frame 4"},
		{"anim", "frame use x", errs.Usage, "frame", `frame "x" is not a frame index or tag:<name>`},
		{"anim", "frame duration 0 0", errs.Usage, "ms", "duration 0 ms is outside 1..60000"},
		{"anim", "frame duration 0 60001", errs.Usage, "ms", "duration 60001 ms is outside 1..60000"},
		{"anim", "tag add idle 0-1", errs.AlreadyExists, "name", `tag "idle" already exists`},
		{"anim", "tag add 1x 0-1", errs.Usage, "name", `invalid name "1x"`},
		{"anim", "tag add t 3-1", errs.Usage, "range", `range "3-1"`},
		{"anim", "tag add t a-b", errs.Usage, "range", `range "a-b"`},
		{"anim", "tag add t 2-9", errs.UnknownFrame, "range", "there is no frame 9"},
		{"anim", "tag rm nope", errs.UnknownFrame, "name", `there is no tag "nope"`},
		{"anim", "px 0,0 ink --frame 9", errs.UnknownFrame, "frame", "there is no frame 9"},
		{"anim", "px 0,0 ink --layer nope", errs.UnknownLayer, "layer", `there is no layer "nope"`},
		{"locked", "frame rm 0", errs.InUse, "frame", "frame 0 is the only frame"},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			c, err := call(t, tt.line)
			if err == nil {
				err = Run(NewCtx(fixture(t, tt.fixture), 0, 0), c)
			}
			e, ok := errors.AsType[*errs.Error](err)
			if !ok || e.Code != tt.code || e.Arg != tt.arg || !strings.HasPrefix(e.Message, tt.msg) {
				t.Fatalf("got %v (%#v), want %s %q on %q", err, e, tt.code, tt.msg, tt.arg)
			}
		})
	}
}

func TestNewCreate(t *testing.T) {
	c, err := call(t, "new hero.pxo --size 4x3 --bg ink")
	if err != nil {
		t.Fatal(err)
	}
	if c.Line != "new hero.pxo --size 4,3 --bg ink" {
		t.Fatalf("line %q", c.Line)
	}
	cr := c.Op.(Creator)
	d, _, err := cr.Create(c.Args)
	if err != nil {
		t.Fatal(err)
	}
	// The default palette: 16 colors and ramps, ink among them.
	if d.W != 4 || d.H != 3 || d.Rev != 0 || len(d.Palette.Entries) != 17 || len(d.Ramps) != 4 || d.Layers[0].Name != "main" {
		t.Fatalf("got %dx%d rev %d, %d entries", d.W, d.H, d.Rev, len(d.Palette.Entries))
	}
	ctx := NewCtx(d, 0, 0)
	if err := cr.Apply(ctx, c.Args); err != nil || ctx.Finish().BBox != (doc.Rect{W: 4, H: 3}) {
		t.Fatalf("--bg ink: %v", err)
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	// --palette none: ink is not in the empty palette.
	c, _ = call(t, "new hero.pxo --palette none --bg ink")
	if c.Line != "new hero.pxo --bg ink --palette none" {
		t.Fatalf("line %q", c.Line)
	}
	d, _, err = cr.Create(c.Args)
	if err != nil || len(d.Palette.Entries) != 1 || len(d.Ramps) != 0 {
		t.Fatalf("--palette none: %v", err)
	}
	if err := cr.Apply(NewCtx(d, 0, 0), c.Args); errs.CodeOf(err) != errs.UnknownColor {
		t.Fatalf("--bg ink: %v", err)
	}
	for line, code := range map[string]errs.Code{
		"new hero":                   errs.Usage,
		"new .pxo":                   errs.Usage,
		"new hero.PXO":               errs.Usage,
		"new a.pxo --size 2000x8":    errs.TooLarge,
		"new a.pxo --palette nosuch": errs.Usage,
		"new a.pxo --palette":        errs.Usage,
	} {
		c, err := call(t, line)
		if err == nil {
			_, _, err = c.Op.(Creator).Create(c.Args)
		}
		if errs.CodeOf(err) != code {
			t.Errorf("%s: %v, want %s", line, err, code)
		}
	}
	if c, _ := call(t, "new a.pxo --palette default"); c.Line != "new a.pxo" || c.Args.Size("size") != (Size{32, 32}) {
		t.Fatalf("defaults: %q %v", c.Line, c.Args.Size("size"))
	}
}

// TestInfoGolden compares info's JSON and human forms with a golden file,
// and checks that observing leaves the document unchanged.
func TestInfoGolden(t *testing.T) {
	for _, name := range []string{"potion", "blank", "layers", "lit"} {
		t.Run(name, func(t *testing.T) {
			fix := name
			if name == "layers" {
				fix = "blank"
			}
			d := fixture(t, fix)
			if name == "layers" {
				// Non-default layer settings, two frames and one color.
				d.Layers = append(d.Layers, doc.Layer{Name: "shine", Locked: true, Opacity: 128, Blend: "multiply"})
				d.Frames = append(d.Frames, doc.Frame{DurationMS: 80})
				d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: "o", Name: "ink", Color: doc.RGBA{A: 0xff}})
				d.Anchors["eye"] = doc.Point{X: 2, Y: 3}
			}
			if name == "lit" { // and with every lint setting
				d.Lint = doc.LintConfig{MaxColors: 12, NearDuplicateDE: 2.5, LowContrastDE: 6, JaggyTolerance: 2, FrameJitterPx: 4, Disable: []string{"banding", "jaggy-line"}, AllowAlpha: []doc.Index{1, 3}}
			}
			before := serialize(t, d)
			op, _ := Default.Lookup("info")
			args, err := Parse(op.Spec().Args, nil)
			if err != nil {
				t.Fatal(err)
			}
			rep, err := Observe(op.(Observer), d, args)
			if err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetEscapeHTML(false)
			if err := enc.Encode(rep); err != nil {
				t.Fatal(err)
			}
			buf.WriteString("---\n" + rep.Text())
			golden.Check(t, filepath.Join("testdata", "info", name+".golden"), buf.Bytes())
			if !bytes.Equal(serialize(t, d), before) {
				t.Fatal("info changed the document")
			}
		})
	}
}

// TestPaletteListGolden compares palette list's JSON and human forms with
// a golden file, and checks that listing leaves the document unchanged.
func TestPaletteListGolden(t *testing.T) {
	for _, name := range []string{"potion", "blank", "default"} {
		t.Run(name, func(t *testing.T) {
			d := fixture(t, name)
			before := serialize(t, d)
			op, _ := Default.Lookup("palette list")
			rep, err := Observe(op.(Observer), d, Args{})
			if err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetEscapeHTML(false)
			if err := enc.Encode(rep); err != nil {
				t.Fatal(err)
			}
			buf.WriteString("---\n" + rep.Text())
			golden.Check(t, filepath.Join("testdata", "palette-list", name+".golden"), buf.Bytes())
			if !bytes.Equal(serialize(t, d), before) {
				t.Fatal("palette list changed the document")
			}
		})
	}
}

// observeFixture returns the documents of TestObserveGolden that fixture
// doesn't have: "wide" (150x80, content from 13,71 to 147,75, so show
// crops it and prints two tiles), "wide-empty" (100x2, nothing drawn) and
// "kw2" (12x3 with key width 2), and "kw2-part" (kw2 with a 3x2 part
// "pair").
func observeFixture(t *testing.T, name string) *doc.Doc {
	t.Helper()
	ink := doc.Entry{Key: "o", Name: "ink", Color: doc.RGBA{R: 0x1a, G: 0x1c, B: 0x2c, A: 0xff}}
	switch name {
	case "wide", "wide-empty":
		w, h := 150, 80
		if name == "wide-empty" {
			w, h = 100, 2
		}
		d, err := doc.New(w, h)
		if err != nil {
			t.Fatal(err)
		}
		d.Palette.Entries = append(d.Palette.Entries, ink)
		if name == "wide" {
			for x := 13; x <= 147; x += 2 {
				d.SetPixel(0, 0, x, 70+x%6, 1)
			}
		}
		return d
	case "kw2":
		d, err := doc.New(12, 3)
		if err != nil {
			t.Fatal(err)
		}
		d.KeyWidth, d.Palette = 2, doc.NewPalette(2)
		ink.Key = "oo"
		d.Palette.Entries = append(d.Palette.Entries, ink,
			doc.Entry{Key: "g1", Name: "glass", Color: doc.RGBA{R: 0x38, G: 0xb7, B: 0x64, A: 0x80}})
		for x := 2; x < 10; x++ {
			d.SetPixel(0, 0, x, 1, doc.Index(1+x%2))
		}
		return d
	case "frames":
		// linked with a second anchor, and cork moved in frame 1.
		d := fixture(t, "linked")
		d.Anchors["hand_r"] = doc.Point{X: 12, Y: 10}
		d.Frames[1].Anchors = map[string]doc.Point{"cork": {X: 8, Y: 2}}
		return d
	case "frame-target":
		// potion whose only frame moves cork to 9,2: get reads the target
		// frame's position.
		d := fixture(t, "potion")
		d.Frames[0].Anchors = map[string]doc.Point{"cork": {X: 9, Y: 2}}
		return d
	case "lintframes":
		// lintbad with a second frame: skin again with a speck at 3,3 and a
		// glass pixel at alpha 128 at 0,0, so each frame has findings of its own.
		d := observeFixture(t, "lintbad")
		d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: "g", Name: "glass", Color: doc.RGBA{R: 0x60, G: 0xa0, B: 0xe0, A: 0x80}})
		d.Frames = append(d.Frames, doc.Frame{DurationMS: 100})
		for y := range 5 {
			for x := range 7 {
				d.SetPixel(0, 1, x, y, 1)
			}
		}
		d.SetPixel(0, 1, 3, 3, 2)
		d.SetPixel(0, 1, 0, 0, 5)
		return d
	case "lintsym":
		// a 4x20 document with symmetry x and one pixel at x=0 in every row
		// of two frames, so each frame breaks symmetry 20 times.
		d, err := doc.New(4, 20)
		if err != nil {
			t.Fatal(err)
		}
		d.Palette.Entries = append(d.Palette.Entries, ink)
		d.Frames = append(d.Frames, doc.Frame{DurationMS: 100})
		d.Symmetry = doc.Symmetry{Mode: doc.SymX, AxisX: 2, AxisY: 10}
		for y := range 20 {
			d.SetPixel(0, 0, 0, y, 1)
			d.SetPixel(0, 1, 0, y, 1)
		}
		return d
	case "lintshape":
		// a 24x12 animation of three frames and two layers, the second empty.
		// Frame 0 is an ink-outlined box of skin with a gap in the bottom
		// outline, a hole in the fill and a bump on top; frame 1 is a clean
		// box ten pixels to the right; frame 2 is a clean box where frame 0
		// has its own, so frame 1 jumps away from two frames that line up.
		d, err := doc.New(24, 12)
		if err != nil {
			t.Fatal(err)
		}
		d.Palette.Entries = append(d.Palette.Entries,
			doc.Entry{Key: "k", Name: "ink", Color: doc.RGBA{R: 0x20, G: 0x20, B: 0x30, A: 0xff}},
			doc.Entry{Key: "s", Name: "skin", Color: doc.RGBA{R: 0xe0, G: 0xa0, B: 0x80, A: 0xff}})
		d.Layers = append(d.Layers, doc.NewLayer("spare"))
		d.Frames = append(d.Frames, doc.Frame{DurationMS: 100}, doc.Frame{DurationMS: 100})
		box := func(frame, x0 int) {
			for y := 2; y <= 9; y++ {
				for x := x0; x < x0+8; x++ {
					c := doc.Index(2)
					if y == 2 || y == 9 || x == x0 || x == x0+7 {
						c = 1
					}
					d.SetPixel(0, frame, x, y, c)
				}
			}
		}
		box(0, 2)
		box(1, 12)
		box(2, 2)
		d.SetPixel(0, 0, 5, 9, 2)               // fill showing through the bottom outline
		d.SetPixel(0, 0, 5, 5, doc.Transparent) // a hole in the fill
		d.SetPixel(0, 0, 5, 1, 1)               // a bump on top
		return d
	case "lintbad-disabled":
		d := observeFixture(t, "lintbad")
		d.Lint.Disable = []string{"orphan-pixel", "unused-color"}
		return d
	case "lintbad":
		// a 7x5 patch of skin with a speck of skin_dark in it, an auto
		// color on the edge, a color nothing uses, and a limit of 2 colors.
		d, err := doc.New(7, 5)
		if err != nil {
			t.Fatal(err)
		}
		d.Palette.Entries = append(d.Palette.Entries,
			doc.Entry{Key: "s", Name: "skin", Color: doc.RGBA{R: 0xe0, G: 0xa0, B: 0x80, A: 0xff}},
			doc.Entry{Key: "k", Name: "skin_dark", Color: doc.RGBA{R: 0x90, G: 0x50, B: 0x40, A: 0xff}},
			doc.Entry{Key: "a", Name: "auto_00ff00", Color: doc.RGBA{G: 0xff, A: 0xff}},
			doc.Entry{Key: "u", Name: "unused", Color: doc.RGBA{R: 1, G: 2, B: 3, A: 0xff}})
		for y := range 5 {
			for x := range 7 {
				d.SetPixel(0, 0, x, y, 1)
			}
		}
		d.SetPixel(0, 0, 2, 2, 2)
		d.SetPixel(0, 0, 6, 4, 3)
		d.Lint.MaxColors = 2
		return d
	case "kw2-part":
		d := observeFixture(t, "kw2")
		d.Parts["pair"] = doc.Part{W: 3, H: 2, Pix: []doc.Index{1, 0, 2, 2, 1, 0}}
		return d
	}
	return fixture(t, name)
}

// lookupLine returns the op that line starts with, one word or two
// (palette list, part show, ...), and the words after its name.
func lookupLine(t testing.TB, line string) (Op, []string) {
	t.Helper()
	f := strings.Fields(line)
	if len(f) > 1 {
		if op, ok := Default.Lookup(f[0] + " " + f[1]); ok {
			return op, f[2:]
		}
	}
	op, ok := Default.Lookup(f[0])
	if !ok {
		t.Fatalf("no op %q", f[0])
	}
	return op, f[1:]
}

// observeCases are TestObserveGolden's cases.
var observeCases = []struct{ name, fixture, line string }{
	{"tag-list", "anim", "tag list"},
	{"tag-list-none", "blank", "tag list"},
	{"show", "potion", "show"},
	{"show-rulers-legend", "potion", "show --grid --rulers --legend"},
	{"show-linked", "linked", "show --legend"},
	{"show-composite", "blended", "show --composite --legend"},
	{"show-layer-hidden", "blended", "show --layer glow --legend"},
	{"show-layer-frame", "anim", "show --layer body --frame 1"},
	{"show-composite-ansi", "blended", "show --composite --ansi --bg dark"},
	{"show-layer-ansi", "blended", "show --layer shine --ansi --bg dark"},
	{"get-composite-blended", "blended", "get 6,0 --composite"},
	{"get-composite-plain", "blended", "get 5,0 --composite"},
	{"get-layer", "blended", "get 6,0 --layer body"},
	{"stats-composite", "blended", "stats --composite"},
	{"stats-layer", "blended", "stats --layer shine"},
	{"show-blank", "blank", "show --rulers --legend"},
	{"show-crop", "wide", "show --rulers --legend"},
	{"show-full", "wide", "show --full --legend"},
	{"show-empty-large", "wide-empty", "show --rulers"},
	{"show-kw2", "kw2", "show --rulers --legend"},
	{"get", "potion", "get 6,0"},
	{"get-transparent", "potion", "get 0,0"},
	{"get-kw2", "kw2", "get 3,1"},
	{"stats", "potion", "stats"},
	{"stats-linked", "linked", "stats"},
	{"stats-blank", "blank", "stats"},
	{"stats-kw2", "kw2", "stats"},
	{"part-list", "parts", "part list"},
	{"part-list-from", "copies", "part list"},
	{"part-list-empty", "blank", "part list"},
	{"part-show", "parts", "part show tag --legend"},
	{"part-show-plain", "potion", "part show bubble"},
	{"part-show-kw2", "kw2-part", "part show pair --legend"},
	{"region-list", "potion", "region list"},
	{"data-list", "data", "data list"},
	{"anchor-list-parts", "data", "anchor list"},
	{"data-list-empty", "potion", "data list"},
	{"region-list-empty", "blank", "region list"},
	{"anchor-list", "frames", "anchor list"},
	{"anchor-list-empty", "blank", "anchor list"},
	{"show-region", "potion", "show --region %neck --rulers --legend"},
	{"show-region-clipped", "potion", "show --region -2,-2,5,4"},
	{"get-anchor", "potion", "get @cork+0,1"},
	{"get-anchor-frame", "frame-target", "get @cork"},
	{"lint-bad", "lintbad", "lint"},
	{"lint-bad-json-rule", "lintbad", "lint --rule orphan-pixel,off-palette"},
	{"lint-bad-fail-on", "lintbad", "lint --fail-on error"},
	{"lint-disabled", "lintbad-disabled", "lint"},
	{"lint-disabled-named", "lintbad-disabled", "lint --rule orphan-pixel"},
	{"lint-region", "lintbad", "lint --region 0,0,4,4"},
	{"lint-region-one-pixel", "lintbad", "lint --region 2,2,1,1"},
	{"lint-region-outside", "lintbad", "lint --region 0,0,2,2"},
	{"lint-region-clipped", "lintbad", "lint --region 5,3,20,20 --rule orphan-pixel,off-palette"},
	{"variant-list", "variants", "variant list"},
	{"variant-list-empty", "potion", "variant list"},
	{"lint-all-frames", "lintframes", "lint --all-frames"},
	{"lint-all-frames-region", "lintframes", "lint --all-frames --region 0,0,4,4 --rule orphan-pixel,stray-alpha"},
	{"lint-all-frames-rules", "lintframes", "lint --all-frames --rule orphan-pixel"},
	{"lint-symmetry-many", "lintsym", "lint --rule symmetry-break"},
	{"lint-symmetry-many-region", "lintsym", "lint --rule symmetry-break --region 0,0,4,20"},
	{"lint-symmetry-region-few", "lintsym", "lint --rule symmetry-break --region 0,3,4,4"},
	{"lint-symmetry-many-all-frames", "lintsym", "lint --rule symmetry-break --all-frames"},
	{"lint-symmetry-limit-none", "lintsym", "lint --rule symmetry-break --all-frames --limit 0"},
	{"lint-clean", "blank", "lint --rule orphan-pixel,off-palette,palette-overflow"},
	{"lint-potion", "potion", "lint"},
	{"lint-shape", "lintshape", "lint"},
	{"lint-shape-all-frames", "lintshape", "lint --all-frames"},
	{"lint-shape-region", "lintshape", "lint --region 0,0,24,4"},
	{"lint-shape-rules", "lintshape", "lint --rule outline-gap,silhouette-noise,frame-jitter,empty-layer --all-frames"},
	{"lint-composite", "blended", "lint"},
	{"lint-layer", "blended", "lint --layer shine"},
	{"lint-frame", "anim", "lint --frame 2 --rule orphan-pixel"},
}

// TestObserveGolden compares the JSON and human forms of show, get and
// stats with golden files, and checks that observing leaves the document
// unchanged. The fixture "linked" has pixels on a second layer and frame
// that these ops must not read (they read the target cel).
func TestObserveGolden(t *testing.T) {
	for _, tt := range observeCases {
		t.Run(tt.name, func(t *testing.T) {
			d := observeFixture(t, tt.fixture)
			before := serialize(t, d)
			op, rest := lookupLine(t, tt.line)
			args, err := Parse(op.Spec().Args, rest)
			if err != nil {
				t.Fatal(err)
			}
			rep, err := Observe(op.(Observer), d, args)
			if err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			buf.WriteString("$ " + tt.line + "\n")
			enc := json.NewEncoder(&buf)
			enc.SetEscapeHTML(false)
			if err := enc.Encode(rep); err != nil {
				t.Fatal(err)
			}
			buf.WriteString("---\n" + rep.Text())
			golden.Check(t, filepath.Join("testdata", "observe", tt.name+".golden"), buf.Bytes())
			if !bytes.Equal(serialize(t, d), before) {
				t.Fatalf("%s changed the document", op.Spec().Name)
			}
		})
	}
}

// TestGetErrors checks that get fails like px for a point off the canvas.
func TestGetErrors(t *testing.T) {
	op, _ := Default.Lookup("get")
	for _, tc := range []struct{ at, msg string }{
		{"16,0", "x=16 is outside the canvas"},
		{"0,-1", "y=-1 is outside the canvas"},
	} {
		args, err := Parse(op.Spec().Args, []string{tc.at})
		if err != nil {
			t.Fatal(err)
		}
		_, err = Observe(op.(Observer), fixture(t, "potion"), args)
		e, ok := errors.AsType[*errs.Error](err)
		if !ok || e.Code != errs.OutOfBounds || e.Message != tc.msg || e.Arg != "at" ||
			e.Hint != "canvas is 16x16; valid "+tc.msg[:1]+" is 0..15" {
			t.Errorf("get %s: %#v", tc.at, err)
		}
	}
}

// TestLintLimit: at most --limit findings of a rule are listed, new ones before
// the repeats of other frames, and the totals and --fail-on cover them all.
func TestLintLimit(t *testing.T) {
	d := observeFixture(t, "lintsym")
	// Frame 1 breaks symmetry in row 0 in a way that frame 0 doesn't.
	d.SetPixel(0, 1, 0, 0, doc.Transparent)
	d.SetPixel(0, 1, 3, 0, 1)
	op, _ := Default.Lookup("lint")
	lintWith := func(line string) *LintReport {
		t.Helper()
		_, rest := lookupLine(t, line)
		args, err := Parse(op.Spec().Args, rest)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := Observe(op.(Observer), d, args)
		if err != nil {
			t.Fatal(err)
		}
		return rep.(*LintReport)
	}
	const base = "lint --rule symmetry-break --all-frames"
	all := lintWith(base + " --limit 0")
	if len(all.Findings) != 34 || all.Omitted != nil || all.Counts.Info != 34 {
		t.Fatalf("all: %d findings, omitted %v, counts %+v", len(all.Findings), all.Omitted, all.Counts)
	}
	if got := lintWith(base); len(got.Findings) != LintLimit || got.Omitted["symmetry-break"] != 34-LintLimit || got.Counts != all.Counts {
		t.Errorf("default: %d findings, omitted %v, counts %+v", len(got.Findings), got.Omitted, got.Counts)
	}
	// 17 findings of frame 0, and the one that only frame 1 has.
	got := lintWith(base + " --limit 18")
	if n := len(got.Findings); n != 18 || *got.Findings[16].Frame != 0 || *got.Findings[17].Frame != 1 || got.Findings[17].At[1] != 0 {
		t.Errorf("limit 18 lists %d, the last %+v", n, got.Findings[n-1])
	}
	if e := lintWith(base + " --limit 1 --fail-on info").Failure(); e == nil || !strings.HasPrefix(e.Message, "34 findings") {
		t.Errorf("--fail-on with a limit: %+v", e)
	}
}

// TestLintFailure checks when lint --fail-on turns a report into the
// lint_failed error, and that the error carries the report.
func TestLintFailure(t *testing.T) {
	d := observeFixture(t, "lintbad")
	op, _ := Default.Lookup("lint")
	for _, tt := range []struct {
		line string
		want int // findings at or above the severity; 0 means no error
	}{
		{"lint", 0},
		{"lint --fail-on error", 1},
		{"lint --fail-on warn", 3},
		{"lint --fail-on info", 4},
		{"lint --fail-on error --rule orphan-pixel", 0},
	} {
		t.Run(tt.line, func(t *testing.T) {
			_, rest := lookupLine(t, tt.line)
			args, err := Parse(op.Spec().Args, rest)
			if err != nil {
				t.Fatal(err)
			}
			rep, err := Observe(op.(Observer), d, args)
			if err != nil {
				t.Fatal(err)
			}
			e := rep.(*LintReport).Failure()
			if tt.want == 0 {
				if e != nil {
					t.Fatalf("got %v", e)
				}
				return
			}
			if e == nil || e.Code != errs.LintFailed || e.Details != rep {
				t.Fatalf("got %+v", e)
			}
			if !strings.HasPrefix(e.Message, strconv.Itoa(tt.want)+" finding") {
				t.Errorf("message %q, want %d findings", e.Message, tt.want)
			}
		})
	}
}

// TestLintErrors checks the usage errors of lint.
func TestLintErrors(t *testing.T) {
	d := observeFixture(t, "blended")
	op, _ := Default.Lookup("lint")
	for _, tt := range []struct{ line, arg string }{
		{"lint --rule nope", "rule"},
		{"lint --rule orphan-pixel,nope", "rule"},
		{"lint --layer shine --composite", "composite"},
	} {
		_, rest := lookupLine(t, tt.line)
		args, err := Parse(op.Spec().Args, rest)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Observe(op.(Observer), d, args)
		e, ok := errors.AsType[*errs.Error](err)
		if !ok || e.Code != errs.Usage || e.Arg != tt.arg {
			t.Errorf("%s: got %v", tt.line, err)
		}
	}
	for _, line := range []string{"lint --layer nope", "lint --frame 9"} {
		_, rest := lookupLine(t, line)
		args, _ := Parse(op.Spec().Args, rest)
		if _, err := Observe(op.(Observer), d, args); err == nil {
			t.Errorf("%s: no error", line)
		}
	}
}
