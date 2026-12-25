package ops

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/lint"
)

// runLine runs script lines on d as one step and returns its change.
func runLine(t *testing.T, d *doc.Doc, lines ...string) (Change, error) {
	t.Helper()
	ctx := NewCtx(d, d.ActiveLayer(), d.ActiveFrame())
	for _, line := range lines {
		c, err := call(t, line)
		if err != nil {
			t.Fatal(err)
		}
		if err := Run(ctx, c); err != nil {
			return Change{}, err
		}
	}
	return ctx.Finish(), nil
}

// fixedRules are the rules lint fix repairs by default.
var fixedRules = []string{"near-duplicate-color", "stray-alpha", "orphan-pixel", "doubled-line"}

func lintCel(d *doc.Doc, rules ...string) []lint.Finding {
	return lint.Run(&lint.Input{Doc: d, Pix: d.Pixels(d.ActiveLayer(), d.ActiveFrame())}, rules)
}

// TestLintFixClearsWhatItFixes: after lint fix the fixed rules find nothing,
// and fixing again changes nothing, so the document's rev would not move.
func TestLintFixClearsWhatItFixes(t *testing.T) {
	d := fixture(t, "lintfix")
	if got := lintCel(d, fixedRules...); len(got) < 5 {
		t.Fatalf("the fixture should have findings for every fixable rule, got %d", len(got))
	}
	ch, err := runLine(t, d, "lint fix")
	if err != nil || ch.Empty() {
		t.Fatalf("fix: %v, empty %t", err, ch.Empty())
	}
	if got := lintCel(d, fixedRules...); len(got) != 0 {
		t.Errorf("findings after the fix: %+v", got)
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	if ch, err := runLine(t, d, "lint fix"); err != nil || !ch.Empty() {
		t.Errorf("a second lint fix changed things: %v %+v", err, ch)
	}
}

// TestLintFixLeavesUnusedColorsUnlessNamed: a fresh document has a palette of
// colors nobody has used yet, and lint fix must not throw it away.
func TestLintFixLeavesUnusedColorsUnlessNamed(t *testing.T) {
	d := fixture(t, "default")
	n := d.Palette.Len()
	if ch, err := runLine(t, d, "lint fix"); err != nil || !ch.Empty() || d.Palette.Len() != n {
		t.Fatalf("lint fix on a fresh document: %v, %d entries of %d", err, d.Palette.Len(), n)
	}
	// Named, it takes what nothing uses, the default palette's ramps too, as
	// palette tidy --unused does. A ramp with a drawn color stays whole.
	tidy := d.Clone()
	if _, err := runLine(t, tidy, "px 0,0 red", "palette tidy --unused"); err != nil {
		t.Fatal(err)
	}
	if _, err := runLine(t, d, "px 0,0 red", "lint fix --rule unused-color"); err != nil || d.Palette.Len() != 5 || len(d.Ramps) != 1 {
		t.Fatalf("named: %v, %d entries and %d ramps left, want 5 and 1", err, d.Palette.Len(), len(d.Ramps))
	}
	if !reflect.DeepEqual(d.Header(), tidy.Header()) {
		t.Errorf("lint fix and palette tidy --unused leave different headers")
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
}

// TestLintFixKeepsDesignedColors: palette rm refuses a ramp step or a
// variant's color, so a merge or a removal that would need it is skipped.
func TestLintFixKeepsDesignedColors(t *testing.T) {
	d := fixture(t, "lintfix")
	// ink2 (index 4) becomes a step of a ramp; unused (index 8) is overridden by a variant.
	d.Ramps["inks"] = doc.Ramp{Steps: []doc.Index{3, 4}}
	d.Variants["night"] = doc.Variant{Entries: map[string]doc.RGBA{"unused": {A: 0xff}}}
	if _, err := runLine(t, d, "lint fix --rule near-duplicate-color,unused-color"); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.Palette.ByName("ink2"); !ok {
		t.Error("ink2 is a ramp step and was merged away")
	}
	if _, ok := d.Palette.ByName("unused"); !ok {
		t.Error("unused is overridden by a variant and was removed")
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
}

// TestLintFixMergesChains: three near colors merge into the first one, even
// though each merge moves the palette.
func TestLintFixMergesChains(t *testing.T) {
	d, _ := doc.New(3, 1)
	for i, c := range []uint8{0x20, 0x21, 0x22} {
		d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: string(rune('a' + i)), Name: fmt.Sprintf("c%d", i), Color: doc.RGBA{R: c, G: c, B: c, A: 255}})
		d.SetPixel(0, 0, i, 0, doc.Index(i+1))
	}
	if _, err := runLine(t, d, "lint fix"); err != nil {
		t.Fatal(err)
	}
	if d.Palette.Len() != 2 || d.Pixel(0, 0, 0, 0) != 1 || d.Pixel(0, 0, 1, 0) != 1 || d.Pixel(0, 0, 2, 0) != 1 {
		t.Errorf("palette %d entries, pixels %v", d.Palette.Len(), d.Pixels(0, 0))
	}
}

// TestLintFixStrayAlphaWithoutTwin: a half-opaque color with no opaque twin
// is left alone, and one under half is erased.
func TestLintFixStrayAlphaWithoutTwin(t *testing.T) {
	d, _ := doc.New(3, 1)
	d.Palette.Entries = append(d.Palette.Entries,
		doc.Entry{Key: "g", Name: "glass", Color: doc.RGBA{R: 1, G: 2, B: 3, A: 200}},
		doc.Entry{Key: "h", Name: "haze", Color: doc.RGBA{R: 1, G: 2, B: 3, A: 20}})
	d.SetPixel(0, 0, 0, 0, 1)
	d.SetPixel(0, 0, 2, 0, 2)
	if _, err := runLine(t, d, "lint fix"); err != nil {
		t.Fatal(err)
	}
	if d.Pixel(0, 0, 0, 0) != 1 || d.Pixel(0, 0, 2, 0) != doc.Transparent || d.Palette.Len() != 3 {
		t.Errorf("pixels %v, %d entries", d.Pixels(0, 0), d.Palette.Len())
	}
}

// TestLintFixDoubledCorner: clearing a doubled corner never makes a hole in
// a shape or between layers.
func TestLintFixDoubledCorner(t *testing.T) {
	const line = "px 1,1 ink 2,1 ink 2,2 ink" // the corner is 2,1
	for _, tt := range []struct {
		name  string
		lines []string
		want  string // the corner's color after the fix
	}{
		{"a line on nothing", []string{line}, "."},
		{"shading around it", []string{line, "px 2,0 red 3,0 red 3,1 red"}, "ink"},
		{"other layers around it, none under it", []string{line, "layer add top", "rect 0,0 5,5 red --layer top", "erase 2,1 --layer top"}, "ink"},
		{"another layer under it", []string{line, "layer add under --below 0", "rect 0,0 5,5 red --layer under", "layer use main"}, "."},
		{"a hidden layer around it", []string{line, "layer add top", "rect 0,0 5,5 red --layer top", "erase 2,1 --layer top", "layer hide top"}, "."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := fixture(t, "default")
			if _, err := runLine(t, d, append(tt.lines, "lint fix")...); err != nil {
				t.Fatal(err)
			}
			main := 0
			for i, l := range d.Layers {
				if l.Name == "main" {
					main = i
				}
			}
			if got := d.Palette.Entries[d.Pixel(main, 0, 2, 1)]; got.Name != tt.want && got.Key != tt.want {
				t.Errorf("the corner is %q, want %q", got.Name, tt.want)
			}
		})
	}
}

