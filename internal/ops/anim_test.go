package ops

import (
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// figureDoc is an 8x8 document with n frames, each with a copy of a small
// figure: a layer "head" of 3 rows with an eye, and a layer "body" of 4 rows
// under it, whose feet stand on row 7.
func figureDoc(t *testing.T, n int) *doc.Doc {
	t.Helper()
	d := fixture(t, "default")
	ctx := NewCtx(d, 0, 0)
	runLines(t, ctx,
		"layer rename main body", "layer add head",
		"grid 1,4 .oooo.,.oooo.,.oooo.,.o..o. --layer body",
		"grid 1,1 .rrrr.,.roor.,.rrrr. --layer head")
	for range n - 1 {
		runLines(t, ctx, "frame add --dup")
	}
	return d
}

// rows draws layer in frame with a mark for each palette key.
func rows(d *doc.Doc, layer, frame int) string {
	var b strings.Builder
	for y := range d.H {
		for x := range d.W {
			b.WriteString(d.Palette.Entries[d.Pixel(layer, frame, x, y)].Key)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func TestSwing(t *testing.T) {
	for _, tt := range []struct {
		n, by int
		want  []int
	}{
		{2, -1, []int{0, -1}},
		{3, 1, []int{0, 1, 1}},
		{4, -1, []int{0, -1, -1, 0}},
		{4, 2, []int{0, 1, 2, 1}},
		{8, 1, []int{0, 0, 1, 1, 1, 1, 0, 0}},
		{8, -3, []int{0, 0, -2, -3, -3, -3, -1, 0}},
	} {
		var got []int
		for i := range tt.n {
			got = append(got, swing(doc.Point{Y: tt.by}, i, tt.n).Y)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%d frames by %d: %v, want %v", tt.n, tt.by, got, tt.want)
		}
	}
}

// Every easing starts at 0 and ends at the whole way, and a motion to the left
// is the one to the right mirrored.
func TestEase(t *testing.T) {
	for kind, want := range map[string][]int{
		easeLinear: {0, 2, 4, 6, 8}, easeIn: {0, 1, 2, 5, 8}, easeOut: {0, 4, 6, 8, 8}, easeInOut: {0, 1, 4, 7, 8},
	} {
		for i, w := range want {
			p := ease(kind, i, 4).along(doc.Point{X: 8, Y: -8}, false)
			if p != (doc.Point{X: w, Y: -w}) {
				t.Errorf("%s at %d/4: %v, want %d", kind, i, p, w)
			}
		}
	}
}

// The upper part sinks as one, whatever layer it is on, and the feet stay.
func TestBreathe(t *testing.T) {
	d := figureDoc(t, 4)
	rest := [2]string{rows(d, 0, 0), rows(d, 1, 0)}
	runLines(t, NewCtx(d, 0, 0), "anim breathe body head")
	for _, f := range []int{0, 3} {
		if rows(d, 0, f) != rest[0] || rows(d, 1, f) != rest[1] {
			t.Errorf("frame %d is not at rest", f)
		}
	}
	for _, f := range []int{1, 2} {
		body, head := strings.Split(rows(d, 0, f), "\n"), strings.Split(rows(d, 1, f), "\n")
		was := [2][]string{strings.Split(rest[0], "\n"), strings.Split(rest[1], "\n")}
		if !slices.Equal(head[2:5], was[1][1:4]) {
			t.Errorf("frame %d: the head changed\n%s", f, strings.Join(head, "\n"))
		}
		if body[7] != was[0][7] || body[4] != "........" || body[5] != was[0][4] {
			t.Errorf("frame %d: the body is\n%s", f, strings.Join(body, "\n"))
		}
	}
}

// Frames that share a cel: the ones that aren't named keep their look, and
// those that go together keep sharing.
func TestShiftLayerSharedCels(t *testing.T) {
	for _, tt := range []struct {
		name, frames string
		links        []int // of the frames afterwards
		moved        []int
	}{
		{"root and one user", "0-1", []int{-1, -1, -1, -1}, []int{0, 1}},
		{"users only", "1-2", []int{-1, -1, -1, 0}, []int{1, 2}},
		{"all", "all", []int{-1, 0, 0, 0}, []int{0, 1, 2, 3}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := figureDoc(t, 4)
			rest := rows(d, 0, 0)
			ctx := NewCtx(d, 0, 0)
			runLines(t, ctx, "cel link body all 0", "frame shift-layer body 1,0 --frames "+tt.frames)
			for f := range d.Frames {
				want := rest
				if slices.Contains(tt.moved, f) {
					var b strings.Builder
					for r := range strings.SplitSeq(strings.TrimSpace(rest), "\n") {
						b.WriteString("." + r[:len(r)-1] + "\n")
					}
					want = b.String()
				}
				if got := rows(d, 0, f); got != want {
					t.Errorf("frame %d:\n%s\nwant\n%s", f, got, want)
				}
				if got := d.LinkOf(0, f); got != tt.links[f] {
					t.Errorf("frame %d links to %d, want %d", f, got, tt.links[f])
				}
			}
			if err := d.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A tween starts from the first frame each time, so that a second one with
// other numbers replaces it without a word, and warns of other art.
func TestTweenAgain(t *testing.T) {
	d := figureDoc(t, 3)
	ctx := NewCtx(d, 0, 0)
	runLines(t, ctx, "tween head 1,0", "tween head 0,2")
	if w := ctx.Warnings(); len(w) != 0 {
		t.Errorf("warnings %q", w)
	}
	again := figureDoc(t, 3)
	runLines(t, NewCtx(again, 0, 0), "tween head 0,2")
	for f := range d.Frames {
		if rows(d, 1, f) != rows(again, 1, f) {
			t.Errorf("frame %d depends on the tween before", f)
		}
	}
	runLines(t, ctx, "px 3,2 green --layer head --frame 2", "tween head 0,2")
	if w := ctx.Warnings(); len(w) != 1 || !strings.Contains(w[0], `what layer "head" had in frame 2 is replaced`) {
		t.Errorf("warnings %q", w)
	}
}

func TestAnimWarnings(t *testing.T) {
	for line, want := range map[string]string{
		"anim bob head --by 0,-2":                   "4 pixels fell off the canvas in frame 2",
		"anim bob empty":                            `layer "empty" is empty in frames 1, 2`,
		"anim breathe empty":                        `layer "empty" is empty in frames 1, 2`,
		"anim blink lid 3,2 --frames all":           "the eyes are closed in every frame",
		"anim blink lid 7,2 --layer head":           "1 pixel fell off the canvas in frame 3",
		"layer import gem.png ref --reference":      "",
		"layer import roll.gif r --frames --at 0,0": "the image has 3 frames and the document 4, so the layer is empty from frame 3 on",
	} {
		ctx := NewCtx(figureDoc(t, 4), 0, 0)
		runLines(t, ctx, "layer add empty", "part add lid rr", line)
		if w := strings.Join(ctx.Warnings(), "\n"); !strings.Contains(w, want) || want == "" && w != "" {
			t.Errorf("%s: warnings %q, want %q", line, w, want)
		}
	}
}

// The anchors move like the pixels under them, in the frames that move, and a
// call without --move-markers warns of those it leaves behind.
func TestAnimMarkers(t *testing.T) {
	at := func(d *doc.Doc, name string) (out []doc.Point) {
		for f := range d.Frames {
			out = append(out, anchorIn(d, name, f))
		}
		return out
	}
	for _, tt := range []struct {
		lines []string
		eye   []doc.Point // at 3,2 on the head
		foot  []doc.Point // at 1,7 on the body
		warn  string
	}{
		{[]string{"anim bob head"}, []doc.Point{{X: 3, Y: 2}, {X: 3, Y: 2}, {X: 3, Y: 2}, {X: 3, Y: 2}}, nil,
			"anchor eye stays in place in frames 1, 2 while the drawing under it moves; to take all anchors along, undo and run this again with --move-markers"},
		{[]string{"anim bob head --move-markers"}, []doc.Point{{X: 3, Y: 2}, {X: 3, Y: 1}, {X: 3, Y: 1}, {X: 3, Y: 2}},
			[]doc.Point{{X: 1, Y: 7}, {X: 1, Y: 6}, {X: 1, Y: 6}, {X: 1, Y: 7}}, ""},
		{[]string{"anim breathe body head"}, nil, nil, "anchor eye stays in place in frames 1, 2"},
		{[]string{"anim breathe body head --move-markers"}, []doc.Point{{X: 3, Y: 2}, {X: 3, Y: 3}, {X: 3, Y: 3}, {X: 3, Y: 2}},
			[]doc.Point{{X: 1, Y: 7}, {X: 1, Y: 7}, {X: 1, Y: 7}, {X: 1, Y: 7}}, ""},
		// The second call moves the rest of the figure.
		{[]string{"anim bob head --by 0,1 --move-markers", "anim bob body --by 0,1"}, nil, nil, "4 pixels fell off"},
		{[]string{"frame shift-layer head 1,0 --frames 2"}, nil, nil, "anchor eye stays in place in frame 2 "},
		{[]string{"frame shift-layer head 1,0 --frames 2 --move-markers", "frame shift-layer body 1,0 --frames 2"},
			[]doc.Point{{X: 3, Y: 2}, {X: 3, Y: 2}, {X: 4, Y: 2}, {X: 3, Y: 2}}, nil, ""},
		// A place of its own in a frame is left to whoever set it.
		{[]string{"anchor set eye 4,3 --frame 1", "anim bob head"}, nil, nil, "anchor eye stays in place in frame 2 "},
		// What scrolls behind the figure has none of its anchors.
		{[]string{"layer add bg --below body", "rect 0,0 8,8 green --layer bg --frame 1", "frame shift-layer bg 0,0 --frames 1", "frame shift-layer bg 0,-1 --frames 1"},
			nil, nil, "8 pixels fell off"},
		{[]string{"anchor set eye 3,3 --frame 1", "tween body 0,-1 --move-markers"}, nil, nil, "the places that eye had in frame 1 are replaced by those of frame 0, moved"},
		{[]string{"tween head 2,0"}, nil, nil, "anchor eye stays in place in frames 1, 2, 3"},
		{[]string{"tween head 2,0 --move-markers", "tween head 0,3 --move-markers"},
			[]doc.Point{{X: 3, Y: 2}, {X: 3, Y: 3}, {X: 3, Y: 4}, {X: 3, Y: 5}}, nil, ""},
	} {
		d := figureDoc(t, 4)
		foot := "7"
		if strings.Contains(tt.lines[0], "--by 0,1") {
			foot = "6"
		}
		if strings.Contains(strings.Join(tt.lines, " "), "tween head") { // 0,3 would take the foot off the canvas
			runLines(t, NewCtx(d, 0, 0), "anchor set eye 3,2")
		} else {
			runLines(t, NewCtx(d, 0, 0), "anchor set eye 3,2", "anchor set foot 1,"+foot)
		}
		ctx := NewCtx(d, 0, 0)
		runLines(t, ctx, tt.lines...)
		if w := strings.Join(ctx.Warnings(), "\n"); !strings.HasPrefix(w, tt.warn) || strings.Contains(w, "\n") || tt.warn == "" && w != "" {
			t.Errorf("%q: warnings %q, want %q", tt.lines, w, tt.warn)
		}
		if got := at(d, "eye"); tt.eye != nil && !slices.Equal(got, tt.eye) {
			t.Errorf("%q: the eye is at %v, want %v", tt.lines, got, tt.eye)
		}
		if tt.foot != nil {
			if got := at(d, "foot"); !slices.Equal(got, tt.foot) {
				t.Errorf("%q: the foot is at %v, want %v", tt.lines, got, tt.foot)
			}
		}
		if err := d.Validate(); err != nil {
			t.Fatal(err)
		}
	}
}

// --split-row chooses the row that goes, also on a figure that is too small for the
// rule, and everything above it sinks.
func TestBreatheRow(t *testing.T) {
	d := figureDoc(t, 2)
	was := strings.Split(rows(d, 0, 0), "\n")
	runLines(t, NewCtx(d, 0, 0), "anim breathe body --split-row 7")
	if got := strings.Split(rows(d, 0, 1), "\n"); got[4] != "........" || !slices.Equal(got[5:8], was[4:7]) {
		t.Errorf("row 7 goes:\n%s", strings.Join(got, "\n"))
	}
	d = figureDoc(t, 2)
	runLines(t, NewCtx(d, 0, 0), "anim breathe head --split-row 2")
	if got := strings.Split(rows(d, 1, 1), "\n"); got[1] != "........" || got[2] != "..rrrr.." || got[3] != "..rrrr.." {
		t.Errorf("row 2 of the head goes:\n%s", strings.Join(got, "\n"))
	}
}

// A blink follows an anchor that is elsewhere in each frame.
func TestBlinkReadsAnchorsPerFrame(t *testing.T) {
	d := figureDoc(t, 3)
	runLines(t, NewCtx(d, 0, 0), "part add lid gg", "anchor set eye 3,2", "anchor set eye 4,6 --frame 2",
		"anim blink lid @eye --frames 1-2 --layer head")
	green, _ := d.Palette.ByKey("g")
	for f, at := range map[int]doc.Point{1: {X: 3, Y: 2}, 2: {X: 4, Y: 6}} {
		if d.Pixel(1, f, at.X, at.Y) != green || d.Pixel(1, f, at.X+1, at.Y) != green {
			t.Errorf("frame %d:\n%s", f, rows(d, 1, f))
		}
	}
	if d.Pixel(1, 2, 3, 2) == green || d.Pixel(1, 0, 3, 2) == green {
		t.Error("an eye is closed where the anchor isn't")
	}
}

// Every frame of a tag, and not only its first.
func TestFramesOfATag(t *testing.T) {
	d := fixture(t, "anim")
	if got, err := celFrames(d, "frames", "tag:walk"); err != nil || !slices.Equal(got, []int{2, 3}) {
		t.Errorf("tag:walk is %v, %v", got, err)
	}
}
