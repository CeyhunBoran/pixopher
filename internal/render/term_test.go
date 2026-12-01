package render

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/golden"
)

// viewDoc is a 6x5 document (an odd height, so the last cell row is half
// empty at zoom 1) with transparent pixels, two opaque colors and one
// translucent one, drawn from scratch (h is translucent white):
//
//	.aa.b.
//	aha.bb
//	...h..
//	b.aa.h
//	bb..aa
func viewDoc(t *testing.T) *doc.Doc {
	t.Helper()
	d, err := doc.New(6, 5)
	if err != nil {
		t.Fatal(err)
	}
	d.Palette.Entries = append(d.Palette.Entries,
		doc.Entry{Key: "a", Name: "red", Color: doc.RGBA{R: 200, G: 40, B: 40, A: 255}},
		doc.Entry{Key: "b", Name: "blue", Color: doc.RGBA{R: 40, G: 60, B: 220, A: 255}},
		doc.Entry{Key: "h", Name: "haze", Color: doc.RGBA{R: 255, G: 255, B: 255, A: 128}},
	)
	rows := []string{
		".aa.b.",
		"aha.bb",
		"...h..",
		"b.aa.h",
		"bb..aa",
	}
	pix := make([]doc.Index, 0, 30)
	for _, r := range rows {
		for _, c := range r {
			i, ok := d.Palette.ByKey(string(c))
			if !ok {
				t.Fatalf("no key %q", c)
			}
			pix = append(pix, i)
		}
	}
	d.Cels[doc.CelKey{}] = &doc.Cel{Pix: pix}
	return d
}

// visible makes escape sequences readable in golden files.
func visible(lines []string) string {
	return strings.ReplaceAll(strings.Join(lines, "\n")+"\n", "\x1b", `\e`)
}

func TestHalfblockGolden(t *testing.T) {
	d := viewDoc(t)
	img, _ := Composite(d, 0)
	var b strings.Builder
	for _, c := range []struct {
		name       string
		v          View
		bg         Background
		cols, rows int
	}{
		{"zoom 1 checker, 3 rows for 5 pixels", View{Zoom: 1}, BgChecker, 6, 3},
		{"zoom 1 dark", View{Zoom: 1}, BgDark, 6, 3},
		{"zoom 1 light", View{Zoom: 1}, BgLight, 6, 3},
		{"zoom 2 checker, centered", View{Zoom: 2}, BgChecker, 14, 6},
		{"zoom 3 panned to 2,1, cut at the edges", View{Zoom: 3, X: 2, Y: 1}, BgChecker, 8, 3},
	} {
		fmt.Fprintf(&b, "# %s (%dx%d cells)\n%s\n", c.name, c.cols, c.rows,
			visible(Halfblock(img, c.v.Clamp(d.W, d.H, c.cols, c.rows*2), c.bg, nil, c.cols, c.rows)))
	}
	golden.Check(t, "testdata/halfblock.golden", []byte(b.String()))
}

func TestHalfblockBlendsTranslucentPixelsOverTheBackground(t *testing.T) {
	d := viewDoc(t)
	img, _ := Composite(d, 0)
	// Pixel (3,2) is white at alpha 128. Over the light background (238)
	// it is (255*128 + 238*127 + 127) / 255 = 247; over dark (32) it is
	// (255*128 + 32*127 + 127) / 255 = 144.
	for _, c := range []struct {
		bg   Background
		want string
	}{{BgLight, "247;247;247"}, {BgDark, "144;144;144"}} {
		// At zoom 1 pixel (3,2) is the top half of cell (3,1).
		line := Halfblock(img, View{Zoom: 1}, c.bg, nil, 6, 3)[1]
		if !strings.Contains(line, "38;2;"+c.want+"m") {
			t.Errorf("%v: translucent pixel is not %s in %q", c.bg, c.want, line)
		}
	}
}

func TestHalfblockLeavesOutsideTheCanvasToTheTerminal(t *testing.T) {
	d := viewDoc(t)
	img, _ := Composite(d, 0)
	rows := Halfblock(img, View{Zoom: 1}, BgDark, nil, 6, 3)
	// The 6th unit is below the canvas, so the last cell row has only top
	// halves and no background is set on it.
	if strings.Contains(rows[2], "48;2;") {
		t.Errorf("last row %q sets a background", rows[2])
	}
	// A half cell next to a cell that has a bg goes back to the default.
	if !strings.Contains(Halfblock(img, View{Zoom: 2}, BgDark, nil, 14, 6)[1], "\x1b[49m") {
		t.Error("the cell after the canvas does not reset the background")
	}
	for _, r := range rows {
		if !strings.HasSuffix(r, "\x1b[0m") {
			t.Errorf("row %q does not end with a reset", r)
		}
	}
	// A screen far bigger than the canvas pads with plain spaces.
	big := Halfblock(img, View{Zoom: 1}, BgDark, nil, 20, 10)
	if got := big[0]; got != strings.Repeat(" ", 20)+"\x1b[0m" {
		t.Errorf("padding row = %q", got)
	}
}

