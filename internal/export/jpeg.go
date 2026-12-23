package export

import (
	"image"
	"io"

	"github.com/CeyhunBoran/pixopher/third_party/jpeg444"
)

const (
	// DefaultQuality is the --quality of a JPEG when none is given.
	DefaultQuality = 95
	// JPEGWarning goes with every JPEG written.
	JPEGWarning = "JPEG blurs pixel art; prefer PNG/WebP"
)

// JPEG writes img as a JPEG, upscaled scale times, with a quality of 1 to
// 100. img must be opaque (see Flatten): a JPEG has no transparency. Color is
// stored at full resolution, so an art pixel of any size keeps its color.
func JPEG(w io.Writer, img *image.NRGBA, scale, quality int) error {
	return jpeg444.Encode(w, scaleNRGBA(img, max(scale, 1)), quality)
}
