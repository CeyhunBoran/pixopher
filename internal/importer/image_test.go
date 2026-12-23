package importer

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

func testImage(t *testing.T, name string, all bool) *Image {
	t.Helper()
	im, err := ReadImage(name, testFile(t, name), all)
	if err != nil {
		t.Fatal(err)
	}
	return im
}

func testFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "images", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// letters builds an image from rows of letters, . for clear.
func letters(rows ...string) *Image {
	im := &Image{W: len(rows[0]), H: len(rows), Frames: make([]Picture, 1)}
	for _, r := range rows {
		for _, c := range []byte(r) {
			v := doc.RGBA{}
			if c != '.' {
				v = rgb(c*37, c*91, c*53)
			}
			im.Frames[0].Pix = append(im.Frames[0].Pix, v)
		}
	}
	return im
}

func same(a, b *Image) bool {
	return a.W == b.W && a.H == b.H && slices.EqualFunc(a.Frames, b.Frames, func(p, q Picture) bool { return slices.Equal(p.Pix, q.Pix) })
}

// Every format gives the same sprite back: exactly from a lossless file, and
// close to it from a lossy one.
func TestReadImage(t *testing.T) {
	gem := testImage(t, "gem.png", false)
	if gem.W != 8 || gem.H != 8 || gem.Frames[0].Pix[2] != rgb(26, 28, 44) || gem.Frames[0].Pix[0] != (doc.RGBA{}) {
		t.Fatalf("gem.png: %dx%d %v", gem.W, gem.H, gem.Frames[0].Pix[:3])
	}
	if got := testImage(t, "lossless.webp", false); !same(got, gem) {
		t.Errorf("lossless.webp differs from the png: %v", got.Frames[0].Pix)
	}
	for _, name := range []string{"gem4x.jpg", "lossy.webp"} {
		im := testImage(t, name, false)
		if n := im.FindScale(); im.W != 32 || n != 4 {
			t.Errorf("%s: %dx%d, enlarged %d times", name, im.W, im.H, n)
			continue
		}
		im.Shrink(8, 8)
		for i, c := range im.Frames[0].Pix {
			want := gem.Frames[0].Pix[i]
			if want.A == 0 {
				want = rgb(244, 244, 244) // the file has a white background
			}
			// Lossy files store color at half the size, so allow a good deal.
			if differ(c, want) > 60 {
				t.Errorf("%s: pixel %d is %v, want about %v", name, i, c, want)
			}
		}
	}
}

func TestReadGIF(t *testing.T) {
	im := testImage(t, "roll.gif", true)
	if len(im.Frames) != 3 || im.Skipped != 0 || im.Frames[0].MS != 100 || im.Frames[1].MS != 80 || im.Frames[2].MS != 200 {
		t.Fatalf("%d frames, %d skipped, %d ms first", len(im.Frames), im.Skipped, im.Frames[0].MS)
	}
	sheet := testImage(t, "sheet.png", false)
	if err := sheet.Split(2, 2); err != nil || !same(sheet, im) {
		t.Errorf("the sheet's frames differ from the GIF's (%v): %d frames", err, len(sheet.Frames))
	}
	if first := testImage(t, "roll.gif", false); len(first.Frames) != 1 || first.Skipped != 2 || !slices.Equal(first.Frames[0].Pix, im.Frames[0].Pix) {
		t.Errorf("without all: %d frames, %d skipped", len(first.Frames), first.Skipped)
	}
}

