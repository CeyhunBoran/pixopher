package ops

import (
	"fmt"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/lint"
	"github.com/CeyhunBoran/pixopher/internal/raster"
	"github.com/CeyhunBoran/pixopher/palettes"
)

// shapeDoc is a document of the given size with one color, ink, and the
// shape drawn by draw in it.
func shapeDoc(t *testing.T, w, h int, draw func(put func(x, y int))) *lint.Input {
	t.Helper()
	d, err := doc.New(w, h)
	if err != nil {
		t.Fatal(err)
	}
	d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: "i", Name: "ink", Color: doc.RGBA{R: 1, G: 2, B: 3, A: 255}})
	pix := make([]doc.Index, w*h)
	draw(func(x, y int) {
		if x >= 0 && y >= 0 && x < w && y < h {
			pix[y*w+x] = 1
		}
	})
	return &lint.Input{Doc: d, Pix: pix}
}

func lineRules(t *testing.T, name string, in *lint.Input) {
	t.Helper()
	if fs := lint.Run(in, []string{"doubled-line", "jaggy-line"}); len(fs) != 0 {
		t.Errorf("%s: pixopher's own shape is flagged: %+v", name, fs[0])
	}
}

// TestOwnShapesPassTheLineRules: shapes drawn by pixopher's rasterizer are
// pixel-perfect by construction (D45, D67, D69), so doubled-line and
// jaggy-line must find nothing in them, or the rules would tell agents to
// "fix" correct drawings (D77, D112).
func TestOwnShapesPassTheLineRules(t *testing.T) {
	t.Run("lines at every slope and direction", func(t *testing.T) {
		const n = 24
		for _, ex := range []int{n - 1, n / 2, 7, 3, 1, 0} {
			for ey := range n {
				for _, sx := range []int{1, -1} {
					a := doc.Point{X: n / 2, Y: n / 2}
					b := doc.Point{X: n/2 + sx*ex, Y: n/2 + ey - n/2}
					in := shapeDoc(t, n, n, func(put func(x, y int)) {
						raster.Line(a, b, put)
					})
					lineRules(t, fmt.Sprintf("line %v to %v", a, b), in)
				}
			}
		}
	})
	t.Run("long lines", func(t *testing.T) {
		for _, b := range []doc.Point{{X: 63, Y: 5}, {X: 63, Y: 17}, {X: 63, Y: 31}, {X: 5, Y: 63}, {X: 40, Y: 63}, {X: 63, Y: 62}, {X: 61, Y: 23}} {
			in := shapeDoc(t, 64, 64, func(put func(x, y int)) { raster.Line(doc.Point{}, b, put) })
			lineRules(t, fmt.Sprintf("line 0,0 to %v", b), in)
		}
	})
	t.Run("rectangle outlines", func(t *testing.T) {
		for w := 2; w <= 9; w++ {
			for h := 2; h <= 9; h++ {
				in := shapeDoc(t, w+2, h+2, func(put func(x, y int)) {
					pts := []doc.Point{{X: 1, Y: 1}, {X: w, Y: 1}, {X: w, Y: h}, {X: 1, Y: h}}
					raster.Polyline(pts, true, false, doc.Rect{W: w + 2, H: h + 2}, put)
				})
				lineRules(t, fmt.Sprintf("rect %dx%d", w, h), in)
			}
		}
	})
	t.Run("ellipse and circle outlines", func(t *testing.T) {
		for rx := 1; rx <= 14; rx++ {
			for ry := 1; ry <= 14; ry++ {
				for _, odd := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
					e := raster.Ellipse{CX2: 2*16 + odd[0], CY2: 2*16 + odd[1], RX: rx, RY: ry}
					in := shapeDoc(t, 34, 34, func(put func(x, y int)) {
						e.Draw(true, doc.Rect{W: 34, H: 34}, put)
					})
					lineRules(t, fmt.Sprintf("ellipse %+v", e), in)
				}
			}
		}
	})
	t.Run("polylines", func(t *testing.T) {
		paths := [][]doc.Point{
			{{X: 1, Y: 1}, {X: 20, Y: 6}, {X: 30, Y: 25}},
			{{X: 1, Y: 20}, {X: 10, Y: 2}, {X: 19, Y: 20}, {X: 28, Y: 2}},
			{{X: 2, Y: 2}, {X: 25, Y: 2}, {X: 25, Y: 18}, {X: 2, Y: 18}},
			{{X: 3, Y: 3}, {X: 28, Y: 12}, {X: 6, Y: 24}},
		}
		for i, pts := range paths {
			for _, closed := range []bool{false, true} {
				if i == 1 && closed {
					// Closing this zigzag makes a very acute vertex, where two
					// lines run side by side for a few pixels: a real thick spot.
					continue
				}
				in := shapeDoc(t, 32, 32, func(put func(x, y int)) {
					raster.Polyline(pts, closed, false, doc.Rect{W: 32, H: 32}, put)
				})
				lineRules(t, fmt.Sprintf("polyline %d closed=%v", i, closed), in)
			}
		}
	})
}

