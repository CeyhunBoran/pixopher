package export

import (
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"io"
	"strconv"
	"strings"
)

// MaxGIFColors is the most distinct colors a GIF holds besides its one
// transparent index.
const MaxGIFColors = 255

// TooManyColorsError is returned by GIF when the frames use more than
// MaxGIFColors colors.
type TooManyColorsError struct{ N int }

func (e *TooManyColorsError) Error() string {
	return fmt.Sprintf("the frames use %d colors, and a GIF holds at most %d plus transparent", e.N, MaxGIFColors)
}

// GIFFrame is one frame of a GIF: a full-canvas composite, how long it
// shows, and its index in the document (for the warnings).
type GIFFrame struct {
	Image      *image.NRGBA
	DurationMS int
	Index      int
}

// GIFOptions controls GIF output.
type GIFOptions struct {
	// Scale is the integer nearest-neighbor upscale. Zero means 1.
	Scale int
	// Loop is how many times the animation plays: 0 forever, 1 once, n
	// n times.
	Loop int
}

// GIF encodes frames as an animated GIF and returns what it had to change
// to fit the format (D110):
//   - the palette is index 0, transparent, then every color the frames use,
//     in the order they first appear (frame by frame, row by row);
//   - a pixel is transparent below alpha 128 and opaque from there, as a GIF
//     has no partial transparency;
//   - delays are in 10 ms units, rounded to nearest, at least 1;
//   - every frame is disposed to the background, so transparent pixels stay
//     transparent from frame to frame.
//
// The bytes depend only on the arguments.
func GIF(w io.Writer, frames []GIFFrame, opt GIFOptions) ([]string, error) {
	if len(frames) == 0 {
		return nil, fmt.Errorf("no frames to write")
	}
	scale := max(opt.Scale, 1)
	pal := color.Palette{color.RGBA{}}
	index := map[[3]uint8]uint8{}
	var partial int
	imgs := make([]*image.NRGBA, len(frames))
	for i, f := range frames {
		partial += partialPixels(f.Image) // of the art, not of the upscaled copy
		imgs[i] = f.Image
		if scale > 1 {
			imgs[i] = scaleNRGBA(f.Image, scale)
		}
	}
	// A first pass fills the palette, so no frame has to be encoded twice.
	for _, img := range imgs {
		for p := 0; p < len(img.Pix); p += 4 {
			a := img.Pix[p+3]
			if a < 128 {
				continue
			}
			k := [3]uint8{img.Pix[p], img.Pix[p+1], img.Pix[p+2]}
			if _, ok := index[k]; !ok {
				if len(pal) > MaxGIFColors {
					return nil, &TooManyColorsError{N: countColors(imgs)}
				}
				index[k] = uint8(len(pal))
				pal = append(pal, color.RGBA{R: k[0], G: k[1], B: k[2], A: 255})
			}
		}
	}
	bounds := imgs[0].Rect
	g := &gif.GIF{Config: image.Config{ColorModel: pal, Width: bounds.Dx(), Height: bounds.Dy()}}
	switch {
	case opt.Loop == 1:
		g.LoopCount = -1
	case opt.Loop > 1:
		g.LoopCount = opt.Loop - 1
	}
	var rounded []string
	reported := map[int]bool{} // a tag that plays a frame twice names it once
	for i, img := range imgs {
		pm := image.NewPaletted(bounds, pal)
		for p := 0; p < len(img.Pix); p += 4 {
			if img.Pix[p+3] >= 128 {
				pm.Pix[p/4] = index[[3]uint8{img.Pix[p], img.Pix[p+1], img.Pix[p+2]}]
			}
		}
		cs := max((frames[i].DurationMS+5)/10, 1)
		if cs*10 != frames[i].DurationMS && !reported[frames[i].Index] {
			reported[frames[i].Index] = true
			rounded = append(rounded, fmt.Sprintf("%d (%d ms to %d ms)", frames[i].Index, frames[i].DurationMS, cs*10))
		}
		g.Image = append(g.Image, pm)
		g.Delay = append(g.Delay, cs)
		g.Disposal = append(g.Disposal, gif.DisposalBackground)
	}
	if err := gif.EncodeAll(w, g); err != nil {
		return nil, err
	}
	var warnings []string
	if len(rounded) > 0 {
		warnings = append(warnings, "GIF delays are multiples of 10 ms; rounded the durations of frame "+strings.Join(rounded, ", "))
	}
	if partial > 0 {
		warnings = append(warnings, "GIF has no partial transparency: "+strconv.Itoa(partial)+
			" pixels with alpha 1 to 254 became transparent below 128 and opaque from 128")
	}
	return warnings, nil
}

// countColors counts the distinct opaque-enough colors of imgs, for the
// error message.
func countColors(imgs []*image.NRGBA) int {
	seen := map[[3]uint8]bool{}
	for _, img := range imgs {
		for p := 0; p < len(img.Pix); p += 4 {
			if img.Pix[p+3] >= 128 {
				seen[[3]uint8{img.Pix[p], img.Pix[p+1], img.Pix[p+2]}] = true
			}
		}
	}
	return len(seen)
}

// partialPixels counts the pixels of img that are neither clear nor opaque.
func partialPixels(img *image.NRGBA) int {
	n := 0
	for p := 3; p < len(img.Pix); p += 4 {
		if a := img.Pix[p]; a != 0 && a != 255 {
			n++
		}
	}
	return n
}
