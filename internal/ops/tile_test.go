package ops

import (
	"fmt"
	"slices"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// tileDoc is an empty 16x16 document with the default palette in tile mode.
func tileDoc(t *testing.T, mode string) *doc.Doc {
	t.Helper()
	c, err := call(t, "new t.pxo --size 16x16 --tile "+mode)
	if err != nil {
		t.Fatal(err)
	}
	d, _, err := c.Op.(Creator).Create(c.Args)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestTileMovesWithTheShape: on a canvas that repeats both ways no place is
// special, so drawing somewhere else is the same as drawing and then scrolling
// the tile. %d,%d in a line is the place.
func TestTileMovesWithTheShape(t *testing.T) {
	at := func(line string, dx, dy int) string {
		var out []byte
		for i := 0; i < len(line); i++ {
			if line[i] != '@' {
				out = append(out, line[i])
				continue
			}
			// @x,y; is a point that moves
			var x, y int
			j := i + slices.Index([]byte(line[i:]), ';')
			if _, err := fmt.Sscanf(line[i+1:j], "%d,%d", &x, &y); err != nil {
				t.Fatal(err)
			}
			out = fmt.Appendf(out, "%d,%d", x+dx, y+dy)
			i = j
		}
		return string(out)
	}
	for name, lines := range map[string][]string{
		"line":       {"line @4,5; @9,8; red"},
		"wide line":  {"line @4,5; @9,8; red --width 3"},
		"rect":       {"rect @3,4; 6,5 red --outline"},
		"circle":     {"circle @8,8; 5 red"},
		"ellipse":    {"ellipse @8,8; 6,3 red --outline"},
		"poly":       {"poly @3,12; @8,3; @13,12; red"},
		"polyline":   {"polyline @3,3; @6,9; @12,7; red"},
		"erase":      {"rect 0,0 16,16 red", "erase @5,5; 4,6"},
		"grid":       {"grid @6,6; or.,.ro"},
		"stamp":      {"part add p or.,.ro", "stamp p @6,6;"},
		"fill":       {"circle @8,8; 5 red --outline", "fill 0,0 blue"},
		"dither":     {"dither @4,4; 6,6 red blue --pattern bayer4"},
		"outline":    {"circle @8,8; 4 red", "outline"},
		"inner":      {"circle @8,8; 4 red", "outline --inner"},
		"shade hard": {"circle @8,8; 6 red", "shade"},
		"shade soft": {"circle @8,8; 6 red", "shade --style soft"},
		"shade rim":  {"circle @8,8; 6 red", "shade --style rim"},
		"highlight":  {"circle @8,8; 6 red", "highlight"},
		"shadow":     {"rect 0,0 16,16 red", "layer add top", "circle @8,8; 3 blue --layer top", "region set o 0,0 16,16", "shade --layer main --occluder %o"},
	} {
		t.Run(name, func(t *testing.T) {
			// Even numbers keep checkerboards, and steps of 4 keep bayer4.
			for _, by := range []doc.Point{{X: 8}, {Y: -8}, {X: -4, Y: 12}, {X: 20, Y: 4}} {
				moved, want := tileDoc(t, "xy"), tileDoc(t, "xy")
				for _, l := range lines {
					if _, err := call(t, at(l, by.X, by.Y)); err != nil {
						t.Fatal(err)
					}
					run(t, moved, at(l, by.X, by.Y))
					run(t, want, at(l, 0, 0))
				}
				run(t, want, fmt.Sprintf("shift %d,%d --wrap --all", by.X, by.Y))
				for i := range want.Layers {
					if a, b := moved.Pixels(i, 0), want.Pixels(i, 0); !slices.Equal(a, b) {
						t.Errorf("moved by %d,%d differs on layer %d\n%s\nwant\n%s", by.X, by.Y, i, serialize(t, moved), serialize(t, want))
					}
				}
			}
		})
	}
}

// TestTileFullIsFlat: a tile without an empty pixel has no edge to shade or
// outline, while off tile mode the canvas edge is one.
func TestTileFullIsFlat(t *testing.T) {
	for _, line := range []string{"shade", "shade --style soft", "shade --style rim", "outline --inner"} {
		d := tileDoc(t, "xy")
		run(t, d, "rect 0,0 16,16 red")
		if n := run(t, d, line); n != 0 {
			t.Errorf("%s changed %d pixels of a full tile", line, n)
		}
		run(t, d, "tile off")
		if n := run(t, d, line); n == 0 {
			t.Errorf("%s changed nothing off tile mode", line)
		}
		// Only the top and the bottom are edges of a ground strip.
		d = tileDoc(t, "x")
		run(t, d, "rect 0,0 16,16 red", line)
		for y := range 16 {
			row := d.Pixels(0, 0)[y*16 : y*16+16]
			if line != "shade --style soft" && slices.Min(row) != slices.Max(row) {
				t.Errorf("%s on a strip isn't even along row %d", line, y)
			}
		}
	}
}

// TestTileMaskAndBounds: a mask holds for wrapped pixels, and the ops that
// take one pixel still refuse one off the canvas.
func TestTileMaskAndBounds(t *testing.T) {
	d := tileDoc(t, "xy")
	run(t, d, "region set m 8,8 8,8", "circle 0,0 4 red --mask %m")
	for i, v := range d.Pixels(0, 0) {
		if x, y := i%16, i/16; v != doc.Transparent && (x < 8 || y < 8) {
			t.Fatalf("painted %d,%d outside the mask", x, y)
		}
	}
	for _, line := range []string{"px 16,0 red", "fill -1,0 red"} {
		c, err := call(t, line)
		if err != nil {
			t.Fatal(err)
		}
		if err := Run(NewCtx(d, 0, 0), c); err == nil {
			t.Errorf("%s worked", line)
		}
	}
}

// TestTileHugeShapes: a shape far larger than the tile is quick and covers it.
func TestTileHugeShapes(t *testing.T) {
	d := tileDoc(t, "xy")
	run(t, d, "circle 0,0 16384 red", "rect -100000,-100000 200000,200000 blue", "line -500000,-500000 500000,499000 red --width 64")
	if slices.Contains(d.Pixels(0, 0), doc.Transparent) {
		t.Error("the tile isn't covered")
	}
}
