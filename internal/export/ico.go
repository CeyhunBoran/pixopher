package export

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"io"
)

// MaxIconSize is the largest side of an image in an ICO.
const MaxIconSize = 256

// ICO writes img, which must be square, as an icon with one image per size,
// in the order given. Each size is 1 to MaxIconSize. A size that is a
// multiple of the side of img is an exact upscale; any other takes the
// nearest pixel. The images are stored as PNG.
func ICO(w io.Writer, img *image.NRGBA, sizes []int) error {
	const headerLen, entryLen = 6, 16
	le := binary.LittleEndian
	head := le.AppendUint16(nil, 0) // reserved
	head = le.AppendUint16(head, 1) // an icon, not a cursor
	head = le.AppendUint16(head, uint16(len(sizes)))
	var body bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.DefaultCompression}
	for _, size := range sizes {
		start := body.Len()
		if err := enc.Encode(&body, withAlpha{resample(img, size)}); err != nil {
			return err
		}
		side := uint8(size) // 256 is stored as 0
		head = append(head, side, side, 0, 0)
		head = le.AppendUint16(head, 1)  // color planes
		head = le.AppendUint16(head, 32) // bits per pixel
		head = le.AppendUint32(head, uint32(body.Len()-start))
		head = le.AppendUint32(head, uint32(headerLen+entryLen*len(sizes)+start))
	}
	if _, err := w.Write(head); err != nil {
		return err
	}
	_, err := w.Write(body.Bytes())
	return err
}

// withAlpha makes the PNG encoder keep the alpha channel of an opaque image:
// Windows wants the PNGs in an icon to be 32-bit.
type withAlpha struct{ *image.NRGBA }

func (withAlpha) Opaque() bool { return false }

// resample scales a square image to size x size by taking, for each pixel,
// the one under its center.
func resample(img *image.NRGBA, size int) *image.NRGBA {
	side := img.Rect.Dx()
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	at := func(i int) int { return (2*i + 1) * side / (2 * size) }
	for y := range size {
		for x := range size {
			p := img.Pix[at(y)*img.Stride+at(x)*4:]
			if p[3] != 0 {
				copy(out.Pix[y*out.Stride+x*4:], p[:4])
			}
		}
	}
	return out
}