func TestLintFixErrors(t *testing.T) {
	d := fixture(t, "lintfix")
	_, err := runLine(t, d, "lint fix --rule jaggy-line")
	if e, ok := errors.AsType[*errs.Error](err); !ok || e.Code != errs.Usage || e.Arg != "rule" {
		t.Errorf("a rule with no fix: %#v", err)
	}
	_, err = runLine(t, d, "lint fix --rule nope")
	if e, ok := errors.AsType[*errs.Error](err); !ok || e.Code != errs.Usage {
		t.Errorf("an unknown rule: %#v", err)
	}
	d.Layers[0].Locked = true
	_, err = runLine(t, d, "lint fix")
	if e, ok := errors.AsType[*errs.Error](err); !ok || e.Code != errs.LayerLocked {
		t.Errorf("a locked layer with something to fix: %#v", err)
	}
	// Palette-only fixing, or nothing to fix, is not an error on a locked layer.
	if _, err := runLine(t, d, "lint fix --rule near-duplicate-color,unused-color"); err != nil {
		t.Errorf("palette fixes on a locked layer: %v", err)
	}
}

// TestLintRejectsBadFlags: --all-frames with --frame, and a region that is
// off the canvas, are errors.
func TestLintRejectsBadFlags(t *testing.T) {
	d := fixture(t, "lintfix")
	op, _ := Default.Lookup("lint")
	for _, tt := range []struct {
		line string
		code errs.Code
		arg  string
	}{
		{"lint --all-frames --frame 0", errs.Usage, "all-frames"},
		{"lint --region 20,20,3,3", errs.OutOfBounds, "region"},
		{"lint --limit -1", errs.Usage, "limit"},
		{"lint --region %nope", errs.UnknownRegion, "region"},
	} {
		_, rest := lookupLine(t, tt.line)
		args, err := Parse(op.Spec().Args, rest)
		if err == nil {
			_, err = Observe(op.(Observer), d, args)
		}
		if e, ok := errors.AsType[*errs.Error](err); !ok || e.Code != tt.code || e.Arg != tt.arg {
			t.Errorf("%s: %#v", tt.line, err)
		}
	}
}

