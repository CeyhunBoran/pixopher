package ops

import (
	"image"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/render"
)

// blendedIndex stands in a composite's pixel list for a pixel whose color
// is no palette entry's, which prints as + (D57).
const blendedIndex = doc.Index(0xFFFF)

// viewArgs are the flags that choose what show, get and stats read: one
// layer's cel, or the composite, of a frame (D108).
var viewArgs = []ArgSpec{
	{Name: "layer", Kind: KindString, Flag: true, Help: "read this layer's cel (name or index); default: the active layer"},
	{Name: "composite", Kind: KindBool, Flag: true, Help: "read the composite of the visible layers, as export draws it; a pixel that is no palette color shows as +"},
	{Name: "frame", Kind: KindString, Flag: true, Help: "read this frame (index or tag:<name>); default: the active frame"},
}

// view is what an observation op reads.
type view struct {
	frame     int
	layer     int  // the layer read, or -1 for the composite
	composite bool // --composite
	solo      bool // --layer was given
	pix       []doc.Index
	img       *image.NRGBA // the composite, for --composite
}

// readView resolves --layer, --composite and --frame against d. Without
// them it is the target cel (D55).
func readView(d *doc.Doc, args Args) (*view, error) {
	l, f := Target(d)
	v := &view{frame: f, layer: l}
	if args.Has("layer") && args.Bool("composite") {
		return nil, errs.New(errs.Usage, "--layer and --composite can't be combined").
			WithHint("--layer reads one layer; --composite reads all the visible ones").WithArg("composite")
	}
	if args.Has("frame") {
		var err error
		if v.frame, err = frameArg(d, "frame", args.String("frame")); err != nil {
			return nil, err
		}
	}
	if args.Has("layer") {
		var err error
		if v.layer, err = layerArg(d, "layer", args.String("layer")); err != nil {
			return nil, err
		}
		v.solo = true
	}
	if args.Bool("composite") {
		v.layer, v.composite = -1, true
		v.img = render.Composite(d, v.frame)
		v.pix = compositeIndices(d, v.img)
		return v, nil
	}
	v.pix = d.Pixels(v.layer, v.frame)
	return v, nil
}

// at returns the palette index at (x, y), blendedIndex for a blended
// composite pixel.
func (v *view) at(d *doc.Doc, x, y int) doc.Index { return pixelAt(d, v.pix, x, y) }

// compositeIndices maps a composite image to palette indices: transparent
// for alpha 0, the first entry with exactly the pixel's color, and
// blendedIndex for any other color (D57).
func compositeIndices(d *doc.Doc, img *image.NRGBA) []doc.Index {
	first := map[doc.RGBA]doc.Index{}
	for i := len(d.Palette.Entries) - 1; i >= 1; i-- {
		first[d.Palette.Entries[i].Color] = doc.Index(i)
	}
	out := make([]doc.Index, d.W*d.H)
	for i := range out {
		px := img.Pix[i*4 : i*4+4]
		if px[3] == 0 {
			continue
		}
		if idx, ok := first[doc.RGBA{R: px[0], G: px[1], B: px[2], A: px[3]}]; ok {
			out[i] = idx
		} else {
			out[i] = blendedIndex
		}
	}
	return out
}
