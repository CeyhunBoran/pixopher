package render

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"image"
	"io"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/golden"
)

func TestKittyGeometry(t *testing.T) {
	d := viewDoc(t)
	img, _ := Composite(d, 0)
	// 10x6 cells of 2x4 pixels is a 20x24 pixel screen; the 6x5 canvas at
	// zoom 2 is 12x10 pixels, centered at (4, 7).
	f, ok := Kitty(img, View{Zoom: 2}, BgDark, nil, 10, 6, 2, 4)
	if !ok {
		t.Fatal("nothing on screen")
	}
	if f.Col != 2 || f.Row != 1 || f.Cols != 6 || f.Rows != 4 {
		t.Fatalf("cells = col %d row %d, %dx%d; want 2,1 6x4", f.Col, f.Row, f.Cols, f.Rows)
	}
	if got := f.Img.Rect; got.Dx() != 12 || got.Dy() != 16 {
		t.Fatalf("image is %v, want 12x16", got)
	}
	at := func(x, y int) [4]uint8 {
		o := (y*12 + x) * 4
		return [4]uint8{f.Img.Pix[o], f.Img.Pix[o+1], f.Img.Pix[o+2], f.Img.Pix[o+3]}
	}
	// Canvas pixel (1,0) is red and covers screen pixels x 6..7, y 7..8,
	// which are image pixels x 2..3, y 3..4.
	for _, p := range [][2]int{{2, 3}, {3, 3}, {2, 4}, {3, 4}} {
		if got := at(p[0], p[1]); got != [4]uint8{200, 40, 40, 255} {
			t.Errorf("image pixel %v = %v, want the red of canvas pixel 1,0", p, got)
		}
	}
	// Canvas pixel (0,0) is transparent: the dark background shows.
	if got := at(0, 3); got != [4]uint8{32, 32, 32, 255} {
		t.Errorf("transparent canvas pixel = %v, want the dark background", got)
	}
	// The rows above the canvas, inside the first cell row, are outside it.
	if got := at(0, 0); got[3] != 0 {
		t.Errorf("pixel outside the canvas = %v, want transparent", got)
	}
}

func TestKittyCheckerMatchesHalfblock(t *testing.T) {
	d := viewDoc(t)
	img, _ := Composite(d, 0)
	// Cells of 1x2 pixels make a screen pixel a half-cell, so the image is
	// the halfblock picture and its checker has the same squares.
	f, _ := Kitty(img, View{Zoom: 2}, BgChecker, nil, 14, 6, 1, 2)
	const ox, oy = 1, 1 // the 12x10 canvas is centered on the 14x12 screen
	for y := range f.Img.Rect.Dy() {
		for x := range f.Img.Rect.Dx() {
			ux, uy := f.Col+x, f.Row*2+y // the screen unit this image pixel is
			cx, cy := (ux-ox)/2, (uy-oy)/2
			if ux < ox || uy < oy || cx >= d.W || cy >= d.H || img.Pix[(cy*d.W+cx)*4+3] != 0 {
				continue
			}
			want := BgChecker.color(ux, uy)
			o := (y*f.Img.Rect.Dx() + x) * 4
			if got := [3]uint8{f.Img.Pix[o], f.Img.Pix[o+1], f.Img.Pix[o+2]}; got != want {
				t.Fatalf("screen unit %d,%d = %v, want checker %v", ux, uy, got, want)
			}
		}
	}
}

func TestKittyFlashAndPan(t *testing.T) {
	d := viewDoc(t)
	img, _ := Composite(d, 0)
	fl := NewFlash(d.W, d.H)
	fl.Add(1, 0)
	f, _ := Kitty(img, View{Zoom: 1}, BgDark, fl, 6, 5, 1, 1)
	o := (0*f.Img.Rect.Dx() + 1) * 4
	if got, want := [3]uint8{f.Img.Pix[o], f.Img.Pix[o+1], f.Img.Pix[o+2]}, flashColor([3]uint8{200, 40, 40}); got != want {
		t.Errorf("flashed pixel = %v, want %v", got, want)
	}
	// Panned to 4,3 at zoom 2 in a window that holds 2x2 canvas pixels: the
	// image is exactly the window, and the first pixel is canvas (4,3), "."
	// over the background.
	f, ok := Kitty(img, View{Zoom: 2, X: 4, Y: 3}, BgDark, nil, 4, 4, 1, 1)
	if !ok || f.Cols != 4 || f.Rows != 4 || f.Col != 0 || f.Row != 0 {
		t.Fatalf("panned frame = %+v", f)
	}
	if got := f.Img.Pix[0:3]; !bytes.Equal(got, []byte{32, 32, 32}) {
		t.Errorf("canvas (4,3) = %v, want the dark background", got)
	}
	// Canvas (5,3) is translucent white: blended over the dark background.
	if got := f.Img.Pix[2*4 : 2*4+3]; !bytes.Equal(got, []byte{144, 144, 144}) {
		t.Errorf("canvas (5,3) = %v, want 144", got)
	}
}