func TestASCIIGolden(t *testing.T) {
	d := viewDoc(t)
	pix := d.Pixels(0, 0)
	var b strings.Builder
	for _, c := range []struct {
		name       string
		v          View
		cols, rows int
	}{
		{"zoom 1", View{Zoom: 1}, 6, 5},
		{"zoom 2, centered", View{Zoom: 2}, 16, 12},
		{"zoom 1 panned to 2,1 in a 3x3 window", View{Zoom: 1, X: 2, Y: 1}, 3, 3},
	} {
		fmt.Fprintf(&b, "# %s (%dx%d)\n%s\n", c.name, c.cols, c.rows,
			strings.Join(ASCII(d, pix, c.v.Clamp(d.W, d.H, c.cols, c.rows), nil, c.cols, c.rows), "\n"))
	}
	golden.Check(t, "testdata/ascii.golden", []byte(b.String()))
}

func TestASCIIKeyWidthTwoAndEmptyCel(t *testing.T) {
	d, err := doc.New(2, 1)
	if err != nil {
		t.Fatal(err)
	}
	d.KeyWidth = 2
	d.Palette = doc.NewPalette(2)
	d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: "ab", Name: "x", Color: doc.RGBA{A: 255}})
	if got := ASCII(d, []doc.Index{1, 0}, View{Zoom: 1}, nil, 4, 1); got[0] != "ab.." {
		t.Errorf("key width 2 = %q", got[0])
	}
	if got := ASCII(d, nil, View{Zoom: 1}, nil, 4, 1); got[0] != "...." {
		t.Errorf("empty cel = %q", got[0])
	}
	// Two units of width 2 need 4 columns; with 3 only one pixel is shown.
	if got := ASCII(d, []doc.Index{1, 0}, View{Zoom: 1}, nil, 3, 1); got[0] != "ab" {
		t.Errorf("narrow = %q", got[0])
	}
}

func TestFlashSet(t *testing.T) {
	var none *Flash
	if none.Has(0, 0) || none.Len() != 0 {
		t.Error("a nil flash is not empty")
	}
	none.Add(1, 1) // must not panic
	f := NewFlash(3, 2)
	f.Add(1, 1)
	f.Add(1, 1)
	f.Add(-1, 0)
	f.Add(3, 0)
	f.Add(0, 2)
	if !f.Has(1, 1) || f.Has(0, 0) || f.Has(-1, 0) || f.Has(3, 1) || f.Len() != 1 {
		t.Errorf("flash has %d pixels, (1,1)=%v", f.Len(), f.Has(1, 1))
	}
}

// TestFlashContrasts: a flashed pixel is pulled toward white, or toward
// black when it is light, whatever it is drawn on (D92).
func TestFlashContrasts(t *testing.T) {
	d := viewDoc(t)
	img, _ := Composite(d, 0)
	f := NewFlash(d.W, d.H)
	f.Add(1, 0) // red (200,40,40): dark, so toward white
	f.Add(4, 0) // blue (40,60,220): dark, so toward white
	f.Add(3, 2) // translucent white over a light background: light, so toward black
	plain := Halfblock(img, View{Zoom: 1}, BgLight, nil, 6, 3)
	lit := Halfblock(img, View{Zoom: 1}, BgLight, f, 6, 3)
	if plain[0] == lit[0] || plain[1] == lit[1] {
		t.Fatal("the flash changed nothing")
	}
	for _, want := range []string{"38;2;227;147;147m", "38;2;147;157;237m"} {
		if !strings.Contains(lit[0], want) {
			t.Errorf("row 0 lacks %s: %q", want, lit[0])
		}
	}
	// 247 pulled halfway to black is 123.
	if !strings.Contains(lit[1], "38;2;123;123;123m") {
		t.Errorf("a light pixel is not darkened: %q", lit[1])
	}
	if plain[2] != lit[2] {
		t.Error("a row with no flashed pixel changed")
	}
	golden.Check(t, "testdata/flash.golden", []byte(visible(lit)+visible(ASCII(d, d.Pixels(0, 0), View{Zoom: 1}, f, 6, 5))))
}

func TestANSIFrame(t *testing.T) {
	d := viewDoc(t)
	img, _ := Composite(d, 0)
	full := image.Rect(0, 0, 6, 5)
	// Zoom 1 is what `watch` draws for the same pixels in a 6x3 window.
	if got, want := ANSI(img, full, 1, BgChecker), Halfblock(img, View{Zoom: 1}, BgChecker, nil, 6, 3); !slices.Equal(got, want) {
		t.Errorf("ANSI differs from Halfblock:\n%s\n%s", visible(got), visible(want))
	}
	var b strings.Builder
	for _, c := range []struct {
		name string
		area image.Rectangle
		zoom int
		bg   Background
	}{
		{"all, zoom 1", full, 1, BgChecker},
		{"all, zoom 2, dark", full, 2, BgDark},
		{"region 2,1 3x3, zoom 1, light", image.Rect(2, 1, 5, 4), 1, BgLight},
		{"region reaching past the canvas is clipped", image.Rect(4, 3, 20, 20), 1, BgDark},
		{"one pixel at zoom 3", image.Rect(1, 1, 2, 2), 3, BgDark},
	} {
		rows := ANSI(img, c.area, c.zoom, c.bg)
		fmt.Fprintf(&b, "# %s (%d rows)\n%s\n", c.name, len(rows), visible(rows))
	}
	golden.Check(t, "testdata/ansi.golden", []byte(b.String()))
	if got := ANSI(img, image.Rect(10, 10, 12, 12), 1, BgDark); got != nil {
		t.Errorf("an area off the canvas gave %q", got)
	}
	// An out-of-range zoom is held to the limits.
	if got := ANSI(img, full, 0, BgDark); !slices.Equal(got, ANSI(img, full, 1, BgDark)) {
		t.Error("zoom 0 is not zoom 1")
	}
}
