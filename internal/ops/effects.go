package ops

import (
	"fmt"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/fx"
)

// The style effects (docs/drawing.md#outline-done). They follow the pixels they
// read, so they take no symmetry: mirroring a lit sprite would turn its
// light around.

func init() {
	for _, op := range []Op{outlineOp{}, shadeOp{}, highlightOp{}, aaOp{}} {
		Default.Register(op)
	}
}

// MaxStrength is the largest `shade --strength`, in whole ramp steps.
const MaxStrength = 4

// DefaultShadow is the length of a cast shadow without `shade --shadow`.
const DefaultShadow = 2

var lightArgSpec = ArgSpec{Name: "light", Kind: KindString, Flag: true,
	Help: "side the light comes from: top-left, top, ..., or degrees clockwise from the top; default: the document's light, else " + doc.DefaultLight}

// noRegionLightsArg is the flag of the ops that light pixels to leave the
// region lights out for one call.
var noRegionLightsArg = ArgSpec{Name: "no-region-lights", Kind: KindBool, Flag: true,
	Help: "use the one light everywhere, without the region lights that shade --region-light stored; they stay stored"}

// callLights are the lights of a call: light, and the region lights stored in
// the document unless --no-region-lights is given.
func callLights(d *doc.Doc, a Args, light string, stored []doc.RegionLight) fx.Lights {
	out := fx.Lights{Light: light}
	if a.Bool(noRegionLightsArg.Name) {
		return out
	}
	for _, l := range stored {
		out.Regions = append(out.Regions, fx.RegionLight{Rect: d.Regions[l.Region], Light: l.Light})
	}
	return out
}

// effectLight is the light a call uses: --light, or the document's, or the
// default. The op stores it in the document, so that later calls, lint and
// the pixels already drawn agree.
func effectLight(d *doc.Doc, a Args) (string, error) {
	if a.Has("light") {
		l, ok := doc.ParseLight(a.String("light"))
		if !ok {
			return "", badLight("light", a.String("light"))
		}
		return l, nil
	}
	if d.Meta.Light != "" {
		return d.Meta.Light, nil
	}
	return doc.DefaultLight, nil
}

func badLight(arg, v string) error {
	return errs.New(errs.Usage, "bad light %q", v).
		WithHint("a light is %s, or degrees 0..359 clockwise from the top", strings.Join(doc.LightNames(), ", ")).WithArg(arg)
}

// celGrid is a copy of the pixels of (layer, frame), so that an effect reads
// the cel as it was before the effect wrote to it. In tile mode it repeats.
func celGrid(d *doc.Doc, layer, frame int) fx.Grid {
	tx, ty := d.Tiles()
	return fx.Grid{W: d.W, H: d.H, Pix: slices.Clone(d.Pixels(layer, frame)), WrapX: tx, WrapY: ty}
}

// warnEmpty warns when g, the cel of layer that an effect follows, has no pixels:
// the call then did nothing, likely because it was meant for another layer.
func warnEmpty(ctx *Ctx, layer int, g fx.Grid) {
	if slices.ContainsFunc(g.Pix, func(v doc.Index) bool { return v != doc.Transparent }) {
		return
	}
	where := ""
	if len(ctx.Doc.Frames) > 1 {
		where = fmt.Sprintf(" in frame %d", ctx.Frame)
	}
	ctx.Warn("nothing was drawn: layer %s has no pixels%s; --layer names another one", Quote(ctx.Doc.Layers[layer].Name), where)
}

type outlineOp struct{}

func (outlineOp) Spec() Spec {
	return Spec{
		Name: "outline", Group: "effects", Summary: "Draw a 1-px line around the content of a layer, or on its border pixels", Mutates: true, Mask: true,
		Args: []ArgSpec{
			{Name: "color", Kind: KindColor, Flag: true, Default: "auto", Help: "outline color; auto is the entry named ink, else the darkest"},
			{Name: "outer", Kind: KindBool, Flag: true, Help: "add the line on the transparent pixels around the content (the default)"},
			{Name: "inner", Kind: KindBool, Flag: true, Help: "recolor the content's border pixels instead"},
			{Name: "corners", Kind: KindBool, Flag: true, Help: "count diagonal neighbors too"},
			{Name: "selective", Kind: KindBool, Flag: true, Help: "take each outline pixel's color from the ramp it borders, one step lighter on the lit side"},
			lightArgSpec,
			noRegionLightsArg,
			{Name: "to-layer", Kind: KindString, Flag: true, Help: "write the outline into this layer, replacing the frame's pixels there; it is added above the source if missing"},
			{Name: "each", Kind: KindBool, Flag: true, Help: "outline every visible layer on its own, so overlapping parts keep a line between them"},
		},
		Examples: []string{"outline", "outline --selective --light top-left", "outline --color ink --corners --to-layer line", "outline --each"},
	}
}