// Frames that only store what changed are put together, by the way each one
// says to clean up after itself.
func TestGIFDisposal(t *testing.T) {
	pal := color.Palette{color.NRGBA{}, color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}}
	part := func(x int, v uint8) *image.Paletted {
		p := image.NewPaletted(image.Rect(x, 0, x+1, 1), pal)
		p.Pix[0] = v
		return p
	}
	full := image.NewPaletted(image.Rect(0, 0, 4, 1), pal)
	full.Pix[0] = 1
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, &gif.GIF{
		Image:    []*image.Paletted{full, part(1, 1), part(2, 2), part(3, 2)},
		Delay:    []int{5, 5, 5, 5},
		Disposal: []byte{gif.DisposalNone, gif.DisposalBackground, gif.DisposalPrevious, gif.DisposalNone},
	}); err != nil {
		t.Fatal(err)
	}
	im, err := ReadImage("x.gif", b.Bytes(), true)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range im.Frames {
		s := ""
		for _, c := range p.Pix {
			switch {
			case c.R > 0:
				s += "r"
			case c.B > 0:
				s += "b"
			default:
				s += "."
			}
		}
		got = append(got, s)
	}
	if want := []string{"r...", "rr..", "r.b.", "r..b"}; !slices.Equal(got, want) {
		t.Errorf("frames %v, want %v", got, want)
	}
}

// A phone stores a turned photo with a note that says how to turn it back.
func TestJPEGOrientation(t *testing.T) {
	data := testFile(t, "ball.jpg")
	flat := testImage(t, "ball.jpg", false)
	exif := func(order binary.AppendByteOrder, mark string, o uint16) []byte {
		b := append([]byte("Exif\x00\x00"), mark...)
		b = order.AppendUint16(b, 42)
		b = order.AppendUint32(b, 8)
		b = order.AppendUint16(b, 1)
		b = order.AppendUint16(b, 0x112)
		b = order.AppendUint16(b, 3)
		b = order.AppendUint32(b, 1)
		b = order.AppendUint16(b, o)
		b = append(b, 0, 0, 0, 0, 0, 0)
		out := binary.BigEndian.AppendUint16([]byte("\xff\xd8\xff\xe1"), uint16(len(b)+2)) //nolint:gosec // a few bytes
		return append(append(out, b...), data[2:]...)
	}
	at := func(im *Image, x, y int) doc.RGBA { return im.Frames[0].Pix[y*im.W+x] }
	for o, corner := range map[uint16][2]int{1: {0, 0}, 2: {95, 0}, 3: {95, 63}, 4: {0, 63}, 5: {0, 0}, 6: {0, 63}, 7: {95, 63}, 8: {95, 0}, 9: {0, 0}} {
		for mark, order := range map[string]binary.AppendByteOrder{"II": binary.LittleEndian, "MM": binary.BigEndian} {
			im, err := ReadImage("x.jpg", exif(order, mark, o), false)
			if err != nil {
				t.Fatal(err)
			}
			w, h := 96, 64
			if o >= 5 && o <= 8 {
				w, h = h, w
			}
			if im.W != w || im.H != h || at(im, 0, 0) != at(flat, corner[0], corner[1]) {
				t.Errorf("orientation %d %s: %dx%d, its first pixel is %v", o, mark, im.W, im.H, at(im, 0, 0))
			}
		}
	}
}

func TestReadImageErrors(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	huge := bytes.Clone(b.Bytes())
	binary.BigEndian.PutUint32(huge[16:], 1<<20)
	binary.BigEndian.PutUint32(huge[20:], 1<<20)
	// The header's checksum covers the size.
	binary.BigEndian.PutUint32(huge[29:], crc(huge[12:29]))
	anim := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x02"), make([]byte, 9)...)
	for name, tt := range map[string]struct {
		data []byte
		code errs.Code
		msg  string
	}{
		"empty": {nil, errs.UnsupportedFormat, "not a PNG, GIF, JPEG or WebP"},
		"text":  {[]byte("hello"), errs.UnsupportedFormat, "not a PNG"},
		"cut":   {b.Bytes()[:40], errs.ParseError, "can't read the image cut: "},
		"huge":  {huge, errs.TooLarge, "more than 67 million pixels"},
		"anim":  {anim, errs.UnsupportedFormat, "animated WebP"},
	} {
		if _, err := ReadImage(name, tt.data, true); code(err) != tt.code || !strings.Contains(err.Error(), tt.msg) {
			t.Errorf("%s: got %v, want %s %q", name, err, tt.code, tt.msg)
		}
	}
}

func crc(b []byte) uint32 {
	c := ^uint32(0)
	for _, x := range b {
		c ^= uint32(x)
		for range 8 {
			c = c>>1 ^ 0xedb88320*(c&1)
		}
	}
	return ^c
}

