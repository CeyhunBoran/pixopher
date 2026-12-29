package ops

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/fx"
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
		"aa":         {"rect 0,0 16,16 white", "line @1,5; @14,8; ink", "aa"},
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

// TestTilePatternWarnings: a dither that is on both sides of an edge that
// repeats says so when it doesn't fit there, and only then.
func TestTilePatternWarnings(t *testing.T) {
	const ramp = "ramp add r ink red yellow"
	for _, tt := range []struct {
		size, mode, line string
		want             []string // a part of each warning
	}{
		{"16x16", "xy", "dither 0,0 16,16 red blue --pattern bayer8 --level 0.3", nil},
		{"12x12", "xy", "dither 0,0 12,12 red blue --pattern bayer8 --level 0.3", []string{
			"12 px wide and bayer8 repeats every 8, so the pattern breaks where the left and the right edge meet: make it a multiple of 8 wide, or use --pattern bayer4",
			"12 px high and bayer8 repeats every 8, so the pattern breaks where the top and the bottom edge meet: make it a multiple of 8 high, or use --pattern bayer4"}},
		{"12x12", "x", "dither 0,0 12,12 red blue --pattern bayer8 --level 0.3", []string{"left and the right"}},
		{"12x12", "off", "dither 0,0 12,12 red blue --pattern bayer8 --level 0.3", nil},
		// Half and half is a checkerboard, and all of one color has no pattern.
		{"10x10", "xy", "dither 0,0 10,10 red blue", nil},
		{"9x10", "xy", "dither 0,0 9,10 red blue", []string{"9 px wide and bayer4 repeats every 2"}},
		{"9x9", "xy", "dither 0,0 9,9 red blue --level 0", nil},
		{"9x9", "xy", "dither 0,0 9,9 red blue --level 1", nil},
		// A pattern that is one color at this level is no advice.
		{"6x6", "x", "dither 0,0 6,6 red blue --level 0.1", []string{"make it a multiple of 4 wide"}},
		// Only the lines that are drawn count: these have no pattern, or fit.
		{"6x6", "x", "dither 0,1 6,1 red blue --level 0.1", nil},
		{"6x8", "x", "gradient 0,4 6,1 r2 --dither bayer8", nil},
		// Only an area that meets itself, or lies over the edge.
		{"10x10", "xy", "dither 1,1 8,8 red blue --level 0.3", nil},
		{"10x10", "xy", "dither 0,2 9,4 red blue --level 0.3", nil},
		{"10x10", "xy", "dither 8,2 4,4 red blue --level 0.3", []string{"left and the right"}},
		{"10x10", "xy", "dither -1,2 4,4 red blue --level 0.3", []string{"left and the right"}},
		{"10x10", "xy", "dither 0,0 10,10 red blue --level 0.3 --mask %m", nil},

		{"10x10", "xy", "gradient 0,0 10,10 r", nil},
		{"12x12", "xy", "gradient 0,0 12,12 r --dither bayer4", nil},
		// Down the tile the ramp starts over, whatever the pattern does.
		{"10x20", "x", "gradient 0,0 10,20 r --dither bayer4", []string{"make it a multiple of 4 wide, or use --dither bayer2"}},
		{"20x10", "xy", "gradient 0,0 20,10 r --dither bayer4 --dir left", []string{"top and the bottom"}},
		{"10x10", "xy", "gradient 2,6 4,8 r --dither bayer4", []string{"top and the bottom"}},
		{"10x10", "y", "gradient 0,0 10,10 r --dither bayer4", nil},
	} {
		d := tileDoc(t, "xy")
		run(t, d, "resize "+tt.size, "tile "+tt.mode, "region set m 2,2 4,4", ramp, "ramp add r2 ink red")
		c, err := call(t, tt.line)
		if err != nil {
			t.Fatal(err)
		}
		ctx := NewCtx(d, 0, 0)
		if err := Run(ctx, c); err != nil {
			t.Fatal(err)
		}
		got := ctx.Warnings()
		ok := len(got) == len(tt.want)
		for i := range tt.want {
			ok = ok && strings.Contains(got[i], tt.want[i]) && (!strings.Contains(tt.line, "--level 0.1") || !strings.Contains(got[i], "or use"))
		}
		if !ok {
			t.Errorf("%s, tile %s, %s:\n%s\nwant\n%s", tt.size, tt.mode, tt.line, strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
		}
	}
}

// TestTilePatternWarningsAreTrue: there is a warning just when the same call on
// a wider canvas goes on differently after the tile's width than it began.
func TestTilePatternWarningsAreTrue(t *testing.T) {
	warned, quiet := 0, 0
	for w := 1; w <= 13; w++ {
		for _, pattern := range fx.PatternNames {
			for _, line := range []string{
				"dither 0,Y W,H red blue --level 0.1 --pattern ", "dither 0,Y W,H red blue --level 0.3 --pattern ", "dither 0,Y W,H red blue --level 0.5 --pattern ",
				"gradient 0,Y W,H r --dither ", "gradient 0,Y W,H r --dir up --dither ",
			} {
				for _, area := range [][2]int{{0, 12}, {3, 1}, {5, 4}} {
					at := func(width int) string {
						return strings.NewReplacer("Y", fmt.Sprint(area[0]), "W", fmt.Sprint(width), "H", fmt.Sprint(area[1])).Replace(line) + pattern
					}
					tile, wide := tileDoc(t, "x"), tileDoc(t, "x")
					run(t, tile, fmt.Sprintf("resize %dx12", w), "ramp add r ink red yellow")
					run(t, wide, fmt.Sprintf("resize %dx12", w+8), "tile off", "ramp add r ink red yellow", at(w+8))
					breaks := false
					for y := range 12 {
						for x := range 8 {
							breaks = breaks || wide.Pixel(0, 0, x, y) != wide.Pixel(0, 0, w+x, y)
						}
					}
					c, err := call(t, at(w))
					if err != nil {
						t.Fatal(err)
					}
					ctx := NewCtx(tile, 0, 0)
					if err := Run(ctx, c); err != nil {
						t.Fatal(err)
					}
					if got := len(ctx.Warnings()) > 0; got != breaks {
						t.Errorf("%d wide, %s: warnings %q, but breaks is %v", w, at(w), ctx.Warnings(), breaks)
					}
					if breaks {
						warned++
					} else {
						quiet++
					}
				}
			}
		}
	}
	if warned < 50 || quiet < 50 {
		t.Errorf("only %d cases that break and %d that don't", warned, quiet)
	}
}