func (outlineOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	o := fx.OutlineOptions{Inner: a.Bool("inner"), Corners: a.Bool("corners"), Selective: a.Bool("selective")}
	switch {
	case o.Inner && a.Bool("outer"):
		return errs.New(errs.Usage, "--outer and --inner can't be used together").WithArg("inner")
	case a.Has("light") && !o.Selective:
		return errs.New(errs.Usage, "--light needs --selective").WithArg("light")
	case a.Bool(noRegionLightsArg.Name) && !o.Selective:
		return errs.New(errs.Usage, "--no-region-lights needs --selective").WithArg(noRegionLightsArg.Name)
	case a.Bool("each") && a.Has("to-layer"):
		return errs.New(errs.Usage, "--each and --to-layer can't be used together").WithArg("to-layer")
	case a.Bool("each") && a.Has(LayerArg.Name):
		return errs.New(errs.Usage, "--each and --layer can't be used together").WithArg(LayerArg.Name)
	}
	br, err := outlineBrush(ctx, a.String("color"))
	if err != nil {
		return err
	}
	o.Plain = br.c.Color
	if o.Selective {
		light, err := effectLight(d, a)
		if err != nil {
			return err
		}
		o.Lights = callLights(d, a, light, d.Meta.RegionLights)
		d.Meta.Light = light
	}
	paint := func(g fx.Grid) error {
		for _, p := range fx.Outline(d, g, o) {
			if p.Plain {
				br.set(p.X, p.Y)
			} else {
				ctx.Set(p.X, p.Y, p.V)
			}
		}
		return br.err
	}

	source := ctx.Layer
	defer func() { ctx.Layer = source }()
	switch {
	case a.Bool("each"):
		for i, l := range d.Layers {
			if !l.Art() || d.Pixels(i, ctx.Frame) == nil {
				continue
			}
			ctx.Layer = i
			if err := writable(ctx); err != nil {
				return err
			}
			if err := paint(celGrid(d, i, ctx.Frame)); err != nil {
				return err
			}
		}
		return nil
	case a.Has("to-layer"):
		g := celGrid(d, source, ctx.Frame)
		to, err := outlineLayer(ctx, a.String("to-layer"))
		if err != nil {
			return err
		}
		source = ctx.Layer // adding a layer may move the source
		ctx.Layer = to
		if err := writable(ctx); err != nil {
			return err
		}
		// Outlining again replaces the line drawn before.
		for y := range d.H {
			for x := range d.W {
				if ctx.Pixel(x, y) != doc.Transparent {
					ctx.Set(x, y, doc.Transparent)
				}
			}
		}
		warnEmpty(ctx, source, g)
		return paint(g)
	}
	if err := writable(ctx); err != nil {
		return err
	}
	g := celGrid(d, source, ctx.Frame)
	warnEmpty(ctx, source, g)
	return paint(g)
}

// outlineBrush paints the --color of outline.
func outlineBrush(ctx *Ctx, text string) (*brush, error) {
	if text != "auto" {
		return newBrush(ctx, "color", text)
	}
	ink, _ := fx.Ink(ctx.Doc) // transparent only when there is no color to outline
	return &brush{ctx: ctx, c: color.Resolved{Color: ctx.Doc.Palette.Entries[ink].Color, Index: ink, InPalette: true}}, nil
}

