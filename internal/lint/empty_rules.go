package lint

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// hasPixels reports whether the (layer, frame) cel draws anything. A linked
// cel counts as its source's pixels (doc.Pixels follows the link), which is
// why usage() cannot be reused here: it skips linked cels to avoid counting
// a color twice.
func hasPixels(d *doc.Doc, layer, frame int) bool {
	for _, p := range d.Pixels(layer, frame) {
		if p != doc.Transparent {
			return true
		}
	}
	return false
}

// anyPixels reports whether anything is drawn anywhere in the document,
// reference layers aside.
func anyPixels(d *doc.Doc) bool {
	for l, layer := range d.Layers {
		for f := range d.Frames {
			if !layer.Reference && hasPixels(d, l, f) {
				return true
			}
		}
	}
	return false
}

// Empty reports whether nothing is drawn in the document, reference layers
// aside. No finding says so, because a new document stays quiet.
func Empty(d *doc.Doc) bool { return !anyPixels(d) }

// emptyLayer: a layer with no pixels in any frame. It is one finding that
// lists the layers, like unused-color. A document with nothing drawn
// at all gets none, so a fresh document stays quiet.
func emptyLayer(in *Input) []Finding {
	d := in.Doc
	if !anyPixels(d) {
		return nil
	}
	var names []string
outer:
	for l, layer := range d.Layers {
		for f := range d.Frames {
			if hasPixels(d, l, f) {
				continue outer
			}
		}
		names = append(names, layer.Name)
	}
	if len(names) == 0 {
		return nil
	}
	list := strings.Join(names, ", ")
	if len(names) > unusedListed {
		list = strings.Join(names[:unusedListed], ", ") + fmt.Sprintf(", and %d more", len(names)-unusedListed)
	}
	count := fmt.Sprintf("%d layers have", len(names))
	hint := "remove them with `layer rm <name>`, or draw on them"
	if len(names) == 1 {
		count = "1 layer has"
		hint = fmt.Sprintf("remove it with `layer rm %s`, or draw on it", names[0])
	}
	return []Finding{{Message: fmt.Sprintf("%s no pixels in any frame: %s", count, list), Hint: hint}}
}

// emptyFrame: a frame where no layer but a reference has pixels, in an animation (a
// document with more than one frame) that has something drawn. One finding
// that lists the frames.
func emptyFrame(in *Input) []Finding {
	d := in.Doc
	if len(d.Frames) < 2 || !anyPixels(d) {
		return nil
	}
	var frames []string
	for f := range d.Frames {
		empty := true
		for l, layer := range d.Layers {
			if !layer.Reference && hasPixels(d, l, f) {
				empty = false
				break
			}
		}
		if empty {
			frames = append(frames, strconv.Itoa(f))
		}
	}
	if len(frames) == 0 {
		return nil
	}
	list := strings.Join(frames, ", ")
	if len(frames) > unusedListed {
		list = strings.Join(frames[:unusedListed], ", ") + fmt.Sprintf(", and %d more", len(frames)-unusedListed)
	}
	count := fmt.Sprintf("%d frames have", len(frames))
	hint := "draw on them, or remove them with `frame rm <n>`"
	if len(frames) == 1 {
		count = "1 frame has"
		hint = fmt.Sprintf("draw on it, or remove it with `frame rm %s`", frames[0])
	}
	return []Finding{{Message: fmt.Sprintf("%s no pixels: %s", count, list), Hint: hint}}
}

// bounds is the bounding box of what a frame shows, inclusive.
type bounds struct{ x0, y0, x1, y1 int }

