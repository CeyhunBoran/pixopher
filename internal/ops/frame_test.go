package ops

import (
	"fmt"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

func tagString(d *doc.Doc) string {
	s := ""
	for _, t := range d.Tags {
		s += fmt.Sprintf("%s:%d-%d ", t.Name, t.From, t.To)
	}
	return s
}

// TestFrameOpsMoveTargetAndTags: the target frame, the active frame and the
// tags follow their frames through add, rm and mv (D105).
func TestFrameOpsMoveTargetAndTags(t *testing.T) {
	tests := []struct {
		name   string
		lines  []string
		target int    // ctx.Frame afterwards
		tags   string // tags afterwards
	}{
		{"add before target", []string{"frame use 2", "frame add --after 0"}, 3, "idle:0-2 walk:3-4 "},
		{"add inside a tag", []string{"frame add --after 2"}, 1, "idle:0-1 walk:2-4 "},
		{"add after a tag", []string{"frame add --after 3"}, 1, "idle:0-1 walk:2-3 "},
		{"add before a tag", []string{"frame add --after 1"}, 1, "idle:0-1 walk:3-4 "},
		{"rm before target", []string{"frame use 2", "frame rm 0"}, 1, "idle:0-0 walk:1-2 "},
		{"rm the target falls back", []string{"frame use 2", "frame rm 2"}, 1, "idle:0-1 walk:2-2 "},
		{"rm the only frame of a tag removes it", []string{"frame rm 3", "frame rm 2"}, 1, "idle:0-1 "},
		{"mv the target", []string{"frame use 0", "frame mv 0 3"}, 3, "idle:0-3 walk:1-2 "},
		{"mv another frame past the target", []string{"frame use 1", "frame mv 0 3"}, 0, "idle:0-3 walk:1-2 "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := fixture(t, "anim") // frame 1 is active
			ctx := NewCtx(d, d.ActiveLayer(), d.ActiveFrame())
			runLines(t, ctx, tt.lines...)
			if got := tagString(d); got != tt.tags {
				t.Fatalf("tags are %q, want %q", got, tt.tags)
			}
			if ctx.Frame != tt.target || d.ActiveFrame() != tt.target {
				t.Fatalf("target %d, active %d, want %d", ctx.Frame, d.ActiveFrame(), tt.target)
			}
			if err := d.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestFrameMovesPixels: pixels stay with their frame through reorders and
// copies; a duplicate copies the duration too.
func TestFrameMovesPixels(t *testing.T) {
	d := fixture(t, "anim")
	f1 := append([]doc.Index(nil), d.Pixels(1, 1)...)
	f2 := append([]doc.Index(nil), d.Pixels(1, 2)...)
	ctx := NewCtx(d, 0, 0)
	runLines(t, ctx, "frame mv 1 3", "frame add --after 0 --dup")
	// Frames now: 0, 0', 2, 3(old 3), 1(old 1)... recompute: after mv: old0,old2,old3,old1.
	want := [][]doc.Index{nil, nil, f2, nil, f1}
	for f, w := range want {
		got := d.Pixels(1, f)
		for p := range d.W * d.H {
			var a, b doc.Index
			if got != nil {
				a = got[p]
			}
			if w != nil {
				b = w[p]
			}
			if a != b {
				t.Fatalf("frame %d differs at %d", f, p)
			}
		}
	}
	if d.Frames[1].DurationMS != d.Frames[0].DurationMS {
		t.Fatal("dup did not copy the duration")
	}
}

// TestSetFrameTag: @set frame=tag:<name> targets the first frame of the tag.
func TestSetFrameTag(t *testing.T) {
	d := fixture(t, "anim")
	c, err := ParseSet([]string{"frame=tag:walk"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewCtx(d, 0, 0)
	if err := Run(ctx, c); err != nil {
		t.Fatal(err)
	}
	if ctx.Frame != 2 {
		t.Fatalf("frame = %d, want 2", ctx.Frame)
	}
}

// TestFlagsDoNotMoveTheTarget: --layer and --frame choose the cel for one
// call only.
func TestFlagsDoNotMoveTheTarget(t *testing.T) {
	d := fixture(t, "anim")
	ctx := NewCtx(d, 0, 1)
	runLines(t, ctx, "px 1,1 ink --layer shine --frame 3")
	if ctx.Layer != 0 || ctx.Frame != 1 {
		t.Fatalf("target moved to %d,%d", ctx.Layer, ctx.Frame)
	}
	if d.Pixel(1, 3, 1, 1) == doc.Transparent {
		t.Fatal("the pixel is not on shine, frame 3")
	}
}