// outlineLayer is the layer --to-layer names. A name that no layer has adds
// one just above the target layer, which ctx keeps pointing at.
func outlineLayer(ctx *Ctx, name string) (int, error) {
	d := ctx.Doc
	to := d.LayerIndex(name)
	switch {
	case to < 0 && isIndex(name):
		var err error
		if to, err = layerArg(d, "to-layer", name); err != nil {
			return 0, err
		}
	case to < 0:
		if err := nameArg("to-layer", name); err != nil {
			return 0, err
		}
		to = ctx.Layer + 1
		return to, ctx.restack(insertAt(d, to, doc.NewLayer(name), -1))
	}
	if to == ctx.Layer {
		return 0, errs.New(errs.Usage, "--to-layer is the layer being outlined").
			WithHint("name another layer, or leave --to-layer out").WithArg("to-layer")
	}
	return to, nil
}

type shadeOp struct{}

func (shadeOp) Spec() Spec {
	return Spec{
		Name: "shade", Group: "effects", Summary: "Light the shapes of a layer, moving each pixel along its own ramp", Mutates: true, Mask: true,
		Args: []ArgSpec{
			lightArgSpec,
			{Name: "style", Kind: KindEnum, Flag: true, Enum: []string{fx.ShadeHard, fx.ShadeSoft, fx.ShadeRim}, Default: fx.ShadeHard, Help: "hard: one shadow and one light; soft: two of each, dithered; rim: edges only"},
			{Name: "strength", Kind: KindNumber, Flag: true, Default: "1", Help: "ramp steps per level of light, up to 4"},
			{Name: "region-light", Kind: KindString, Flag: true, Help: "another light inside regions: %face=top,%hat=left; the document remembers them for later calls, and none forgets them all", Several: "%face=top,%hat=left"},
			noRegionLightsArg,
			{Name: "occluder", Kind: KindString, Flag: true, Help: "regions that cast a shadow away from the light: %brim,%chin"},
			{Name: "shadow", Kind: KindInt, Flag: true, Help: "length of the occluders' shadow in pixels, default 2"},
		},
		Examples: []string{"shade --light top-left", "shade --style soft --strength 2", "shade --occluder %brim --region-light %face=top"},
	}
}

func (shadeOp) Apply(ctx *Ctx, a Args) error {
	if err := writable(ctx); err != nil {
		return err
	}
	d := ctx.Doc
	strength := a.Number("strength")
	if strength <= 0 || strength > MaxStrength*NumberScale {
		return errs.New(errs.Usage, "bad strength %s", formatNumber(strength)).
			WithHint("strength is more than 0 and at most %d", MaxStrength).WithArg("strength")
	}
	o := fx.ShadeOptions{
		Style:     a.String("style"),
		Strength:  int(strength) * (fx.StrengthScale / NumberScale),
		ShadowLen: DefaultShadow,
	}
	light, err := effectLight(d, a)
	if err != nil {
		return err
	}
	lights := d.Meta.RegionLights
	if a.Has("region-light") {
		if a.Bool(noRegionLightsArg.Name) {
			return errs.New(errs.Usage, "--region-light and --no-region-lights can't be used together").
				WithHint("--region-light none forgets the stored ones; --no-region-lights leaves them out of this call").WithArg(noRegionLightsArg.Name)
		}
		if lights, err = regionLights(d, a.String("region-light")); err != nil {
			return err
		}
	}
	o.Lights = callLights(d, a, light, lights)
	if a.Has("shadow") {
		if !a.Has("occluder") {
			return errs.New(errs.Usage, "--shadow needs --occluder").WithArg("shadow")
		}
		if o.ShadowLen = a.Int("shadow"); o.ShadowLen < 1 || o.ShadowLen > doc.MaxSize {
			return errs.New(errs.Usage, "bad shadow length %d", o.ShadowLen).
				WithHint("the length is 1..%d pixels", doc.MaxSize).WithArg("shadow")
		}
	}
	if a.Has("occluder") {
		if o.Occluder, err = occluder(d, ctx.Frame, a.String("occluder")); err != nil {
			return err
		}
	}
	g := celGrid(d, ctx.Layer, ctx.Frame)
	warnEmpty(ctx, ctx.Layer, g)
	paints := fx.Shade(d, g, o)
	for _, p := range paints {
		ctx.Set(p.X, p.Y, p.V)
	}
	warnNoRamp(ctx, ctx.painted(paints))
	d.Meta.Light = light
	setRegionLights(d, lights)
	return nil
}

