package ops

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// importLine runs an import line and returns its document and warnings.
func importLine(t *testing.T, line string) (*doc.Doc, []string, error) {
	t.Helper()
	c, err := call(t, line)
	if err != nil {
		return nil, nil, err
	}
	d, made, err := c.Op.(Creator).Create(c.Args)
	if err == nil {
		if err := d.Validate(); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		roundTrip(t, serialize(t, d))
	}
	return d, made.Warnings, err
}

func TestImportErrors(t *testing.T) {
	for _, tt := range []struct {
		line string
		code errs.Code
		arg  string
		msg  string
	}{
		{"import gem.png gem", errs.Usage, "file", ""},
		{"import gem.png", errs.Usage, "file", ""},
		{"import gem.png a.pxo --palette doc", errs.Usage, "palette", "a new document has no palette"},
		{"import gem.png a.pxo --palette quantize", errs.Usage, "palette", `bad palette "quantize"`},
		{"import gem.png a.pxo --palette quantize:1", errs.Usage, "palette", `bad palette "quantize:1"`},
		{"import gem.png a.pxo --palette quantize:257", errs.Usage, "palette", `bad palette "quantize:257"`},
		{"import gem.png a.pxo --palette nosuch", errs.Usage, "palette", ""},
		{"import gem.png a.pxo --frames", errs.Usage, "frames", "the image has one frame"},
		{"import roll.gif a.pxo --sheet 2x1", errs.Usage, "sheet", "the image is an animation"},
		{"import roll.gif a.pxo --frames --sheet 2x1", errs.Usage, "sheet", "--frames and --sheet can't be combined"},
		{"import gem.png a.pxo --sheet 3x1", errs.Usage, "sheet", "an image of 8x8 can't be cut"},
		{"import gem4x.png a.pxo --detect-scale --pixelate 8x8", errs.Usage, "pixelate", "--detect-scale and --pixelate"},
	} {
		_, _, err := importLine(t, tt.line)
		e, ok := errors.AsType[*errs.Error](err)
		if !ok || e.Code != tt.code || e.Arg != tt.arg || !strings.HasPrefix(e.Message, tt.msg) {
			t.Errorf("%s: got %v, want %s %q on %q", tt.line, err, tt.code, tt.msg, tt.arg)
		}
	}
	for _, tt := range []struct {
		fixture, line string
		code          errs.Code
		arg           string
		msg           string
	}{
		{"potion", "layer import ball.png b", errs.TooLarge, "image", "the image is 96x64, and the canvas is 16x16"},
		{"potion", "layer import gem.png body", errs.AlreadyExists, "name", ""},
		{"potion", "layer import gem.png 9x", errs.Usage, "name", ""},
		{"potion", "layer import gem.png g --opacity 300", errs.Usage, "opacity", ""},
		{"potion", "layer import gem.png g --below nope", errs.UnknownLayer, "below", ""},
		{"stacked", "layer merge shine --into nope", errs.UnknownLayer, "into", ""},
	} {
		c, err := call(t, tt.line)
		if err == nil {
			err = Run(NewCtx(fixture(t, tt.fixture), 0, 0), c)
		}
		e, ok := errors.AsType[*errs.Error](err)
		if !ok || e.Code != tt.code || e.Arg != tt.arg || !strings.HasPrefix(e.Message, tt.msg) {
			t.Errorf("%s: got %v, want %s %q on %q", tt.line, err, tt.code, tt.msg, tt.arg)
		}
	}
	for line, code := range map[string]errs.Code{
		"layer import ball.png b":                        errs.Usage, // no color to match
		"layer import ball.png b --palette quantize:100": errs.PaletteFull,
	} {
		d, err := doc.New(96, 64)
		if err != nil {
			t.Fatal(err)
		}
		c, err := call(t, line)
		if err == nil {
			err = Run(NewCtx(d, 0, 0), c)
		}
		if e, ok := errors.AsType[*errs.Error](err); !ok || e.Code != code || e.Arg != "palette" {
			t.Errorf("%s: %v, want %s", line, err, code)
		}
		if d.Palette.Len() != 1 || len(d.Layers) != 1 {
			t.Errorf("%s changed the document though it failed", line)
		}
	}
}

func TestImportWarnings(t *testing.T) {
	for line, want := range map[string]string{
		"import gem.png a.pxo": "",
		"import ball.png a.pxo --palette quantize:6 --sheet 32x32":        "for frames of 32x32 use --sheet 3x2",
		"import ball.png a.pxo --palette quantize:6 --sheet 3x2":          "",
		"import ball.png a.pxo --palette quantize:6 --sheet 24x1":         "",
		"import gem4x.png a.pxo":                                          "enlarged 4 times; --detect-scale imports it at 8x8",
		"import gem4x.jpg a.pxo --detect-scale":                           "its scale is a guess: 4 times, which makes it 8x8",
		"import gem4x.jpg a.pxo --palette quantize:6":                     "enlarged 4 times",
		"import gem.png a.pxo --detect-scale":                             "no enlarged pixels of one size were found",
		"import roll.gif a.pxo":                                           "only the first of 3 frames is imported; --frames",
		"import soft.png a.pxo --palette quantize:4":                      "2 pixels that were partly see-through",
		"import soft.png a.pxo --palette default":                         "2 pixels that were partly see-through",
		"import ball.png a.pxo":                                           "colors, which is hard to edit as pixel art",
		"import ball.png a.pxo --palette quantize:16":                     "",
		"import ball.png a.pxo --pixelate 1000x1000 --palette quantize:8": "fits already",
		"import gem.png a.pxo --palette #1a1c2c,#f4f4f4":                  "",
	} {
		_, notes, err := importLine(t, line)
		if err != nil {
			t.Errorf("%s: %v", line, err)
			continue
		}
		if want == "" && len(notes) > 0 || want != "" && (len(notes) != 1 || !strings.Contains(notes[0], want)) {
			t.Errorf("%s: warnings %q, want %q", line, notes, want)
		}
	}
}