// TestOwnDrawingPassesSymmetryBreak: whatever pixopher draws with symmetry
// on is symmetric, so symmetry-break finds nothing in it, for every mode,
// for an odd and an even canvas, and with the axis moved off center.
func TestOwnDrawingPassesSymmetryBreak(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h int
		sym  string
	}{
		{"x even", 16, 12, "sym x"},
		{"x odd, axis through a pixel", 17, 12, "sym x --axis-x 8.5"},
		{"y even", 16, 12, "sym y"},
		{"xy odd", 17, 13, "sym xy --axis-x 8.5 --axis-y 6.5"},
		{"xy off center", 20, 20, "sym xy --axis-x 6 --axis-y 9.5"},
		{"x off center", 20, 12, "sym x --axis-x 5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, _ := doc.New(tc.w, tc.h)
			d.Palette.Entries = append(d.Palette.Entries,
				doc.Entry{Key: "a", Name: "ink", Color: doc.RGBA{R: 1, A: 255}},
				doc.Entry{Key: "b", Name: "sky", Color: doc.RGBA{B: 1, A: 255}})
			if _, err := runLine(t, d,
				tc.sym,
				"fill 0,0 sky",
				"line 1,2 6,5 ink",
				"rect 2,6 4,3 ink --outline",
				"ellipse 5,4 3,2 ink --outline",
				"circle 7.5,7.5 2 sky",
				"px 3,3 ink",
				"polyline 1,9 3,11 5,9 ink",
				"erase 4,4",
			); err != nil {
				t.Fatal(err)
			}
			if got := lintCel(d, "symmetry-break"); len(got) != 0 {
				t.Errorf("pixopher's own symmetric drawing is flagged: %+v", got[0])
			}
			// Negative: a pixel drawn without symmetry breaks it.
			if _, err := runLine(t, d, "px 1,1 ink --no-sym"); err != nil {
				t.Fatal(err)
			}
			if got := lintCel(d, "symmetry-break"); len(got) == 0 {
				t.Errorf("a pixel drawn with --no-sym is not flagged")
			}
		})
	}
}

// rampDoc is an empty square document with a ramp of four steps, sea.
func rampDoc(t *testing.T, side int) *doc.Doc {
	t.Helper()
	d, err := doc.New(side, side)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runLine(t, d, "ramp gen sea #3b5dc9 --steps 4"); err != nil {
		t.Fatal(err)
	}
	return d
}

// TestOwnShadingPassesSymmetryBreak: light from a side makes the halves of a
// symmetric shape differ, which is no mistake.
func TestOwnShadingPassesSymmetryBreak(t *testing.T) {
	for _, light := range []string{"shade --light top-left", "shade --light right --style soft", "shade --strength 2", "outline --selective", "highlight"} {
		d := rampDoc(t, 32)
		if _, err := runLine(t, d, "sym x", "circle 16,16 11 sea", light); err != nil {
			t.Fatal(err)
		}
		if got := lintCel(d, "symmetry-break"); len(got) != 0 {
			t.Errorf("%s: %d findings, first %+v", light, len(got), got[0])
		}
	}
}

