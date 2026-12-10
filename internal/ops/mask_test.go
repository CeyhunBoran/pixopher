package ops

import (
	"errors"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// maskOps are the ops that take --mask (D89).
var maskOps = []string{
	"px", "line", "rect", "fill", "erase", "replace", "clear", "gradient", "dither",
	"grid", "stamp", "ellipse", "circle", "poly", "polyline", "mirror", "lint fix",
	"outline", "shade", "highlight", "flip", "rotate", "shift", "shear", "scale",
}

func TestMaskFlagOnWritingOps(t *testing.T) {
	want := map[string]bool{}
	for _, n := range maskOps {
		want[n] = true
	}
	for _, op := range Default.All() {
		s := op.Spec()
		_, has := s.Arg(MaskArg.Name)
		if has != want[s.Name] {
			t.Errorf("%s: takes --mask is %t, want %t", s.Name, has, want[s.Name])
		}
		if has != s.Mask {
			t.Errorf("%s: Spec.Mask is %t but the flag is %t", s.Name, s.Mask, has)
		}
	}
}

func TestMaskParseErrors(t *testing.T) {
	for _, tt := range []struct{ line, msg string }{
		{"px 0,0 ink --mask @cork", "is a point"},
		{"px 0,0 ink --mask %neck.center", "is a point"},
		{"px 0,0 ink --mask %neck.tl+1,0", "is a point"},
		{"px 0,0 ink --mask 'bad name'", "bad mask"},
		{"px 0,0 ink --mask", "mask"},
	} {
		_, err := call(t, tt.line)
		e, ok := errors.AsType[*errs.Error](err)
		if !ok || e.Code != errs.Usage || e.Arg != "mask" || !strings.Contains(e.Message, tt.msg) {
			t.Errorf("%s: got %v, want a usage error on mask containing %q", tt.line, err, tt.msg)
		}
	}
}

func TestMaskFormatKeepsText(t *testing.T) {
	for _, tt := range []struct{ line, want string }{
		{"px 0,0 ink --mask %neck", "px 0,0 ink --mask %neck"},
		{"rect %flask ink --mask shine", "rect %flask ink --mask shine"},
		{"rect 0,0 2,2 ink --mask 1", "rect 0,0,2,2 ink --mask 1"},
	} {
		c, err := call(t, tt.line)
		if err != nil {
			t.Fatal(err)
		}
		if c.Line != tt.want {
			t.Errorf("%s: logged %q, want %q", tt.line, c.Line, tt.want)
		}
	}
}

func TestMaskResolveErrors(t *testing.T) {
	for _, tt := range []struct {
		line, hint string
		code       errs.Code
	}{
		{"px 0,0 ink --mask %nek", "neck", errs.UnknownRegion},
		{"px 0,0 ink --mask nope", "layers:", errs.UnknownLayer},
		{"px 0,0 ink --mask 7", "layers are 0..", errs.UnknownLayer},
		{"px 0,0 ink --mask neck", "%neck", errs.UnknownLayer},
	} {
		d := fixture(t, "potion")
		c, err := call(t, tt.line)
		if err != nil {
			t.Fatal(err)
		}
		ctx := NewCtx(d, 0, 0)
		err = Run(ctx, c)
		e, ok := errors.AsType[*errs.Error](err)
		if !ok || e.Code != tt.code || e.Arg != "mask" || !strings.Contains(e.Hint, tt.hint) {
			t.Errorf("%s: got %#v, want %s on mask with a hint containing %q", tt.line, err, tt.code, tt.hint)
		}
		if n := len(ctx.Finish().Pixels); n != 0 {
			t.Errorf("%s: wrote %d pixels", tt.line, n)
		}
	}
}

// A mask lasts one call: the next call of the same step is unmasked.
func TestMaskIsPerCall(t *testing.T) {
	d := fixture(t, "blank")
	ctx := NewCtx(d, 0, 0)
	for _, line := range []string{"region set r 0,0 2,2", "px 0,0 #ff0000 5,5 #ff0000 --mask %r", "px 6,6 #00ff00"} {
		c, err := call(t, line)
		if err != nil {
			t.Fatal(err)
		}
		if err := Run(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	if ctx.mask != nil {
		t.Error("mask is still set after the call")
	}
	for _, p := range []struct {
		x, y int
		set  bool
	}{{0, 0, true}, {5, 5, false}, {6, 6, true}} {
		if got := d.Pixel(0, 0, p.x, p.y) != doc.Transparent; got != p.set {
			t.Errorf("pixel %d,%d painted is %t, want %t", p.x, p.y, got, p.set)
		}
	}
}

// A failing call clears its mask too.
func TestMaskClearedOnError(t *testing.T) {
	d := fixture(t, "blank")
	ctx := NewCtx(d, 0, 0)
	c, err := call(t, "region set r 0,0 2,2")
	if err != nil {
		t.Fatal(err)
	}
	if err := Run(ctx, c); err != nil {
		t.Fatal(err)
	}
	c, err = call(t, "px 0,0 nope --mask %r")
	if err != nil {
		t.Fatal(err)
	}
	if err := Run(ctx, c); err == nil {
		t.Fatal("want an error for the unknown color")
	}
	if ctx.mask != nil {
		t.Error("mask is still set after the failed call")
	}
}

// A layer mask is read in the target frame, and a call that writes its own
// mask layer works from a snapshot.
func TestMaskLayer(t *testing.T) {
	run := func(d *doc.Doc, layer, frame int, line string) {
		t.Helper()
		c, err := call(t, line)
		if err != nil {
			t.Fatal(err)
		}
		if err := Run(NewCtx(d, layer, frame), c); err != nil {
			t.Fatal(err)
		}
	}
	count := func(d *doc.Doc, layer, frame int) (n int) {
		for y := range d.H {
			for x := range d.W {
				if d.Pixel(layer, frame, x, y) != doc.Transparent {
					n++
				}
			}
		}
		return n
	}

	// "linked" has shine pixels at 5,5 and 6,5 in frame 0, and one at 0,15
	// in frame 1. Painting frame 1 through shine uses frame 1's pixel.
	d := fixture(t, "linked")
	run(d, 1, 1, "rect 0,0 16,16 ink --mask shine")
	if n := count(d, 1, 1); n != 1 {
		t.Errorf("frame 1 has %d pixels after the masked rect, want its 1 masked pixel", n)
	}
	if d.Pixel(1, 1, 5, 5) != doc.Transparent {
		t.Error("the mask read shine's pixels of frame 0 for a call on frame 1")
	}

	d = fixture(t, "linked")
	run(d, 1, 0, "erase 0,0 16,16 --mask shine")
	if n := count(d, 1, 0); n != 0 {
		t.Errorf("erasing through the layer's own mask left %d pixels", n)
	}
}
