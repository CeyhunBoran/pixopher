package fx

import (
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// Autotile templates.
const (
	Blob47 = "blob47" // a tile for every way the 8 neighbors can matter
	Wang16 = "wang16" // a tile for every set of the 4 side neighbors
)

// AutotileTemplates lists the templates.
var AutotileTemplates = []string{Blob47, Wang16}

// AutotilePieces are the tiles an autotile sheet is made of, in the order they
// stand on the canvas. Each quarter of a sheet's tile is the same quarter of
// one of them.
var AutotilePieces = []string{"island", "column", "row", "cross", "fill"}

const (
	pieceIsland = iota // edges on all four sides
	pieceColumn        // the terrain goes on above and below
	pieceRow           // it goes on left and right
	pieceCross         // it goes on at all sides but not diagonally: four inner corners
	pieceFill          // it goes on everywhere
)

// Autotile is one tile of a sheet.
type Autotile struct {
	// Mask says which neighbors have the terrain too, one bit each, in the
	// order of Neighbors.
	Mask      int
	Neighbors []string
	Rect      doc.Rect // on the sheet
}

// The neighbors of the templates, in the order of the bits of a mask.
var (
	blobNeighbors = []string{"n", "ne", "e", "se", "s", "sw", "w", "nw"}
	wangNeighbors = []string{"n", "e", "s", "w"}
)

// AutotileNeighbors is the neighbors that the bits of a template's masks stand
// for, from bit 0.
func AutotileNeighbors(template string) []string {
	if template == Wang16 {
		return wangNeighbors
	}
	return blobNeighbors
}

// BlobMask clears the diagonal bits of a blob47 mask that don't matter: a
// diagonal neighbor changes a tile only when both sides next to it have the
// terrain too. That leaves 47 of the 256 masks.
func BlobMask(mask int) int {
	for k := 1; k < 8; k += 2 {
		if mask>>(k-1)&1 == 0 || mask>>((k+1)%8)&1 == 0 {
			mask &^= 1 << k
		}
	}
	return mask
}

// AutotileCols is how many tiles a row of the template's sheet has.
func AutotileCols(template string) int {
	if template == Wang16 {
		return 4
	}
	return 8
}

// AutotileSheet puts the sheet of a template together from the five pieces
// side by side on g, whose width is five tiles. The tiles are in the order of
// their masks, row by row; the cells left over at the end are empty.
func AutotileSheet(g Grid, template string) (Grid, []Autotile) {
	w, h, cols := g.W/len(AutotilePieces), g.H, AutotileCols(template)
	names := AutotileNeighbors(template)
	var tiles []Autotile
	for mask := range 1 << len(names) {
		if template == Blob47 && BlobMask(mask) != mask {
			continue
		}
		t := Autotile{Mask: mask, Neighbors: []string{}, Rect: doc.Rect{X: len(tiles) % cols * w, Y: len(tiles) / cols * h, W: w, H: h}}
		for k, name := range names {
			if mask>>k&1 == 1 {
				t.Neighbors = append(t.Neighbors, name)
			}
		}
		tiles = append(tiles, t)
	}
	rows := (len(tiles) + cols - 1) / cols
	out := Grid{W: cols * w, H: rows * h, Pix: make([]doc.Index, cols*w*rows*h)}
	for _, t := range tiles {
		for y := range h {
			for x := range w {
				p := quarterPiece(template, t.Mask, x < w/2, y < h/2)
				out.Pix[(t.Rect.Y+y)*out.W+t.Rect.X+x] = g.At(p*w+x, y)
			}
		}
	}
	return out, tiles
}

// quarterPiece is the piece that the left or right, top or bottom quarter of
// the tile for mask comes from. Only the three neighbors at that corner count.
func quarterPiece(template string, mask int, left, top bool) int {
	bit := func(k int) bool { return mask>>k&1 == 1 }
	v, side := 0, 1 // the neighbors above or below, and beside
	if !top {
		v = 2
	}
	if left {
		side = 3
	}
	diagonal := false // wang16 doesn't look at it: a path that bends has none
	if template == Blob47 {
		corner := map[[2]bool]int{{false, true}: 1, {false, false}: 3, {true, false}: 5, {true, true}: 7}
		diagonal = bit(corner[[2]bool{left, top}])
		v, side = 2*v, 2*side
	}
	switch {
	case bit(v) && bit(side) && diagonal:
		return pieceFill
	case bit(v) && bit(side):
		return pieceCross
	case bit(v):
		return pieceColumn
	case bit(side):
		return pieceRow
	}
	return pieceIsland
}

// autotileMap is a made-up map on which every blob47 tile is there, and so every
// wang16 one, with a wide area at the top left.
var autotileMap = []string{
	"..................",
	".#####..###.#..##.",
	".#####.####.##.#..",
	".###########.####.",
	".########.#####...",
	"..##.#..####.##.#.",
	".##.###.#.#.#####.",
	"..##.#.#.##.#.#...",
	".#..#############.",
	"..####.###.#.####.",
	"..................",
}

// AutotileMap lays the tiles of a template out on a made-up map: rows of
// indexes into tiles, -1 where the terrain isn't.
func AutotileMap(template string, tiles []Autotile) [][]int {
	has := func(x, y int) bool {
		return y >= 0 && y < len(autotileMap) && x >= 0 && x < len(autotileMap[y]) && autotileMap[y][x] == '#'
	}
	steps := map[string]doc.Point{
		"n": {Y: -1}, "ne": {X: 1, Y: -1}, "e": {X: 1}, "se": {X: 1, Y: 1}, "s": {Y: 1}, "sw": {X: -1, Y: 1}, "w": {X: -1}, "nw": {X: -1, Y: -1},
	}
	byMask := map[int]int{}
	for i, t := range tiles {
		byMask[t.Mask] = i
	}
	out := make([][]int, len(autotileMap))
	for y, row := range autotileMap {
		for x := range len(row) {
			if !has(x, y) {
				out[y] = append(out[y], -1)
				continue
			}
			mask := 0
			for bit, name := range AutotileNeighbors(template) {
				if s := steps[name]; has(x+s.X, y+s.Y) {
					mask |= 1 << bit
				}
			}
			if template == Blob47 {
				mask = BlobMask(mask)
			}
			out[y] = append(out[y], byMask[mask])
		}
	}
	return out
}

// AutotilePlace is where on a map two pieces meet.
type AutotilePlace int

// The places. In the middle, two halves of a tile come from different pieces.
// At an edge, two pieces go on from the same neighbor.
const (
	AutotileMiddleX AutotilePlace = iota // left and right halves
	AutotileMiddleY                      // upper and lower halves
	AutotileLeft
	AutotileRight
	AutotileTop
	AutotileBottom
)

// autotileJoins are the pieces that take each other's place at each of them, so
// that they have to look the same there. No others ever meet: beside a fill
// there is only another fill, for example. wang16 is without the fill.
var autotileJoins = []struct {
	place  AutotilePlace
	pieces []int
}{
	{AutotileMiddleX, []int{pieceIsland, pieceRow}},
	{AutotileMiddleX, []int{pieceColumn, pieceCross, pieceFill}},
	{AutotileMiddleY, []int{pieceIsland, pieceColumn}},
	{AutotileMiddleY, []int{pieceRow, pieceCross, pieceFill}},
	{AutotileLeft, []int{pieceRow, pieceCross}},
	{AutotileRight, []int{pieceRow, pieceCross}},
	{AutotileTop, []int{pieceColumn, pieceCross}},
	{AutotileBottom, []int{pieceColumn, pieceCross}},
}

// AutotileMisfit is two pieces that don't fit at a place.
type AutotileMisfit struct {
	Place AutotilePlace
	A, B  int       // indexes into AutotilePieces
	N, Of int       // how many of the rows, or columns, along the place differ
	At    doc.Point // the first pixel that differs, from the top left of its tile
}

// AutotileMisfits compares the pieces on g, except those in skip, where a
// template puts them together. In the middle, a row fits when only one of the two
// pixels at the cut differs, because the halves then meet as they do in one of
// the drawn tiles. It doesn't when the pixel across the cut differs in the row
// above or below: that is a diagonal line.
func AutotileMisfits(g Grid, template string, skip []int, same func(a, b doc.Index) bool) []AutotileMisfit {
	w, h := g.W/len(AutotilePieces), g.H
	var out []AutotileMisfit
	compare := func(place AutotilePlace, a, b int) {
		m := AutotileMisfit{Place: place, A: a, B: b, Of: h}
		upright := place == AutotileMiddleX || place == AutotileLeft || place == AutotileRight
		size := w
		if !upright {
			m.Of, size = w, h
		}
		// at is the pixel in line i, a row or a column, at pos along it.
		at := func(pos, i int) doc.Point {
			if upright {
				return doc.Point{X: pos, Y: i}
			}
			return doc.Point{X: i, Y: pos}
		}
		differ := func(pos, i int) bool {
			p := at(pos, i)
			return i >= 0 && i < m.Of && !same(g.At(a*w+p.X, p.Y), g.At(b*w+p.X, p.Y))
		}
		pos, middle := 0, place == AutotileMiddleX || place == AutotileMiddleY
		switch {
		case middle:
			pos = size/2 - 1
		case place == AutotileRight || place == AutotileBottom:
			pos = size - 1
		}
		for i := range m.Of {
			if !differ(pos, i) || middle && !differ(pos+1, i-1) && !differ(pos+1, i) && !differ(pos+1, i+1) {
				continue
			}
			if m.N == 0 {
				m.At = at(pos, i)
			}
			m.N++
		}
		if m.N > 0 {
			out = append(out, m)
		}
	}
	for _, j := range autotileJoins {
		for i, a := range j.pieces {
			for _, b := range j.pieces[i+1:] {
				if slices.Contains(skip, a) || slices.Contains(skip, b) || template == Wang16 && b == pieceFill {
					continue
				}
				compare(j.place, a, b)
			}
		}
	}
	return out
}
