package jpeg444

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	_ "github.com/CeyhunBoran/pixopher/internal/golden" // for the -update flag, which every test binary takes
)

// checker has a hard color change at every pixel, which subsampled color
// can't keep.
func checker(w, h int) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	colors := []color.NRGBA{{R: 190, G: 60, B: 80, A: 255}, {R: 60, G: 90, B: 200, A: 255}, {R: 240, G: 240, B: 240, A: 255}}
	for y := range h {
		for x := range w {
			m.SetNRGBA(x, y, colors[(x+y)%len(colors)])
		}
	}
	return m
}

func TestEncode(t *testing.T) {
	for _, size := range []image.Point{{1, 1}, {8, 8}, {9, 7}, {17, 33}} {
		m := checker(size.X, size.Y)
		var buf bytes.Buffer
		if err := Encode(&buf, m, 100); err != nil {
			t.Fatal(err)
		}
		got, err := jpeg.Decode(&buf)
		if err != nil {
			t.Fatal(err)
		}
		y, ok := got.(*image.YCbCr)
		if !ok || y.SubsampleRatio != image.YCbCrSubsampleRatio444 || y.Rect.Size() != size {
			t.Fatalf("%v: decoded as %T of %v", size, got, got.Bounds())
		}
		for i := range m.Pix {
			if i%4 == 3 {
				continue
			}
			p := i / 4
			r, g, b, _ := got.At(p%size.X, p/size.X).RGBA()
			if d := int([]uint32{r, g, b}[i%4]>>8) - int(m.Pix[i]); d < -6 || d > 6 {
				t.Fatalf("%v: pixel %d is off by %d", size, p, d)
			}
		}
	}
}

func TestEncodeQuality(t *testing.T) {
	last := 0
	for _, q := range []int{1, 49, 50, 95, 100} {
		var buf bytes.Buffer
		if err := Encode(&buf, checker(32, 32), q); err != nil {
			t.Fatal(err)
		}
		if buf.Len() <= last {
			t.Errorf("quality %d gives %d bytes, not more than %d", q, buf.Len(), last)
		}
		last = buf.Len()
	}
	if err := Encode(&bytes.Buffer{}, image.NewNRGBA(image.Rect(0, 0, 0, 4)), 95); err == nil {
		t.Error("an empty image was encoded")
	}
}
