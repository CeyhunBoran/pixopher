package ops

import (
	"fmt"
	"image"
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/render"
)

// The layer group (docs/cli.md#layers-and-frames-m4). Layers are
// stacked bottom first. Property ops (use, hide, show, lock, unlock,
// opacity, blend, rename) change the header only. Ops that change the order
// or the number of layers (add, rm, mv, dup) renumber the cels, which
// restack does through pixel deltas, so undo needs nothing new.

func init() {
	for _, op := range []Op{
		layerAddOp{}, layerRmOp{}, layerMergeOp{}, layerFlattenOp{}, layerRenameOp{}, layerMvOp{}, layerDupOp{},
		layerUseOp{},
		layerFlagOp{name: "hide", summary: "Hide a layer from the composite; its pixels stay", set: func(l *doc.Layer) { l.Visible = false }},
		layerFlagOp{name: "show", summary: "Show a hidden layer again", set: func(l *doc.Layer) { l.Visible = true }},
		layerFlagOp{name: "lock", summary: "Lock a layer: drawing on it fails with layer_locked", set: func(l *doc.Layer) { l.Locked = true }},
		layerFlagOp{name: "unlock", summary: "Unlock a layer", set: func(l *doc.Layer) { l.Locked = false }},
		layerOpacityOp{}, layerBlendOp{}, layerReferenceOp{},
	} {
		Default.Register(op)
	}
}

// Blend modes a layer can have (docs/cli.md).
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

var (
	belowArg = ArgSpec{Name: "below", Kind: KindString, Flag: true, Help: "put the layer just below this layer"}
	aboveArg = ArgSpec{Name: "above", Kind: KindString, Flag: true, Help: "put the layer just above this layer"}
)