// TestOwnDitherPassesLint: the patterns that gradient and dither draw are not
// specks, so lint doesn't report them and lint fix leaves them.
func TestOwnDitherPassesLint(t *testing.T) {
	for _, pattern := range []string{"checker", "bayer2", "bayer4", "bayer8"} {
		lines := []string{}
		for _, dir := range []string{"down", "up", "left", "right"} {
			lines = append(lines, "gradient 0,0 64,64 sea --dir "+dir+" --dither "+pattern)
		}
		for _, level := range []string{"0.02", "0.0625", "0.125", "0.25", "0.5", "0.75", "0.95"} {
			lines = append(lines, "dither 0,0 32,32 sea_0 sea_3 --pattern "+pattern+" --level "+level)
		}
		for _, line := range lines {
			d := rampDoc(t, 64)
			if _, err := runLine(t, d, line); err != nil {
				t.Fatal(err)
			}
			if got := lintCel(d, "orphan-pixel"); len(got) != 0 {
				t.Errorf("%s: %d findings, first %+v", line, len(got), got[0])
			}
			before := slices.Clone(d.Pixels(0, 0))
			if _, err := runLine(t, d, "lint fix --rule orphan-pixel"); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(before, d.Pixels(0, 0)) {
				t.Errorf("%s: lint fix changed the pattern", line)
			}
		}
	}
}

// TestLintFixAllowsAlpha: a see-through color that allow_alpha lists stays
// when lint fix snaps an accidental one in the same cel.
func TestLintFixAllowsAlpha(t *testing.T) {
	d := fixture(t, "lintfix")
	if _, err := runLine(t, d, "lint config set allow_alpha glass", "lint fix --rule stray-alpha"); err != nil {
		t.Fatal(err)
	}
	if d.Pixel(0, 0, 1, 5) != 5 || d.Pixel(0, 0, 1, 6) != doc.Transparent {
		t.Errorf("glass is %d and haze %d, want 5 and 0", d.Pixel(0, 0, 1, 5), d.Pixel(0, 0, 1, 6))
	}
	if fs := lintCel(d, "stray-alpha"); len(fs) != 0 {
		t.Errorf("findings %+v", fs)
	}
}

// TestLintFixAllFramesLikeEach: --all-frames does what lint fix does on each
// frame in turn, and a second one changes nothing.
func TestLintFixAllFramesLikeEach(t *testing.T) {
	for _, mask := range []string{"", " --mask %head", " --mask top"} {
		build := func() *doc.Doc {
			d := fixture(t, "lintfix-frames")
			d.SetPixel(1, 0, 4, 2, 1) // a layer mask with other pixels in each frame
			d.SetPixel(1, 1, 2, 3, 1)
			return d
		}
		all, each := build(), build()
		if _, err := runLine(t, all, "lint fix --all-frames"+mask); err != nil {
			t.Fatal(err)
		}
		if _, err := runLine(t, each, "lint fix --frame 0"+mask, "lint fix --frame 1"+mask, "lint fix --frame 2"+mask, "lint fix --frame 3"+mask); err != nil {
			t.Fatal(err)
		}
		if a, b := serialize(t, all), serialize(t, each); !bytes.Equal(a, b) {
			t.Errorf("mask %q: all frames\n%s\none by one\n%s", mask, a, b)
		}
		if ch, err := runLine(t, all, "lint fix --all-frames"+mask); err != nil || !ch.Empty() {
			t.Errorf("mask %q: a second pass changed things: %v %+v", mask, err, ch)
		}
		if all.LinkOf(0, 2) != 1 {
			t.Error("the linked frame lost its link")
		}
	}
}

// TestLintFixSharedHole: a doubled corner of a cel that another frame links
// to stays when clearing it would open a hole in that frame.
func TestLintFixSharedHole(t *testing.T) {
	d, _ := doc.New(5, 5)
	d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: "i", Name: "ink", Color: doc.RGBA{A: 255}})
	d.Layers = append(d.Layers, doc.NewLayer("top"))
	d.Frames = append(d.Frames, doc.Frame{DurationMS: 100})
	for _, p := range [][2]int{{1, 2}, {2, 2}, {2, 3}} {
		d.SetPixel(0, 0, p[0], p[1], 1)
	}
	d.SetLink(0, 1, 0)
	plain := d.Clone()
	d.SetPixel(1, 1, 2, 1, 1)
	d.SetPixel(1, 1, 3, 2, 1)
	for want, doc := range map[doc.Index]*doc.Doc{0: plain, 1: d} {
		if _, err := runLine(t, doc, "lint fix --rule doubled-line"); err != nil {
			t.Fatal(err)
		}
		if got := doc.Pixel(0, 0, 2, 2); got != want {
			t.Errorf("the corner is %d, want %d", got, want)
		}
	}
}