// setRegionLights stores the region lights, with nil for none so that every
// state has one form.
func setRegionLights(d *doc.Doc, ls []doc.RegionLight) {
	if len(ls) == 0 {
		ls = nil
	}
	d.Meta.RegionLights = ls
}

// regionLightsText is the region lights as --region-light takes them,
// "%face=right,%hat=left", or "".
func regionLightsText(d *doc.Doc) string {
	ls := make([]string, len(d.Meta.RegionLights))
	for i, l := range d.Meta.RegionLights {
		ls[i] = "%" + l.Region + "=" + l.Light
	}
	return strings.Join(ls, ",")
}

// markedRegion is the rect of the region that text, written %name, names.
func markedRegion(d *doc.Doc, arg, text string) (doc.Rect, error) {
	name, ok := strings.CutPrefix(text, "%")
	if !ok || !doc.ValidName(name) {
		return doc.Rect{}, errs.New(errs.Usage, "%q is not a %%region", text).
			WithHint("a region is written %%name; set one with region set").WithArg(arg)
	}
	r, ok := d.Regions[name]
	if !ok {
		return doc.Rect{}, unknownMarker(errs.UnknownRegion, "region", name, doc.SortedKeys(d.Regions), arg)
	}
	return r, nil
}

// regionLights parses --region-light: %region=light, separated by commas, or
// none. It returns the region lights the document has afterwards: the ones
// given, which win where regions overlap, then those it had for other
// regions, so that shading a second layer keeps the lights of the first.
func regionLights(d *doc.Doc, v string) ([]doc.RegionLight, error) {
	if v == "none" {
		return nil, nil
	}
	var out []doc.RegionLight
	add := func(l doc.RegionLight) {
		if !slices.ContainsFunc(out, func(o doc.RegionLight) bool { return o.Region == l.Region }) {
			out = append(out, l)
		}
	}
	for part := range strings.SplitSeq(v, ",") {
		region, light, ok := strings.Cut(part, "=")
		if !ok {
			return nil, errs.New(errs.Usage, "%q is not %%region=light", part).
				WithHint("write %%face=top,%%hat=left, or none to forget the region lights").WithArg("region-light")
		}
		if _, err := markedRegion(d, "region-light", region); err != nil {
			return nil, err
		}
		l, ok := doc.ParseLight(light)
		if !ok {
			return nil, badLight("region-light", light)
		}
		add(doc.RegionLight{Region: region[1:], Light: l})
	}
	for _, l := range d.Meta.RegionLights {
		add(l)
	}
	return out, nil
}

// occluder marks the pixels that --occluder's regions hold on any visible
// layer of the frame, W*H long.
func occluder(d *doc.Doc, frame int, v string) ([]bool, error) {
	m := make([]bool, d.W*d.H)
	for part := range strings.SplitSeq(v, ",") {
		r, err := markedRegion(d, "occluder", part)
		if err != nil {
			return nil, err
		}
		r, _ = clipTo(d, r)
		for l := range d.Layers {
			if !d.Layers[l].Art() || d.Pixels(l, frame) == nil {
				continue
			}
			for y := r.Y; y < r.Y+r.H; y++ {
				for x := r.X; x < r.X+r.W; x++ {
					m[y*d.W+x] = m[y*d.W+x] || d.Pixel(l, frame, x, y) != doc.Transparent
				}
			}
		}
	}
	return m, nil
}

// painted counts the paints that --mask lets through.
func (c *Ctx) painted(paints []fx.Paint) int {
	n := 0
	for _, p := range paints {
		if c.mask == nil || c.mask[p.Y*c.Doc.W+p.X] {
			n++
		}
	}
	return n
}