// TestReadBrokenImage: a file that is cut or changed anywhere is an error or
// another picture, never a panic.
func TestReadBrokenImage(t *testing.T) {
	for _, name := range []string{"gem.png", "roll.gif", "lossless.webp", "lossy.webp"} {
		data := testFile(t, name)
		for i := range data {
			_, _ = ReadImage(name, data[:i], true)
			for _, v := range []byte{0, 1, 0x7f, 0xff} {
				b := bytes.Clone(data)
				b[i] = v
				_, _ = ReadImage(name, b, true)
			}
		}
	}
}

func FuzzReadImage(f *testing.F) {
	for _, name := range []string{"gem.png", "roll.gif", "gem4x.jpg", "lossless.webp", "lossy.webp"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "images", name))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		im, err := ReadImage("x", data, true)
		if err != nil {
			return
		}
		for _, p := range im.Frames {
			if len(p.Pix) != im.W*im.H || im.W < 1 || im.H < 1 {
				t.Fatalf("%dx%d with %d pixels", im.W, im.H, len(p.Pix))
			}
		}
	})
}

func TestFindScale(t *testing.T) {
	big := testImage(t, "gem4x.png", false)
	if big.FindScale() != 4 || big.ExactScale() != 4 {
		t.Errorf("gem4x.png: %d, exact %d", big.FindScale(), big.ExactScale())
	}
	// Saved as a JPEG, however small, it is still 4 times and not 2, the size of
	// the format's own color blocks.
	flat := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for i, c := range big.Frames[0].Pix {
		flat.SetNRGBA(i%32, i/32, color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255})
	}
	for _, q := range []int{40, 60, 80, 95} {
		var b bytes.Buffer
		if err := jpeg.Encode(&b, flat, &jpeg.Options{Quality: q}); err != nil {
			t.Fatal(err)
		}
		im, err := ReadImage("x.jpg", b.Bytes(), false)
		if err != nil || im.FindScale() != 4 {
			t.Errorf("quality %d: %d times, %v", q, im.FindScale(), err)
		}
	}
	big.Shrink(8, 8)
	if !same(big, testImage(t, "gem.png", false)) {
		t.Error("the shrunk image is not the original")
	}
	for _, tt := range []struct {
		want int
		rows []string
	}{
		{1, []string{"ab", "ba"}},
		{1, []string{"aaaa", "aaaa"}}, // one color says nothing
		{2, []string{"aabb", "aabb"}},
		{1, []string{"aabbb", "aabbb", "aaaaa", "aaaaa", "aaaaa"}},
		{3, []string{"aaabbb", "aaabbb", "aaabbb"}},
		{1, []string{"aabb", "aabb", "aaba", "aabb"}},
	} {
		if got := letters(tt.rows...).FindScale(); got != tt.want {
			t.Errorf("%v: %d, want %d", tt.rows, got, tt.want)
		}
	}
	if n := testImage(t, "ball.jpg", false).FindScale(); n != 1 {
		t.Errorf("a photo is enlarged %d times", n)
	}
}

