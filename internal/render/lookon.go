package render

import (
	"image"
	"image/color"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// The art has half its longer side of the background around it, within these.
const (
	lookOnMinMargin = 8
	lookOnMaxMargin = 32
)

// Backdrop is what AddOn shows the art on: a plane of pixels, and the point of
// it where the top left corner of the canvas goes.
type Backdrop struct {
	W, H int
	Pix  []doc.RGBA // in reading order
	At   image.Point
	// Repeats says that the picture goes on in every direction. Otherwise the
	// canvas must be inside it at At.
	Repeats bool
}

// under is the pixel of the plane at p, over mid gray where it is see-through.
func (b Backdrop) under(p image.Point) [3]uint8 {
	x, y := ((p.X%b.W)+b.W)%b.W, ((p.Y%b.H)+b.H)%b.H
	return overBG(color.NRGBA(b.Pix[y*b.W+x]), lookMid)
}

// AddOn grows the sheet downward by two tiles, "on:1x" and "on:2x": frame of
// d on b at real size and at twice that, with some of b around it. A picture
// that doesn't repeat ends at its edge, so there the art has less around it.
// The tiles are side by side, or one above the other when the sheet would get
// wider than it is and than LookMaxSide.
func (s *Sheet) AddOn(d *doc.Doc, frame int, b Backdrop) {
	margin := min(max(max(d.W, d.H)/2, lookOnMinMargin), lookOnMaxMargin)
	canvas := image.Rect(0, 0, d.W, d.H).Add(b.At)
	part := canvas.Inset(-margin)
	if !b.Repeats {
		part = part.Intersect(image.Rect(0, 0, b.W, b.H))
	}
	art := Composite(d, frame)
	band := lookBand(s.scale)
	size := s.Image.Rect.Size()
	w, h := part.Dx(), part.Dy()
	w1 := max(w, TextWidth("on 1x")*s.scale)

	one := image.Pt(lookPad, size.Y+band)
	two := one.Add(image.Pt(w1+lookPad, 0))
	by := image.Pt(two.X+2*w+lookPad, band+2*h+lookPad)
	if by.X > max(size.X, LookMaxSide) {
		two = one.Add(image.Pt(0, h+lookPad+band))
		by = image.Pt(2*w+2*lookPad, 2*band+3*h+2*lookPad)
	}
	s.grow(by)
	for _, t := range []struct {
		name, label string
		at          image.Point
		z           int
	}{{"on:1x", "on 1x", one, 1}, {"on:2x", "on 2x", two, 2}} {
		for y := range h {
			for x := range w {
				p := part.Min.Add(image.Pt(x, y))
				c := b.under(p)
				if p.In(canvas) {
					p = p.Sub(canvas.Min)
					c = overBG(art.NRGBAAt(p.X, p.Y), c)
				}
				fillRect(s.Image, cell(t.at, x, y, t.z), c)
			}
		}
		s.Tiles = append(s.Tiles, Tile{t.name, image.Rectangle{t.at, t.at.Add(image.Pt(w*t.z, h*t.z))}})
		s.label(t.label, t.at.Sub(image.Pt(0, band)), max(w*t.z, w1))
	}
}
