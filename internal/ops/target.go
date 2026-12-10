package ops

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// setSpec describes `@set`, the batch script directive that changes the
// target cel for the lines after it (docs/agent-workflow.md#batch-scripts).
// It is not in the registry: it is no command, and only scripts use it.
var setSpec = Spec{
	Name: "@set", Group: "script", Mutates: true,
	Summary: "Change the target layer and frame for the following lines",
	Args: []ArgSpec{
		{Name: "layer", Kind: KindString, Flag: true, Help: "layer name or index"},
		{Name: "frame", Kind: KindString, Flag: true, Help: "frame index, or tag:<name>"},
	},
}

// LayerArg and FrameArg are the flags the registry adds to every op whose
// spec has Mask, the ops that write pixels of the target cel: they choose
// the cel for this call only (D105). The layer is a name or an index, the
// frame an index or tag:<name>.
var (
	LayerArg = ArgSpec{Name: "layer", Kind: KindString, Flag: true, Help: "draw on this layer (name or index) for this call; default: the active layer"}
	FrameArg = ArgSpec{Name: "frame", Kind: KindString, Flag: true, Help: "draw on this frame (index or tag:<name>) for this call; default: the active frame"}
)

// retarget points ctx at the cel that c's --layer and --frame name, and
// returns what restores the target. It does nothing for a call without
// them.
func (c *Ctx) retarget(a Args) (restore func(), err error) {
	layer, frame := c.Layer, c.Frame
	if a.Has(LayerArg.Name) {
		if layer, err = layerArg(c.Doc, LayerArg.Name, a.String(LayerArg.Name)); err != nil {
			return nil, err
		}
	}
	if a.Has(FrameArg.Name) {
		if frame, err = frameArg(c.Doc, FrameArg.Name, a.String(FrameArg.Name)); err != nil {
			return nil, err
		}
	}
	oldLayer, oldFrame := c.Layer, c.Frame
	oldName := c.Doc.Layers[oldLayer].Name
	c.Layer, c.Frame = layer, frame
	// The old layer is found by name, as a call may add a layer below it
	// (outline --to-layer).
	return func() { c.Layer, c.Frame = max(c.Doc.LayerIndex(oldName), 0), oldFrame }, nil
}

type setOp struct{}

func (setOp) Spec() Spec { return setSpec }

// Apply moves ctx's target to the layer and frame in a, keeping the parts
// that a leaves out. It writes nothing.
func (setOp) Apply(ctx *Ctx, a Args) error {
	layer, frame := ctx.Layer, ctx.Frame
	if a.Has("layer") {
		var err error
		if layer, err = layerArg(ctx.Doc, "layer", a.String("layer")); err != nil {
			return err
		}
	}
	if a.Has("frame") {
		var err error
		if frame, err = frameArg(ctx.Doc, "frame", a.String("frame")); err != nil {
			return err
		}
	}
	ctx.Layer, ctx.Frame = layer, frame
	return nil
}

// frameArg finds the frame that v names: an index, or tag:<name> for the
// first frame of a tag (D105). Errors name arg.
func frameArg(d *doc.Doc, arg, v string) (int, error) {
	if validTag(v) {
		name := strings.TrimPrefix(v, "tag:")
		for _, t := range d.Tags {
			if t.Name == name {
				return t.From, nil
			}
		}
		return 0, unknownTag(d, arg, name)
	}
	if !isIndex(v) {
		return 0, errs.New(errs.Usage, "%s %q is not a frame index or tag:<name>", arg, v).WithArg(arg)
	}
	n, _ := strconv.Atoi(v)
	if n >= len(d.Frames) {
		return 0, errs.New(errs.UnknownFrame, "there is no frame %d", n).
			WithHint("frames are 0..%d", len(d.Frames)-1).WithArg(arg)
	}
	return n, nil
}

// ResolveLayer is the layer a --layer value names: a name or an index.
func ResolveLayer(d *doc.Doc, arg, v string) (int, error) { return layerArg(d, arg, v) }

