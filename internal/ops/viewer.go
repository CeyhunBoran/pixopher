package ops

import (
	"fmt"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// Viewer settings (D109): which layer `watch` shows alone, and the onion
// skin. They are stored in the document so everyone who opens it sees the
// same thing, they change the header only, and they never change what
// `render`, `export` or the observation ops produce.

func init() {
	for _, op := range []Op{layerSoloOp{}, layerUnsoloOp{}, onionOp{}} {
		Default.Register(op)
	}
}

type layerSoloOp struct{}

func (layerSoloOp) Spec() Spec {
	return layerSpec("solo", "Show only this layer in watch; export and render are not affected",
		[]string{"layer solo shine"})
}

func (layerSoloOp) Apply(ctx *Ctx, a Args) error {
	i, err := layerArg(ctx.Doc, "layer", a.String("layer"))
	if err != nil {
		return err
	}
	ctx.Doc.Meta.SoloLayer = ctx.Doc.Layers[i].Name
	return nil
}

type layerUnsoloOp struct{}

func (layerUnsoloOp) Spec() Spec {
	return Spec{
		Name: "layer unsolo", Group: "layers", Mutates: true,
		Summary:  "Show all the visible layers in watch again",
		Examples: []string{"layer unsolo"},
	}
}

func (layerUnsoloOp) Apply(ctx *Ctx, _ Args) error {
	ctx.Doc.Meta.SoloLayer = ""
	return nil
}

type onionOp struct{}

func (onionOp) Spec() Spec {
	return Spec{
		Name: "onion", Group: "frames", Mutates: true,
		Summary: "Turn the onion skin of watch on or off: neighbor frames drawn as a faint tinted ghost",
		Args: []ArgSpec{
			{Name: "state", Kind: KindEnum, Required: true, Enum: []string{"on", "off"}, Help: "on or off"},
			{Name: "before", Kind: KindInt, Flag: true, Help: fmt.Sprintf("frames before the shown one to ghost, 0..%d (default 1)", doc.MaxOnion)},
			{Name: "after", Kind: KindInt, Flag: true, Help: fmt.Sprintf("frames after the shown one to ghost, 0..%d (default 1)", doc.MaxOnion)},
		},
		Examples: []string{"onion on", "onion on --before 2 --after 0", "onion off"},
	}
}

func (onionOp) Apply(ctx *Ctx, a Args) error {
	m := &ctx.Doc.Meta
	if a.String("state") == "off" {
		if a.Has("before") || a.Has("after") {
			return errs.New(errs.Usage, "--before and --after only apply to onion on").WithArg("state")
		}
		m.OnionBefore, m.OnionAfter = 0, 0
		return nil
	}
	b, af := 1, 1
	if a.Has("before") {
		b = a.Int("before")
	}
	if a.Has("after") {
		af = a.Int("after")
	}
	for _, v := range []struct {
		name string
		n    int
	}{{"before", b}, {"after", af}} {
		if v.n < 0 || v.n > doc.MaxOnion {
			return errs.New(errs.Usage, "--%s %d is out of range", v.name, v.n).
				WithHint("use 0 to %d", doc.MaxOnion).WithArg(v.name)
		}
	}
	if b == 0 && af == 0 {
		return errs.New(errs.Usage, "--before and --after are both 0, so there is nothing to show").
			WithHint("use onion off to turn it off").WithArg("before")
	}
	m.OnionBefore, m.OnionAfter = b, af
	return nil
}
