package engine

import (
	"testing"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/render"
)

func timelapse(t *testing.T, path string, opt TimelapseOptions) ([]TimelapseFrame, []string) {
	t.Helper()
	d, chain, err := Direct{}.History(path)
	if err != nil {
		t.Fatal(err)
	}
	if opt.FPS == 0 {
		opt.FPS = 10
	}
	if opt.Scale == 0 {
		opt.Scale = 1
	}
	if opt.From == 0 && opt.To == 0 {
		opt.From, opt.To = -1, -1
	}
	if opt.Frame == 0 {
		opt.Frame = -1
	}
	frames, warnings, err := Timelapse(d, chain, opt)
	if err != nil {
		t.Fatal(err)
	}
	return frames, warnings
}

func durations(frames []TimelapseFrame) []int {
	out := make([]int, len(frames))
	for i, f := range frames {
		out[i] = f.DurationMS
	}
	return out
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestTimelapseFrames: one frame for the start and one per step; a step
// that looks like the one before (a checkpoint, a layer use) is merged into
// its frame; the last is held; --per-tx keeps the last step of each run; a
// canvas that grows makes every frame as big, with the art at the top left.
func TestTimelapseFrames(t *testing.T) {
	path := newFile(t) // 8x8
	apply(t, path, "cli", bstep(t, "", "px 0,0 o"))
	apply(t, path, "cli", bstep(t, "a", "px 1,0 o"), bstep(t, "b", "px 2,0 o"))
	if _, err := (Direct{}).Checkpoint(path, "three", opts()); err != nil {
		t.Fatal(err)
	}
	apply(t, path, "cli", bstep(t, "", "resize 10x8"))
	apply(t, path, "cli", bstep(t, "", "px 9,7 o"))

	frames, warnings := timelapse(t, path, TimelapseOptions{HoldLast: time.Second})
	// rev 0, 1, 2, 3, (4 checkpoint, 5 resize: same pixels), 6
	if got := durations(frames); !sameInts(got, []int{100, 100, 100, 300, 1100}) || len(warnings) != 0 {
		t.Fatalf("durations %v, warnings %v", got, warnings)
	}
	for _, f := range frames {
		if b := f.Image.Bounds(); b.Dx() != 10 || b.Dy() != 8 {
			t.Fatalf("a frame is %v, want 10x8", b)
		}
	}
	if a := frames[0].Image.NRGBAAt(9, 0).A; a != 0 {
		t.Error("the 8x8 start is not padded with transparent pixels")
	}

	frames, _ = timelapse(t, path, TimelapseOptions{PerTx: true})
	if len(frames) != 4 { // rev 0, 1, 3 (the run), 6; checkpoint and resize merge
		t.Errorf("--per-tx: %d frames", len(frames))
	}
	frames, _ = timelapse(t, path, TimelapseOptions{From: 2, To: 3})
	if len(frames) != 2 {
		t.Errorf("--from 2 --to 3: %d frames", len(frames))
	}

	// Captions add a strip under the art, so steps that draw nothing still
	// get a frame of their own.
	frames, _ = timelapse(t, path, TimelapseOptions{Captions: true, Scale: 8})
	if len(frames) != 7 {
		t.Errorf("with captions: %d frames, want 7", len(frames))
	}
	// The art stays at its own size until the frame is encoded.
	if b := frames[0].Image.Bounds(); b.Dx() != 10 || b.Dy() != 8 {
		t.Errorf("the art of a captioned frame is %v", b)
	}
	if b := frames[0].Caption().Bounds(); b.Dx() != 80 || b.Dy() != render.CaptionHeight(8) {
		t.Errorf("the caption is %v", b)
	}
}

// TestTimelapseThin: a history longer than --duration allows is thinned to
// evenly spread frames, keeping the first and the last.
func TestTimelapseThin(t *testing.T) {
	path := newFile(t)
	for x := range 8 {
		for y := range 4 {
			apply(t, path, "cli", bstep(t, "", "px "+itoa(x)+","+itoa(y)+" o"))
		}
	}
	frames, warnings := timelapse(t, path, TimelapseOptions{Duration: time.Second}) // 10 at 10 fps
	if len(frames) != 10 || len(warnings) != 1 {
		t.Fatalf("%d frames, warnings %v", len(frames), warnings)
	}
	last := frames[len(frames)-1].Image
	d, _ := Direct{}.Load(path)
	if want := render.Composite(d, 0); string(last.Pix) != string(want.Pix) {
		t.Error("the last frame is not the document")
	}
	if got := thin([]state{{0, 0}, {1, 0}, {2, 0}, {3, 0}, {4, 0}}, 3); got[0].entry != 0 || got[1].entry != 2 || got[2].entry != 4 {
		t.Errorf("thin = %v", got)
	}
}

// TestTimelapsePerPixel: --per-pixel draws a step in up to PixelFrames
// parts, each with more of its pixels.
func TestTimelapsePerPixel(t *testing.T) {
	path := newFile(t)
	apply(t, path, "cli", bstep(t, "", "rect 0,0 8,8 o"))                     // 64 pixels
	apply(t, path, "cli", bstep(t, "", "px 0,0 transparent 1,0 transparent")) // 2 pixels
	frames, _ := timelapse(t, path, TimelapseOptions{PerPixel: true})
	if len(frames) != 1+PixelFrames+2 {
		t.Fatalf("%d frames, want %d", len(frames), 1+PixelFrames+2)
	}
	drawn := func(i int) int {
		n := 0
		for p := 3; p < len(frames[i].Image.Pix); p += 4 {
			if frames[i].Image.Pix[p] != 0 {
				n++
			}
		}
		return n
	}
	for i := 1; i <= PixelFrames; i++ {
		if got := drawn(i); got != i*2 {
			t.Fatalf("frame %d has %d pixels, want %d", i, got, i*2)
		}
	}
	if drawn(len(frames)-1) != 62 {
		t.Errorf("the last frame has %d pixels", drawn(len(frames)-1))
	}
}

func itoa(n int) string { return string(rune('0' + n)) }
