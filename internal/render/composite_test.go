package render

import (
	"image/color"
	"slices"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// testDoc is a 2x1 document with entries a (opaque red), b (opaque blue),
// h (half-transparent white) and z (alpha 0 but not black).
func testDoc(t *testing.T) *doc.Doc {
	t.Helper()
	d, err := doc.New(2, 1)
	if err != nil {
		t.Fatal(err)
	}
	d.Palette.Entries = append(d.Palette.Entries,
		doc.Entry{Key: "a", Name: "red", Color: doc.RGBA{R: 255, A: 255}},
		doc.Entry{Key: "b", Name: "blue", Color: doc.RGBA{B: 255, A: 255}},
		doc.Entry{Key: "h", Name: "haze", Color: doc.RGBA{R: 255, G: 255, B: 255, A: 128}},
		doc.Entry{Key: "z", Name: "ghost", Color: doc.RGBA{R: 9, G: 9, B: 9}},
	)
	return d
}

func at(t *testing.T, d *doc.Doc, x int) color.NRGBA {
	t.Helper()
	img := Composite(d, 0)
	return img.NRGBAAt(x, 0)
}

func TestCompositeSingleLayerKeepsPaletteColors(t *testing.T) {
	d := testDoc(t)
	d.Cels[doc.CelKey{}] = &doc.Cel{Pix: []doc.Index{1, 3}}
	img := Composite(d, 0)
	want := []byte{255, 0, 0, 255, 255, 255, 255, 128}
	if !slices.Equal(img.Pix, want) {
		t.Fatalf("pix %v, want %v", img.Pix, want)
	}
}

func TestCompositeTransparentIsZero(t *testing.T) {
	d := testDoc(t)
	d.Cels[doc.CelKey{}] = &doc.Cel{Pix: []doc.Index{4, 0}}
	img := Composite(d, 0)
	if !slices.Equal(img.Pix, make([]byte, 8)) {
		t.Fatalf("pix %v, want all zero", img.Pix)
	}
}

func TestCompositeStacksVisibleLayers(t *testing.T) {
	d := testDoc(t)
	d.Layers = append(d.Layers, doc.NewLayer("top"), doc.NewLayer("hidden"))
	d.Layers[2].Visible = false
	d.Cels[doc.CelKey{Layer: 0}] = &doc.Cel{Pix: []doc.Index{1, 1}}
	d.Cels[doc.CelKey{Layer: 1}] = &doc.Cel{Pix: []doc.Index{2, 3}}
	d.Cels[doc.CelKey{Layer: 2}] = &doc.Cel{Pix: []doc.Index{2, 2}}
	if got, want := at(t, d, 0), (color.NRGBA{B: 255, A: 255}); got != want {
		t.Errorf("opaque over opaque: %v, want %v", got, want)
	}
	// White at alpha 128 over opaque red: 255*128/255 + 255*127/255.
	if got, want := at(t, d, 1), (color.NRGBA{R: 255, G: 128, B: 128, A: 255}); got != want {
		t.Errorf("half white over red: %v, want %v", got, want)
	}
}

func TestCompositeLayerOpacity(t *testing.T) {
	d := testDoc(t)
	d.Layers = append(d.Layers, doc.NewLayer("top"))
	d.Layers[1].Opacity = 51 // 20%
	d.Cels[doc.CelKey{Layer: 1}] = &doc.Cel{Pix: []doc.Index{2, 3}}
	if got, want := at(t, d, 0), (color.NRGBA{B: 255, A: 51}); got != want {
		t.Errorf("blue at 20%%: %v, want %v", got, want)
	}
	// 128 * 51 / 255 = 25.6, rounded to 26.
	if got, want := at(t, d, 1), (color.NRGBA{R: 255, G: 255, B: 255, A: 26}); got != want {
		t.Errorf("haze at 20%%: %v, want %v", got, want)
	}
	d.Cels[doc.CelKey{Layer: 0}] = &doc.Cel{Pix: []doc.Index{1, 1}}
	// Blue at alpha 51 over opaque red: red 255*204/255, blue 255*51/255.
	if got, want := at(t, d, 0), (color.NRGBA{R: 204, B: 51, A: 255}); got != want {
		t.Errorf("blue at 20%% over red: %v, want %v", got, want)
	}
	d.Layers[1].Opacity = 0
	if got, want := at(t, d, 0), (color.NRGBA{R: 255, A: 255}); got != want {
		t.Errorf("opacity 0: %v, want %v", got, want)
	}
}

func TestCompositeOverTranslucent(t *testing.T) {
	d := testDoc(t)
	d.Layers = append(d.Layers, doc.NewLayer("top"))
	d.Cels[doc.CelKey{Layer: 0}] = &doc.Cel{Pix: []doc.Index{3, 0}}
	d.Cels[doc.CelKey{Layer: 1}] = &doc.Cel{Pix: []doc.Index{3, 0}}
	// Two layers of alpha 128: a = 128 + 128*127/255 = 191.75, rounded to 192.
	if got, want := at(t, d, 0), (color.NRGBA{R: 255, G: 255, B: 255, A: 192}); got != want {
		t.Errorf("haze over haze: %v, want %v", got, want)
	}
}

func TestCompositeFollowsLinksAndFrames(t *testing.T) {
	d := testDoc(t)
	d.Frames = append(d.Frames, doc.Frame{DurationMS: 100})
	d.Cels[doc.CelKey{Frame: 0}] = &doc.Cel{Pix: []doc.Index{1, 0}}
	d.Cels[doc.CelKey{Frame: 1}] = &doc.Cel{Linked: true, LinkFrame: 0}
	img := Composite(d, 1)
	if got, want := img.NRGBAAt(0, 0), (color.NRGBA{R: 255, A: 255}); got != want {
		t.Errorf("linked cel: %v, want %v", got, want)
	}
}

// blendDoc has a backdrop layer with a mid color on pixel 0 and nothing on
// pixel 1, and a top layer with a mid color on both, in the given mode.
func blendDoc(t *testing.T, mode string, opacity uint8) *doc.Doc {
	t.Helper()
	d := testDoc(t)
	d.Palette.Entries = append(d.Palette.Entries,
		doc.Entry{Key: "p", Name: "plum", Color: doc.RGBA{R: 200, G: 100, B: 50, A: 255}},
		doc.Entry{Key: "q", Name: "sky", Color: doc.RGBA{R: 100, G: 150, B: 250, A: 255}})
	d.Layers = append(d.Layers, doc.NewLayer("top"))
	d.Layers[1].Blend, d.Layers[1].Opacity = mode, opacity
	d.Cels[doc.CelKey{Layer: 0}] = &doc.Cel{Pix: []doc.Index{5, 0}} // plum
	d.Cels[doc.CelKey{Layer: 1}] = &doc.Cel{Pix: []doc.Index{6, 6}} // sky
	return d
}

func TestCompositeBlendModes(t *testing.T) {
	tests := []struct {
		mode     string
		opacity  uint8
		over     color.NRGBA // pixel 0: sky over plum
		overNone color.NRGBA // pixel 1: sky over nothing
	}{
		{"normal", 255, color.NRGBA{R: 100, G: 150, B: 250, A: 255}, color.NRGBA{R: 100, G: 150, B: 250, A: 255}},
		{"multiply", 255, color.NRGBA{R: 78, G: 59, B: 49, A: 255}, color.NRGBA{R: 100, G: 150, B: 250, A: 255}},
		{"screen", 255, color.NRGBA{R: 222, G: 191, B: 251, A: 255}, color.NRGBA{R: 100, G: 150, B: 250, A: 255}},
		{"add", 255, color.NRGBA{R: 255, G: 250, B: 255, A: 255}, color.NRGBA{R: 100, G: 150, B: 250, A: 255}},
		{"multiply", 128, color.NRGBA{R: 139, G: 79, B: 49, A: 255}, color.NRGBA{R: 100, G: 150, B: 250, A: 128}},
	}
	for _, tt := range tests {
		t.Run(tt.mode, func(t *testing.T) {
			img := Composite(blendDoc(t, tt.mode, tt.opacity), 0)
			if got := img.NRGBAAt(0, 0); got != tt.over {
				t.Errorf("over a backdrop: %v, want %v", got, tt.over)
			}
			if got := img.NRGBAAt(1, 0); got != tt.overNone {
				t.Errorf("over nothing: %v, want %v", got, tt.overNone)
			}
		})
	}
}

func TestCompositeWithOptions(t *testing.T) {
	d := blendDoc(t, "normal", 255)
	d.Layers[1].Visible = false
	if got := CompositeWith(d, 0, Options{}).NRGBAAt(0, 0); got != (color.NRGBA{R: 200, G: 100, B: 50, A: 255}) {
		t.Errorf("hidden layer drawn: %v", got)
	}
	if got := CompositeWith(d, 0, Options{IncludeHidden: true}).NRGBAAt(0, 0); got != (color.NRGBA{R: 100, G: 150, B: 250, A: 255}) {
		t.Errorf("IncludeHidden: %v", got)
	}
	if got := CompositeWith(d, 0, Options{Layers: []int{1}, IncludeHidden: true}).NRGBAAt(1, 0); got.A != 255 {
		t.Errorf("only layer 1: %v", got)
	}
	if got := CompositeWith(d, 0, Options{Layers: []int{0}}).NRGBAAt(1, 0); got.A != 0 {
		t.Errorf("only layer 0 should leave pixel 1 empty: %v", got)
	}
}

func TestOnion(t *testing.T) {
	d := testDoc(t)
	d.Frames = append(d.Frames, doc.Frame{DurationMS: 100}, doc.Frame{DurationMS: 100})
	d.Cels[doc.CelKey{Frame: 0}] = &doc.Cel{Pix: []doc.Index{1, 0}} // red on pixel 0
	d.Cels[doc.CelKey{Frame: 1}] = &doc.Cel{Pix: []doc.Index{0, 2}} // blue on pixel 1
	d.Cels[doc.CelKey{Frame: 2}] = &doc.Cel{Pix: []doc.Index{2, 0}} // blue on pixel 0

	img := Onion(d, 1, 1, 1, Options{})
	// Pixel 0 is empty in frame 1 and filled in both neighbors; the nearer
	// frame after is drawn last, over the one before.
	if got := img.NRGBAAt(0, 0); got.A <= onionAlpha || got.B <= got.R {
		t.Errorf("ghost of frame 2 over frame 0: %v", got)
	}
	// Pixel 1 is the shown frame's own, untouched.
	if got := img.NRGBAAt(1, 0); got != (color.NRGBA{B: 255, A: 255}) {
		t.Errorf("own pixel: %v", got)
	}
	// One frame back only: red ghost, and none past the first frame.
	if got := Onion(d, 1, 1, 0, Options{}).NRGBAAt(0, 0); got != (color.NRGBA{R: 0xe0, G: 0x50, B: 0x50, A: onionAlpha}) {
		t.Errorf("before ghost: %v", got)
	}
	if got := Onion(d, 0, 2, 0, Options{}).NRGBAAt(1, 0); got.A != 0 {
		t.Errorf("a ghost past the first frame: %v", got)
	}
	// Two frames away is half as strong.
	d.Cels[doc.CelKey{Frame: 0}] = &doc.Cel{Pix: []doc.Index{1, 1}}
	d.Cels[doc.CelKey{Frame: 1}] = &doc.Cel{}
	if got := Onion(d, 2, 2, 0, Options{}).NRGBAAt(1, 0); got.A != onionAlpha/2 {
		t.Errorf("a ghost two frames away: %v", got)
	}
}

// A reference shows to whoever draws, and is no part of the art.
func TestReference(t *testing.T) {
	d := blendDoc(t, "normal", 255)
	d.Layers[1].Reference = true
	want := color.NRGBA{R: 200, G: 100, B: 50, A: 255}
	if got := Composite(d, 0).NRGBAAt(0, 0); got == want {
		t.Error("a viewer doesn't show the reference")
	}
	if got := Art(d, 0).NRGBAAt(0, 0); got != want {
		t.Errorf("the art has %v, want %v", got, want)
	}
	d.Frames = append(d.Frames, doc.Frame{DurationMS: 100})
	if got := Onion(d, 1, 1, 0, Options{Layers: []int{1}}).NRGBAAt(0, 0); got.A != 0 {
		t.Errorf("a ghost of the reference: %v", got)
	}
}
