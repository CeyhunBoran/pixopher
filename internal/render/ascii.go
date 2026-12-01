package render

import (
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// ASCII draws the part of the canvas that v shows as palette keys, like
// `show` does: pix is a cel of d (nil for an empty one), a pixel is its key
// repeated Zoom times in a row and Zoom rows high, and transparent pixels
// are the transparent key. The screen has cols/KeyWidth units across, and
// space is left where the canvas is not. No color, so the background does
// not apply. Keys of pixels in fl (which may be nil) are drawn in reverse
// video, the stroke flash (D92).
func ASCII(d *doc.Doc, pix []doc.Index, v View, fl *Flash, cols, rows int) []string {
	kw := d.KeyWidth
	xs, ys := axis(d.W, v.Zoom, v.X, cols/kw), axis(d.H, v.Zoom, v.Y, rows)
	out := make([]string, rows)
	var sb strings.Builder
	for r, y := range ys {
		sb.Reset()
		for _, x := range xs {
			switch {
			case x < 0 || y < 0:
				sb.WriteString(strings.Repeat(" ", kw))
			default:
				key := d.Palette.Entries[doc.Transparent].Key
				if pix != nil {
					key = d.Palette.Entries[pix[y*d.W+x]].Key
				}
				if fl.Has(x, y) {
					key = "\x1b[7m" + key + "\x1b[27m"
				}
				sb.WriteString(key)
			}
		}
		out[r] = strings.TrimRight(sb.String(), " ")
	}
	return out
}
