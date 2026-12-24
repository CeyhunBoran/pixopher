package render

import (
	"fmt"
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
		{1, 1, 1, 64}, {2, 2, 12, 64}, {120, 120, 2, 8}, {300, 300, 3, 8},
		{4, 4, 120, 8}, {1, 1, 1000, 8},
	} {
		for _, labels := range []bool{false, true} {
			s := Look(lookDoc(t, c.w, c.h, c.frames), 0, nil, LookOptions{Zoom: c.zoom, Labels: labels})
			wantNames := order
			if c.frames < 2 {
				wantNames = order[:7]
			}
			if got := names(s); !slices.Equal(got, wantNames) {
				t.Errorf("%v: tiles %v", c, got)
			}
			checkPlaced(t, fmt.Sprint(c, labels), s)
			if labels && len(s.labels) == 0 || !labels && len(s.labels) != 0 {
				t.Errorf("%v, labels %t: %d labels", c, labels, len(s.labels))
			}
		}
	}
}

// checkPlaced fails when a tile or label leaves the sheet, or overlaps
// another tile or label: no label covers art, and no two frame numbers
// touch. The frames rect spans the numbers of its later rows, which sit
// between its frames.
func checkPlaced(t *testing.T, name string, s Sheet) {
	t.Helper()
	all := append(slices.Clone(s.Tiles), s.labels...)
	number := func(tl Tile) bool { _, err := strconv.Atoi(tl.Name); return err == nil }
	for i, a := range all {
		if !a.Rect.In(s.Image.Rect) {
			t.Errorf("%s: %s %v is off the sheet %v", name, a.Name, a.Rect, s.Image.Rect)
		}
		for _, b := range all[i+1:] {
			if a.Name == "frames" && number(b) {
				continue
			}
			if number(a) && number(b) && a.Rect.Inset(-1).Overlaps(b.Rect) {
				t.Errorf("%s: frame numbers %s %v and %s %v touch", name, a.Name, a.Rect, b.Name, b.Rect)
				continue
			}
			if a.Rect.Overlaps(b.Rect) {
				t.Errorf("%s: %s %v overlaps %s %v", name, a.Name, a.Rect, b.Name, b.Rect)
			}
		}
	}
}