// Blocks that don't start at the corner are found, and only a margin is cut.
func TestFindBlocks(t *testing.T) {
	for name, tt := range map[string]struct {
		rows []string
		want Blocks
		out  []string
	}{
		"margin": {[]string{
			".........",
			".aabbaa..",
			".aabbaa..",
			".bbaabb..",
			".bbaabb..",
			".aaaabb..",
			".aaaabb..",
			".........",
			".........",
		}, Blocks{2, 1, 1}, []string{"aba.", "bab.", "aab.", "...."}},
		"cut art": {[]string{
			"abbaabba",
			"baabbaab",
			"baabbaab",
			"abbaabba",
			"abbaabba",
			"baabbaab",
		}, Blocks{2, 1, 1}, []string{"ababa", "babab", "ababa", "babab"}},
		"one square": {[]string{
			".....",
			".aaa.",
			".aaa.",
			".aaa.",
			".....",
		}, Blocks{N: 1}, nil},
		"real size": {[]string{"abba", "baab", "abab", "bbaa"}, Blocks{N: 1}, nil},
	} {
		im := letters(tt.rows...)
		if got := im.FindBlocks(); got != tt.want {
			t.Errorf("%s: %+v, want %+v", name, got, tt.want)
			continue
		}
		if tt.out == nil {
			continue
		}
		if im.ShrinkBlocks(tt.want); !same(im, letters(tt.out...)) {
			t.Errorf("%s: %dx%d %v, want %v", name, im.W, im.H, im.Frames, tt.out)
		}
	}
	// A screenshot of the fixture comes back as the fixture.
	big, gem := testImage(t, "gem4x.png", false), testImage(t, "gem.png", false)
	const m = 3
	shot := &Image{W: big.W + 2*m, H: big.H + 2*m}
	pix := make([]doc.RGBA, shot.W*shot.H)
	for i := range pix {
		pix[i] = rgb(255, 0, 255)
	}
	for i, c := range big.Frames[0].Pix {
		pix[(i/big.W+m)*shot.W+i%big.W+m] = c
	}
	shot.Frames = []Picture{{Pix: pix}}
	b := shot.FindBlocks()
	if shot.ShrinkBlocks(b); b != (Blocks{4, m, m}) || !same(shot, gem) {
		t.Errorf("the screenshot has %+v and is %dx%d", b, shot.W, shot.H)
	}
}

// Art of real size on a grid of tiles, and a horizon, are no enlarged art, be
// it as a PNG or a JPEG.
func TestFindScaleOfTiles(t *testing.T) {
	tiles, horizon := image.NewNRGBA(image.Rect(0, 0, 32, 32)), image.NewNRGBA(image.Rect(0, 0, 64, 64))
	four := []color.NRGBA{{R: 200, G: 60, B: 40, A: 255}, {R: 40, G: 60, B: 160, A: 255}, {R: 230, G: 220, B: 180, A: 255}, {R: 30, G: 120, B: 60, A: 255}}
	for i := range 32 * 32 {
		x, y := i%32, i/32
		c, n := four[(x/8*3+y/8)%4], uint8((x*7+y*13)%3*10) //nolint:gosec // 0 to 20
		tiles.SetNRGBA(x, y, color.NRGBA{R: c.R + n, G: c.G + n, B: c.B + n, A: 255})
	}
	for i := range 64 * 64 {
		x, y := uint8(i%64), uint8(i/64) //nolint:gosec // below 64
		c := color.NRGBA{R: 60 + x, G: 120 + x/2, B: 200, A: 255}
		if y >= 32 {
			c = color.NRGBA{R: 40, G: 60 + x/2, B: 30, A: 255}
		}
		horizon.SetNRGBA(int(x), int(y), c)
	}
	for name, m := range map[string]image.Image{"tiles": tiles, "horizon": horizon} {
		for _, q := range []int{0, 85, 95} {
			var b bytes.Buffer
			err := png.Encode(&b, m)
			if q > 0 {
				b.Reset()
				err = jpeg.Encode(&b, m, &jpeg.Options{Quality: q})
			}
			if err != nil {
				t.Fatal(err)
			}
			im, err := ReadImage(name, b.Bytes(), false)
			if err != nil {
				t.Fatal(err)
			}
			if n := im.FindScale(); n != 1 {
				t.Errorf("%s at quality %d: %d times", name, q, n)
			}
		}
	}
}

func TestShrink(t *testing.T) {
	im := letters("aab..c", "aab...", "abb...")
	im.Shrink(2, 1)
	if want := letters("a."); !same(im, want) {
		t.Errorf("got %v, want %v", im.Frames[0].Pix, want.Frames[0].Pix)
	}
	for _, tt := range [][6]int{
		{96, 64, 48, 48, 48, 32},
		{96, 64, 10, 48, 10, 7},
		{64, 96, 48, 48, 32, 48},
		{30, 20, 48, 48, 30, 20},
		{30, 20, 30, 10, 15, 10},
		{300, 2, 10, 10, 10, 1},
	} {
		im := &Image{W: tt[0], H: tt[1], Frames: []Picture{{Pix: make([]doc.RGBA, tt[0]*tt[1])}}}
		im.Fit(tt[2], tt[3])
		if im.W != tt[4] || im.H != tt[5] || len(im.Frames[0].Pix) != tt[4]*tt[5] {
			t.Errorf("%dx%d in %dx%d is %dx%d, want %dx%d", tt[0], tt[1], tt[2], tt[3], im.W, im.H, tt[4], tt[5])
		}
	}
}

