package export

import (
	"image"
	"image/color"
	"io"

	"github.com/HugoSmits86/nativewebp"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// WebP writes img as a lossless WebP, upscaled scale times. With at most 256
// colors it is written with a palette, in the order prefer gives (as in
// PNGOptions), which is smaller and much faster.
func WebP(w io.Writer, img *image.NRGBA, scale int, prefer []doc.RGBA) error {
	scale = max(scale, 1)
	var out image.Image
	if pal, idx, ok := indexed(img, prefer); ok {
		for i, c := range pal {
			pal[i] = exactColor(c.(color.NRGBA))
		}
		out = scalePaletted(img.Rect.Dx(), img.Rect.Dy(), pal, idx, scale)
	} else {
		out = scaleNRGBA(img, scale)
	}
	return nativewebp.Encode(w, out, nil)
}

// exactColor is a color that survives the way through premultiplied alpha.
// The WebP encoder takes palette colors that way, and rounds down on the way
// back, so a plain color.NRGBA that is half see-through can come out one
// lower.
type exactColor color.NRGBA

// RGBA rounds up, to the smallest value that gives back the color.
func (c exactColor) RGBA() (r, g, b, a uint32) {
	a = uint32(c.A) * 0x101
	up := func(v uint8) uint32 { return (uint32(v)<<8*a + 0xfffe) / 0xffff }
	return up(c.R), up(c.G), up(c.B), a
}