// TestLookLabels: the text of each label, its size, which is doubled once
// the large tiles are wide enough for "silhouette" at twice the size, and
// the frame numbers, which shrink rather than be cut.
func TestLookLabels(t *testing.T) {
	texts := func(s Sheet) []string {
		var out []string
		for _, l := range s.labels {
			out = append(out, l.Name)
		}
		return out
	}
	for _, c := range []struct {
		w, frames, zoom, scale int
		want                   []string
	}{
		{16, 1, 8, 2, []string{"dark", "light", "grid 8x", "1x", "2x", "silhouette", "changes"}},
		{12, 1, 8, 1, []string{"dark", "light", "grid 8x", "1x", "2x", "silhouette", "changes"}},
		{4, 2, 8, 1, []string{"dark", "light", "gri...", "1x", "2x", "sil...", "cha...", "frames", "0", "1"}},
		{13, 3, 8, 2, []string{"dark", "light", "grid 8x", "1x", "2x", "silhouette", "changes", "frames", "0", "1", "2"}},
	} {
		s := Look(lookDoc(t, c.w, c.w, c.frames), 0, nil, LookOptions{Zoom: c.zoom, Labels: true})
		if s.scale != c.scale {
			t.Errorf("%dx%d at %d: label scale %d, want %d", c.w, c.w, c.zoom, s.scale, c.scale)
		}
		if got := texts(s); !slices.Equal(got, c.want) {
			t.Errorf("%dx%d at %d: labels %q, want %q", c.w, c.w, c.zoom, got, c.want)
		}
		for _, l := range s.labels {
			if l.Rect.Dy() != GlyphH*s.scale {
				t.Errorf("%dx%d: label %q is %d px high", c.w, c.w, l.Name, l.Rect.Dy())
			}
		}
	}

	// Each frame of the strip has its number in the band above it, in the
	// label color.
	d := lookDoc(t, 16, 16, 3)
	s := Look(d, 0, nil, LookOptions{Zoom: 8, Labels: true})
	strip := tileOf(t, s, "frames")
	band := image.Rect(strip.Min.X, strip.Min.Y-lookBand(s.scale), strip.Max.X, strip.Min.Y)
	lit := 0
	for y := band.Min.Y; y < band.Max.Y; y++ {
		for x := band.Min.X; x < band.Max.X; x++ {
			if s.Image.NRGBAAt(x, y) == lookLabelColor {
				lit++
			}
		}
	}
	if lit == 0 {
		t.Error("the frames strip has no numbers")
	}
	// Without labels, nothing on the sheet is in the label color.
	plain := Look(d, 0, nil, LookOptions{Zoom: 8})
	for i := 0; i < len(plain.Image.Pix); i += 4 {
		c := lookLabelColor
		if plain.Image.Pix[i] == c.R && plain.Image.Pix[i+1] == c.G && plain.Image.Pix[i+2] == c.B {
			t.Fatal("a sheet without labels has label pixels")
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
		s := Look(d, 0, nil, LookOptions{Zoom: c.zoom, Labels: true})
		before, tiles := s.Image.Rect, len(s.Tiles)
		s.AddVariants(d, 0, list)
		checkPlaced(t, fmt.Sprint(c), s)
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
	for _, c := range []struct {
		w, h, frames, zoom, cols int
		labels                   bool
	}{
		{32, 32, 4, 3, 3, false},   // fits beside the large tiles
		{64, 64, 4, 2, 2, false},   // 2x, a little below them
		{32, 32, 100, 1, 8, false}, // too many frames for 2x
		{512, 16, 2, 1, 2, false},  // too wide for 2x
		// The number bands don't count against the row: the art of two
		// rows of 3x frames is as tall as the large tiles', and the bands
		// make the row a little taller.
		{8, 8, 4, 3, 3, true},
		{16, 16, 4, 3, 3, true},
		{24, 24, 6, 3, 3, true},
	} {
		s := Look(lookDoc(t, c.w, c.h, c.frames), 0, nil, LookOptions{Zoom: 8, Labels: c.labels})
		band := 0
		if c.labels {
			band = lookBand(s.scale)
		}
		rows := (c.frames + c.cols - 1) / c.cols
		want := image.Pt(c.cols*(c.w*c.zoom+lookPad)-lookPad, rows*(band+c.h*c.zoom+lookPad)-lookPad-band)
		if got := tileOf(t, s, "frames").Size(); got != want {
			t.Errorf("%dx%d, %d frames: strip %v, want %v", c.w, c.h, c.frames, got, want)
		}
		if got := s.Image.Bounds(); c.labels && got.Dx() > LookMaxSide || got.Dy() > LookMaxSide {
			t.Errorf("%dx%d, %d frames: sheet %v is larger than %d", c.w, c.h, c.frames, got.Size(), LookMaxSide)
		}
	}
}

func TestLookZoom(t *testing.T) {
	for _, c := range []struct{ w, h, ask, want int }{
		{16, 16, 8, 8}, {32, 32, 8, 8}, {64, 64, 8, 4}, {16, 16, 3, 3},
		{16, 128, 8, 3}, {1024, 1024, 8, 1}, {16, 16, 0, 1},
	} {
		s := Look(lookDoc(t, c.w, c.h, 1), 0, nil, LookOptions{Zoom: c.ask})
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
// recolored pixels, but not a palette reorder, and for a frame the base lacks what differs from the
// frame before it.
func TestLookChanges(t *testing.T) {
	base := lookDoc(t, 4, 4, 1)
	base.SetPixel(0, 0, 0, 0, ink(base))
	base.SetPixel(0, 0, 1, 0, ink(base))

	if s := Look(base, 0, nil, LookOptions{Zoom: 8}); s.Changed != 0 {
		t.Errorf("no base: %d changes", s.Changed)
	}
	if s := Look(base, 0, base.Clone(), LookOptions{Zoom: 8}); s.Changed != 0 {
		t.Errorf("same: %d changes", s.Changed)
	}

	d := base.Clone()
	d.SetPixel(0, 0, 0, 0, doc.Transparent) // erased
	d.SetPixel(0, 0, 2, 2, ink(d))          // drawn
	s := Look(d, 0, base, LookOptions{Zoom: 8})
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
	small := Look(d, 0, base, LookOptions{Zoom: 2})
	p := tileOf(t, small, "changes").Min
	if got := small.Image.NRGBAAt(p.X+4+1, p.Y+4+1); got != magenta {
		t.Errorf("zoom 2: pixel 2,2 is %v", got)
	}

	two := d.Clone()
	two.Frames = append(two.Frames, two.Frames[0])
	two.SetPixel(0, 1, 3, 3, ink(two))
	if s := Look(two, 1, base, LookOptions{Zoom: 8}); s.Changed != 3 {
		t.Errorf("new empty frame: changed %d, want 3, the pixels of frame 0 and its own", s.Changed)
	}
	two.SetPixel(0, 1, 1, 0, ink(two))
	two.SetPixel(0, 1, 2, 2, ink(two))
	if s := Look(two, 1, base, LookOptions{Zoom: 8}); s.Changed != 1 {
		t.Errorf("copied frame: changed %d, want 1, its own pixel", s.Changed)
	}
	if s := Look(two, 1, nil, LookOptions{Zoom: 8}); s.Changed != 0 {
		t.Errorf("new frame, no base: changed %d, want 0", s.Changed)
	}
}

// TestLookTilesColors spot-checks the backgrounds, the silhouette and the
// grid lines.
func TestLookTilesColors(t *testing.T) {
	d := lookDoc(t, 16, 16, 1)
	d.SetPixel(0, 0, 0, 0, ink(d))
	s := Look(d, 0, nil, LookOptions{Zoom: 8})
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
// the edge of the tile, and nothing anywhere else.
func TestLookMarks(t *testing.T) {
	d := lookDoc(t, 8, 8, 1)
	plain := Look(d, 0, nil, LookOptions{Zoom: 8})
	off := Look(d, 0, nil, LookOptions{Zoom: 8, Marks: []image.Point{{-1, 0}, {8, 7}}})
	if !slices.Equal(plain.Image.Pix, off.Image.Pix) {
		t.Error("a mark off the canvas drew something")
	}

	s := Look(d, 0, nil, LookOptions{Zoom: 8, Marks: []image.Point{{3, 3}, {4, 3}, {0, 0}}})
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

// The silhouette is that of the art: a reference would hide its shape.
func TestLookSilhouetteWithoutReference(t *testing.T) {
	d := testDoc(t)
	ref := doc.NewLayer("ref")
	ref.Reference = true
	d.Layers = append(d.Layers, ref)
	d.SetPixel(0, 0, 0, 0, 1)
	d.SetPixel(1, 0, 1, 0, 2)
	s := Look(d, 0, nil, LookOptions{Zoom: 4})
	for _, tile := range s.Tiles {
		if tile.Name != "silhouette" {
			continue
		}
		at := tile.Rect.Min
		if a, b := s.Image.NRGBAAt(at.X+1, at.Y+1), s.Image.NRGBAAt(at.X+5, at.Y+1); a == b {
			t.Errorf("the art is %v and the reference %v", a, b)
		}
		return
	}
	t.Error("no silhouette tile")
}

// TestPairFrames: frames added or removed in the middle leave the others with
// the frame they were, also when one of those changed a little.
func TestPairFrames(t *testing.T) {
	// A letter is a frame with its own column, and a capital that with a dot
	// more.
	build := func(frames string) *doc.Doc {
		d := lookDoc(t, 8, 8, len(frames))
		clear(d.Cels)
		for f, c := range frames {
			x := int(c|0x20) - 'a'
			for y := range 6 {
				d.SetPixel(0, f, x, y, ink(d))
			}
			if c < 'a' {
				d.SetPixel(0, f, x, 7, ink(d))
			}
		}
		return d
	}
	for _, tt := range []struct {
		base, cur string
		want      []int
	}{
		{"abc", "abc", []int{0, 1, 2}},
		{"abc", "cab", []int{0, 1, 2}}, // as many as before: by number
		{"abc", "abcd", []int{0, 1, 2, -1}},
		{"abc", "agbc", []int{0, -1, 1, 2}},
		{"abc", "aAbC", []int{0, -1, 1, 2}},
		{"abc", "abbc", []int{0, 1, -1, 2}},
		{"abc", "gabhc", []int{0, 0, 1, -1, 2}},
		{"a", "aaaa", []int{0, -1, -1, -1}},
		{"abcd", "acD", []int{0, 2, 3}},
		{"abcd", "d", []int{3}},
	} {
		if got := pairFrames(build(tt.cur), build(tt.base)); !slices.Equal(got, tt.want) {
			t.Errorf("%s to %s: %v, want %v", tt.base, tt.cur, got, tt.want)
		}
	}
}

// TestLookComparedLabel: the changes tile says so when it doesn't compare with
// the frame of the same number.
func TestLookComparedLabel(t *testing.T) {
	base := lookDoc(t, 24, 24, 2)
	cur := lookDoc(t, 24, 24, 3) // the frame added in the middle is a copy of the first
	clear(base.Cels)
	clear(cur.Cels)
	base.SetPixel(0, 1, 9, 9, ink(base))
	cur.SetPixel(0, 2, 9, 9, ink(cur))
	for frame, want := range []struct {
		label   string
		against int
		own     bool
	}{{"changes", 0, false}, {"vs frame 0", 0, true}, {"was frame 1", 1, false}} {
		s := Look(cur, frame, base, LookOptions{Zoom: 8, Labels: true})
		if !slices.ContainsFunc(s.labels, func(l Tile) bool { return l.Name == want.label }) {
			t.Errorf("frame %d: no label %q in %v", frame, want.label, s.labels)
		}
		if s.Against != want.against || s.Own != want.own || s.Changed != 0 {
			t.Errorf("frame %d: against %d, own %v, changed %d", frame, s.Against, s.Own, s.Changed)
		}
	}
}

// TestLookChangedFrames: the frames that changed are listed whichever one is
// shown large, and their numbers in the strip have the color of changes.
func TestLookChangedFrames(t *testing.T) {
	base, cur := lookDoc(t, 24, 24, 4), lookDoc(t, 24, 24, 4)
	cur.SetPixel(0, 1, 9, 9, ink(cur))
	cur.SetPixel(0, 3, 0, 0, ink(cur))
	added := lookDoc(t, 24, 24, 5)
	added.SetPixel(0, 4, 9, 9, ink(added))
	for _, tt := range []struct {
		name      string
		cur, base *doc.Doc
		want      []int
	}{
		{"two of four", cur, base, []int{1, 3}},
		{"none", base, base, []int{}},
		{"the same again", lookDoc(t, 24, 24, 4), base, []int{}},
		{"a new one", added, base, []int{4}},
		{"nothing to compare with", cur, nil, nil},
	} {
		for frame := range 2 {
			s := Look(tt.cur, frame, tt.base, LookOptions{Zoom: 8, Labels: true})
			if !slices.Equal(s.Frames, tt.want) || (s.Frames == nil) != (tt.want == nil) {
				t.Errorf("%s, frame %d: %v, want %v", tt.name, frame, s.Frames, tt.want)
			}
			for _, l := range s.labels {
				f, err := strconv.Atoi(l.Name)
				if err != nil {
					continue
				}
				marked := false
				for y := l.Rect.Min.Y; y < l.Rect.Max.Y; y++ {
					for x := l.Rect.Min.X; x < l.Rect.Max.X; x++ {
						c := s.Image.NRGBAAt(x, y)
						marked = marked || [3]uint8{c.R, c.G, c.B} == lookChangeColor
					}
				}
				if marked != slices.Contains(tt.want, f) {
					t.Errorf("%s: number %d marked: %v", tt.name, f, marked)
				}
			}
		}
	}
}

// TestLookRepeat: a tile document gets one more tile, its art repeated without a
// gap in the directions it repeats; another document's sheet has none.
func TestLookRepeat(t *testing.T) {
	d, err := doc.New(8, 8)
	if err != nil {
		t.Fatal(err)
	}
	d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: "r", Name: "red", Color: doc.RGBA{R: 200, A: 255}})
	d.SetPixel(0, 0, 0, 3, 1)
	for mode, want := range map[string]image.Point{"": {}, "x": {X: 3, Y: 1}, "y": {X: 1, Y: 3}, "xy": {X: 3, Y: 3}} {
		d.Meta.Tile = mode
		s := Look(d, 0, nil, LookOptions{Zoom: 4, Labels: true})
		plain := s.Image.Rect
		s.AddRepeat(d, 0)
		last := s.Tiles[len(s.Tiles)-1]
		if mode == "" {
			if last.Name == "repeat" || s.Image.Rect != plain {
				t.Error("a sprite got a repeat tile")
			}
			continue
		}
		if last.Name != "repeat" || last.Rect.Size() != image.Pt(want.X*32, want.Y*32) || !last.Rect.In(s.Image.Rect) {
			t.Fatalf("tile %s: %+v on %v", mode, last, s.Image.Rect)
		}
		for j := range want.Y {
			for i := range want.X {
				p := last.Rect.Min.Add(image.Pt(i*32, j*32+3*4))
				if c := s.Image.NRGBAAt(p.X, p.Y); c.R != 200 {
					t.Errorf("tile %s: copy %d,%d is %v", mode, i, j, c)
				}
			}
		}
	}
}