func (layerAddOp) Spec() Spec {
	return Spec{
		Name: "layer add", Group: "layers", Mutates: true,
		Summary: "Add an empty layer on top, or next to another one",
		Args: []ArgSpec{
			{Name: "name", Kind: KindString, Required: true, Help: "new layer name"},
			belowArg, aboveArg,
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
	at, err := layerPlace(d, a, len(d.Layers))
	if err != nil {
		return err
	}
	return ctx.restack(insertAt(d, at, doc.NewLayer(name), -1))
}

// layerPlace is the index of a new layer: where --below or --above puts it,
// else def.
func layerPlace(d *doc.Doc, a Args, def int) (int, error) {
	if a.Has("below") && a.Has("above") {
		return 0, errs.New(errs.Usage, "--below and --above can't be used together").WithArg("above")
	}
	if a.Has("below") {
		return layerArg(d, "below", a.String("below"))
	}
	if a.Has("above") {
		i, err := layerArg(d, "above", a.String("above"))
		return i + 1, err
	}
	return def, nil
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
	return ctx.restack(removeLayer(d, i))
}

// removeLayer is the restack that drops layer i; the layer below it takes
// over as the target.
func removeLayer(d *doc.Doc, i int) restack {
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
	return rs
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
	if d.Meta.SoloLayer == d.Layers[i].Name {
		d.Meta.SoloLayer = to
	}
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

// ---- reference

type layerReferenceOp struct{}

func (layerReferenceOp) Spec() Spec {
	return layerSpec("reference", "Make a layer a reference to draw over, locked and left out of exports and lint, or a normal layer again",
		[]string{"layer reference sketch", "layer reference sketch off"},
		ArgSpec{Name: "state", Kind: KindEnum, Enum: []string{"on", "off"}, Default: "on", Help: "on, which also locks the layer, or off, which unlocks it"})
}

func (layerReferenceOp) Apply(ctx *Ctx, a Args) error {
	i, err := layerArg(ctx.Doc, "layer", a.String("layer"))
	if err != nil {
		return err
	}
	on := a.String("state") == "on"
	if l := &ctx.Doc.Layers[i]; l.Reference != on {
		l.Reference, l.Locked = on, on
	}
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
	v, err := opacityArg("value", a.Int("value"))
	if err != nil {
		return err
	}
	ctx.Doc.Layers[i].Opacity = v
	return nil
}

func opacityArg(arg string, v int) (uint8, error) {
	if v < 0 || v > 255 {
		return 0, errs.New(errs.Usage, "opacity %d is outside 0..255", v).WithArg(arg)
	}
	return uint8(v), nil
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

// ---- merge

type layerMergeOp struct{}

func (layerMergeOp) Spec() Spec {
	return layerSpec("merge", "Paint a layer onto the one below it, or --into another, and remove it",
		[]string{"layer merge shine", "layer merge shine --into body"},
		ArgSpec{Name: "into", Kind: KindString, Flag: true, Help: "the layer to merge into (default: the one just below)"})
}

func (layerMergeOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	u, err := layerArg(d, "layer", a.String("layer"))
	if err != nil {
		return err
	}
	lo := u - 1
	if a.Has("into") {
		if lo, err = layerArg(d, "into", a.String("into")); err != nil {
			return err
		}
	}
	switch up := d.Layers[u]; {
	case lo < 0:
		return errs.New(errs.Usage, "layer %q is the bottom layer, so there is nothing below it", up.Name).
			WithHint("name the layer to merge into with --into").WithArg("layer")
	case lo == u:
		return errs.New(errs.Usage, "can't merge layer %q into itself", up.Name).WithArg("into")
	case up.Reference || d.Layers[lo].Reference:
		ref := up
		if !up.Reference {
			ref = d.Layers[lo]
		}
		return errs.New(errs.Usage, "layer %q is a reference, which is not part of the art", ref.Name).
			WithHint("make it a normal layer first: layer reference %s off", ref.Name).WithArg("layer")
	case !up.Visible || up.Opacity != doc.DefaultOpacity || up.Blend != doc.DefaultBlend:
		return errs.New(errs.Usage, "layer %q is hidden, translucent or blended, so its pixels have no palette colors to merge", up.Name).
			WithHint("show it and set opacity 255 and blend normal first; flatten bakes translucent layers into colors").WithArg("layer")
	case up.Locked:
		return errs.New(errs.LayerLocked, "layer %q is locked", up.Name).
			WithHint("unlock the layer first; merging removes it").WithArg("layer")
	case d.Layers[lo].Locked:
		return errs.New(errs.LayerLocked, "layer %q is locked", d.Layers[lo].Name).
			WithHint("unlock the layer first; merging paints on it").WithArg("into")
	}
	for f := range d.Frames {
		pix := slices.Clone(d.Pixels(u, f))
		if pix == nil {
			continue
		}
		// Painting on a cel that shares pixels would change the other
		// frames too, so those frames get their own pixels first.
		for g := range d.Frames {
			if g == f || d.LinkOf(lo, g) == f {
				ctx.unlinkCel(lo, g)
			}
		}
		for p, v := range pix {
			if v != doc.Transparent {
				ctx.SetAt(lo, f, p%d.W, p/d.W, v)
			}
		}
	}
	return ctx.restack(removeLayer(d, u))
}

// unlinkCel gives the cel (layer, frame) pixels of its own when it is linked.
func (c *Ctx) unlinkCel(layer, frame int) {
	d := c.Doc
	if d.LinkOf(layer, frame) < 0 {
		return
	}
	pix := slices.Clone(d.Pixels(layer, frame))
	c.SetLink(layer, frame, -1)
	for p, v := range pix {
		if v != doc.Transparent {
			c.SetAt(layer, frame, p%d.W, p/d.W, v)
		}
	}
}

// ---- flatten

type layerFlattenOp struct{}

func (layerFlattenOp) Spec() Spec {
	return Spec{
		Name: "layer flatten", Group: "layers", Mutates: true,
		Summary:  "Bake the visible layers of every frame into one layer, as the composite shows them",
		Examples: []string{"layer flatten"},
	}
}

// Apply paints the composite of each frame on the bottom layer that is no
// reference, which keeps its name, and removes the others, except references. Hidden layers are dropped, as the
// composite doesn't show them. A composite color that is no palette entry,
// from a translucent or blended layer, becomes an auto entry, the
// way a raw hex color does, and the first entry with the exact color is
// used otherwise.
func (layerFlattenOp) Apply(ctx *Ctx, _ Args) error {
	d := ctx.Doc
	to := -1 // the layer to paint on
	for i, l := range d.Layers {
		if l.Reference {
			continue
		}
		if l.Locked {
			return errs.New(errs.LayerLocked, "layer %q is locked", l.Name).
				WithHint("unlock it first; flattening rewrites every layer")
		}
		if to < 0 {
			to = i
		}
	}
	if to < 0 {
		return nil // only references
	}
	imgs := make([]*image.NRGBA, len(d.Frames))
	for f := range d.Frames {
		imgs[f] = render.Art(d, f)
	}
	for f := range d.Frames {
		ctx.unlinkCel(to, f)
	}
	pal := &d.Palette
	known := map[doc.RGBA]doc.Index{}
	for f, img := range imgs {
		for p := range d.W * d.H {
			px := img.Pix[p*4 : p*4+4]
			c := doc.RGBA{R: px[0], G: px[1], B: px[2], A: px[3]}
			cur := d.Pixel(to, f, p%d.W, p/d.W)
			var idx doc.Index
			switch i, ok := known[c]; {
			case c.A == 0:
				idx = doc.Transparent
			case int(cur) < len(pal.Entries) && cur != doc.Transparent && pal.Entries[cur].Color == c:
				idx = cur // already that color: keep the entry
			case ok:
				idx = i
			default:
				if i, ok := pal.ByColor(c); ok {
					idx = i
				} else {
					e, err := pal.AutoEntry(c, d.KeyWidth)
					if err != nil {
						return err
					}
					pal.Entries = append(pal.Entries, e)
					idx = doc.Index(len(pal.Entries) - 1)
				}
				known[c] = idx
			}
			if idx != cur {
				ctx.SetAt(to, f, p%d.W, p/d.W, idx)
			}
		}
	}
	rs := restack{keep: make([]int, len(d.Layers))}
	for j, l := range d.Layers {
		switch {
		case j == to:
			l, rs.fall = doc.NewLayer(l.Name), len(rs.layers)
		case !l.Reference:
			rs.keep[j] = -1
			continue
		}
		rs.keep[j] = len(rs.layers)
		rs.layers, rs.src = append(rs.layers, l), append(rs.src, j)
	}
	return ctx.restack(rs)
}