// ResolveFrame is the frame a --frame value names: an index or tag:<name>.
func ResolveFrame(d *doc.Doc, arg, v string) (int, error) { return frameArg(d, arg, v) }

// unknownTag is the error for a tag that doesn't exist: unknown_frame, as
// a tag stands for a frame.
func unknownTag(d *doc.Doc, arg, name string) error {
	names := make([]string, len(d.Tags))
	for i, t := range d.Tags {
		names[i] = t.Name
	}
	e := errs.New(errs.UnknownFrame, "there is no tag %q", name).WithArg(arg)
	if len(names) == 0 {
		return e.WithHint("this document has no tags; add one with tag add")
	}
	return e.WithHint("tags: %s", strings.Join(names, ", "))
}

// layerArg finds the layer that v names: an index, or else a name. Errors
// name arg.
func layerArg(d *doc.Doc, arg, v string) (int, error) {
	if n, err := strconv.Atoi(v); err == nil {
		if n < 0 || n >= len(d.Layers) {
			return 0, errs.New(errs.UnknownLayer, "there is no layer %d", n).
				WithHint("layers are 0..%d", len(d.Layers)-1).WithArg(arg)
		}
		return n, nil
	}
	if i := d.LayerIndex(v); i >= 0 {
		return i, nil
	}
	names := make([]string, len(d.Layers))
	for i, l := range d.Layers {
		names[i] = l.Name
	}
	return 0, errs.New(errs.UnknownLayer, "there is no layer %q", v).
		WithHint("layers: %s", strings.Join(names, ", ")).WithArg(arg)
}

// ParseSet parses the `key=value` tokens after `@set` into a call. The keys
// are layer (a name or an index) and frame (an index or tag:<name>); at
// least one is needed and each at most once. Malformed tokens are usage
// errors. The call's Line is canonical: layer, then frame.
func ParseSet(tokens []string) (Call, error) {
	if len(tokens) == 0 {
		return Call{}, errs.New(errs.Usage, "@set needs layer=<name|index> or frame=<index>")
	}
	a := Args{}
	for _, t := range tokens {
		key, val, ok := strings.Cut(t, "=")
		switch {
		case !ok || key != "layer" && key != "frame":
			return Call{}, errs.New(errs.Usage, "@set takes layer=<name|index> and frame=<index>, not %q", t)
		case a.Has(key):
			return Call{}, errs.New(errs.Usage, "@set gives %s twice", key).WithArg(key)
		case key == "layer" && !isIndex(val) && !doc.ValidName(val):
			return Call{}, errs.New(errs.Usage, "layer=%q is not a layer name or index", val).WithArg(key)
		case key == "frame" && !isIndex(val) && !validTag(val):
			return Call{}, errs.New(errs.Usage, "frame=%q is not a frame index or tag:<name>", val).WithArg(key)
		}
		a[key] = val
	}
	return Call{Op: setOp{}, Args: a, Line: setLine(a)}, nil
}

// SetLine returns the @set line that targets the cel (layer, frame) of d,
// naming the layer.
func SetLine(d *doc.Doc, layer, frame int) string {
	return setLine(Args{"layer": d.Layers[layer].Name, "frame": strconv.Itoa(frame)})
}

func setLine(a Args) string {
	var b strings.Builder
	b.WriteString("@set")
	for _, k := range []string{"layer", "frame"} {
		if a.Has(k) {
			fmt.Fprintf(&b, " %s=%s", k, a.String(k))
		}
	}
	return b.String()
}

// IsSet reports whether c is an @set directive.
func IsSet(c Call) bool { _, ok := c.Op.(setOp); return ok }

// isIndex reports whether s is a non-negative decimal integer that fits an
// int.
func isIndex(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	_, err := strconv.Atoi(s)
	return err == nil
}

func validTag(s string) bool {
	tag, ok := strings.CutPrefix(s, "tag:")
	return ok && doc.ValidName(tag)
}
