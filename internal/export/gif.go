package export

import (
	"bytes"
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

// MaxGIFLoop is the most times a GIF can say that it plays: the count of
// repeats has 16 bits.
const MaxGIFLoop = 1 << 16

// maxGIFDelay is the longest a frame can show, in 10 ms units.
const maxGIFDelay = 1<<16 - 1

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
	// Below, when set, draws a strip that goes under the enlarged image, at the
	// size it is shown: as wide as that, and as high in every frame. It is
	// drawn when it is needed, so that no strip has to be kept.
	Below func() *image.NRGBA
}

// parts are the pictures of f from the top down.
func (f GIFFrame) parts() []*image.NRGBA {
	if f.Below == nil {
		return []*image.NRGBA{f.Image}
	}
	return []*image.NRGBA{f.Image, f.Below()}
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
// to fit the format:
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
	partial := 0
	// A first pass fills the palette, so no frame has to be encoded twice. The
	// art has the same colors as the enlarged frames, in the same order.
	for _, f := range frames {
		partial += partialPixels(f.Image)
		for _, img := range f.parts() {
			for p := 0; p < len(img.Pix); p += 4 {
				px := img.Pix[p : p+4 : p+4]
				if px[3] < 128 {
					continue
				}
				k := [3]uint8{px[0], px[1], px[2]}
				if _, ok := index[k]; !ok {
					if len(pal) > MaxGIFColors {
						return nil, &TooManyColorsError{N: countColors(frames)}
					}
					index[k] = uint8(len(pal))
					pal = append(pal, color.RGBA{R: k[0], G: k[1], B: k[2], A: 255})
				}
			}
		}
	}
	b := frames[0].Image.Rect
	bounds := image.Rect(0, 0, b.Dx()*scale, b.Dy()*scale)
	if f := frames[0]; f.Below != nil {
		bounds.Max.Y += f.Below().Rect.Dy()
	}
	out := gifWriter{w: w, config: image.Config{ColorModel: pal, Width: bounds.Dx(), Height: bounds.Dy()}, loop: -1}
	switch {
	case len(frames) == 1 || opt.Loop == 1:
	case opt.Loop > 1:
		out.loop = opt.Loop - 1
	default:
		out.loop = 0
	}
	var rounded, cut []string
	reported := map[int]bool{} // a tag that plays a frame twice names it once
	for _, f := range frames {
		cs := max((f.DurationMS+5)/10, 1)
		if first := !reported[f.Index]; cs > maxGIFDelay {
			cs = maxGIFDelay
			if first {
				cut = append(cut, strconv.Itoa(f.Index))
			}
		} else if cs*10 != f.DurationMS && first {
			rounded = append(rounded, fmt.Sprintf("%d (%d ms to %d ms)", f.Index, f.DurationMS, cs*10))
		}
		reported[f.Index] = true
		if err := out.frame(paletted(f, bounds, scale, pal, index), cs); err != nil {
			return nil, err
		}
	}
	if err := out.close(); err != nil {
		return nil, err
	}
	var warnings []string
	if len(rounded) > 0 {
		warnings = append(warnings, "GIF delays are multiples of 10 ms; rounded the durations of frame "+strings.Join(rounded, ", "))
	}
	if len(cut) > 0 {
		warnings = append(warnings, fmt.Sprintf("a GIF frame shows for %d ms at most; cut the durations of frame %s", maxGIFDelay*10, strings.Join(cut, ", ")))
	}
	if partial > 0 {
		warnings = append(warnings, "GIF has no partial transparency: "+strconv.Itoa(partial)+
			" pixels with alpha 1 to 254 became transparent below 128 and opaque from 128")
	}
	return warnings, nil
}

// countColors counts the distinct opaque-enough colors of frames, for the
// error message.
func countColors(frames []GIFFrame) int {
	seen := map[[3]uint8]bool{}
	for _, f := range frames {
		for _, img := range f.parts() {
			for p := 0; p < len(img.Pix); p += 4 {
				if img.Pix[p+3] >= 128 {
					seen[[3]uint8{img.Pix[p], img.Pix[p+1], img.Pix[p+2]}] = true
				}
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

// paletted is f with its image enlarged scale times, in the colors of pal.
func paletted(f GIFFrame, bounds image.Rectangle, scale int, pal color.Palette, index map[[3]uint8]uint8) *image.Paletted {
	out := image.NewPaletted(bounds, pal)
	pix := out.Pix
	for _, img := range f.parts() {
		pix = pix[paint(pix, out.Stride, img, scale, index):]
		scale = 1 // what is below has its size already
	}
	return out
}

// paint writes img enlarged scale times to the rows of pix, and returns how many
// bytes of pix those are.
func paint(pix []uint8, stride int, img *image.NRGBA, scale int, index map[[3]uint8]uint8) int {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	for y := range h {
		row := pix[y*scale*stride : (y*scale+1)*stride]
		for x := range w {
			px := img.Pix[y*img.Stride+x*4:]
			if px[3] < 128 {
				continue
			}
			i := index[[3]uint8{px[0], px[1], px[2]}]
			for s := range scale {
				row[x*scale+s] = i
			}
		}
		for s := 1; s < scale; s++ {
			copy(pix[(y*scale+s)*stride:], row)
		}
	}
	return h * scale * stride
}

// gifWriter writes an animated GIF frame by frame. gif.EncodeAll wants every
// frame at once, which for a long animation at a large scale is gigabytes. So
// each frame is encoded as a GIF of its own, and only its part is kept: the
// bytes are those that EncodeAll writes for all of them.
type gifWriter struct {
	w       io.Writer
	config  image.Config
	loop    int // the repeat count to write; -1 for none
	started bool
}

func (g *gifWriter) frame(img *image.Paletted, delay int) error {
	var buf bytes.Buffer
	err := gif.EncodeAll(&buf, &gif.GIF{
		Image: []*image.Paletted{img}, Delay: []int{delay}, Disposal: []byte{gif.DisposalBackground}, Config: g.config,
	})
	if err != nil {
		return err
	}
	// The header is the signature and the screen descriptor, 13 bytes, and the
	// color table, whose size is in the low bits of byte 10. The last byte
	// ends the file.
	b := buf.Bytes()
	head := 13 + 3<<(b[10]&7+1)
	if !g.started {
		g.started = true
		if _, err := g.w.Write(b[:head]); err != nil {
			return err
		}
		if g.loop >= 0 {
			ext := append([]byte("\x21\xff\x0bNETSCAPE2.0\x03\x01"), byte(g.loop), byte(g.loop>>8), 0)
			if _, err := g.w.Write(ext); err != nil {
				return err
			}
		}
	}
	_, err = g.w.Write(b[head : len(b)-1])
	return err
}

func (g *gifWriter) close() error {
	_, err := g.w.Write([]byte{0x3b})
	return err
}
