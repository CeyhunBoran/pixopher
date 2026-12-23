package importer

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"slices"

	"golang.org/x/image/webp"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// Image is a picture read from a file, one or more frames of one size.
type Image struct {
	W, H   int
	Frames []Picture
	// Skipped is how many frames of an animation were not read.
	Skipped int
	// lossy means that the format changed the colors a little, as JPEG does.
	lossy bool
}

// Picture is one frame of an Image: its pixels in reading order, and how long
// it shows, 0 when the file doesn't say.
type Picture struct {
	Pix []doc.RGBA
	MS  int
}

// ImageFormats names the image files ReadImage takes, for messages.
const ImageFormats = "PNG, GIF, JPEG or WebP"

// maxPixels bounds the pixels of an image, all its frames together. A small
// file can claim to be a huge picture, so it is checked before decoding.
const maxPixels = 1 << 26

// ReadImage reads an image file. Its first bytes tell the format, because
// files often have the extension of another one. Only the first frame of an
// animation is read, unless all is set. name is for messages.
func ReadImage(name string, data []byte, all bool) (*Image, error) {
	im, err := readImage(data, all)
	if err == nil {
		return im, nil
	}
	e, ok := errors.AsType[*errs.Error](err)
	if !ok {
		e = errs.New(errs.ParseError, "%v", err)
	}
	e.Message = fmt.Sprintf("can't read the image %s: %s", name, e.Message)
	return nil, e
}

func readImage(data []byte, all bool) (*Image, error) {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return still(data, png.DecodeConfig, png.Decode)
	case bytes.HasPrefix(data, []byte("GIF8")):
		return readGIF(data, all)
	case bytes.HasPrefix(data, []byte("\xff\xd8")):
		im, err := still(data, jpeg.DecodeConfig, jpeg.Decode)
		if err == nil {
			im.lossy = true
			im.orient(orientation(data))
		}
		return im, err
	case len(data) >= 21 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		if string(data[12:16]) == "VP8X" && data[20]&2 != 0 {
			return nil, errs.New(errs.UnsupportedFormat, "it is an animated WebP").WithHint("save it as a GIF, or save one frame")
		}
		im, err := still(data, webp.DecodeConfig, decodeWebP)
		if err == nil {
			im.lossy = !bytes.Contains(data[12:min(len(data), 64)], []byte("VP8L"))
		}
		return im, err
	}
	return nil, errs.New(errs.UnsupportedFormat, "it is not a %s file", ImageFormats)
}

// checkPixels fails for an image too large to hold in memory.
func checkPixels(w, h, frames int) error {
	if w < 1 || h < 1 {
		return bad("it has no pixels")
	}
	if int64(w)*int64(h) > maxPixels/int64(frames) {
		e := errs.New(errs.TooLarge, "it has more than %d million pixels", maxPixels/1_000_000)
		if frames > 1 {
			e.Message += fmt.Sprintf(" in its %d frames", frames)
		}
		return e.WithHint("make it smaller first")
	}
	return nil
}

func still(data []byte, config func(io.Reader) (image.Config, error), decode func(io.Reader) (image.Image, error)) (*Image, error) {
	c, err := config(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if err := checkPixels(c.Width, c.Height, 1); err != nil {
		return nil, err
	}
	m, err := decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := m.Bounds()
	return &Image{W: b.Dx(), H: b.Dy(), Frames: []Picture{{Pix: pixels(m)}}}, nil
}

// pixels returns the colors of m in reading order, not premultiplied. Fully
// transparent ones are all the zero color.
func pixels(m image.Image) []doc.RGBA {
	b := m.Bounds()
	out := make([]doc.RGBA, 0, b.Dx()*b.Dy())
	// What At and a conversion do for each pixel, without the allocations.
	at := func(x, y int) color.NRGBA { return color.NRGBAModel.Convert(m.At(x, y)).(color.NRGBA) }
	switch m := m.(type) {
	case *image.NRGBA:
		at = m.NRGBAAt
	case *image.Paletted:
		pal := make([]color.NRGBA, 256)
		for i, c := range m.Palette {
			pal[i] = color.NRGBAModel.Convert(c).(color.NRGBA)
		}
		at = func(x, y int) color.NRGBA { return pal[m.ColorIndexAt(x, y)] }
	case *image.YCbCr:
		at = func(x, y int) color.NRGBA {
			c := m.YCbCrAt(x, y)
			r, g, b := color.YCbCrToRGB(c.Y, c.Cb, c.Cr)
			return color.NRGBA{R: r, G: g, B: b, A: 255}
		}
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := at(x, y)
			if c.A == 0 {
				c = color.NRGBA{}
			}
			out = append(out, doc.RGBA(c))
		}
	}
	return out
}

// decodeWebP decodes a WebP. The lossy kind stores its colors in the range of
// video (16 to 235), which image.YCbCr takes for the full range of JPEG: it
// would come out pale. The numbers are those of the format's own decoder.
func decodeWebP(r io.Reader) (image.Image, error) {
	m, err := webp.Decode(r)
	if err != nil {
		return nil, err
	}
	var (
		yuv   *image.YCbCr
		alpha func(x, y int) uint8
	)
	switch m := m.(type) {
	case *image.YCbCr:
		yuv, alpha = m, func(int, int) uint8 { return 255 }
	case *image.NYCbCrA:
		yuv, alpha = &m.YCbCr, func(x, y int) uint8 { return m.A[m.AOffset(x, y)] }
	default:
		return m, nil
	}
	clip := func(v int) uint8 { return uint8(min(max(v>>6, 0), 255)) }
	out := image.NewNRGBA(yuv.Rect)
	for y := yuv.Rect.Min.Y; y < yuv.Rect.Max.Y; y++ {
		for x := yuv.Rect.Min.X; x < yuv.Rect.Max.X; x++ {
			c := yuv.YCbCrAt(x, y)
			l, u, v := int(c.Y)*19077>>8, int(c.Cb), int(c.Cr)
			out.SetNRGBA(x, y, color.NRGBA{
				R: clip(l + v*26149>>8 - 14234),
				G: clip(l - u*6419>>8 - v*13320>>8 + 8708),
				B: clip(l + u*33050>>8 - 17685),
				A: alpha(x, y),
			})
		}
	}
	return out, nil
}

