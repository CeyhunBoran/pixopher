package render

import (
	"image"
	"image/color"
	"slices"
	"strconv"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

func lookDoc(t *testing.T, w, h, frames int) *doc.Doc {
	t.Helper()
	d, err := doc.New(w, h)
	if err != nil {
		t.Fatal(err)
	}
	d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: "o", Name: "ink", Color: doc.RGBA{R: 10, G: 20, B: 30, A: 255}})
	for range frames - 1 {
		d.Frames = append(d.Frames, d.Frames[0])
	}
	return d
}

func ink(d *doc.Doc) doc.Index { return doc.Index(len(d.Palette.Entries) - 1) }

func names(s Sheet) []string {
	var out []string
	for _, tl := range s.Tiles {
		out = append(out, tl.Name)
	}
	return out
}

func tileOf(t *testing.T, s Sheet, name string) image.Rectangle {
	t.Helper()
	for _, tl := range s.Tiles {
		if tl.Name == name {
			return tl.Rect
		}
	}
	t.Fatalf("no tile %s", name)
	return image.Rectangle{}
}

// TestLookTiles checks the order of the tiles, that none leaves the sheet
// or overlaps another, and the strip, for canvases of several shapes.
func TestLookTiles(t *testing.T) {
	order := []string{"dark", "light", "grid", "1x", "2x", "silhouette", "changes", "frames"}
	for _, c := range []struct{ w, h, frames, zoom int }{
		{16, 16, 1, 8}, {16, 16, 4, 8}, {8, 32, 12, 8}, {64, 8, 3, 8},
		{1, 1, 100, 8}, {1024, 1, 2, 8}, {1, 1024, 2, 8}, {64, 64, 200, 8},
	} {
		s := Look(lookDoc(t, c.w, c.h, c.frames), 0, nil, c.zoom)
		wantNames := order
		if c.frames < 2 {
			wantNames = order[:7]
		}
		if got := names(s); !slices.Equal(got, wantNames) {
			t.Errorf("%v: tiles %v", c, got)
		}
		for i, a := range s.Tiles {
			if !a.Rect.In(s.Image.Rect) {
				t.Errorf("%v: %s %v is off the sheet %v", c, a.Name, a.Rect, s.Image.Rect)
			}
			for _, b := range s.Tiles[i+1:] {
				if a.Rect.Overlaps(b.Rect) {
					t.Errorf("%v: %s %v overlaps %s %v", c, a.Name, a.Rect, b.Name, b.Rect)
				}
			}
		}
	}
}

// TestLookVariants: a tile per variant, below the sheet, in the order
// given, in the variant's colors, wrapped to rows and zoomed to fit.
func TestLookVariants(t *testing.T) {
	for _, c := range []struct{ w, h, variants, zoom int }{
		{8, 8, 1, 8}, {8, 8, 12, 8}, {64, 64, 20, 8}, {1, 1, 40, 8}, {1024, 1, 2, 8}, {1, 1024, 2, 8},
	} {
		d := lookDoc(t, c.w, c.h, 1)
		d.SetPixel(0, 0, 0, 0, ink(d))
		var list []string
		for i := range c.variants {
			name := "v" + strconv.Itoa(100+i)
			list = append(list, name)
			d.Variants[name] = doc.Variant{Entries: map[string]doc.RGBA{"ink": {R: uint8(i), G: 200, A: 255}}}
		}
		s := Look(d, 0, nil, c.zoom)
		before, tiles := s.Image.Rect, len(s.Tiles)
		s.AddVariants(d, 0, list)
		if len(s.Tiles) != tiles+c.variants {
			t.Fatalf("%v: tiles %v", c, names(s))
		}
		for i, name := range list {
			a := s.Tiles[tiles+i]
			if a.Name != "variant:"+name || !a.Rect.In(s.Image.Rect) || a.Rect.Min.Y < before.Max.Y {
				t.Errorf("%v: tile %d is %s %v on %v, below %v", c, i, a.Name, a.Rect, s.Image.Rect, before)
			}
			for _, b := range s.Tiles[tiles+i+1:] {
				if a.Rect.Overlaps(b.Rect) {
					t.Errorf("%v: %v overlaps %v", c, a, b)
				}
			}
			want := color.NRGBA{R: uint8(i), G: 200, A: 255}
			if got := s.Image.NRGBAAt(a.Rect.Min.X, a.Rect.Min.Y); got != want {
				t.Errorf("%v: %s shows %v, want %v", c, a.Name, got, want)
			}
		}
		if z := s.Tiles[tiles].Rect.Dx() / c.w; z > 1 && s.Image.Rect.Dy() > LookMaxSide {
			t.Errorf("%v: zoom %d makes the sheet %v", c, z, s.Image.Rect)
		}
		if d.Palette.Entries[1].Color != (doc.RGBA{R: 10, G: 20, B: 30, A: 255}) {
			t.Errorf("%v: the document's palette changed", c)
		}
	}
}