// TestRawPolylineIsFlagged is the control for the test above: a polyline
// drawn with --raw keeps the L-corners its joints make, and doubled-line
// finds them, so the rule has teeth.
func TestRawPolylineIsFlagged(t *testing.T) {
	pts := []doc.Point{{X: 1, Y: 1}, {X: 9, Y: 2}, {X: 18, Y: 20}}
	in := shapeDoc(t, 24, 24, func(put func(x, y int)) {
		raster.Polyline(pts, false, true, doc.Rect{W: 24, H: 24}, put)
	})
	fs := lint.Run(in, []string{"doubled-line"})
	clean := shapeDoc(t, 24, 24, func(put func(x, y int)) {
		raster.Polyline(pts, false, false, doc.Rect{W: 24, H: 24}, put)
	})
	if len(fs) == 0 || len(lint.Run(clean, []string{"doubled-line"})) != 0 {
		t.Errorf("raw findings %d, pixel-perfect findings %d; want some and none", len(fs), len(lint.Run(clean, []string{"doubled-line"})))
	}
}

// TestBuiltInPalettesAreQuiet: a fresh document from every built-in
// palette, with every color used, gets no near-duplicate-color or
// low-contrast-ramp finding. The default thresholds (D77, D112) sit below
// the closest pair and the closest ramp neighbors of the palettes pixopher
// ships, because an agent would "fix" a palette it was handed.
func TestBuiltInPalettesAreQuiet(t *testing.T) {
	for _, name := range palettes.Names() {
		d, ok := palettes.Load(name)
		if !ok {
			t.Fatalf("palette %q does not load", name)
		}
		n := d.Palette.Len()
		w := n
		d.W, d.H = w, 1
		for i := 1; i < n; i++ {
			d.SetPixel(0, 0, i, 0, doc.Index(i))
		}
		in := &lint.Input{Doc: d, Pix: d.Pixels(0, 0)}
		if fs := lint.Run(in, []string{"near-duplicate-color", "low-contrast-ramp"}); len(fs) != 0 {
			t.Errorf("palette %q: %s", name, fs[0].Message)
		}
	}
}

// shapeRules are the rules about a shape's outline and shading (D114). They
// have to be silent on what pixopher draws, as the line rules are.
var shapeRules = []string{"silhouette-noise", "outline-gap", "banding", "pillow-shading"}

func quiet(t *testing.T, name string, in *lint.Input) {
	t.Helper()
	if fs := lint.Run(in, shapeRules); len(fs) != 0 {
		t.Errorf("%s: pixopher's own shape is flagged: %s: %s", name, fs[0].Rule, fs[0].Message)
	}
}

// TestOwnShapesPassTheShapeRules: filled and outlined shapes drawn by the
// rasterizer, in one color, have no bumps, holes, gaps or shading rings.
func TestOwnShapesPassTheShapeRules(t *testing.T) {
	t.Run("ellipses and circles, filled and outlined", func(t *testing.T) {
		for rx := 1; rx <= 14; rx++ {
			for ry := 1; ry <= 14; ry++ {
				for _, odd := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
					for _, outline := range []bool{false, true} {
						e := raster.Ellipse{CX2: 2*16 + odd[0], CY2: 2*16 + odd[1], RX: rx, RY: ry}
						in := shapeDoc(t, 34, 34, func(put func(x, y int)) {
							e.Draw(outline, doc.Rect{W: 34, H: 34}, put)
						})
						quiet(t, fmt.Sprintf("ellipse %+v outline=%v", e, outline), in)
					}
				}
			}
		}
	})
	t.Run("rectangles, filled and outlined", func(t *testing.T) {
		for w := 1; w <= 12; w++ {
			for h := 1; h <= 12; h++ {
				fill := shapeDoc(t, w+4, h+4, func(put func(x, y int)) {
					for y := range h {
						for x := range w {
							put(x+2, y+2)
						}
					}
				})
				quiet(t, fmt.Sprintf("filled rect %dx%d", w, h), fill)
				if w < 2 || h < 2 {
					continue
				}
				in := shapeDoc(t, w+4, h+4, func(put func(x, y int)) {
					pts := []doc.Point{{X: 2, Y: 2}, {X: w + 1, Y: 2}, {X: w + 1, Y: h + 1}, {X: 2, Y: h + 1}}
					raster.Polyline(pts, true, false, doc.Rect{W: w + 4, H: h + 4}, put)
				})
				quiet(t, fmt.Sprintf("rect outline %dx%d", w, h), in)
			}
		}
	})
	t.Run("lines at every slope", func(t *testing.T) {
		const n = 24
		for ex := range n {
			for ey := range n {
				in := shapeDoc(t, n, n, func(put func(x, y int)) {
					raster.Line(doc.Point{X: 0, Y: 0}, doc.Point{X: ex, Y: ey}, put)
				})
				quiet(t, fmt.Sprintf("line to %d,%d", ex, ey), in)
			}
		}
	})
}

