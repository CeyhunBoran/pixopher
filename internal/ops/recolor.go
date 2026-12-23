package ops

import (
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

func init() { Default.Register(recolorOp{}) }

type recolorOp struct{}

func (recolorOp) Spec() Spec {
	return Spec{
		Name: "recolor", Group: "palette", Mutates: true,
		Summary: "Repaint colors or ramps on every cel at once, or make a variant the palette",
		Args: []ArgSpec{
			{Name: "pair", Kind: KindString, Repeat: true, Help: "from=to, each a color or both ramps (mapped step by step); all apply at once"},
			{Name: "region", Kind: KindRect, Flag: true, Help: "only repaint inside this rect or %region, clipped to the canvas; parts are left alone"},
			{Name: "variant", Kind: KindString, Flag: true, Help: "give the palette this variant's colors; takes no pairs"},
		},
		Examples: []string{"recolor glass=liquid", "recolor R=o --region %flask", "recolor ink=navy navy=ink", "recolor --variant night"},
	}
}

func (recolorOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	pairs, _ := args["pair"].([]string)
	if args.Has("variant") {
		name := args.String("variant")
		switch {
		case len(pairs) > 0:
			return errs.New(errs.Usage, "--variant takes no from=to pairs").WithArg("variant")
		case args.Has("region"):
			return errs.New(errs.Usage, "--variant changes the palette, so it takes no --region").WithArg("region")
		}
		v, ok := d.Variants[name]
		if !ok {
			return UnknownVariant(d, "variant", name)
		}
		d.ApplyVariant(v)
		return nil
	}
	if len(pairs) == 0 {
		return errs.New(errs.Usage, "nothing to recolor").
			WithHint("give from=to pairs, such as glass=liquid, or --variant").WithArg("pair")
	}
	m := recolorMap{d: d, to: map[doc.Index]doc.Index{}}
	for _, p := range pairs {
		if err := m.add(p); err != nil {
			return err
		}
	}

	// A color mapped onto itself changes nothing, so it must not trip over a
	// locked layer.
	for from, to := range m.to {
		if _, hex := m.hex[from]; !hex && from == to {
			delete(m.to, from)
		}
	}

	area, region := doc.Rect{W: d.W, H: d.H}, args.Has("region")
	if region {
		var ok bool
		if area, ok = clipTo(d, args.Rect("region")); !ok {
			return nil
		}
	}
	for _, k := range d.CelKeys() {
		c := d.Cels[k]
		if c.Linked {
			continue // shares the pixels of an unlinked cel, repainted there
		}
		if d.Layers[k.Layer].Reference {
			continue // not part of the art
		}
		for y := area.Y; y < area.Y+area.H; y++ {
			for x := area.X; x < area.X+area.W; x++ {
				from := c.Pix[y*d.W+x]
				if _, ok := m.to[from]; !ok {
					continue
				}
				if l := d.Layers[k.Layer]; l.Locked {
					return errs.New(errs.LayerLocked, "layer %q is locked and has pixels to recolor", l.Name).
						WithHint("unlock it with: layer unlock %s", l.Name)
				}
				to, err := m.target(from)
				if err != nil {
					return err
				}
				ctx.SetAt(k.Layer, k.Frame, x, y, to)
			}
		}
	}
	// Parts are stamped later, so a recolor of everything takes them along.
	if region {
		return nil
	}
	for _, name := range doc.SortedKeys(d.Parts) {
		for i, from := range d.Parts[name].Pix {
			if _, ok := m.to[from]; !ok {
				continue
			}
			to, err := m.target(from)
			if err != nil {
				return err
			}
			d.Parts[name].Pix[i] = to
		}
	}
	return nil
}

// recolorMap is what recolor repaints: palette index to palette index. A
// target that is a hex color with no entry yet is added when the first pixel
// needs it.
type recolorMap struct {
	d     *doc.Doc
	to    map[doc.Index]doc.Index // by source; a source in hex maps to itself until it is added
	hex   map[doc.Index]doc.RGBA  // by source, for targets with no entry
	added map[doc.RGBA]doc.Index
}

// add reads one from=to pair. Two ramp names map step by step; anything else
// is two colors.
func (m *recolorMap) add(pair string) error {
	d := m.d
	left, right, err := splitPair("pair", pair)
	if err != nil {
		return err
	}
	isRamp := func(s string) bool {
		if _, ok := d.Palette.ByKey(s); ok && len(s) == d.KeyWidth {
			return false // a key comes first
		}
		_, ok := d.Ramps[s]
		return ok
	}
	if isRamp(left) && isRamp(right) {
		from, to := d.Ramps[left].Steps, d.Ramps[right].Steps
		if len(from) != len(to) {
			e := errs.New(errs.InvalidColor, "ramp %q has %d steps and %q has %d", left, len(from), right, len(to)).WithArg("pair")
			_, a := d.Palette.ByName(left)
			if _, b := d.Palette.ByName(right); a && b {
				return e.WithHint("for the palette entries of those names, write name:%s=name:%s", left, right)
			}
			return e.WithHint("only ramps of the same length map step by step")
		}
		for i := range from {
			if err := m.set(from[i], to[i]); err != nil {
				return err
			}
		}
		return nil
	}
	// A name that is only a ramp would stand for its base step, which is not
	// what a lone ramp in a pair means.
	for _, s := range []string{left, right} {
		if _, entry := d.Palette.ByName(s); isRamp(s) && !entry {
			return errs.New(errs.InvalidColor, "%q is a ramp, and the other side of %q is not", s, pair).
				WithHint("map a ramp onto a ramp, or name one step, such as %s:0", s).WithArg("pair")
		}
	}
	from, err := color.Resolve(d, left)
	if err != nil {
		return withArg(err, "pair")
	}
	to, err := color.Resolve(d, right)
	if err != nil {
		return withArg(err, "pair")
	}
	switch {
	case from.InPalette && from.Index == doc.Transparent:
		return errs.New(errs.InvalidColor, "recolor doesn't paint transparent pixels").
			WithHint("use fill or replace on one cel").WithArg("pair")
	case !from.InPalette:
		return nil // a color in no entry is on no pixel
	case to.InPalette:
		return m.set(from.Index, to.Index)
	}
	if _, ok := m.to[from.Index]; ok {
		return m.twice(from.Index)
	}
	if m.hex == nil {
		m.hex, m.added = map[doc.Index]doc.RGBA{}, map[doc.RGBA]doc.Index{}
	}
	m.to[from.Index], m.hex[from.Index] = from.Index, to.Color
	return nil
}

// set maps the pixels of entry from to entry to.
func (m *recolorMap) set(from, to doc.Index) error {
	if old, ok := m.to[from]; ok {
		if _, hex := m.hex[from]; hex || old != to {
			return m.twice(from)
		}
	}
	m.to[from] = to
	return nil
}

func (m *recolorMap) twice(from doc.Index) error {
	return errs.New(errs.Usage, "%s is recolored two ways", strings.TrimSpace(m.d.Palette.Entries[from].Name)).WithArg("pair")
}

// target is the index the pixels of entry from become.
func (m *recolorMap) target(from doc.Index) (doc.Index, error) {
	c, ok := m.hex[from]
	if !ok {
		return m.to[from], nil
	}
	if i, ok := m.added[c]; ok {
		return i, nil
	}
	e, err := m.d.Palette.AutoEntry(c, m.d.KeyWidth)
	if err != nil {
		return 0, withArg(err, "pair")
	}
	i := doc.Index(m.d.Palette.Len())
	m.d.Palette.Entries = append(m.d.Palette.Entries, e)
	m.added[c] = i
	return i, nil
}
