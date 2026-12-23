package render

import (
	"image"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// Onion skin tints: frames before the shown one are ghosted red,
// frames after it blue, the way animation editors show them.
var (
	onionBefore = doc.RGBA{R: 0xe0, G: 0x50, B: 0x50, A: 0xff}
	onionAfter  = doc.RGBA{R: 0x50, G: 0x90, B: 0xe0, A: 0xff}
)

// onionAlpha is the opacity, out of 255, of a ghost one frame away; a ghost
// n frames away has 1/n of it.
const onionAlpha = 110

// Onion draws frame of d with its neighbors as ghosts under it: up to before
// frames before and after frames after, each frame's whole composite turned
// into one tint at a fraction of its pixel alpha, the farthest first, then
// the frame itself on top as CompositeWith draws it. Frames past either end
// are skipped; nothing wraps around.
func Onion(d *doc.Doc, frame, before, after int, opt Options) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, d.W, d.H))
	ghosts := opt
	ghosts.NoReference = true // a reference doesn't move
	for n := max(before, after); n >= 1; n-- {
		for _, g := range []struct {
			f    int
			ok   bool
			tint doc.RGBA
		}{
			{frame - n, n <= before, onionBefore},
			{frame + n, n <= after, onionAfter},
		} {
			if !g.ok || g.f < 0 || g.f >= len(d.Frames) {
				continue
			}
			ghost := CompositeWith(d, g.f, ghosts)
			for i := 0; i < len(ghost.Pix); i += 4 {
				if a := uint32(ghost.Pix[i+3]); a != 0 {
					over(img.Pix[i:i+4:i+4], g.tint, uint8((a*onionAlpha/255+uint32(n)/2)/uint32(n)))
				}
			}
		}
	}
	top := CompositeWith(d, frame, opt)
	for i := 0; i < len(top.Pix); i += 4 {
		if a := top.Pix[i+3]; a != 0 {
			over(img.Pix[i:i+4:i+4], doc.RGBA{R: top.Pix[i], G: top.Pix[i+1], B: top.Pix[i+2], A: a}, a)
		}
	}
	return img
}
