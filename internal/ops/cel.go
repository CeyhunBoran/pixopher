package ops

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// Linked cels (docs/file-format.md#cels-and-grids): a cel that shares
// the pixels of the same layer's cel in another frame, for layers that
// don't change across an animation.

func init() {
	Default.Register(celLinkOp{})
	Default.Register(celUnlinkOp{})
}

var celFramesArg = ArgSpec{Name: "frames", Kind: KindString, Required: true, Help: "a frame, a range <from>-<to>, tag:<name> for all frames of a tag, or all"}

// celFrames resolves a frames argument: a frame, a range <from>-<to>, every
// frame of tag:<name>, or "all", in ascending order.
func celFrames(d *doc.Doc, arg, v string) ([]int, error) {
	if v == "all" {
		out := make([]int, len(d.Frames))
		for i := range out {
			out[i] = i
		}
		return out, nil
	}
	for _, t := range d.Tags {
		if v == "tag:"+t.Name {
			v = fmt.Sprintf("%d-%d", t.From, t.To)
			break
		}
	}
	if from, to, ok := strings.Cut(v, "-"); ok && isIndex(from) && isIndex(to) {
		a, _ := strconv.Atoi(from)
		b, _ := strconv.Atoi(to)
		if a > b {
			return nil, errs.New(errs.Usage, "range %q has from after to", v).WithArg(arg)
		}
		if b >= len(d.Frames) {
			return nil, errs.New(errs.UnknownFrame, "there is no frame %d", b).
				WithHint("frames are 0..%d", len(d.Frames)-1).WithArg(arg)
		}
		out := make([]int, 0, b-a+1)
		for f := a; f <= b; f++ {
			out = append(out, f)
		}
		return out, nil
	}
	f, err := frameArg(d, arg, v)
	if err != nil {
		return nil, err
	}
	return []int{f}, nil
}

type celLinkOp struct{}

func (celLinkOp) Spec() Spec {
	return Spec{
		Name: "cel link", Group: "cels", Mutates: true,
		Summary: "Make a layer's cels in some frames share the pixels of one frame",
		Args: []ArgSpec{
			layerArgSpec, celFramesArg,
			{Name: "from", Kind: KindString, Required: true, Help: "the frame whose pixels they share"},
		},
		Examples: []string{"cel link bg 1-3 0", "cel link bg all 0"},
	}
}

func (celLinkOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	l, err := layerArg(d, "layer", a.String("layer"))
	if err != nil {
		return err
	}
	src, err := frameArg(d, "from", a.String("from"))
	if err != nil {
		return err
	}
	if o := d.LinkOf(l, src); o >= 0 {
		src = o // a link points at the cel that holds the pixels
	}
	frames, err := celFrames(d, "frames", a.String("frames"))
	if err != nil {
		return err
	}
	if c := d.Cels[doc.CelKey{Layer: l, Frame: src}]; c == nil || c.Empty() {
		return errs.New(errs.Usage, "layer %q has no pixels in frame %d to share", d.Layers[l].Name, src).
			WithHint("draw on it first").WithArg("from")
	}
	if d.Layers[l].Locked {
		return errs.New(errs.LayerLocked, "layer %q is locked", d.Layers[l].Name).
			WithHint("unlock the layer first; linking replaces its pixels in those frames").WithArg("layer")
	}
	targets := map[int]bool{}
	for _, f := range frames {
		if f != src {
			targets[f] = true
		}
	}
	// A frame whose pixels other frames show can't take on a link unless
	// those frames are linked now too.
	for f := range targets {
		for u := range d.Frames {
			if d.LinkOf(l, u) == f && !targets[u] && u != src {
				return errs.New(errs.InUse, "frame %d holds the pixels that frame %d shows", f, u).
					WithHint("link frame %d too, or unlink it first", u).WithArg("frames")
			}
		}
	}
	for _, f := range slices.Sorted(maps.Keys(targets)) {
		if d.LinkOf(l, f) == src {
			continue
		}
		if pix := slices.Clone(d.Pixels(l, f)); d.LinkOf(l, f) < 0 && pix != nil {
			for p, v := range pix {
				if v != doc.Transparent {
					ctx.SetAt(l, f, p%d.W, p/d.W, doc.Transparent)
				}
			}
		}
		ctx.SetLink(l, f, src)
	}
	return nil
}

type celUnlinkOp struct{}

func (celUnlinkOp) Spec() Spec {
	return Spec{
		Name: "cel unlink", Group: "cels", Mutates: true,
		Summary:  "Give linked cels pixels of their own, so drawing on one leaves the others alone",
		Args:     []ArgSpec{layerArgSpec, celFramesArg},
		Examples: []string{"cel unlink bg 2", "cel unlink bg all"},
	}
}

func (celUnlinkOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	l, err := layerArg(d, "layer", a.String("layer"))
	if err != nil {
		return err
	}
	frames, err := celFrames(d, "frames", a.String("frames"))
	if err != nil {
		return err
	}
	for _, f := range frames {
		if d.LinkOf(l, f) < 0 {
			continue
		}
		ctx.unlinkCel(l, f)
	}
	return nil
}