// TestGradientsPassTheShadingRules: a gradient walks a ramp in straight
// bands across a rectangle, so its bands do not follow the edge and the
// shading rules say nothing about them, whichever way it goes.
func TestGradientsPassTheShadingRules(t *testing.T) {
	for _, ramp := range []string{"liquid", "glass"} {
		for _, dir := range []string{"down", "up", "left", "right"} {
			for _, size := range [][2]int{{3, 3}, {4, 12}, {12, 4}, {8, 8}, {14, 6}, {6, 14}, {16, 16}} {
				d := fixture(t, "potion")
				line := fmt.Sprintf("gradient 0,0 %d,%d %s --dir %s", size[0], size[1], ramp, dir)
				if _, err := runLine(t, d, "clear", line); err != nil {
					t.Fatalf("%s: %v", line, err)
				}
				in := &lint.Input{Doc: d, Pix: d.Pixels(d.ActiveLayer(), d.ActiveFrame())}
				if fs := lint.Run(in, shapeRules); len(fs) != 0 {
					t.Errorf("%s: %s: %s", line, fs[0].Rule, fs[0].Message)
				}
			}
		}
	}
}

// TestOutlinedShapesPassTheOutlineRules: the sprite an agent builds, a
// filled shape in one color with its outline drawn over it in another, has
// no gap, bump or hole, whatever the size (D114).
func TestOutlinedShapesPassTheOutlineRules(t *testing.T) {
	two := func(t *testing.T, w, h int, fill, edge func(put func(x, y int))) *lint.Input {
		t.Helper()
		in := shapeDoc(t, w, h, fill)
		in.Doc.Palette.Entries = append(in.Doc.Palette.Entries, doc.Entry{Key: "k", Name: "skin", Color: doc.RGBA{R: 200, G: 150, B: 100, A: 255}})
		for i, p := range in.Pix { // the fill is skin, the edge drawn over it is ink
			if p == 1 {
				in.Pix[i] = 2
			}
		}
		edge(func(x, y int) {
			if x >= 0 && y >= 0 && x < w && y < h {
				in.Pix[y*w+x] = 1
			}
		})
		return in
	}
	check := func(t *testing.T, name string, in *lint.Input) {
		t.Helper()
		if fs := lint.Run(in, []string{"outline-gap", "silhouette-noise", "banding", "pillow-shading"}); len(fs) != 0 {
			t.Errorf("%s: %s: %s at %v", name, fs[0].Rule, fs[0].Message, fs[0].At)
		}
	}
	t.Run("ellipses", func(t *testing.T) {
		for rx := 1; rx <= 14; rx++ {
			for ry := 1; ry <= 14; ry++ {
				for _, odd := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
					e := raster.Ellipse{CX2: 2*16 + odd[0], CY2: 2*16 + odd[1], RX: rx, RY: ry}
					clip := doc.Rect{W: 34, H: 34}
					in := two(t, 34, 34, func(put func(x, y int)) { e.Draw(false, clip, put) }, func(put func(x, y int)) { e.Draw(true, clip, put) })
					check(t, fmt.Sprintf("ellipse %+v", e), in)
				}
			}
		}
	})
	t.Run("rectangles", func(t *testing.T) {
		for w := 2; w <= 12; w++ {
			for h := 2; h <= 12; h++ {
				in := two(t, w+4, h+4, func(put func(x, y int)) {
					for y := range h {
						for x := range w {
							put(x+2, y+2)
						}
					}
				}, func(put func(x, y int)) {
					pts := []doc.Point{{X: 2, Y: 2}, {X: w + 1, Y: 2}, {X: w + 1, Y: h + 1}, {X: 2, Y: h + 1}}
					raster.Polyline(pts, true, false, doc.Rect{W: w + 4, H: h + 4}, put)
				})
				check(t, fmt.Sprintf("rect %dx%d", w, h), in)
			}
		}
	})
}