// TestLintFixReports: the counts are of what changed, pixels or colors, and add
// up over the calls of a step. A mask leaves out what it covers.
func TestLintFixReports(t *testing.T) {
	report := func(lines ...string) ([]RuleCount, []string) {
		t.Helper()
		d := fixture(t, "lintfix")
		ctx := NewCtx(d, d.ActiveLayer(), d.ActiveFrame())
		for _, line := range lines {
			c, err := call(t, line)
			if err != nil {
				t.Fatal(err)
			}
			if err := Run(ctx, c); err != nil {
				t.Fatal(err)
			}
		}
		return ctx.Fixed(), ctx.Warnings()
	}
	all, _ := report("lint fix")
	var ids []string
	for _, c := range all {
		if c.Count < 1 {
			t.Errorf("%s has count %d", c.Rule, c.Count)
		}
		ids = append(ids, c.Rule)
	}
	if !slices.Equal(ids, fixedRules) {
		t.Errorf("fixed %v, want %v", ids, fixedRules)
	}
	split, _ := report("lint fix --rule near-duplicate-color,orphan-pixel", "lint fix")
	if !slices.Equal(split, all) {
		t.Errorf("in two calls %v, in one %v", split, all)
	}
	if none, _ := report("lint fix", "layer use top"); none == nil {
		t.Error("another call lost the counts")
	}
	if none, _ := report("lint fix --layer top --rule orphan-pixel"); none == nil || len(none) != 0 {
		t.Errorf("nothing to fix: %#v, want an empty list", none)
	}
	if none, _ := report("px 0,0 ink"); none != nil {
		t.Errorf("without lint fix: %#v, want nil", none)
	}
}