func TestSplit(t *testing.T) {
	im := letters("ab..", "ba..")
	if err := im.Split(2, 1); err != nil || !same(im, letters("ab", "ba")) {
		t.Errorf("clear cells at the end stay: %d frames, %v", len(im.Frames), err)
	}
	im = letters("..ab")
	if err := im.Split(2, 1); err != nil || len(im.Frames) != 2 {
		t.Errorf("a clear cell before the end is gone: %v", err)
	}
	if err := letters("abc").Split(2, 1); code(err) != errs.Usage {
		t.Errorf("uneven cells: %v", err)
	}
}

func TestQuantize(t *testing.T) {
	im := testImage(t, "ball.png", false)
	was := im.Colors()
	im.Quantize(8)
	got := im.Colors()
	if len(got) != 8 {
		t.Fatalf("%d colors, want 8", len(got))
	}
	for _, c := range got {
		if !slices.Contains(was, c) {
			t.Errorf("%v is not a color of the image", c)
		}
	}
	again := testImage(t, "ball.png", false)
	again.Quantize(8)
	if !same(im, again) {
		t.Error("a second run gives other pixels")
	}
	// Few colors stay as they are, however few pixels one has.
	gem := testImage(t, "gem.png", false)
	gem.Quantize(5)
	if !same(gem, testImage(t, "gem.png", false)) {
		t.Error("an image with 5 colors changed")
	}
	gem.Quantize(2)
	if n := len(gem.Colors()); n != 2 {
		t.Errorf("%d colors, want 2", n)
	}
}

// A small bright spot keeps its color next to large areas of close shades.
func TestQuantizeKeepsAccents(t *testing.T) {
	im := &Image{W: 64, H: 64, Frames: []Picture{{}}}
	for i := range 64 * 64 {
		im.Frames[0].Pix = append(im.Frames[0].Pix, rgb(40, uint8(60+i/64), 150)) //nolint:gosec // below 124
	}
	red := rgb(220, 30, 50)
	for i := range 6 {
		im.Frames[0].Pix[i] = red
	}
	im.Quantize(4)
	if !slices.Contains(im.Colors(), red) {
		t.Errorf("the red is gone: %v", im.Colors())
	}
}

func TestHarden(t *testing.T) {
	soft := testImage(t, "soft.png", false)
	keep := doc.RGBA{R: 177, G: 62, B: 83, A: 60}
	if n := soft.Harden(func(c doc.RGBA) bool { return c == keep }); n != 1 {
		t.Errorf("%d pixels changed, want 1", n)
	}
	if p := soft.Frames[0].Pix; p[0] != rgb(177, 62, 83) || p[7] != keep {
		t.Errorf("got %v and %v", p[0], p[7])
	}
	if n := soft.Harden(func(doc.RGBA) bool { return false }); n != 1 || soft.Frames[0].Pix[7] != (doc.RGBA{}) {
		t.Errorf("a faint pixel is %v", soft.Frames[0].Pix[7])
	}
}

// A strip of colors is a palette, in its own order. A color it repeats counts
// once.
func TestReadStrip(t *testing.T) {
	got, err := ReadPalette("strip.PNG", testFile(t, "strip.png"))
	want := []Swatch{{Color: rgb(26, 28, 44)}, {Color: rgb(41, 54, 111)}, {Color: rgb(59, 93, 201)}, {Color: rgb(65, 166, 246)}, {Color: rgb(244, 244, 244)}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
	if _, err := ReadPalette("ball.png", testFile(t, "ball.png")); code(err) != errs.TooLarge {
		t.Errorf("a picture as a palette: %v", err)
	}
}
