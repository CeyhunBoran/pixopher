package ops

import (
	"maps"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// The frame group (docs/cli.md#layers-and-frames-done): like layer
// ops, `use` and `duration` change the header only, and `add`, `rm` and
// `mv` renumber the cels through restackFrames.

func init() {
	for _, op := range []Op{frameAddOp{}, frameRmOp{}, frameMvOp{}, frameUseOp{}, frameDurationOp{}} {
		Default.Register(op)
	}
}

// RestacksFrames reports whether a logged line adds, removes or moves frames,
// which renumbers the cels' frame indices.
func RestacksFrames(line string) bool {
	for _, p := range []string{"frame add", "frame rm", "frame mv"} {
		if line == p || strings.HasPrefix(line, p+" ") {
			return true
		}
	}
	return false
}

// MaxDurationMS is the longest frame duration.
const MaxDurationMS = 60000

var frameArgSpec = ArgSpec{Name: "frame", Kind: KindString, Required: true, Help: "frame index, or tag:<name> for the first frame of a tag"}

func frameSpec(name, summary string, examples []string, more ...ArgSpec) Spec {
	return Spec{
		Name: "frame " + name, Group: "frames", Mutates: true, Summary: summary,
		Args: append([]ArgSpec{frameArgSpec}, more...), Examples: examples,
	}
}

type frameAddOp struct{}

func (frameAddOp) Spec() Spec {
	return Spec{
		Name: "frame add", Group: "frames", Mutates: true,
		Summary: "Add an empty frame at the end, or after another frame; it keeps showing the references",
		Args: []ArgSpec{
			{Name: "after", Kind: KindString, Flag: true, Help: "put the frame after this frame (default: the last one)"},
			{Name: "dup", Kind: KindBool, Flag: true, Help: "start from a copy of the frame it follows: its pixels, duration and anchors"},
		},
		Examples: []string{"frame add", "frame add --after 1 --dup"},
	}
}

func (frameAddOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	n := len(d.Frames)
	after := n - 1
	if a.Has("after") {
		var err error
		if after, err = frameArg(d, "after", a.String("after")); err != nil {
			return err
		}
	}
	at := after + 1
	nf := doc.Frame{DurationMS: doc.DefaultDurationMS}
	from := -1
	if a.Bool("dup") {
		from = after
		nf.DurationMS = d.Frames[after].DurationMS
		nf.Anchors = maps.Clone(d.Frames[after].Anchors)
	}
	fr := frameRestack{keep: make([]int, n), fall: -1}
	for i := range n {
		if i == at {
			fr.frames, fr.src = append(fr.frames, nf), append(fr.src, from)
		}
		fr.frames, fr.src = append(fr.frames, d.Frames[i]), append(fr.src, i)
		fr.keep[i] = len(fr.frames) - 1
	}
	if at == n {
		fr.frames, fr.src = append(fr.frames, nf), append(fr.src, from)
	}
	if err := ctx.restackFrames(fr); err != nil {
		return err
	}
	ctx.showReferences(at, after)
	return nil
}

// showReferences makes the new frame at show the references that the frame
// after shows: they are there to draw every frame over.
func (c *Ctx) showReferences(at, after int) {
	d := c.Doc
	drawn := func(l, f int) bool { return trimmed(d, d.Pixels(l, f)) != nil }
	for l, layer := range d.Layers {
		// A restack may leave a cel that is there and has nothing in it.
		if !layer.Reference || drawn(l, at) || !drawn(l, after) {
			continue
		}
		to := after
		if from := d.LinkOf(l, after); from >= 0 {
			to = from
		}
		c.SetLink(l, at, to)
	}
}

type frameRmOp struct{}

func (frameRmOp) Spec() Spec {
	return frameSpec("rm", "Remove a frame with its pixels", []string{"frame rm 2"})
}

func (frameRmOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	r, err := frameArg(d, "frame", a.String("frame"))
	if err != nil {
		return err
	}
	if len(d.Frames) == 1 {
		return errs.New(errs.InUse, "frame 0 is the only frame").
			WithHint("a document needs at least one frame; add another one first").WithArg("frame")
	}
	for l, layer := range d.Layers {
		if layer.Locked && !layer.Reference && d.Pixels(l, r) != nil {
			return errs.New(errs.LayerLocked, "layer %q is locked and has pixels in frame %d", layer.Name, r).
				WithHint("unlock the layer first; removing the frame would delete them").WithArg("frame")
		}
	}
	n := len(d.Frames)
	fr := frameRestack{keep: make([]int, n), fall: max(r-1, 0)}
	for j := range n {
		if j == r {
			fr.keep[j] = -1
			continue
		}
		fr.frames, fr.src = append(fr.frames, d.Frames[j]), append(fr.src, j)
		fr.keep[j] = len(fr.frames) - 1
	}
	return ctx.restackFrames(fr)
}

type frameMvOp struct{}

func (frameMvOp) Spec() Spec {
	return frameSpec("mv", "Move a frame to another position", []string{"frame mv 3 0"},
		ArgSpec{Name: "to", Kind: KindString, Required: true, Help: "the new index"})
}

func (frameMvOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	from, err := frameArg(d, "frame", a.String("frame"))
	if err != nil {
		return err
	}
	to, err := frameArg(d, "to", a.String("to"))
	if err != nil {
		return err
	}
	if from == to {
		return nil
	}
	n := len(d.Frames)
	order := make([]int, 0, n)
	for j := range n {
		if j != from {
			order = append(order, j)
		}
	}
	order = append(order[:to], append([]int{from}, order[to:]...)...)
	fr := frameRestack{keep: make([]int, n), fall: -1}
	for ni, old := range order {
		fr.frames, fr.src = append(fr.frames, d.Frames[old]), append(fr.src, old)
		fr.keep[old] = ni
	}
	return ctx.restackFrames(fr)
}

type frameUseOp struct{}

func (frameUseOp) Spec() Spec {
	return frameSpec("use", "Make a frame the one that commands draw on and read", []string{"frame use 1"})
}

func (frameUseOp) Apply(ctx *Ctx, a Args) error {
	f, err := frameArg(ctx.Doc, "frame", a.String("frame"))
	if err != nil {
		return err
	}
	ctx.Doc.SetActiveFrame(f)
	ctx.Frame = f
	return nil
}

type frameDurationOp struct{}

func (frameDurationOp) Spec() Spec {
	return frameSpec("duration", "Set how long a frame shows, in milliseconds", []string{"frame duration 0 120"},
		ArgSpec{Name: "ms", Kind: KindInt, Required: true, Help: "1..60000"})
}

func (frameDurationOp) Apply(ctx *Ctx, a Args) error {
	f, err := frameArg(ctx.Doc, "frame", a.String("frame"))
	if err != nil {
		return err
	}
	ms := a.Int("ms")
	if ms < 1 || ms > MaxDurationMS {
		return errs.New(errs.Usage, "duration %d ms is outside 1..%d", ms, MaxDurationMS).WithArg("ms")
	}
	ctx.Doc.Frames[f].DurationMS = ms
	return nil
}
