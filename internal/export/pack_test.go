package export

import (
	"image"
	"math/rand/v2"
	"slices"
	"testing"
)

// TestPack packs random pictures: none overlaps another or its padding, all
// are on the sheet, and the sheet isn't mostly empty.
func TestPack(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		sizes := make([]image.Point, 1+r.IntN(80))
		area := 0
		for i := range sizes {
			sizes[i] = image.Pt(r.IntN(40), 1+r.IntN(40)) // some are empty
			area += sizes[i].X * sizes[i].Y
		}
		padding := r.IntN(4)
		size, at := Pack(sizes, padding, MaxSide)
		inside := image.Rectangle{Min: image.Pt(padding, padding), Max: size.Sub(image.Pt(padding, padding))}
		var rects []image.Rectangle
		for i, p := range at {
			rect := image.Rectangle{Min: p, Max: p.Add(sizes[i])}
			if rect.Empty() {
				if p != (image.Point{}) {
					t.Fatalf("an empty picture is at %v", p)
				}
				continue
			}
			if !rect.In(inside) {
				t.Fatalf("%v is not in %v", rect, inside)
			}
			wide := image.Rectangle{Min: rect.Min, Max: rect.Max.Add(image.Pt(padding, padding))}
			for _, o := range rects {
				if wide.Overlaps(image.Rectangle{Min: o.Min, Max: o.Max.Add(image.Pt(padding, padding))}) {
					t.Fatalf("%v and %v are closer than %d", rect, o, padding)
				}
			}
			rects = append(rects, rect)
		}
		if len(rects) > 30 && padding == 0 && area*10 < size.X*size.Y*7 {
			t.Errorf("%d pictures fill %d of %d pixels", len(rects), area, size.X*size.Y)
		}
		if s, a := Pack(sizes, padding, MaxSide); s != size || !slices.Equal(a, at) {
			t.Fatal("the same sizes are packed in two ways")
		}
	}
}

// TestPackLimit: a sheet stays within the limit when a wider or taller one
// would waste less.
func TestPackLimit(t *testing.T) {
	sizes := make([]image.Point, 90)
	for i := range sizes {
		sizes[i] = image.Pt(10, 10)
	}
	if size, _ := Pack(sizes, 0, 100); size.X > 100 || size.Y > 100 {
		t.Errorf("90 pictures of 10x10 take %v", size)
	}
	if size, _ := Pack([]image.Point{{0, 0}}, 2, 100); size != image.Pt(1, 1) {
		t.Errorf("nothing takes %v", size)
	}
}