// TestLintFixWarnsOfOtherLayers: a finding that lint still has on another layer
// is a warning, which says to run lint fix there only when that would help.
// TestLintFixLeftScope: the command in the warning looks where the first one did,
// and a layer that was repaired or is locked is said to be so.
func TestLintFixLeftScope(t *testing.T) {
	d, _ := doc.New(12, 5)
	d.Palette.Entries = append(d.Palette.Entries,
		doc.Entry{Key: "i", Name: "ink", Color: doc.RGBA{A: 255}},
		doc.Entry{Key: "s", Name: "skin", Color: doc.RGBA{R: 255, G: 200, B: 150, A: 255}})
	d.Layers = append(d.Layers, doc.NewLayer("hat"))
	d.Layers[1].Locked = true
	d.Frames = append(d.Frames, doc.Frame{DurationMS: 100})
	d.Regions = map[string]doc.Rect{"brim": {X: 6, Y: 0, W: 5, H: 5}}
	for y := range 5 {
		for x := range 5 {
			d.SetPixel(0, 1, x, y, 2)
			d.SetPixel(1, 1, x+6, y, 2)
		}
	}
	d.SetPixel(1, 1, 8, 2, 1)
	ctx := NewCtx(d, 0, 0)
	run := func(line string) {
		t.Helper()
		c, err := call(t, line)
		if err != nil {
			t.Fatal(err)
		}
		if err := Run(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	run("lint fix --layer 0 --frame 1 --mask %brim")
	want := []string{"lint still finds orphan-pixel (1) on layer hat: lint fix repairs one layer, so run `lint fix --layer hat --frame 1 --mask %brim` too; it is locked, so `layer unlock hat` first"}
	if got := LeftWarnings(d, ctx.Left()); !slices.Equal(got, want) {
		t.Errorf("warnings %q, want %q", got, want)
	}
	d.Layers[1].Locked = false
	run("lint fix --layer hat --frame 1 --mask %brim")
	if got := LeftWarnings(d, ctx.Left()); len(got) > 0 {
		t.Errorf("warnings %q after the hat was repaired", got)
	}
}

func TestLintFixWarnsOfOtherLayers(t *testing.T) {
	d, _ := doc.New(12, 5)
	d.Palette.Entries = append(d.Palette.Entries,
		doc.Entry{Key: "i", Name: "ink", Color: doc.RGBA{A: 255}},
		doc.Entry{Key: "s", Name: "skin", Color: doc.RGBA{R: 255, G: 200, B: 150, A: 255}})
	d.Layers = append(d.Layers, doc.NewLayer("hat"), doc.NewLayer("left eye"))
	for y := range 5 {
		for x := range 5 {
			d.SetPixel(0, 0, x, y, 2)   // skin on the first layer
			d.SetPixel(1, 0, x+6, y, 2) // and on the hat
		}
	}
	d.SetPixel(1, 0, 8, 2, 1) // a speck in the hat
	d.SetPixel(2, 0, 2, 2, 1) // an eye on a layer of its own
	d.Frames = append(d.Frames, doc.Frame{DurationMS: 100})
	hat := "lint still finds orphan-pixel (1) on layer hat: lint fix repairs one layer, so run `lint fix --layer hat%s` too"
	eye := "lint still finds orphan-pixel (1) on layer 'left eye', which lint fix can't repair there: leave it if it is a deliberate detail"
	for _, tt := range []struct {
		line string
		want []string
	}{
		{"lint fix --layer 0", []string{fmt.Sprintf(hat, ""), eye}},
		{"lint fix --layer 0 --all-frames", []string{fmt.Sprintf(hat, " --all-frames"), eye}},
		{"lint fix --layer 0 --rule orphan-pixel", []string{fmt.Sprintf(hat, " --rule orphan-pixel"), eye}},
		{"lint fix --layer hat", []string{eye}},
		{"lint fix --layer 0 --frame 1", nil},
		{"lint fix --layer 0 --rule doubled-line", nil},
		{"lint fix --layer 0 --mask 2", []string{eye}},
	} {
		c := d.Clone()
		ctx := NewCtx(c, 0, 0)
		line, err := call(t, tt.line)
		if err != nil {
			t.Fatal(err)
		}
		if err := Run(ctx, line); err != nil {
			t.Fatal(err)
		}
		if got := LeftWarnings(c, ctx.Left()); !slices.Equal(got, tt.want) {
			t.Errorf("%s: warnings %q, want %q", tt.line, got, tt.want)
		}
	}
}

// TestLintFixUntilNothingIsLeft: one fix can uncover the next finding, and one
// call repairs them all, on any drawing. Undo takes it back as one step.
func TestLintFixUntilNothingIsLeft(t *testing.T) {
	names := []string{".", "ink", "white"}
	rounds := 0
	for seed := range uint64(1500) {
		r := rand.New(rand.NewPCG(seed, 7))
		d := fixture(t, "default")
		ctx := NewCtx(d, 0, 0)
		for y := range d.H {
			for x := range d.W {
				k, _ := d.Palette.ByName(names[r.IntN(len(names))])
				if r.IntN(2) > 0 && x > 0 {
					k = d.Pixel(0, 0, x-1, y)
				}
				ctx.Set(x, y, k)
			}
		}
		before := rows(d, 0, 0)
		one := NewCtx(d.Clone(), 0, 0)
		pixelFixes(one.Doc, 0, 0, fixedRules, func(_ string, x, y int, v doc.Index) { one.Set(x, y, v) })
		ch, err := runLine(t, d, "lint fix")
		if err != nil {
			t.Fatal(err)
		}
		if rows(d, 0, 0) != rows(one.Doc, 0, 0) {
			rounds++
		}
		after := rows(d, 0, 0)
		if again, err := runLine(t, d, "lint fix"); err != nil || !again.Empty() {
			t.Fatalf("seed %d: a second lint fix changed\n%s\nto\n%s", seed, after, rows(d, 0, 0))
		}
		for _, p := range ch.Pixels {
			if d.Pixel(p.Layer, p.Frame, p.X, p.Y) != p.After {
				t.Fatalf("seed %d: the change doesn't lead to the result", seed)
			}
			NewCtx(d, 0, 0).Set(p.X, p.Y, p.Before)
		}
		if rows(d, 0, 0) != before {
			t.Fatalf("seed %d: undone, the drawing differs", seed)
		}
	}
	if rounds == 0 {
		t.Error("no drawing needed a second round, so this tests nothing")
	}
}
