package export

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/golden"
)

// frame returns a w x h image from rows of one character per pixel:
// . transparent, r red, b blue, h half-transparent white.
func frame(t *testing.T, rows ...string) *image.NRGBA {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, len(rows[0]), len(rows)))
	for y, row := range rows {
		for x, c := range row {
			var p color.NRGBA
			switch c {
			case 'r':
				p = color.NRGBA{R: 255, A: 255}
			case 'b':
				p = color.NRGBA{B: 255, A: 255}
			case 'h':
				p = color.NRGBA{R: 255, G: 255, B: 255, A: 100}
			}
			img.SetNRGBA(x, y, p)
		}
	}
	return img
}

func TestGIF(t *testing.T) {
	frames := []GIFFrame{
		{Image: frame(t, "r.", ".b"), DurationMS: 100, Index: 0},
		{Image: frame(t, "bh", "rr"), DurationMS: 25, Index: 3},
	}
	var buf bytes.Buffer
	warnings, err := GIF(&buf, frames, GIFOptions{Scale: 2, Loop: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 2 || !strings.Contains(warnings[0], "3 (25 ms to 30 ms)") || !strings.Contains(warnings[1], "1 pixels") {
		t.Errorf("warnings %q", warnings)
	}
	g, err := gif.DecodeAll(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 2 || g.Delay[0] != 10 || g.Delay[1] != 3 || g.LoopCount != 2 || g.Config.Width != 4 {
		t.Fatalf("frames %d, delays %v, loop %d, width %d", len(g.Image), g.Delay, g.LoopCount, g.Config.Width)
	}
	if _, _, _, a := g.Image[0].At(2, 0).RGBA(); a != 0 {
		t.Error("a transparent pixel is opaque")
	}
	if r, _, _, a := g.Image[0].At(0, 0).RGBA(); r != 0xffff || a != 0xffff {
		t.Errorf("red pixel %v", g.Image[0].At(0, 0))
	}
	// The half-transparent pixel (alpha 100) is transparent.
	if _, _, _, a := g.Image[1].At(2, 0).RGBA(); a != 0 {
		t.Error("alpha 100 is not transparent")
	}
	for _, d := range g.Disposal {
		if d != gif.DisposalBackground {
			t.Errorf("disposal %d", d)
		}
	}
}

func TestGIFLoopValues(t *testing.T) {
	for loop, want := range map[int]int{0: 0, 1: -1, 2: 1} {
		var buf bytes.Buffer
		if _, err := GIF(&buf, []GIFFrame{{Image: frame(t, "r"), DurationMS: 100, Index: 0}, {Image: frame(t, "b"), DurationMS: 100, Index: 1}}, GIFOptions{Loop: loop}); err != nil {
			t.Fatal(err)
		}
		g, err := gif.DecodeAll(&buf)
		if err != nil || g.LoopCount != want {
			t.Errorf("--loop %d: loop count %d (%v), want %d", loop, g.LoopCount, err, want)
		}
	}
}

func TestGIFTooManyColors(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 300, 1))
	for x := range 300 {
		img.SetNRGBA(x, 0, color.NRGBA{R: uint8(x), G: uint8(x >> 8), A: 255})
	}
	_, err := GIF(&bytes.Buffer{}, []GIFFrame{{Image: img, DurationMS: 100, Index: 0}}, GIFOptions{})
	var tm *TooManyColorsError
	if !errors.As(err, &tm) || tm.N != 300 {
		t.Fatalf("error %v", err)
	}
}

func TestSheetLayouts(t *testing.T) {
	fs := []*image.NRGBA{frame(t, "r."), frame(t, ".b"), frame(t, "rr"), frame(t, "bb"), frame(t, "h.")}
	for _, tt := range []struct {
		layout string
		cols   int
		size   image.Point
		last   image.Rectangle
	}{
		{SheetRow, 0, image.Pt(10, 1), image.Rect(8, 0, 10, 1)},
		{SheetCol, 0, image.Pt(2, 5), image.Rect(0, 4, 2, 5)},
		{SheetGrid, 2, image.Pt(4, 3), image.Rect(0, 2, 2, 3)},
		{SheetGrid, 0, image.Pt(10, 1), image.Rect(8, 0, 10, 1)},
		{SheetGrid, 9, image.Pt(10, 1), image.Rect(8, 0, 10, 1)},
	} {
		img, rects := Sheet(fs, tt.layout, tt.cols)
		if img.Rect.Size() != tt.size || rects[4] != tt.last {
			t.Errorf("%s/%d: size %v last %v, want %v %v", tt.layout, tt.cols, img.Rect.Size(), rects[4], tt.size, tt.last)
		}
	}
	img, rects := Sheet(fs, SheetGrid, 2)
	if got := img.NRGBAAt(rects[1].Min.X+1, rects[1].Min.Y); got != (color.NRGBA{B: 255, A: 255}) {
		t.Errorf("frame 1 pixel %v", got)
	}
}

func TestAtlasGoldens(t *testing.T) {
	frames := []SheetFrame{
		{Index: 0, Rect: image.Rect(0, 0, 4, 4), DurationMS: 100, Anchors: map[string]doc.Point{"hand": {X: 3, Y: 2}}},
		{Index: 1, Rect: image.Rect(4, 0, 8, 4), DurationMS: 80, Anchors: map[string]doc.Point{"hand": {X: 3, Y: 3}, "foot": {X: 1, Y: 3}}},
		{Index: 2, Rect: image.Rect(0, 4, 4, 8), DurationMS: 120},
	}
	tags := []doc.Tag{{Name: "idle", From: 0, To: 1, Direction: "pingpong"}, {Name: "gone", From: 2, To: 3, Direction: "forward"}}
	for _, f := range []string{AtlasPixopher, AtlasAseprite, AtlasAsepriteArray} {
		t.Run(f, func(t *testing.T) {
			got, err := Atlas(f, "hero.png", "hero", image.Pt(8, 8), 1, frames, tags)
			if err != nil {
				t.Fatal(err)
			}
			golden.Check(t, filepath.Join("testdata", "atlas-"+f+".json"), got)
		})
	}
	if _, err := Atlas("nope", "a.png", "a", image.Pt(1, 1), 1, frames, nil); err == nil {
		t.Error("an unknown format")
	}
}

// TestStableJSONFiles holds the atlases and the JSON export, which other
// programs read, to docs/stability.md. The goldens above are the samples.
func TestStableJSONFiles(t *testing.T) {
	var facts []string
	for name, maps := range map[string][]string{
		"atlas-pixopher": {".frames[].anchors"}, "atlas-aseprite": {".frames"}, "atlas-aseprite-array": nil, "dump": nil,
	} {
		data, err := os.ReadFile(filepath.Join("testdata", name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		got, err := golden.Shape(name, data, maps...)
		if err != nil {
			t.Fatal(err)
		}
		facts = append(facts, got...)
	}
	golden.Stable(t, filepath.Join("testdata", "stable.txt"), facts)
}

func TestSVGMergesRects(t *testing.T) {
	var buf bytes.Buffer
	img := frame(t,
		"rrb.",
		"rrb.",
		"r.bh")
	if err := SVG(&buf, img, SVGOptions{Scale: 4}); err != nil {
		t.Fatal(err)
	}
	golden.Check(t, filepath.Join("testdata", "merge.svg"), buf.Bytes())
	buf.Reset()
	vars := map[[3]uint8]string{{255, 0, 0}: "red", {255, 255, 255}: "paper"}
	if err := SVG(&buf, img, SVGOptions{Vars: vars}); err != nil {
		t.Fatal(err)
	}
	golden.Check(t, filepath.Join("testdata", "vars.svg"), buf.Bytes())
	buf.Reset()
	if err := SVG(&buf, image.NewNRGBA(image.Rect(0, 0, 2, 2)), SVGOptions{}); err != nil || strings.Contains(buf.String(), "<rect") {
		t.Errorf("an empty image: %v %q", err, buf.String())
	}
}

func TestDump(t *testing.T) {
	var buf bytes.Buffer
	if err := Dump(&buf, []*image.NRGBA{frame(t, "r.", "hb")}, []int{100}, "0.8.0"); err != nil {
		t.Fatal(err)
	}
	golden.Check(t, filepath.Join("testdata", "dump.json"), buf.Bytes())
}