func TestKittyCutsAtTheLimitOfPlaceholders(t *testing.T) {
	d, err := doc.New(400, 2)
	if err != nil {
		t.Fatal(err)
	}
	img, _ := Composite(d, 0)
	f, ok := Kitty(img, View{Zoom: 1}, BgDark, nil, 400, 2, 1, 1)
	if !ok || f.Cols != maxKittyCells || f.Img.Rect.Dx() != maxKittyCells {
		t.Fatalf("cols = %d, image %v; want %d", f.Cols, f.Img.Rect, maxKittyCells)
	}
	if _, ok := Kitty(img, View{Zoom: 1}, BgDark, nil, 0, 2, 1, 1); ok {
		t.Error("a screen without cells shows a frame")
	}
}

// chunks splits a run of graphics commands into its options and payloads.
func chunks(t *testing.T, s string) (opts, payload []string) {
	t.Helper()
	for c := range strings.SplitSeq(strings.TrimSuffix(s, "\x1b\\"), "\x1b\\") {
		body, ok := strings.CutPrefix(c, "\x1b_G")
		if !ok {
			t.Fatalf("%q is not a graphics command", c)
		}
		o, p, _ := strings.Cut(body, ";")
		opts, payload = append(opts, o), append(payload, p)
	}
	return opts, payload
}

func TestKittyUploadRoundTrip(t *testing.T) {
	// Pixels that do not compress, so that the upload needs several chunks.
	pix := make([]byte, 64*64*4)
	for i, s := 0, uint32(1); i < len(pix); i++ {
		s = s*1664525 + 1013904223
		pix[i] = byte(s >> 24)
	}
	f := KittyFrame{Col: 3, Row: 2, Cols: 8, Rows: 4, Img: &image.NRGBA{Pix: pix, Stride: 64 * 4, Rect: image.Rect(0, 0, 64, 64)}}
	opts, payload := chunks(t, KittyUpload(KittyID, f, false))
	if len(opts) < 3 {
		t.Fatalf("%d chunks, want several", len(opts))
	}
	if want := "a=T,U=1,f=32,s=64,v=64,i=5265488,c=8,r=4,q=2,o=z,m=1"; opts[0] != want {
		t.Errorf("first chunk options = %q, want %q", opts[0], want)
	}
	var b64 strings.Builder
	for i, o := range opts {
		if len(payload[i]) > 4096 {
			t.Errorf("chunk %d has %d characters", i, len(payload[i]))
		}
		if i > 0 && i < len(opts)-1 && o != "m=1" {
			t.Errorf("chunk %d options = %q, want m=1", i, o)
		}
		b64.WriteString(payload[i])
	}
	if last := opts[len(opts)-1]; last != "m=0" {
		t.Errorf("last chunk options = %q, want m=0", last)
	}
	raw, err := base64.StdEncoding.DecodeString(b64.String())
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(zr)
	if err != nil || !bytes.Equal(got, pix) {
		t.Errorf("the payload does not inflate to the pixels (err %v)", err)
	}
}

func TestKittyTmuxWrap(t *testing.T) {
	f := KittyFrame{Cols: 1, Rows: 1, Img: image.NewNRGBA(image.Rect(0, 0, 2, 2))}
	plain, wrapped := KittyUpload(KittyID, f, false), KittyUpload(KittyID, f, true)
	inner, ok := strings.CutPrefix(wrapped, "\x1bPtmux;")
	if !ok || !strings.HasSuffix(inner, "\x1b\\") {
		t.Fatalf("not a tmux passthrough: %q", wrapped)
	}
	inner = strings.ReplaceAll(strings.TrimSuffix(inner, "\x1b\\"), "\x1b\x1b", "\x1b")
	if inner != plain {
		t.Errorf("unwrapped = %q, want %q", inner, plain)
	}
	if got := KittyDelete(KittyID, true); !strings.HasPrefix(got, "\x1bPtmux;") {
		t.Errorf("delete is not wrapped: %q", got)
	}
}

func TestKittyGolden(t *testing.T) {
	d := viewDoc(t)
	img, _ := Composite(d, 0)
	f, _ := Kitty(img, View{Zoom: 1}, BgChecker, nil, 8, 4, 2, 2)
	var b strings.Builder
	fmt.Fprintf(&b, "# the frame\ncol %d row %d, %dx%d cells, image %dx%d px\n",
		f.Col, f.Row, f.Cols, f.Rows, f.Img.Rect.Dx(), f.Img.Rect.Dy())
	b.WriteString("\n# upload (uncompressed, one chunk)\n")
	b.WriteString(strings.ReplaceAll(kittyTransmit(KittyID, f, f.Img.Pix, false, false), "\x1b", `\e`))
	b.WriteString("\n# upload in tmux\n")
	b.WriteString(strings.ReplaceAll(kittyTransmit(KittyID, f, f.Img.Pix[:8], false, true), "\x1b", `\e`))
	b.WriteString("\n# delete\n")
	b.WriteString(strings.ReplaceAll(KittyDelete(KittyID, false), "\x1b", `\e`))
	b.WriteString("\n# placeholder rows (8 rows on screen)\n")
	for _, r := range KittyRows(KittyID, f, 8) {
		b.WriteString(strings.ReplaceAll(r, "\x1b", `\e`) + "|\n")
	}
	golden.Check(t, "testdata/kitty.golden", []byte(b.String()))
}