// frameBounds returns the bounding box of the visible layers' pixels in a
// frame: the silhouette's extent. It uses the cels directly and not a
// blended composite, since coverage is all that matters, so lint needs no
// compositing code. ok is false for a frame that shows nothing.
func frameBounds(d *doc.Doc, frame int) (b bounds, ok bool) {
	for l, layer := range d.Layers {
		if !layer.Art() || layer.Opacity == 0 {
			continue
		}
		for i, p := range d.Pixels(l, frame) {
			if p == doc.Transparent {
				continue
			}
			x, y := i%d.W, i/d.W
			if !ok {
				b, ok = bounds{x, y, x, y}, true
				continue
			}
			b.x0, b.y0, b.x1, b.y1 = min(b.x0, x), min(b.y0, y), max(b.x1, x), max(b.y1, y)
		}
	}
	return b, ok
}

// frameJitter: the silhouette of one frame sits more than [lint]
// frame_jitter_px pixels away from where its two neighbors have it, while
// the neighbors line up with each other and the silhouette keeps its size.
// That is a frame that wobbles, not an animation that moves: a steady drift
// or a walk across the canvas is never flagged (the same "differs from both
// neighbors" idea as jaggy-line), and neither is a pose that changes the
// silhouette's extent, since a swinging arm moves the box without moving the
// character.
//
// Position is the center of the bounding box of the visible layers, in half
// pixels; the two axes are judged on their own. The first and last frames
// have only one neighbor, so they are never flagged. It is one finding per
// frame, and the rule is about the whole document, so it runs once.
func frameJitter(in *Input) []Finding {
	d := in.Doc
	tol := orDefault(d.Lint.FrameJitterPx, DefaultFrameJitterPx)
	if len(d.Frames) < 3 {
		return nil
	}
	bs := make([]bounds, len(d.Frames))
	have := make([]bool, len(d.Frames))
	for f := range d.Frames {
		bs[f], have[f] = frameBounds(d, f)
	}
	var out []Finding
	for f := 1; f < len(d.Frames)-1; f++ {
		if !have[f-1] || !have[f] || !have[f+1] {
			continue
		}
		a, b, c := bs[f-1], bs[f], bs[f+1]
		var parts []string
		// off returns the doubled shift of b from a when b is off on this
		// axis: a and c agree, and b has the same size but sits elsewhere.
		off := func(a0, a1, b0, b1, c0, c1 int) (shift2 int, flagged bool) {
			ca, cb, cc := a0+a1, b0+b1, c0+c1 // doubled centers
			sa, sb, sc := a1-a0, b1-b0, c1-c0
			if abs(cc-ca) > 2*tol || abs(sb-sa) > tol || abs(sb-sc) > tol {
				return 0, false
			}
			din, dout := cb-ca, cc-cb
			if abs(din) <= 2*tol || abs(dout) <= 2*tol {
				return 0, false
			}
			return din, true
		}
		if s, ok := off(a.x0, a.x1, b.x0, b.x1, c.x0, c.x1); ok {
			parts = append(parts, halfPixels(abs(s))+" px "+pick(s > 0, "right", "left"))
		}
		if s, ok := off(a.y0, a.y1, b.y0, b.y1, c.y0, c.y1); ok {
			parts = append(parts, halfPixels(abs(s))+" px "+pick(s > 0, "down", "up"))
		}
		if len(parts) == 0 {
			continue
		}
		out = append(out, Finding{
			Message: fmt.Sprintf("frame %d: the silhouette sits %s of frames %d and %d, which line up", f, strings.Join(parts, " and "), f-1, f+1),
			Hint: fmt.Sprintf("redraw frame %d in place, or if the move is deliberate raise the limit (now %d) with `lint config set frame_jitter_px <n>`, or `lint config disable frame-jitter`",
				f, tol),
		})
	}
	return out
}

// halfPixels prints a doubled length as pixels: 6 is "3", 5 is "2.5".
func halfPixels(n2 int) string {
	if n2%2 == 0 {
		return strconv.Itoa(n2 / 2)
	}
	return strconv.Itoa(n2/2) + ".5"
}

func pick(c bool, a, b string) string {
	if c {
		return a
	}
	return b
}
