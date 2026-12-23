package render

import (
	"image"
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// Options say which layers CompositeWith draws.
type Options struct {
	// Layers are the layers to draw, by index; nil means all of them.
	Layers []int
	// IncludeHidden draws hidden layers too. A layer whose opacity is 0 is
	// never drawn.
	IncludeHidden bool
	// NoReference leaves the reference layers out.
	NoReference bool
}

// Composite flattens frame of d: its visible layers, bottom first, are
// drawn over a transparent canvas, each pixel's alpha multiplied by its
// layer's opacity and its color mixed with what is below by the layer's
// blend mode (see CompositeWith). The math is integer and exact, so the
// result is the same on every platform, and a single opaque layer gives
// back exactly its palette colors. A fully transparent result pixel is
// always 0,0,0,0.
func Composite(d *doc.Doc, frame int) *image.NRGBA {
	return CompositeWith(d, frame, Options{})
}

// Art is Composite without the reference layers: what the document exports.
// Composite is what viewers show.
func Art(d *doc.Doc, frame int) *image.NRGBA {
	return CompositeWith(d, frame, Options{NoReference: true})
}

// CompositeWith is Composite for the layers and visibility in opt.
//
// Blend modes follow the usual model: with the backdrop color b and
// alpha ab, and the layer's color s, the layer is drawn with the color
// (1-ab)*s + ab*B(b, s) at its alpha, source-over, where B is the blend
// function per channel: normal s; multiply b*s; screen b+s-b*s; add
// min(1, b+s). Over nothing, every mode gives the layer's own color.
func CompositeWith(d *doc.Doc, frame int, opt Options) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, d.W, d.H))
	use := func(li int) bool {
		return opt.Layers == nil || slices.Contains(opt.Layers, li)
	}
	entries := d.Palette.Entries
	for li, l := range d.Layers {
		if !use(li) || !l.Visible && !opt.IncludeHidden || l.Opacity == 0 || l.Reference && opt.NoReference {
			continue
		}
		pix := d.Pixels(li, frame)
		if pix == nil {
			continue
		}
		for i, v := range pix {
			if v == doc.Transparent || int(v) >= len(entries) {
				continue
			}
			c := entries[v].Color
			sa := c.A
			if l.Opacity != 255 {
				sa = uint8((uint32(c.A)*uint32(l.Opacity) + 127) / 255)
			}
			dst := img.Pix[i*4 : i*4+4 : i*4+4]
			if l.Blend != doc.DefaultBlend && dst[3] != 0 {
				c = blend(l.Blend, c, dst)
			}
			over(dst, c, sa)
		}
	}
	return img
}

// blend returns the color to draw for source color s over the backdrop
// pixel b (alpha not 0) with the blend mode.
func blend(mode string, s doc.RGBA, b []byte) doc.RGBA {
	ab := uint32(b[3])
	ch := func(sc, bc uint8) uint8 {
		sv, bv := uint32(sc), uint32(bc)
		var m uint32
		switch mode {
		case "multiply":
			m = (bv*sv + 127) / 255
		case "screen":
			m = bv + sv - (bv*sv+127)/255
		case "add":
			m = min(255, bv+sv)
		default:
			m = sv
		}
		return uint8((sv*(255-ab) + m*ab + 127) / 255)
	}
	return doc.RGBA{R: ch(s.R, b[0]), G: ch(s.G, b[1]), B: ch(s.B, b[2]), A: s.A}
}

// over draws color c with alpha sa over the non-premultiplied pixel dst.
func over(dst []byte, c doc.RGBA, sa uint8) {
	switch {
	case sa == 0:
		return
	case sa == 255 || dst[3] == 0:
		dst[0], dst[1], dst[2], dst[3] = c.R, c.G, c.B, sa
		return
	}
	s, da := uint32(sa), uint32(dst[3])
	// Both alphas scaled by 255: a = sa + da*(1-sa), and each channel is
	// (c*sa + d*da*(1-sa)) / a, rounded to nearest.
	db := da * (255 - s)
	a := s*255 + db
	mix := func(sc, dc uint8) uint8 {
		return uint8((uint32(sc)*s*255 + uint32(dc)*db + a/2) / a)
	}
	dst[0], dst[1], dst[2] = mix(c.R, dst[0]), mix(c.G, dst[1]), mix(c.B, dst[2])
	dst[3] = uint8((a + 127) / 255)
}
