package lint

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// animation returns a document with the given number of frames and layers
// named l0, l1, ..., nothing drawn. The Input is only a carrier: the rules
// about the whole document read the Doc.
func animation(t *testing.T, w, h, frames, layers int) (*doc.Doc, *Input) {
	t.Helper()
	d, _ := grid(t, strings.Repeat(".", w))
	d.H = h
	d.Layers = d.Layers[:0]
	for l := range layers {
		d.Layers = append(d.Layers, doc.NewLayer(fmt.Sprintf("l%d", l)))
	}
	d.Frames = d.Frames[:0]
	for range frames {
		d.Frames = append(d.Frames, doc.Frame{DurationMS: 100})
	}
	d.Cels = map[doc.CelKey]*doc.Cel{}
	return d, &Input{Doc: d, Pix: make([]doc.Index, w*h)}
}

// block draws a w x h rectangle of color 1 with its top left at x,y.
func block(d *doc.Doc, layer, frame, x, y, w, h int) {
	for j := range h {
		for i := range w {
			d.SetPixel(layer, frame, x+i, y+j, 1)
		}
	}
}

func TestEmptyLayer(t *testing.T) {
	t.Run("positive: a layer with nothing on it, named", func(t *testing.T) {
		d, in := animation(t, 8, 8, 1, 3)
		block(d, 0, 0, 1, 1, 2, 2)
		fs := only(in, "empty-layer")
		if len(fs) != 1 || fs[0].At != nil || fs[0].Severity != Info ||
			fs[0].Message != "2 layers have no pixels in any frame: l1, l2" ||
			!strings.Contains(fs[0].Hint, "layer rm") {
			t.Fatalf("findings %+v", fs)
		}
	})
	t.Run("positive: one layer reads in the singular, with its name in the hint", func(t *testing.T) {
		d, in := animation(t, 8, 8, 1, 2)
		block(d, 0, 0, 1, 1, 2, 2)
		fs := only(in, "empty-layer")
		if len(fs) != 1 || fs[0].Message != "1 layer has no pixels in any frame: l1" || fs[0].Hint != "remove it with `layer rm l1`, or draw on it" {
			t.Fatalf("findings %+v", fs)
		}
	})
	t.Run("positive: more than six names are summed up", func(t *testing.T) {
		d, in := animation(t, 8, 8, 1, 9)
		block(d, 0, 0, 1, 1, 2, 2)
		fs := only(in, "empty-layer")
		if len(fs) != 1 || !strings.HasSuffix(fs[0].Message, "l1, l2, l3, l4, l5, l6, and 2 more") {
			t.Fatalf("findings %+v", fs)
		}
	})
	t.Run("positive: a layer whose pixels were erased is empty, hidden or not", func(t *testing.T) {
		d, in := animation(t, 8, 8, 1, 2)
		block(d, 0, 0, 1, 1, 2, 2)
		d.Layers[1].Visible = false
		d.SetPixel(1, 0, 3, 3, 1)
		d.SetPixel(1, 0, 3, 3, doc.Transparent)
		if got := ids(only(in, "empty-layer")); !slices.Equal(got, []string{"empty-layer"}) {
			t.Fatalf("findings %v", got)
		}
	})
	t.Run("negative: a document with nothing drawn is a fresh one", func(t *testing.T) {
		_, in := animation(t, 8, 8, 2, 3)
		if got := ids(only(in, "empty-layer")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("negative: pixels in any one frame, or on a hidden layer, count", func(t *testing.T) {
		d, in := animation(t, 8, 8, 3, 2)
		block(d, 0, 2, 1, 1, 2, 2)
		d.Layers[1].Visible = false
		block(d, 1, 1, 1, 1, 2, 2)
		if got := ids(only(in, "empty-layer")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("negative: a linked cel has its source's pixels", func(t *testing.T) {
		d, in := animation(t, 8, 8, 2, 2)
		block(d, 0, 0, 1, 1, 2, 2)
		block(d, 1, 0, 4, 4, 1, 1)
		d.Cels[doc.CelKey{Layer: 1, Frame: 1}] = &doc.Cel{Linked: true, LinkFrame: 0}
		if got := ids(only(in, "empty-layer")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("positive: a linked cel of an empty source is still empty", func(t *testing.T) {
		d, in := animation(t, 8, 8, 2, 2)
		block(d, 0, 0, 1, 1, 2, 2)
		d.Cels[doc.CelKey{Layer: 1, Frame: 1}] = &doc.Cel{Linked: true, LinkFrame: 0}
		if got := ids(only(in, "empty-layer")); !slices.Equal(got, []string{"empty-layer"}) {
			t.Errorf("findings %v", got)
		}
	})
}

func TestEmptyFrame(t *testing.T) {
	t.Run("positive: frames with nothing on any layer, listed", func(t *testing.T) {
		d, in := animation(t, 8, 8, 4, 2)
		block(d, 0, 0, 1, 1, 2, 2)
		block(d, 1, 2, 1, 1, 2, 2)
		fs := only(in, "empty-frame")
		if len(fs) != 1 || fs[0].At != nil || fs[0].Severity != Info ||
			fs[0].Message != "2 frames have no pixels: 1, 3" || !strings.Contains(fs[0].Hint, "frame rm") {
			t.Fatalf("findings %+v", fs)
		}
	})
	t.Run("positive: one frame reads in the singular", func(t *testing.T) {
		d, in := animation(t, 8, 8, 2, 1)
		block(d, 0, 0, 1, 1, 2, 2)
		fs := only(in, "empty-frame")
		if len(fs) != 1 || fs[0].Message != "1 frame has no pixels: 1" || fs[0].Hint != "draw on it, or remove it with `frame rm 1`" {
			t.Fatalf("findings %+v", fs)
		}
	})
	t.Run("negative: one frame is not an animation", func(t *testing.T) {
		_, in := animation(t, 8, 8, 1, 1)
		if got := ids(only(in, "empty-frame")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("negative: nothing drawn anywhere is a fresh document", func(t *testing.T) {
		_, in := animation(t, 8, 8, 3, 1)
		if got := ids(only(in, "empty-frame")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("negative: pixels on a hidden layer, or in a linked cel, count", func(t *testing.T) {
		d, in := animation(t, 8, 8, 3, 2)
		block(d, 0, 0, 1, 1, 2, 2)
		d.Layers[1].Visible = false
		block(d, 1, 1, 1, 1, 2, 2)
		d.Cels[doc.CelKey{Layer: 0, Frame: 2}] = &doc.Cel{Linked: true, LinkFrame: 0}
		if got := ids(only(in, "empty-frame")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
}

// hops draws a 4x4 block on layer 0 in every frame, its top left at the
// given x positions and a fixed y.
func hops(d *doc.Doc, xs ...int) {
	for f, x := range xs {
		block(d, 0, f, x, 6, 4, 4)
	}
}

func TestFrameJitter(t *testing.T) {
	t.Run("positive: a frame that jumps away from two that line up", func(t *testing.T) {
		d, in := animation(t, 32, 16, 3, 1)
		hops(d, 4, 9, 4)
		fs := only(in, "frame-jitter")
		if len(fs) != 1 || fs[0].At != nil || fs[0].Severity != Info ||
			fs[0].Message != "frame 1: the silhouette sits 5 px right of frames 0 and 2, which line up" ||
			!strings.Contains(fs[0].Hint, "frame_jitter_px") || !strings.Contains(fs[0].Hint, "(now 2)") {
			t.Fatalf("findings %+v", fs)
		}
	})
	t.Run("positive: left, and the vertical axis", func(t *testing.T) {
		d, in := animation(t, 32, 16, 3, 1)
		hops(d, 10, 4, 10)
		if fs := only(in, "frame-jitter"); len(fs) != 1 || !strings.Contains(fs[0].Message, "6 px left") {
			t.Fatalf("findings %+v", fs)
		}
		d, in = animation(t, 16, 32, 3, 1)
		block(d, 0, 0, 2, 10, 4, 4)
		block(d, 0, 1, 2, 4, 4, 4)
		block(d, 0, 2, 2, 10, 4, 4)
		if fs := only(in, "frame-jitter"); len(fs) != 1 || !strings.Contains(fs[0].Message, "6 px up") {
			t.Fatalf("findings %+v", fs)
		}
	})
	t.Run("positive: both axes in one finding, and half pixels", func(t *testing.T) {
		d, in := animation(t, 32, 32, 3, 1)
		block(d, 0, 0, 4, 4, 4, 4)
		block(d, 0, 1, 8, 9, 3, 3) // 3 wide: the center moves 3.5 right; 1 smaller in each size
		block(d, 0, 2, 4, 4, 4, 4)
		fs := only(in, "frame-jitter")
		if len(fs) != 1 || fs[0].Message != "frame 1: the silhouette sits 3.5 px right and 4.5 px down of frames 0 and 2, which line up" {
			t.Fatalf("findings %+v", fs)
		}
	})
	t.Run("negative: a steady drift is movement, not jitter", func(t *testing.T) {
		d, in := animation(t, 40, 16, 4, 1)
		hops(d, 4, 10, 16, 22)
		if got := ids(only(in, "frame-jitter")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("negative: a shift within the threshold, and one at it", func(t *testing.T) {
		d, in := animation(t, 32, 16, 3, 1)
		hops(d, 4, 6, 4) // 2 px: not more than the default 2
		if got := ids(only(in, "frame-jitter")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("negative: a pose that changes the silhouette's extent", func(t *testing.T) {
		d, in := animation(t, 32, 16, 3, 1)
		block(d, 0, 0, 4, 6, 4, 4)
		block(d, 0, 1, 4, 6, 10, 4) // an arm sticks out: the box grows and its center moves
		block(d, 0, 2, 4, 6, 4, 4)
		if got := ids(only(in, "frame-jitter")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("negative: two frames, and the ends of an animation", func(t *testing.T) {
		d, in := animation(t, 32, 16, 2, 1)
		hops(d, 4, 20)
		if got := ids(only(in, "frame-jitter")); len(got) != 0 {
			t.Errorf("two frames: %v", got)
		}
		d, in = animation(t, 32, 16, 3, 1)
		hops(d, 20, 4, 4) // the first frame is the odd one, but it has one neighbor only
		if got := ids(only(in, "frame-jitter")); len(got) != 0 {
			t.Errorf("first frame: %v", got)
		}
	})
	t.Run("negative: a frame that shows nothing breaks the comparison", func(t *testing.T) {
		d, in := animation(t, 32, 16, 3, 1)
		block(d, 0, 0, 4, 6, 4, 4)
		block(d, 0, 2, 4, 6, 4, 4)
		if got := ids(only(in, "frame-jitter")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("hidden layers are not the silhouette", func(t *testing.T) {
		d, in := animation(t, 32, 16, 3, 2)
		d.Layers[1].Visible = false
		block(d, 1, 0, 20, 6, 4, 4)
		block(d, 1, 1, 26, 6, 4, 4)
		block(d, 1, 2, 20, 6, 4, 4)
		if got := ids(only(in, "frame-jitter")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
		d.Layers[1].Visible = true
		if got := ids(only(in, "frame-jitter")); len(got) == 0 {
			t.Errorf("a visible layer that wobbles is not found")
		}
	})
	t.Run("frame_jitter_px moves the threshold", func(t *testing.T) {
		d, in := animation(t, 32, 16, 3, 1)
		hops(d, 4, 9, 4)
		d.Lint.FrameJitterPx = 5
		if got := ids(only(in, "frame-jitter")); len(got) != 0 {
			t.Errorf("5 px with a threshold of 5: %v", got)
		}
		d.Lint.FrameJitterPx = 4
		if got := ids(only(in, "frame-jitter")); len(got) != 1 {
			t.Errorf("5 px with a threshold of 4: %v", got)
		}
	})
	t.Run("a linked cel is its source's silhouette", func(t *testing.T) {
		d, in := animation(t, 32, 16, 3, 1)
		block(d, 0, 0, 4, 6, 4, 4)
		block(d, 0, 1, 12, 6, 4, 4)
		d.Cels[doc.CelKey{Layer: 0, Frame: 2}] = &doc.Cel{Linked: true, LinkFrame: 0}
		if got := ids(only(in, "frame-jitter")); len(got) != 1 {
			t.Errorf("findings %v", got)
		}
	})
}
