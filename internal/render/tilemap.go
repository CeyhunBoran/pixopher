package render

import (
	"image"
)

// TileMap draws a map of tiles that are at rects on sheet, all of them w x h;
// an index of -1 is a cell without one. It is on the mid gray that look
// shows art on, at the largest whole zoom, up to LookZoom, at which it stays
// within LookMaxSide, and at 1 when it is larger.
func TileMap(sheet *image.NRGBA, rects []image.Rectangle, cells [][]int, w, h int) *image.NRGBA {
	size := image.Pt(len(cells[0])*w, len(cells)*h)
	z := LookZoom
	for z > 1 && max(size.X, size.Y)*z > LookMaxSide {
		z--
	}
	img := image.NewNRGBA(image.Rectangle{Max: size.Mul(z)})
	fillRect(img, img.Rect, lookMid)
	for cy, row := range cells {
		for cx, i := range row {
			if i < 0 {
				continue
			}
			for y := range h {
				for x := range w {
					c := sheet.NRGBAAt(rects[i].Min.X+x, rects[i].Min.Y+y)
					fillRect(img, cell(image.Point{}, cx*w+x, cy*h+y, z), overBG(c, lookMid))
				}
			}
		}
	}
	return img
}
