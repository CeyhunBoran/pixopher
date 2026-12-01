package ops

import (
	"errors"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// MaskArg is the flag the registry adds to every op whose spec has Mask.
var MaskArg = ArgSpec{
	Name: "mask", Kind: KindMask, Flag: true,
	Help: "only change pixels inside this %region, or where this layer has pixels (in the target frame)",
}

// setMask makes v, the resolved value of --mask, the mask of the call about
// to run. v is a doc.Rect (a %region) or a string (a layer name or index).
// A layer mask is a snapshot of that layer's opaque pixels taken now, so a
// call that writes the layer it is masked by does not change its own mask.
func (c *Ctx) setMask(v any) error {
	d := c.Doc
	m := make([]bool, d.W*d.H)
	switch v := v.(type) {
	case doc.Rect:
		r, _ := clipTo(d, v)
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				m[y*d.W+x] = true
			}
		}
	case string:
		l, err := layerArg(d, MaskArg.Name, v)
		if err != nil {
			// A bare name is a layer; point at the region of that name.
			if _, ok := d.Regions[v]; ok {
				if e, ok := errors.AsType[*errs.Error](err); ok {
					e.Hint = "a region is written %" + v + "; " + e.Hint
				}
			}
			return err
		}
		for y := range d.H {
			for x := range d.W {
				m[y*d.W+x] = d.Pixel(l, c.Frame, x, y) != doc.Transparent
			}
		}
	}
	c.mask = m
	return nil
}