// defaultDelayMS stands for a GIF delay of 0 or 10 ms, as in browsers.
const defaultDelayMS = 100

// readGIF reads the frames of a GIF as they show: each one is drawn over what
// the frames before it left.
func readGIF(data []byte, all bool) (*Image, error) {
	c, err := gif.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	count := gifFrames(data)
	read := 1
	if all {
		read = max(count, 1)
	}
	if err := checkPixels(c.Width, c.Height, read); err != nil {
		return nil, err
	}
	g := &gif.GIF{Delay: []int{0}, Disposal: []byte{0}}
	if all {
		if g, err = gif.DecodeAll(bytes.NewReader(data)); err != nil {
			return nil, err
		}
	} else {
		m, err := gif.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		g.Image = []*image.Paletted{m.(*image.Paletted)}
	}
	im := &Image{W: c.Width, H: c.Height, Skipped: max(count, 1) - len(g.Image)}
	canvas := make([]doc.RGBA, im.W*im.H)
	for i, m := range g.Image {
		var before []doc.RGBA
		if g.Disposal[i] == gif.DisposalPrevious {
			before = slices.Clone(canvas)
		}
		b := m.Bounds().Intersect(image.Rect(0, 0, im.W, im.H))
		part := pixels(m.SubImage(b))
		for y := range b.Dy() {
			for x := range b.Dx() {
				if v := part[y*b.Dx()+x]; v.A != 0 {
					canvas[(b.Min.Y+y)*im.W+b.Min.X+x] = v
				}
			}
		}
		ms := g.Delay[i] * 10
		if ms <= 10 {
			ms = defaultDelayMS
		}
		im.Frames = append(im.Frames, Picture{Pix: slices.Clone(canvas), MS: ms})
		switch g.Disposal[i] {
		case gif.DisposalPrevious:
			canvas = before
		case gif.DisposalBackground:
			for y := b.Min.Y; y < b.Max.Y; y++ {
				clear(canvas[y*im.W+b.Min.X : y*im.W+b.Max.X])
			}
		}
	}
	return im, nil
}

// gifFrames counts the frames of a GIF without decoding them. A broken file
// gives the frames up to the break; decoding it says what is wrong.
func gifFrames(data []byte) int {
	c := &cursor{b: data, order: binary.LittleEndian}
	table := func(flags int) {
		if flags&0x80 != 0 {
			c.take(3 << (flags&7 + 1))
		}
	}
	blocks := func() {
		for n := c.u8(); n != 0; n = c.u8() {
			c.take(n)
		}
	}
	c.take(10)
	flags := c.u8()
	c.take(2)
	table(flags)
	n := 0
	for !c.short {
		switch c.u8() {
		case 0x21: // an extension
			c.take(1)
			blocks()
		case 0x2c: // a frame
			c.take(8)
			table(c.u8())
			c.take(1)
			blocks()
			if !c.short {
				n++
			}
		default:
			return n
		}
	}
	return n
}

// orientation reads how a JPEG is to be turned from its Exif data, 1 (not at
// all) to 8. Cameras store a photo as the sensor saw it and say here which
// side was up.
func orientation(data []byte) int {
	c := &cursor{b: data[2:], order: binary.BigEndian}
	for !c.short && c.u8() == 0xff {
		marker, size := c.u8(), c.u16()
		if marker == 0xda { // the pixels start
			return 1
		}
		seg := c.take(size - 2)
		if marker != 0xe1 || !bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
			continue
		}
		tiff := seg[6:]
		t := &cursor{b: tiff, order: binary.BigEndian}
		if bytes.HasPrefix(tiff, []byte("II")) {
			t.order = binary.LittleEndian
		}
		t.take(4)
		at := t.u32()
		if t.short || at > len(tiff) {
			return 1
		}
		t.b = tiff[at:]
		for range t.u16() {
			tag := t.u16()
			t.take(6)
			v := t.u16()
			t.take(2)
			if t.short {
				break
			}
			if tag == 0x0112 && v >= 1 && v <= 8 {
				return v
			}
		}
		return 1
	}
	return 1
}

// orient turns a photo as an Exif orientation says.
func (im *Image) orient(o int) {
	if o < 2 || o > 8 {
		return
	}
	w, h := im.W, im.H
	if o >= 5 {
		w, h = h, w
	}
	// from is the stored pixel that shows at (x, y).
	from := func(x, y int) (int, int) {
		switch o {
		case 2:
			return w - 1 - x, y
		case 3:
			return w - 1 - x, h - 1 - y
		case 4:
			return x, h - 1 - y
		case 5:
			return y, x
		case 6:
			return y, w - 1 - x
		case 7:
			return h - 1 - y, w - 1 - x
		}
		return h - 1 - y, x
	}
	for f, p := range im.Frames {
		out := make([]doc.RGBA, w*h)
		for y := range h {
			for x := range w {
				sx, sy := from(x, y)
				out[y*w+x] = p.Pix[sy*im.W+sx]
			}
		}
		im.Frames[f].Pix = out
	}
	im.W, im.H = w, h
}
