package render

import (
	"image"
)

// ANSI draws area of img as one frame of truecolor halfblock text, one
// string per cell row, for `show --ansi` (D91, D93). Every canvas pixel is
// zoom x zoom screen units, and there is no window: the frame is as big as
// the area needs, zoom columns and half a row per pixel, so an odd number
// of unit rows leaves the last half row to the terminal. Transparent pixels
// show bg. The bytes are the same as `watch` writes for the same pixels.
func ANSI(img *image.NRGBA, area image.Rectangle, zoom int, bg Background) []string {
	area = area.Intersect(img.Rect)
	if area.Empty() {
		return nil
	}
	zoom = min(max(zoom, 1), MaxZoom)
	w, h := area.Dx(), area.Dy()
	// Halfblock indexes img by its width, so the area is copied out rather
	// than taken as a sub-image that shares the full canvas's stride.
	part := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		src := img.PixOffset(area.Min.X, area.Min.Y+y)
		copy(part.Pix[y*w*4:(y+1)*w*4], img.Pix[src:src+w*4])
	}
	return Halfblock(part, View{Zoom: zoom}, bg, nil, w*zoom, (h*zoom+1)/2)
}
