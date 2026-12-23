package export

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"path/filepath"
	"testing"

	"golang.org/x/image/webp"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/golden"
)

func TestFlatten(t *testing.T) {
	img := frame(t, "r.", "hb")
	got := Flatten(img, doc.RGBA{R: 10, G: 20, B: 30, A: 255})
	want := []uint8{
		255, 0, 0, 255, 10, 20, 30, 255,
		106, 112, 118, 255, 0, 0, 255, 255,
	}
	if !bytes.Equal(got.Pix, want) {
		t.Errorf("got %v, want %v", got.Pix, want)
	}
}

func TestJPEG(t *testing.T) {
	img := Flatten(frame(t, "rb.", "brh", ".hr"), doc.RGBA{R: 255, G: 255, B: 255, A: 255})
	for _, scale := range []int{1, 3} {
		var buf bytes.Buffer
		if err := JPEG(&buf, img, scale, DefaultQuality); err != nil {
			t.Fatal(err)
		}
		if scale == 3 {
			golden.Check(t, filepath.Join("testdata", "flat.jpg"), buf.Bytes())
		}
		m, err := jpeg.Decode(&buf)
		if err != nil {
			t.Fatal(err)
		}
		if m.Bounds().Dx() != 3*scale {
			t.Fatalf("width %d", m.Bounds().Dx())
		}
		// Colors stay in their own pixel, at an odd scale too.
		for y := range 3 * scale {
			for x := range 3 * scale {
				r, g, b, _ := m.At(x, y).RGBA()
				want := img.NRGBAAt(x/scale, y/scale)
				for _, d := range []int{int(r>>8) - int(want.R), int(g>>8) - int(want.G), int(b>>8) - int(want.B)} {
					if d < -24 || d > 24 {
						t.Errorf("scale %d: %d,%d is %d,%d,%d, want %v", scale, x, y, r>>8, g>>8, b>>8, want)
						break
					}
				}
			}
		}
	}
}

// decodeWebP reads back what WebP wrote.
func decodeWebP(t *testing.T, img *image.NRGBA, scale int, prefer []doc.RGBA) (*image.NRGBA, []byte) {
	t.Helper()
	var buf bytes.Buffer
	if err := WebP(&buf, img, scale, prefer); err != nil {
		t.Fatal(err)
	}
	m, err := webp.Decode(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	return m.(*image.NRGBA), buf.Bytes()
}

func TestWebP(t *testing.T) {
	img := frame(t, "rb.", "brh", ".hr")
	got, data := decodeWebP(t, img, 3, []doc.RGBA{{}, {B: 255, A: 255}})
	golden.Check(t, filepath.Join("testdata", "lossless.webp"), data)
	if !bytes.Equal(got.Pix, scaleNRGBA(img, 3).Pix) {
		t.Error("the picture changed")
	}
}

// TestWebPLossless checks that every pixel comes back, with a palette of any
// size (they are packed differently), and with too many colors for one.
func TestWebPLossless(t *testing.T) {
	for _, n := range []int{1, 2, 3, 4, 5, 16, 17, 255, 256, 257, 900} {
		img := image.NewNRGBA(image.Rect(0, 0, 37, 29))
		for i := range 37 * 29 {
			v := i * 7 % n
			img.SetNRGBA(i%37, i/37, color.NRGBA{R: uint8(v), G: uint8(v * 3), B: uint8(v >> 8), A: uint8(255 - v%255)})
		}
		if got, _ := decodeWebP(t, img, 1, nil); !bytes.Equal(got.Pix, img.Pix) {
			t.Errorf("%d colors: the picture changed", n)
		}
	}
	// Every alpha with every value.
	for a := 1; a < 256; a++ {
		img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		for v := range 256 {
			img.SetNRGBA(v%16, v/16, color.NRGBA{R: uint8(v), G: uint8(255 - v), B: uint8(v / 2), A: uint8(a)})
		}
		if got, _ := decodeWebP(t, img, 1, nil); !bytes.Equal(got.Pix, img.Pix) {
			t.Fatalf("alpha %d: the picture changed", a)
		}
	}
}

func TestICO(t *testing.T) {
	opaque := frame(t, "rb", "br")
	mixed := frame(t, "r.", "hb")
	for _, tt := range []struct {
		name string
		img  *image.NRGBA
	}{{"opaque", opaque}, {"icon", mixed}} {
		sizes := []int{2, 3, 16, 256}
		var buf bytes.Buffer
		if err := ICO(&buf, tt.img, sizes); err != nil {
			t.Fatal(err)
		}
		data := buf.Bytes()
		if tt.name == "icon" {
			golden.Check(t, filepath.Join("testdata", "icon.ico"), data)
		}
		le := binary.LittleEndian
		if le.Uint16(data) != 0 || le.Uint16(data[2:]) != 1 || int(le.Uint16(data[4:])) != len(sizes) {
			t.Fatalf("header % x", data[:6])
		}
		next := 6 + 16*len(sizes)
		for i, size := range sizes {
			e := data[6+16*i:]
			if e[0] != uint8(size) || e[1] != uint8(size) || le.Uint16(e[4:]) != 1 || le.Uint16(e[6:]) != 32 {
				t.Errorf("entry %d: % x", i, e[:16])
			}
			length, offset := int(le.Uint32(e[8:])), int(le.Uint32(e[12:]))
			if offset != next {
				t.Fatalf("entry %d starts at %d, want %d", i, offset, next)
			}
			next = offset + length
			body := data[offset:next]
			if body[25] != 6 { // the color type in IHDR
				t.Errorf("%s %d: PNG color type %d, want 6 (RGBA)", tt.name, size, body[25])
			}
			m, err := png.Decode(bytes.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			if m.Bounds().Dx() != size || m.Bounds().Dy() != size {
				t.Errorf("entry %d is %v", i, m.Bounds())
			}
			if size%2 == 0 && !bytes.Equal(m.(*image.NRGBA).Pix, scaleNRGBA(tt.img, size/2).Pix) {
				t.Errorf("%s %d is not an exact upscale", tt.name, size)
			}
		}
		if next != len(data) {
			t.Errorf("%d bytes left over", len(data)-next)
		}
	}
}