// TestLookStrip checks the zoom of the frames strip.
func TestLookStrip(t *testing.T) {
	for _, c := range []struct{ w, h, frames, zoom, cols int }{
		{32, 32, 4, 3, 3},   // fits beside the large tiles
		{64, 64, 4, 2, 2},   // 2x, a little below them
		{32, 32, 100, 1, 8}, // too many frames for 2x
		{512, 16, 2, 1, 2},  // too wide for 2x
	} {
		s := Look(lookDoc(t, c.w, c.h, c.frames), 0, nil, 8)
		rows := (c.frames + c.cols - 1) / c.cols
		want := image.Pt(c.cols*(c.w*c.zoom+lookPad)-lookPad, rows*(c.h*c.zoom+lookPad)-lookPad)
		if got := tileOf(t, s, "frames").Size(); got != want {
			t.Errorf("%dx%d, %d frames: strip %v, want %v", c.w, c.h, c.frames, got, want)
		}
	}
}

func TestLookZoom(t *testing.T) {
	for _, c := range []struct{ w, h, ask, want int }{
		{16, 16, 8, 8}, {32, 32, 8, 8}, {64, 64, 8, 4}, {16, 16, 3, 3},
		{16, 128, 8, 3}, {1024, 1024, 8, 1}, {16, 16, 0, 1},
	} {
		s := Look(lookDoc(t, c.w, c.h, 1), 0, nil, c.ask)
		if s.Zoom != c.want {
			t.Errorf("%dx%d at %d: zoom %d, want %d", c.w, c.h, c.ask, s.Zoom, c.want)
		}
		size := s.Image.Rect.Size()
		if s.Zoom > 1 && (size.X > LookMaxSide || size.Y > LookMaxSide) {
			t.Errorf("%dx%d at %d: sheet %v is larger than %d", c.w, c.h, c.ask, size, LookMaxSide)
		}
	}
}

// TestLookChanges counts what differs from the base: drawn, erased and
// recolored pixels, but not a palette reorder, and a frame the base lacks.
func TestLookChanges(t *testing.T) {
	base := lookDoc(t, 4, 4, 1)
	base.SetPixel(0, 0, 0, 0, ink(base))
	base.SetPixel(0, 0, 1, 0, ink(base))

	if s := Look(base, 0, nil, 8); s.Changed != 0 {
		t.Errorf("no base: %d changes", s.Changed)
	}
	if s := Look(base, 0, base.Clone(), 8); s.Changed != 0 {
		t.Errorf("same: %d changes", s.Changed)
	}

	d := base.Clone()
	d.SetPixel(0, 0, 0, 0, doc.Transparent) // erased
	d.SetPixel(0, 0, 2, 2, ink(d))          // drawn
	s := Look(d, 0, base, 8)
	if s.Changed != 2 {
		t.Errorf("changed %d, want 2", s.Changed)
	}
	at := tileOf(t, s, "changes").Min
	magenta := color.NRGBA{255, 0, 255, 255}
	for _, c := range []struct {
		x, y int
		ring bool
	}{{0, 0, true}, {2, 2, true}, {1, 0, false}, {3, 3, false}} {
		got := s.Image.NRGBAAt(at.X+c.x*8, at.Y+c.y*8) == magenta
		if got != c.ring {
			t.Errorf("pixel %d,%d: ring %v, want %v", c.x, c.y, got, c.ring)
		}
		if s.Image.NRGBAAt(at.X+c.x*8+4, at.Y+c.y*8+4) == magenta {
			t.Errorf("pixel %d,%d: its middle is magenta", c.x, c.y)
		}
	}
	// Small zooms fill the pixel instead.
	small := Look(d, 0, base, 2)
	p := tileOf(t, small, "changes").Min
	if got := small.Image.NRGBAAt(p.X+4+1, p.Y+4+1); got != magenta {
		t.Errorf("zoom 2: pixel 2,2 is %v", got)
	}

	two := d.Clone()
	two.Frames = append(two.Frames, two.Frames[0])
	two.SetPixel(0, 1, 3, 3, ink(two))
	if s := Look(two, 1, base, 8); s.Changed != 1 {
		t.Errorf("new frame: changed %d, want 1", s.Changed)
	}
}

