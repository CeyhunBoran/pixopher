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
// not apply.
func ASCII(d *doc.Doc, pix []doc.Index, v View, cols, rows int) []string {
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
			case pix == nil:
				sb.WriteString(d.Palette.Entries[doc.Transparent].Key)
			default:
				sb.WriteString(d.Palette.Entries[pix[y*d.W+x]].Key)
			}
		}
		out[r] = strings.TrimRight(sb.String(), " ")
	}
	return out
}
