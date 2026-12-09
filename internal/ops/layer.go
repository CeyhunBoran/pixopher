package ops

import (
	"fmt"
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// The layer group (docs/cli.md#layers-and-frames-m4, D104). Layers are
// stacked bottom first. Property ops (use, hide, show, lock, unlock,
// opacity, blend, rename) change the header only. Ops that change the order
// or the number of layers (add, rm, mv, dup) renumber the cels, which
// restack does through pixel deltas, so undo needs nothing new.

func init() {
	for _, op := range []Op{
		layerAddOp{}, layerRmOp{}, layerRenameOp{}, layerMvOp{}, layerDupOp{},
		layerUseOp{},
		layerFlagOp{name: "hide", summary: "Hide a layer from the composite; its pixels stay", set: func(l *doc.Layer) { l.Visible = false }},
		layerFlagOp{name: "show", summary: "Show a hidden layer again", set: func(l *doc.Layer) { l.Visible = true }},
		layerFlagOp{name: "lock", summary: "Lock a layer: drawing on it fails with layer_locked", set: func(l *doc.Layer) { l.Locked = true }},
		layerFlagOp{name: "unlock", summary: "Unlock a layer", set: func(l *doc.Layer) { l.Locked = false }},
		layerOpacityOp{}, layerBlendOp{},
	} {
		Default.Register(op)
	}
}

// Blend modes a layer can have (docs/cli.md). Only normal is drawn so far;
// the rest are stored (D104).
var blendModes = []string{doc.DefaultBlend, "multiply", "add", "screen"}

var layerArgSpec = ArgSpec{Name: "layer", Kind: KindString, Required: true, Help: "layer name or index"}

// layerSpec returns the spec of a layer op with the layer as its first
// argument, followed by more.
func layerSpec(name, summary string, examples []string, more ...ArgSpec) Spec {
	return Spec{
		Name: "layer " + name, Group: "layers", Mutates: true, Summary: summary,
		Args: append([]ArgSpec{layerArgSpec}, more...), Examples: examples,
	}
}

// layerFree fails with already_exists when a layer other than self has the
// name. Pass -1 as self for a new layer.
func layerFree(d *doc.Doc, arg, name string, self int) error {
	if i := d.LayerIndex(name); i >= 0 && i != self {
		return errs.New(errs.AlreadyExists, "layer %q already exists", name).
			WithHint("pick another name").WithArg(arg)
	}
	return nil
}

// ---- add

type layerAddOp struct{}

func (layerAddOp) Spec() Spec {
	return Spec{
		Name: "layer add", Group: "layers", Mutates: true,
		Summary: "Add an empty layer on top, or next to another one",
		Args: []ArgSpec{
			{Name: "name", Kind: KindString, Required: true, Help: "new layer name"},
			{Name: "below", Kind: KindString, Flag: true, Help: "put the layer just below this layer"},
			{Name: "above", Kind: KindString, Flag: true, Help: "put the layer just above this layer"},
		},
		Examples: []string{"layer add shine", "layer add shadow --below body"},
	}
}

func (layerAddOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	name := a.String("name")
	if err := nameArg("name", name); err != nil {
		return err
	}
	if err := layerFree(d, "name", name, -1); err != nil {
		return err
	}
	if a.Has("below") && a.Has("above") {
		return errs.New(errs.Usage, "--below and --above can't be used together").WithArg("above")
	}
	at := len(d.Layers) // the new layer's index
	if a.Has("below") {
		i, err := layerArg(d, "below", a.String("below"))
		if err != nil {
			return err
		}
		at = i
	}
	if a.Has("above") {
		i, err := layerArg(d, "above", a.String("above"))
		if err != nil {
			return err
		}
		at = i + 1
	}
	return ctx.restack(insertAt(d, at, doc.NewLayer(name), -1))
}

// insertAt is the restack that puts layer l at index at, with the cels of
// layer from (or nothing for -1).
func insertAt(d *doc.Doc, at int, l doc.Layer, from int) restack {
	n := len(d.Layers)
	rs := restack{keep: make([]int, n), fall: -1}
	for i := range n {
		if i == at {
			rs.layers, rs.src = append(rs.layers, l), append(rs.src, from)
		}
		rs.layers, rs.src = append(rs.layers, d.Layers[i]), append(rs.src, i)
		rs.keep[i] = len(rs.layers) - 1
	}
	if at == n {
		rs.layers, rs.src = append(rs.layers, l), append(rs.src, from)
	}
	return rs
}

// ---- rm

type layerRmOp struct{}

func (layerRmOp) Spec() Spec {
	return layerSpec("rm", "Remove a layer with its pixels",
		[]string{"layer rm shine"})
}

func (layerRmOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	i, err := layerArg(d, "layer", a.String("layer"))
	if err != nil {
		return err
	}
	if len(d.Layers) == 1 {
		return errs.New(errs.InUse, "layer %q is the only layer", d.Layers[i].Name).
			WithHint("a document needs at least one layer; add another one first").WithArg("layer")
	}
	if d.Layers[i].Locked {
		return errs.New(errs.LayerLocked, "layer %q is locked", d.Layers[i].Name).
			WithHint("unlock the layer first; removing it would delete its pixels").WithArg("layer")
	}
	n := len(d.Layers)
	rs := restack{keep: make([]int, n), fall: max(i-1, 0)}
	for j := range n {
		if j == i {
			rs.keep[j] = -1
			continue
		}
		rs.layers, rs.src = append(rs.layers, d.Layers[j]), append(rs.src, j)
		rs.keep[j] = len(rs.layers) - 1
	}
	return ctx.restack(rs)
}

// ---- rename

type layerRenameOp struct{}

func (layerRenameOp) Spec() Spec {
	return layerSpec("rename", "Rename a layer",
		[]string{"layer rename main body"},
		ArgSpec{Name: "to", Kind: KindString, Required: true, Help: "the new name"})
}

func (layerRenameOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	i, err := layerArg(d, "layer", a.String("layer"))
	if err != nil {
		return err
	}
	to := a.String("to")
	if err := nameArg("to", to); err != nil {
		return err
	}
	if err := layerFree(d, "to", to, i); err != nil {
		return err
	}
	active := d.ActiveLayer()
	d.Layers[i].Name = to
	d.SetActiveLayer(active) // the stored name follows the rename
	return nil
}

// ---- mv

type layerMvOp struct{}

func (layerMvOp) Spec() Spec {
	return layerSpec("mv", "Move a layer to a stacking index (0 is the bottom)",
		[]string{"layer mv shine 2"},
		ArgSpec{Name: "index", Kind: KindInt, Required: true, Help: "the new index, 0 for the bottom"})
}

func (layerMvOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	i, err := layerArg(d, "layer", a.String("layer"))
	if err != nil {
		return err
	}
	to := a.Int("index")
	if to < 0 || to >= len(d.Layers) {
		return errs.New(errs.OutOfBounds, "index %d is not a layer position", to).
			WithHint("indices are 0..%d, bottom first", len(d.Layers)-1).WithArg("index")
	}
	if to == i {
		return nil
	}
	n := len(d.Layers)
	order := make([]int, 0, n) // old index of the layer at each new index
	for j := range n {
		if j != i {
			order = append(order, j)
		}
	}
	order = slices.Insert(order, to, i)
	rs := restack{keep: make([]int, n), fall: -1}
	for ni, old := range order {
		rs.layers, rs.src = append(rs.layers, d.Layers[old]), append(rs.src, old)
		rs.keep[old] = ni
	}
	return ctx.restack(rs)
}

// ---- dup

type layerDupOp struct{}

func (layerDupOp) Spec() Spec {
	return layerSpec("dup", "Copy a layer, with its pixels and settings, just above it",
		[]string{"layer dup body", "layer dup body body_alt"},
		ArgSpec{Name: "name", Kind: KindString, Help: "name of the copy (default: <layer>_copy)"})
}

func (layerDupOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	i, err := layerArg(d, "layer", a.String("layer"))
	if err != nil {
		return err
	}
	name := a.String("name")
	if a.Has("name") {
		if err := nameArg("name", name); err != nil {
			return err
		}
		if err := layerFree(d, "name", name, -1); err != nil {
			return err
		}
	} else if name = copyName(d, d.Layers[i].Name); name == "" {
		return errs.New(errs.Usage, "the name of the copy of %q would be too long", d.Layers[i].Name).
			WithHint("give the copy a name").WithArg("name")
	}
	cp := d.Layers[i]
	cp.Name = name
	return ctx.restack(insertAt(d, i+1, cp, i))
}

// copyName returns the first free name of the form <name>_copy, <name>_copy2,
// ..., or "" when none fits in a name.
func copyName(d *doc.Doc, name string) string {
	for n := 1; n < 1000; n++ {
		c := name + "_copy"
		if n > 1 {
			c = fmt.Sprintf("%s_copy%d", name, n)
		}
		if !doc.ValidName(c) {
			return ""
		}
		if d.LayerIndex(c) < 0 {
			return c
		}
	}
	return ""
}

// ---- use

type layerUseOp struct{}

func (layerUseOp) Spec() Spec {
	return layerSpec("use", "Make a layer the one that commands draw on and read",
		[]string{"layer use shine"})
}

func (layerUseOp) Apply(ctx *Ctx, a Args) error {
	i, err := layerArg(ctx.Doc, "layer", a.String("layer"))
	if err != nil {
		return err
	}
	ctx.Doc.SetActiveLayer(i)
	ctx.Layer = i
	return nil
}

// ---- hide, show, lock, unlock

// layerFlagOp is a layer op that sets one boolean property: hide, show,
// lock and unlock.
type layerFlagOp struct {
	name, summary string
	set           func(*doc.Layer)
}

func (o layerFlagOp) Spec() Spec {
	return layerSpec(o.name, o.summary, []string{"layer " + o.name + " shine"})
}

func (o layerFlagOp) Apply(ctx *Ctx, a Args) error {
	i, err := layerArg(ctx.Doc, "layer", a.String("layer"))
	if err != nil {
		return err
	}
	o.set(&ctx.Doc.Layers[i])
	return nil
}

// ---- opacity, blend

type layerOpacityOp struct{}

func (layerOpacityOp) Spec() Spec {
	return layerSpec("opacity", "Set a layer's opacity, 0 (invisible) to 255 (opaque)",
		[]string{"layer opacity shine 128"},
		ArgSpec{Name: "value", Kind: KindInt, Required: true, Help: "0..255"})
}

func (layerOpacityOp) Apply(ctx *Ctx, a Args) error {
	i, err := layerArg(ctx.Doc, "layer", a.String("layer"))
	if err != nil {
		return err
	}
	v := a.Int("value")
	if v < 0 || v > 255 {
		return errs.New(errs.Usage, "opacity %d is outside 0..255", v).WithArg("value")
	}
	ctx.Doc.Layers[i].Opacity = uint8(v)
	return nil
}

type layerBlendOp struct{}

func (layerBlendOp) Spec() Spec {
	return layerSpec("blend", "Set how a layer is combined with the ones below",
		[]string{"layer blend shadow multiply"},
		ArgSpec{Name: "mode", Kind: KindEnum, Required: true, Enum: blendModes, Help: "normal, multiply, add or screen"})
}

func (layerBlendOp) Apply(ctx *Ctx, a Args) error {
	i, err := layerArg(ctx.Doc, "layer", a.String("layer"))
	if err != nil {
		return err
	}
	ctx.Doc.Layers[i].Blend = a.String("mode")
	return nil
}

// ---- restack

// restack describes a new layer order. Layers[i] is the layer at new index
// i and src[i] the old index whose cels it gets: i when they stay, another
// index when they move or are copied, -1 for no cels. keep maps each old
// index to its new one, or -1 when the layer is gone, in which case fall is
// the new index that takes over as the target and the active layer.
type restack struct {
	layers []doc.Layer
	src    []int
	keep   []int
	fall   int
}

// restack gives ctx's document the layer order rs, moving cels by pixel
// writes so the step undoes like any other. The active layer and the
// target layer follow their layers (D104). A layer whose cels move or are
// removed can't have linked cels, since a link isn't in the undo record.
func (c *Ctx) restack(rs restack) error {
	d := c.Doc
	oldN, newN := len(d.Layers), len(rs.layers)

	// Old layers whose cels this restack reads, overwrites or drops.
	touched := make([]bool, oldN)
	for i, s := range rs.src {
		if s != i {
			if s >= 0 {
				touched[s] = true
			}
			if i < oldN {
				touched[i] = true
			}
		}
	}
	for j := newN; j < oldN; j++ {
		touched[j] = true
	}
	for k, cel := range d.Cels {
		if cel.Linked && k.Layer < oldN && touched[k.Layer] {
			return errs.New(errs.InUse, "layer %q has linked cels", d.Layers[k.Layer].Name).
				WithHint("layers with linked cels can't be moved, copied or removed yet")
		}
	}

	// Read every source before any write.
	type celKey = doc.CelKey
	old := map[celKey][]doc.Index{}
	for j, t := range touched {
		for f := range d.Frames {
			if t {
				old[celKey{Layer: j, Frame: f}] = slices.Clone(d.Pixels(j, f))
			}
		}
	}
	write := func(layer, frame int, want []doc.Index) {
		have := d.Pixels(layer, frame)
		for p := range d.W * d.H {
			var w, h doc.Index
			if want != nil {
				w = want[p]
			}
			if have != nil {
				h = have[p]
			}
			if w != h {
				c.SetAt(layer, frame, p%d.W, p/d.W, w)
			}
		}
	}
	for i, s := range rs.src {
		if s == i {
			continue
		}
		for f := range d.Frames {
			var want []doc.Index
			if s >= 0 {
				want = old[celKey{Layer: s, Frame: f}]
			}
			write(i, f, want)
		}
	}
	for j := newN; j < oldN; j++ {
		for f := range d.Frames {
			write(j, f, nil)
		}
	}

	active := d.ActiveLayer()
	d.Layers = rs.layers
	d.TrimCels() // the cels of dropped layers are empty now
	d.SetActiveLayer(rs.follow(active))
	c.Layer = rs.follow(c.Layer)
	return nil
}

// follow returns the new index of the layer that had index old.
func (rs restack) follow(old int) int {
	if n := rs.keep[old]; n >= 0 {
		return n
	}
	return rs.fall
}
