package render

import (
	"image"
	"image/color"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// plane is a picture whose colors tell the position: red is x and green is y.
func plane(w, h int) Backdrop {
	b := Backdrop{W: w, H: h}
	for y := range h {
		for x := range w {
			b.Pix = append(b.Pix, doc.RGBA{R: uint8(x), G: uint8(y), A: 255})
		}
	}
	return b
}

// TestLookOn checks what is under and around the art, pixel by pixel.
func TestLookOn(t *testing.T) {
	d := lookDoc(t, 10, 6, 1)
	d.SetPixel(0, 0, 2, 1, ink(d))
	inkColor := color.NRGBA{10, 20, 30, 255}
	at := func(x, y int) color.NRGBA { return color.NRGBA{uint8(x), uint8(y), 0, 255} }

	scene := plane(100, 50)
	scene.At = image.Pt(40, 20)
	edge := plane(100, 50)
	edge.At = image.Pt(90, 0)
	tiled := plane(4, 4)
	tiled.Repeats = true
	shifted := tiled
	shifted.At = image.Pt(-3, 1)
	for name, c := range map[string]struct {
		b    Backdrop
		part image.Rectangle // of the plane, with the margin of 8
	}{
		"scene":   {scene, image.Rect(32, 12, 58, 34)},
		"edge":    {edge, image.Rect(82, 0, 100, 14)},
		"tile":    {tiled, image.Rect(-8, -8, 18, 14)},
		"shifted": {shifted, image.Rect(-11, -7, 15, 15)},
	} {
		for _, labels := range []bool{true, false} {
			s := Look(d, 0, nil, LookOptions{Zoom: 8, Labels: labels})
			s.AddOn(d, 0, c.b)
			checkPlaced(t, name, s)
			for tile, z := range map[string]int{"on:1x": 1, "on:2x": 2} {
				r := tileOf(t, s, tile)
				if r.Size() != c.part.Size().Mul(z) {
					t.Fatalf("%s: %s is %v, want %v times %d", name, tile, r, c.part.Size(), z)
				}
				for y := range r.Dy() {
					for x := range r.Dx() {
						p := c.part.Min.Add(image.Pt(x/z, y/z))
						want := at((p.X+400)%c.b.W, (p.Y+400)%c.b.H)
						if p == c.b.At.Add(image.Pt(2, 1)) {
							want = inkColor
						}
						if got := s.Image.NRGBAAt(r.Min.X+x, r.Min.Y+y); got != want {
							t.Fatalf("%s: %s has %v at %d,%d, want %v", name, tile, got, x, y, want)
						}
					}
				}
			}
		}
	}
}

// TestLookOnSizes: the tiles fit beside or below each other for any canvas,
// and what is see-through in the picture is gray.
func TestLookOnSizes(t *testing.T) {
	seeThrough := Backdrop{W: 1, H: 1, Pix: []doc.RGBA{{}}, Repeats: true}
	for _, size := range []image.Point{{1, 1}, {3, 64}, {64, 3}, {300, 20}, {512, 16}} {
		d := lookDoc(t, size.X, size.Y, 1)
		s := Look(d, 0, nil, LookOptions{Zoom: 8, Labels: true})
		wide := max(s.Image.Rect.Dx(), LookMaxSide)
		s.AddOn(d, 0, seeThrough)
		checkPlaced(t, size.String(), s)
		one, two := tileOf(t, s, "on:1x"), tileOf(t, s, "on:2x")
		if fits := two.Dx()+one.Dx()+3*lookPad <= wide; fits != (one.Min.Y == two.Min.Y) {
			t.Errorf("%v: the tiles are at %v and %v", size, one, two)
		}
		if got := s.Image.NRGBAAt(one.Min.X, one.Min.Y); got != (color.NRGBA{128, 128, 128, 255}) {
			t.Errorf("%v: see-through is %v", size, got)
		}
	}
}
