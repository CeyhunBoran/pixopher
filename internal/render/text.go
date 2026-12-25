package render

import (
	"image"
	"image/color"
)

// The size of a caption glyph: Spleen 5x8.
const (
	GlyphW = 5
	GlyphH = 8
)

// glyph returns the rows of r's glyph, top first, with the leftmost pixel in
// bit 7. A character outside printable ASCII is drawn as '?'.
func glyph(r rune) [GlyphH]uint8 {
	if r < ' ' || r > '~' {
		r = '?'
	}
	return spleen[r-' ']
}

// TextWidth is how wide s is drawn at a scale of 1, in pixels.
func TextWidth(s string) int { return len([]rune(s)) * GlyphW }

// DrawText draws s on img with its top left corner at (x, y), each font
// pixel as a scale×scale block of c. Only the set pixels are drawn, and
// pixels off img are clipped. Nothing is smoothed.
func DrawText(img *image.NRGBA, x, y int, s string, c color.NRGBA, scale int) {
	scale = max(scale, 1)
	b := img.Bounds()
	for i, r := range []rune(s) {
		g := glyph(r)
		for gy, row := range g {
			for gx := range GlyphW {
				if row&(0x80>>gx) == 0 {
					continue
				}
				x0, y0 := x+(i*GlyphW+gx)*scale, y+gy*scale
				for py := y0; py < y0+scale; py++ {
					for px := x0; px < x0+scale; px++ {
						if (image.Point{X: px, Y: py}).In(b) {
							img.SetNRGBA(px, py, c)
						}
					}
				}
			}
		}
	}
}

// FitText cuts s to at most n characters, ending in "..." when it was cut
// and there is room for it.
func FitText(s string, n int) string {
	rs := []rune(s)
	if len(rs) <= n {
		return s
	}
	if n <= 3 {
		return string(rs[:max(n, 0)])
	}
	return string(rs[:n-3]) + "..."
}

// Caption colors: light text on a dark strip, fixed so the bytes of a
// timelapse don't depend on the document.
var (
	CaptionBg   = color.NRGBA{R: 0x14, G: 0x14, B: 0x18, A: 0xff}
	CaptionText = color.NRGBA{R: 0xf0, G: 0xf0, B: 0xf0, A: 0xff}
)

// CaptionScale is the font scale of captions under art drawn at scale: a
// quarter of it, at least 1, so a glyph edge stays on the art's pixel grid
// and a 32-pixel sprite at scale 8 fits about 25 characters.
func CaptionScale(scale int) int { return max(scale/4, 1) }

// CaptionHeight is the height of the caption strip under art drawn at
// scale: one line of text and a font pixel of margin above and below.
func CaptionHeight(scale int) int {
	fs := CaptionScale(scale)
	return (GlyphH + 2) * fs
}

// Caption is the caption strip under art of w pixels drawn at scale: text, cut
// to fit with "...".
func Caption(w, scale int, text string) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w*scale, CaptionHeight(scale)))
	for i := 0; i < len(out.Pix); i += 4 {
		copy(out.Pix[i:], []uint8{CaptionBg.R, CaptionBg.G, CaptionBg.B, CaptionBg.A})
	}
	fs := CaptionScale(scale)
	fit := (w*scale - 2*fs) / (GlyphW * fs)
	DrawText(out, fs, fs, FitText(text, fit), CaptionText, fs)
	return out
}
