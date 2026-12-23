package export

import (
	"image"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// Flatten returns img drawn over the opaque color bg: every pixel of the
// result is opaque. The alpha of bg is ignored.
func Flatten(img *image.NRGBA, bg doc.RGBA) *image.NRGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		src, dst := img.Pix[y*img.Stride:], out.Pix[y*out.Stride:]
		for i := 0; i < w*4; i += 4 {
			a := int(src[i+3])
			for c, under := range [3]uint8{bg.R, bg.G, bg.B} {
				// Integer math, rounded to nearest.
				dst[i+c] = uint8((int(src[i+c])*a + int(under)*(255-a) + 127) / 255)
			}
			dst[i+3] = 255
		}
	}
	return out
}
