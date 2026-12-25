package export

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"strings"
	"testing"
)

// TestGIFIsWhatTheStandardLibraryWrites: frames written one at a time give the
// bytes of gif.EncodeAll with all of them.
func TestGIFIsWhatTheStandardLibraryWrites(t *testing.T) {
	colors := []color.NRGBA{{}, {R: 255, A: 255}, {G: 200, A: 255}, {B: 90, A: 255}, {R: 9, G: 9, B: 9, A: 255}}
	for _, tt := range []struct{ frames, scale, loop, count int }{
		{1, 1, 0, 0}, {1, 3, 5, 4}, {3, 1, 0, 0}, {3, 4, 1, -1}, {5, 2, 7, 6}, {2, 1, MaxGIFLoop, MaxGIFLoop - 1},
	} {
		var frames []GIFFrame
		want := &gif.GIF{LoopCount: tt.count}
		pal := color.Palette{color.RGBA{}}
		index := map[color.NRGBA]uint8{}
		for f := range tt.frames {
			img := image.NewNRGBA(image.Rect(0, 0, 7, 5))
			for i := range 35 {
				c := colors[(i*i+f*3)%len(colors)]
				img.SetNRGBA(i%7, i/7, c)
				if _, ok := index[c]; !ok && c.A > 0 {
					index[c] = uint8(len(pal))
					pal = append(pal, color.RGBA(c))
				}
			}
			frames = append(frames, GIFFrame{Image: img, DurationMS: 100 + 10*f, Index: f})
		}
		for f, fr := range frames {
			pm := image.NewPaletted(image.Rect(0, 0, 7*tt.scale, 5*tt.scale), pal)
			for i := range pm.Pix {
				pm.Pix[i] = index[fr.Image.NRGBAAt(i%pm.Stride/tt.scale, i/pm.Stride/tt.scale)]
			}
			want.Image = append(want.Image, pm)
			want.Delay = append(want.Delay, 10+f)
			want.Disposal = append(want.Disposal, gif.DisposalBackground)
		}
		want.Config = image.Config{ColorModel: pal, Width: 7 * tt.scale, Height: 5 * tt.scale}
		var a, b bytes.Buffer
		if _, err := GIF(&a, frames, GIFOptions{Scale: tt.scale, Loop: tt.loop}); err != nil {
			t.Fatal(err)
		}
		if err := gif.EncodeAll(&b, want); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a.Bytes(), b.Bytes()) {
			t.Errorf("%+v: %d bytes differ from the library's %d", tt, a.Len(), b.Len())
		}
	}
}

// TestGIFLongestDelay: a longer duration is cut, and never wraps around.
func TestGIFLongestDelay(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	var buf bytes.Buffer
	ws, err := GIF(&buf, []GIFFrame{{Image: img, DurationMS: 700_000, Index: 4}}, GIFOptions{})
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(&buf)
	if err != nil || g.Delay[0] != maxGIFDelay {
		t.Errorf("delay %v, %v", g, err)
	}
	if len(ws) != 1 || !strings.Contains(ws[0], "frame 4") {
		t.Errorf("warnings %q", ws)
	}
}

// TestGIFBelow: a strip under an enlarged image gives the bytes of a picture that
// already holds both, and a translucent pixel counts once at any scale.
func TestGIFBelow(t *testing.T) {
	const scale = 4
	var parts, whole []GIFFrame
	for f := range 3 {
		img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
		img.SetNRGBA(f, 0, color.NRGBA{R: 200, A: 255})
		img.SetNRGBA(f, 1, color.NRGBA{B: 90, A: 200})
		strip := image.NewNRGBA(image.Rect(0, 0, 3*scale, 5))
		for i := range 3 * scale * 5 {
			strip.SetNRGBA(i%strip.Rect.Dx(), i/strip.Rect.Dx(), color.NRGBA{G: uint8(i % (2 + f) * 80), A: 255})
		}
		all := image.NewNRGBA(image.Rect(0, 0, 3*scale, 2*scale+5))
		for y := range all.Rect.Dy() {
			for x := range all.Rect.Dx() {
				if y < 2*scale {
					all.SetNRGBA(x, y, img.NRGBAAt(x/scale, y/scale))
				} else {
					all.SetNRGBA(x, y, strip.NRGBAAt(x, y-2*scale))
				}
			}
		}
		parts = append(parts, GIFFrame{Image: img, DurationMS: 100, Index: f, Below: func() *image.NRGBA { return strip }})
		whole = append(whole, GIFFrame{Image: all, DurationMS: 100, Index: f})
	}
	var a, b bytes.Buffer
	ws, err := GIF(&a, parts, GIFOptions{Scale: scale})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := GIF(&b, whole, GIFOptions{}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Error("the bytes differ")
	}
	if len(ws) != 1 || !strings.Contains(ws[0], ": 3 pixels") {
		t.Errorf("warnings %q", ws)
	}
}
