package fx

import (
	"maps"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// pieces is a canvas of five w x h tiles on which every pixel says which tile
// it is from and where in it.
func pieces(w, h int) Grid {
	g := Grid{W: 5 * w, H: h, Pix: make([]doc.Index, 5*w*h)}
	for i := range g.Pix {
		g.Pix[i] = doc.Index(i + 1)
	}
	return g
}

func TestAutotileMasks(t *testing.T) {
	for template, want := range map[string]int{Blob47: 47, Wang16: 16} {
		_, tiles := AutotileSheet(pieces(4, 4), template)
		if len(tiles) != want {
			t.Errorf("%s has %d tiles, want %d", template, len(tiles), want)
		}
		if !slices.IsSortedFunc(tiles, func(a, b Autotile) int { return a.Mask - b.Mask }) {
			t.Errorf("%s: the tiles are not in the order of their masks", template)
		}
		has := map[int]bool{}
		for _, tile := range tiles {
			has[tile.Mask] = true
		}
		for mask := range 256 {
			if template == Wang16 {
				mask &= 15
			} else {
				mask = BlobMask(mask)
			}
			if !has[mask] {
				t.Errorf("%s has no tile for mask %d", template, mask)
			}
		}
	}
}

// Every quarter of a tile on a map is the quarter of the piece that the three
// neighbors at that corner ask for, worked out here from the map itself.
func TestAutotileMap(t *testing.T) {
	const w, h, n = 5, 4, 24 // an odd width: the right half is the wider one
	src := pieces(w, h)
	rng := rand.New(rand.NewPCG(1, 2))
	terrain := map[[2]int]bool{}
	for y := range n {
		for x := range n {
			terrain[[2]int{x, y}] = rng.IntN(10) < 7
		}
	}
	steps := map[string][2]int{"n": {0, -1}, "ne": {1, -1}, "e": {1, 0}, "se": {1, 1}, "s": {0, 1}, "sw": {-1, 1}, "w": {-1, 0}, "nw": {-1, -1}}
	for _, template := range AutotileTemplates {
		sheet, tiles := AutotileSheet(src, template)
		for y := range n {
			for x := range n {
				mask := 0
				for bit, name := range AutotileNeighbors(template) {
					if s := steps[name]; terrain[[2]int{x + s[0], y + s[1]}] {
						mask |= 1 << bit
					}
				}
				if template == Blob47 {
					mask = BlobMask(mask)
				}
				tile := tiles[slices.IndexFunc(tiles, func(a Autotile) bool { return a.Mask == mask })]
				for py := range h {
					for px := range w {
						dx, dy := 1, 1
						if px < w/2 {
							dx = -1
						}
						if py < h/2 {
							dy = -1
						}
						beside, over := terrain[[2]int{x + dx, y}], terrain[[2]int{x, y + dy}]
						piece := 0
						switch {
						case beside && over && (template == Blob47 && terrain[[2]int{x + dx, y + dy}]):
							piece = 4
						case beside && over:
							piece = 3
						case beside:
							piece = 2
						case over:
							piece = 1
						}
						if got, want := sheet.At(tile.Rect.X+px, tile.Rect.Y+py), src.At(piece*w+px, py); got != want {
							t.Fatalf("%s: cell %d,%d pixel %d,%d is %d, want %d (tile %d)", template, x, y, px, py, got, want, piece)
						}
					}
				}
			}
		}
	}
}

// Every tile is on the made-up map, and a fill lies beside a fill both ways.
func TestAutotilePreviewHasEveryTile(t *testing.T) {
	for _, template := range AutotileTemplates {
		_, tiles := AutotileSheet(pieces(4, 4), template)
		cells := AutotileMap(template, tiles)
		seen := map[int]bool{}
		full := len(tiles) - 1 // all neighbors
		across, down := false, false
		for y, row := range cells {
			if len(row) != len(cells[0]) {
				t.Fatalf("row %d has %d cells", y, len(row))
			}
			for x, i := range row {
				seen[i] = true
				across = across || i == full && x > 0 && row[x-1] == full
				down = down || i == full && y > 0 && cells[y-1][x] == full
			}
		}
		if len(seen) != len(tiles)+1 || !across || !down {
			t.Errorf("%s: %d of %d tiles, full beside full %v and %v", template, len(seen)-1, len(tiles), across, down)
		}
	}
}

// autotileJoins has exactly the pieces that take each other's place somewhere:
// worked out here from every tile, and every two tiles that can be neighbors.
func TestAutotileJoinsAreAllThatMeet(t *testing.T) {
	type pair struct {
		place AutotilePlace
		a, b  int
	}
	for _, template := range AutotileTemplates {
		want, got := map[pair]bool{}, map[pair]bool{}
		add := func(m map[pair]bool, place AutotilePlace, a, b int) {
			if a != b {
				m[pair{place, min(a, b), max(a, b)}] = true
			}
		}
		_, tiles := AutotileSheet(pieces(4, 4), template)
		has := func(m Autotile, n string) bool { return slices.Contains(m.Neighbors, n) }
		for _, m := range tiles {
			for _, top := range []bool{true, false} {
				add(want, AutotileMiddleX, quarterPiece(template, m.Mask, true, top), quarterPiece(template, m.Mask, false, top))
			}
			for _, left := range []bool{true, false} {
				add(want, AutotileMiddleY, quarterPiece(template, m.Mask, left, true), quarterPiece(template, m.Mask, left, false))
			}
			for _, o := range tiles {
				// o right of m, and o below m. What both see has to agree. A blob
				// tile without a diagonal bit may have that neighbor all the same,
				// so only a bit that counts for the tile is compared.
				agree := func(m Autotile, side, diagonal string, o Autotile, oside, odiagonal string) bool {
					if template == Wang16 {
						return true
					}
					return has(m, side) && has(o, oside) == has(m, diagonal) || !has(m, side) && !has(o, odiagonal)
				}
				if has(m, "e") && has(o, "w") {
					for _, v := range []string{"n", "s"} {
						if agree(m, v, v+"e", o, v, v+"w") && agree(o, v, v+"w", m, v, v+"e") {
							a, b := quarterPiece(template, m.Mask, false, v == "n"), quarterPiece(template, o.Mask, true, v == "n")
							add(want, AutotileLeft, a, b)
							add(want, AutotileRight, a, b)
						}
					}
				}
				if has(m, "s") && has(o, "n") {
					for _, h := range []string{"e", "w"} {
						if agree(m, h, "s"+h, o, h, "n"+h) && agree(o, h, "n"+h, m, h, "s"+h) {
							a, b := quarterPiece(template, m.Mask, h == "w", false), quarterPiece(template, o.Mask, h == "w", true)
							add(want, AutotileTop, a, b)
							add(want, AutotileBottom, a, b)
						}
					}
				}
			}
		}
		for _, j := range autotileJoins {
			for i, a := range j.pieces {
				for _, b := range j.pieces[i+1:] {
					if template == Blob47 || b != pieceFill {
						add(got, j.place, a, b)
					}
				}
			}
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s compares %v, but %v meet", template, got, want)
		}
	}
}

func TestAutotileMisfits(t *testing.T) {
	const w, h = 6, 4
	same := func(a, b doc.Index) bool { return a == b }
	flat := func() Grid {
		g := Grid{W: 5 * w, H: h, Pix: make([]doc.Index, 5*w*h)}
		for i := range g.Pix {
			g.Pix[i] = 1
		}
		return g
	}
	for _, tt := range []struct {
		name     string
		template string
		paint    []doc.Point
		want     []AutotileMisfit
	}{
		{"all the same", Blob47, nil, nil},
		{"one side of the middle", Blob47, []doc.Point{{X: 3*w + 2, Y: 2}}, nil},
		{"both sides of the middle", Blob47, []doc.Point{{X: 2, Y: 0}, {X: 3, Y: 0}, {X: 2, Y: 3}, {X: 3, Y: 3}}, []AutotileMisfit{
			{AutotileMiddleX, pieceIsland, pieceRow, 2, h, doc.Point{X: 2}}}},
		{"a diagonal over the middle", Blob47, []doc.Point{{X: 2, Y: 2}, {X: 3, Y: 3}}, []AutotileMisfit{
			{AutotileMiddleX, pieceIsland, pieceRow, 1, h, doc.Point{X: 2, Y: 2}}}},
		{"a pixel at the left edge of the cross", Blob47, []doc.Point{{X: 3 * w, Y: 3}}, []AutotileMisfit{
			{AutotileLeft, pieceRow, pieceCross, 1, h, doc.Point{Y: 3}},
			{AutotileBottom, pieceColumn, pieceCross, 1, w, doc.Point{Y: 3}}}},
		{"an edge that never meets another piece", Blob47, []doc.Point{{X: 4 * w, Y: 0}, {X: 0, Y: 0}, {X: w, Y: 1}, {X: 2*w + 4, Y: 0}}, nil},
		{"the middle of the fill", Wang16, []doc.Point{{X: 4*w + 2, Y: 0}, {X: 4*w + 3, Y: 0}}, nil},
	} {
		g := flat()
		for _, p := range tt.paint {
			g.Pix[p.Y*g.W+p.X] = 2
		}
		if got := AutotileMisfits(g, tt.template, nil, same); !slices.Equal(got, tt.want) {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
	g := flat()
	for y := range h {
		for x := range w {
			g.Pix[y*g.W+3*w+x] = 0
		}
	}
	if got := AutotileMisfits(g, Blob47, []int{pieceCross}, same); len(got) != 0 {
		t.Errorf("a piece to skip is compared: %+v", got)
	}
}