// warnNoRamp warns when shade or highlight changed nothing and most of the target
// cel has colors that are in no ramp, which they leave alone. The entry named ink
// doesn't count, as they leave it alone too. With --mask, only what is inside
// counts.
func warnNoRamp(ctx *Ctx, changed int) {
	d := ctx.Doc
	if changed > 0 {
		return
	}
	pos := d.RampPositions()
	ink, hasInk := d.Palette.ByName(fx.InkName)
	count := make([]int, d.Palette.Len()) // of the colors in no ramp
	in, out := 0, 0
	for p, v := range d.Pixels(ctx.Layer, ctx.Frame) {
		if v == doc.Transparent || hasInk && v == ink || ctx.mask != nil && !ctx.mask[p] {
			continue
		}
		if _, ok := pos[v]; ok {
			in++
			continue
		}
		out++
		count[v]++
	}
	if out <= in {
		return
	}
	most := doc.Index(slices.Index(count, slices.Max(count)))
	entry := d.Palette.Entries[most].Name
	name := Quote(entry)
	if variantOf(d, func(v doc.Variant) bool { _, ok := v.Entries[entry]; return ok }) != "" {
		// palette tidy keeps such an entry apart.
		ctx.Warn("nothing was lit: %s is in no ramp; make one around it with ramp add <name> <darker> %s <lighter>", name, name)
		return
	}
	ctx.Warn("nothing was lit: %s is in no ramp; to make one, run ramp gen <name> %s and then palette tidy, which puts the drawing's %s into it", name, name, name)
}

type highlightOp struct{}

func (highlightOp) Spec() Spec {
	return Spec{
		Name: "highlight", Group: "effects", Summary: "Put the lightest ramp step on the edge pixels that face the light most directly", Mutates: true, Mask: true,
		Args:     []ArgSpec{lightArgSpec, noRegionLightsArg},
		Examples: []string{"highlight", "highlight --light top"},
	}
}

func (highlightOp) Apply(ctx *Ctx, a Args) error {
	if err := writable(ctx); err != nil {
		return err
	}
	d := ctx.Doc
	light, err := effectLight(d, a)
	if err != nil {
		return err
	}
	g, lights := celGrid(d, ctx.Layer, ctx.Frame), callLights(d, a, light, d.Meta.RegionLights)
	warnEmpty(ctx, ctx.Layer, g)
	paints, lit := fx.Highlight(d, g, lights)
	for _, p := range paints {
		ctx.Set(p.X, p.Y, p.V)
	}
	warnNoRamp(ctx, ctx.painted(paints))
	if !lit && len(lights.Regions) > 0 {
		if _, lit = fx.Highlight(d, g, fx.Lights{Light: light}); lit {
			ctx.Warn("no highlight: the brightest edge of each light lies where another light shines; --no-region-lights uses the one light everywhere")
		}
	}
	d.Meta.Light = light
	return nil
}

type aaOp struct{}

func (aaOp) Spec() Spec {
	return Spec{
		Name: "aa", Group: "effects", Summary: "Soften jagged edges between two colors with one in-between pixel per step", Mutates: true, Mask: true,
		Examples: []string{"aa", "aa --layer body", "aa --mask %head"},
	}
}

func (aaOp) Apply(ctx *Ctx, _ Args) error {
	if err := writable(ctx); err != nil {
		return err
	}
	d := ctx.Doc
	g := celGrid(d, ctx.Layer, ctx.Frame)
	warnEmpty(ctx, ctx.Layer, g)
	paints, missed := fx.AA(d, g)
	for _, p := range paints {
		ctx.Set(p.X, p.Y, p.V)
	}
	warnNoMiddle(ctx, missed)
	return nil
}

// warnNoMiddle warns when aa left steps because the palette has no color
// between the ones that meet. It names the pair with the most steps, or the
// first of those. With --mask, only the steps inside count.
func warnNoMiddle(ctx *Ctx, missed []fx.Unsoftened) {
	type pair struct{ dark, light doc.Index }
	count := map[pair]int{}
	var most pair
	for _, m := range missed {
		if ctx.mask != nil && !ctx.mask[m.Y*ctx.Doc.W+m.X] {
			continue
		}
		count[pair{m.Dark, m.Light}]++
	}
	for _, m := range missed {
		if p := (pair{m.Dark, m.Light}); count[p] > count[most] {
			most = p
		}
	}
	if count[most] == 0 {
		return
	}
	dark, light := ctx.Doc.Palette.Entries[most.dark], ctx.Doc.Palette.Entries[most.light]
	ctx.Warn("aa left the steps between %s and %s: the palette has no color halfway; add one like %s with palette add",
		Quote(dark.Name), Quote(light.Name), color.Hex(color.Mix(dark.Color, light.Color)))
}
