package ops

import (
	"errors"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// TestCelLinkShares: linked frames show the pixels of one frame, and a draw
// on one of them lands on the shared cel, so every linked frame has it.
func TestCelLinkShares(t *testing.T) {
	d := fixture(t, "anim")
	ctx := NewCtx(d, 0, 0)
	runLines(t, ctx, "cel link body all 0", "px 0,0 ink --frame 2")
	for f := range d.Frames {
		if d.Pixel(0, f, 0, 0) != d.Pixel(0, 0, 0, 0) || d.Pixel(0, f, 0, 0) == doc.Transparent {
			t.Fatalf("frame %d does not show the shared pixel", f)
		}
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	ch := ctx.Finish()
	for _, p := range ch.Pixels {
		if p.Frame != 0 && p.After != doc.Transparent {
			t.Fatalf("a pixel is recorded on the linked cel (%d, %d)", p.Layer, p.Frame)
		}
	}
	if len(ch.Links) != 3 {
		t.Fatalf("%d link deltas, want 3", len(ch.Links))
	}
}

// TestCelLinkInUse: a frame that other frames show can't take on a link
// unless they do too.
func TestCelLinkInUse(t *testing.T) {
	d := fixture(t, "anim")
	ctx := NewCtx(d, 0, 0)
	runLines(t, ctx, "cel link body 2 0")
	c, err := call(t, "cel link body 0 3")
	if err != nil {
		t.Fatal(err)
	}
	err = Run(ctx, c)
	if e, ok := errors.AsType[*errs.Error](err); !ok || e.Code != errs.InUse {
		t.Fatalf("got %v, want in_use", err)
	}
	runLines(t, ctx, "cel link body 0-2 3")
	if got := d.LinkOf(0, 2); got != 3 {
		t.Fatalf("frame 2 links to %d, want 3", got)
	}
}

// TestCelUnlinkKeepsTheLook: unlinking gives the cel the pixels it showed.
func TestCelUnlinkKeepsTheLook(t *testing.T) {
	d := fixture(t, "linked")
	want := append([]doc.Index(nil), d.Pixels(0, 1)...)
	ctx := NewCtx(d, 0, 0)
	runLines(t, ctx, "cel unlink body 1", "px 0,0 ink --frame 1")
	if d.LinkOf(0, 1) >= 0 {
		t.Fatal("still linked")
	}
	if d.Pixel(0, 0, 0, 0) != doc.Transparent {
		t.Fatal("the draw leaked into the other frame")
	}
	got := d.Pixels(0, 1)
	for p := range want {
		if p != 0 && got[p] != want[p] {
			t.Fatalf("pixel %d differs", p)
		}
	}
}