// TestLookTilesColors spot-checks the backgrounds, the silhouette and the
// grid lines.
func TestLookTilesColors(t *testing.T) {
	d := lookDoc(t, 16, 16, 1)
	d.SetPixel(0, 0, 0, 0, ink(d))
	s := Look(d, 0, nil, 8)
	at := func(name string, x, y int) color.NRGBA {
		p := tileOf(t, s, name).Min
		return s.Image.NRGBAAt(p.X+x, p.Y+y)
	}
	art := color.NRGBA{10, 20, 30, 255}
	gray := func(v uint8) color.NRGBA { return color.NRGBA{v, v, v, 255} }
	for _, c := range []struct {
		name string
		x, y int
		want color.NRGBA
	}{
		{"dark", 4, 4, art}, {"dark", 12, 12, gray(darkBG[0])},
		{"light", 12, 12, gray(lightBG[0])},
		{"1x", 0, 0, art}, {"2x", 1, 1, art},
		{"silhouette", 4, 4, gray(0)}, {"silhouette", 12, 12, gray(lightBG[0])},
		{"grid", 12, 12, gray(lookMid[0])},
		{"grid", 16, 12, color.NRGBA{80, 80, 80, 255}},    // a line
		{"grid", 64, 12, color.NRGBA{208, 208, 208, 255}}, // every 8th
	} {
		if got := at(c.name, c.x, c.y); got != c.want {
			t.Errorf("%s %d,%d: %v, want %v", c.name, c.x, c.y, got, c.want)
		}
	}
	if got := s.Image.NRGBAAt(0, 0); got != (color.NRGBA{lookGapColor[0], lookGapColor[1], lookGapColor[2], 255}) {
		t.Errorf("margin %v", got)
	}
}

// TestLookMarks checks the boxes of marked pixels on the grid tile: around
// the pixel and not over it, one outline for marks that touch, cut off at
// the edge of the tile, and nothing anywhere else (D117).
func TestLookMarks(t *testing.T) {
	d := lookDoc(t, 8, 8, 1)
	plain := Look(d, 0, nil, 8)
	off := Look(d, 0, nil, 8, image.Pt(-1, 0), image.Pt(8, 7))
	if !slices.Equal(plain.Image.Pix, off.Image.Pix) {
		t.Error("a mark off the canvas drew something")
	}

	s := Look(d, 0, nil, 8, image.Pt(3, 3), image.Pt(4, 3), image.Pt(0, 0))
	grid := tileOf(t, s, "grid")
	red := color.NRGBA{R: 255, A: 255}
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	// At zoom 8 the cells of 3,3 and 4,3 are x 24 to 39 of the tile, and
	// the box is 2 px of red with 1 px of white outside it.
	for _, c := range []struct {
		x, y int
		want color.NRGBA
	}{
		{22, 28, red}, {23, 28, red}, {21, 28, white},
		{40, 28, red}, {41, 28, red}, {42, 28, white},
		{32, 22, red}, {32, 21, white}, {32, 33, red}, {32, 34, white},
		{8, 4, red}, {9, 4, red}, {10, 4, white}, // 0,0: two sides are off the tile
	} {
		if got := s.Image.NRGBAAt(grid.Min.X+c.x, grid.Min.Y+c.y); got != c.want {
			t.Errorf("%d,%d of the grid tile is %v, want %v", c.x, c.y, got, c.want)
		}
	}
	marked := []image.Rectangle{
		image.Rect(24, 24, 40, 32).Add(grid.Min), image.Rect(0, 0, 8, 8).Add(grid.Min),
	}
	for y := range s.Image.Rect.Dy() {
		for x := range s.Image.Rect.Dx() {
			p := image.Pt(x, y)
			if (p.In(grid) && !p.In(marked[0]) && !p.In(marked[1])) || s.Image.NRGBAAt(x, y) == plain.Image.NRGBAAt(x, y) {
				continue
			}
			t.Fatalf("a mark drew at %v, on a marked pixel or off the grid tile", p)
		}
	}
}
