package render

import (
	"image"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// pixelOver is what shows at canvas pixel (x, y) of img over the background
// color base: base for a transparent pixel, the pixel blended over base with
// the integer math of Composite for a translucent one, and then pulled toward
// white or black when the stroke flash has the pixel (D92).
func pixelOver(img *image.NRGBA, x, y int, base [3]uint8, fl *Flash) [3]uint8 {
	w := img.Rect.Dx()
	c := base
	if p := img.Pix[(y*w+x)*4 : (y*w+x)*4+4]; p[3] != 0 {
		dst := []byte{c[0], c[1], c[2], 255}
		over(dst, doc.RGBA{R: p[0], G: p[1], B: p[2], A: p[3]}, p[3])
		c = [3]uint8{dst[0], dst[1], dst[2]}
	}
	if fl.Has(x, y) {
		c = flashColor(c)
	}
	return c
}

// Halfblock draws the part of img that v shows as cols x rows terminal
// cells, one string per row. Each cell is a half block with truecolor fg and
// bg, so it carries two screen units vertically. Transparent pixels show the
// background, and translucent ones are blended over it with the same
// integer math as Composite, so the output is the same on every platform.
// A cell whose halves have one color is a space on that background. Cells
// with nothing of the canvas in them are left to the terminal. Rows
// end with a reset. Pixels in fl (which may be nil) are drawn pulled toward
// white or black, the stroke flash (D92).
func Halfblock(img *image.NRGBA, v View, bg Background, fl *Flash, cols, rows int) []string {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	uw, uh := cols, rows*2
	xs, ys := axis(w, v.Zoom, v.X, uw), axisAligned(h, v.Zoom, v.Y, uh, 2)
	unit := func(ux, uy int) (c [3]uint8, ok bool) {
		x, y := xs[ux], ys[uy]
		if x < 0 || y < 0 {
			return c, false
		}
		c = pixelOver(img, x, y, bg.color(ux, uy), fl)
		return c, true
	}
	out := make([]string, rows)
	var sb strings.Builder
	for r := range rows {
		sb.Reset()
		var fg, back *[3]uint8 // what the terminal is set to; nil is the default
		set := func(code string, cur **[3]uint8, c *[3]uint8) {
			if c == nil && *cur != nil {
				sb.WriteString("\x1b[" + code[:1] + "9m")
			} else if c != nil && (*cur == nil || **cur != *c) {
				sb.WriteString("\x1b[" + code + ";2;" + strconv.Itoa(int(c[0])) + ";" +
					strconv.Itoa(int(c[1])) + ";" + strconv.Itoa(int(c[2])) + "m")
			}
			*cur = c
		}
		for x := range cols {
			top, tok := unit(x, 2*r)
			bot, bok := unit(x, 2*r+1)
			switch {
			case tok && bok && top == bot:
				// One color in both halves: a plain background, no glyph, so a
				// font whose half block overshoots its cell cannot paint
				// ticks over the neighboring row.
				set("48", &back, &top)
				sb.WriteString(" ")
			case tok && bok:
				set("38", &fg, &top)
				set("48", &back, &bot)
				sb.WriteString("▀")
			case tok:
				set("38", &fg, &top)
				set("48", &back, nil)
				sb.WriteString("▀")
			case bok:
				set("38", &fg, &bot)
				set("48", &back, nil)
				sb.WriteString("▄")
			default:
				set("48", &back, nil)
				sb.WriteString(" ")
			}
		}
		sb.WriteString("\x1b[0m")
		out[r] = sb.String()
	}
	return out
}