// Art of 4 times with a margin is also made of whole blocks of 2 or 1, and still
// comes in at its real size.
func TestImportMargins(t *testing.T) {
	gem := testdataImage(t, "gem4x.png")
	for _, tt := range []struct {
		left, right int
		scale       int
		size        int
		note        string
	}{
		{2, 2, 4, 8, "start at 2,2"},
		{1, 0, 4, 8, "start at 1,1"},
		{0, 3, 4, 8, "right or bottom"},
		{4, 4, 4, 10, ""},
		{0, 0, 4, 8, ""},
	} {
		side := gem.Bounds().Dx() + tt.left + tt.right
		shot := image.NewNRGBA(image.Rect(0, 0, side, side))
		draw.Draw(shot, gem.Bounds().Add(image.Pt(tt.left, tt.left)), gem, image.Point{}, draw.Src)
		var b bytes.Buffer
		if err := png.Encode(&b, shot); err != nil {
			t.Fatal(err)
		}
		c, err := call(t, "import gem.png a.pxo --detect-scale")
		if err != nil {
			t.Fatal(err)
		}
		SetPayload(c, b.Bytes())
		_, made, err := c.Op.(Creator).Create(c.Args)
		if err != nil {
			t.Fatal(err)
		}
		notes := strings.Join(made.Warnings, "; ")
		if im := made.Imported; im.Scale != tt.scale || im.Size[0] != tt.size || im.Size[1] != tt.size ||
			(notes == "") != (tt.note == "") || !strings.Contains(notes, tt.note) {
			t.Errorf("margins of %d and %d: %+v, %q", tt.left, tt.right, *im, notes)
		}
	}
}

func testdataImage(t *testing.T, name string) image.Image {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "images", name))
	if err != nil {
		t.Fatal(err)
	}
	im, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return im
}

// The layer has the image, matched, in the frame it was imported in.
func TestLayerImportWarnings(t *testing.T) {
	for line, want := range map[string]string{
		"layer import gem.png g --at 12,0 --palette keep": "23 pixels fell off the canvas",
		"layer import roll.gif g --palette keep":          "only the first of 3 frames is imported",
	} {
		ctx := NewCtx(fixture(t, "potion"), 0, 0)
		runLines(t, ctx, line)
		if w := ctx.Warnings(); len(w) != 1 || !strings.Contains(w[0], want) {
			t.Errorf("%s: warnings %q, want %q", line, w, want)
		}
	}
}

// A reference is a guide and not art: what works on the art as a whole passes
// it by.
func TestReferenceIsNoArt(t *testing.T) {
	d := fixture(t, "potion")
	ctx := NewCtx(d, 0, 0)
	runLines(t, ctx, "layer import gem.png ref --reference")
	l := d.Layers[0]
	if !l.Reference || !l.Locked || l.Opacity != 128 {
		t.Fatalf("layer %+v", l)
	}
	ref := slices.Clone(d.Pixels(0, 0))
	for _, tt := range []struct {
		line string
		code errs.Code
	}{
		{"px 0,0 ink --layer ref", errs.LayerLocked},
		{"layer merge body --into ref", errs.Usage},
	} {
		c, err := call(t, tt.line)
		if err == nil {
			err = Run(ctx, c)
		}
		if errs.CodeOf(err) != tt.code {
			t.Errorf("%s: %v, want %s", tt.line, err, tt.code)
		}
	}
	runLines(t, ctx, "recolor ink=glass", "layer flatten")
	if len(d.Layers) != 2 || !d.Layers[0].Reference || !slices.Equal(d.Pixels(0, 0), ref) {
		t.Errorf("%d layers after flatten, or the reference changed", len(d.Layers))
	}
	runLines(t, ctx, "layer reference ref off")
	if l := d.Layers[0]; l.Reference || l.Locked {
		t.Errorf("after off: %+v", l)
	}
}

// A new frame keeps showing the references, wherever it is put.
func TestFrameAddShowsReference(t *testing.T) {
	d := fixture(t, "anim")
	ctx := NewCtx(d, 0, 0)
	runLines(t, ctx, "layer import gem.png ref --reference", "frame add --after 0", "frame add --after 2", "frame add")
	for f := range d.Frames {
		if !slices.Equal(d.Pixels(0, f), d.Pixels(0, 0)) {
			t.Errorf("frame %d doesn't show the reference", f)
		}
	}
}

// An enlarged image that is too large gets the flag that makes it fit.
func TestLayerImportTooLargeHint(t *testing.T) {
	c, err := call(t, "layer import gem4x.png g")
	if err != nil {
		t.Fatal(err)
	}
	e, ok := errors.AsType[*errs.Error](Run(NewCtx(fixture(t, "potion"), 0, 0), c))
	if !ok || e.Code != errs.TooLarge || !strings.Contains(e.Hint, "--detect-scale imports it at 8x8") {
		t.Errorf("%+v", e)
	}
}
