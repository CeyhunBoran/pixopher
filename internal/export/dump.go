package export

import (
	"fmt"
	"image"
	"io"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// Dump writes frames as a JSON document for tooling:
//
//	{"version": "0.8.0", "size": [2, 1], "durations_ms": [100], "frames": [[["#00000000", "#1a1c2c"]]]}
//
// version is that of the pixopher that wrote it.
// frames[frame][row][column] is the pixel's color as #rrggbb, or #rrggbbaa
// when not opaque, and a fully transparent pixel is #00000000. The text is
// laid out one row of pixels per line.
func Dump(w io.Writer, frames []*image.NRGBA, durationsMS []int, version string) error {
	var b strings.Builder
	cw, ch := frames[0].Rect.Dx(), frames[0].Rect.Dy()
	ds := make([]string, len(durationsMS))
	for i, d := range durationsMS {
		ds[i] = fmt.Sprint(d)
	}
	fmt.Fprintf(&b, "{\n  \"version\": %q,\n  \"size\": [%d, %d],\n  \"durations_ms\": [%s],\n  \"frames\": [", version, cw, ch, strings.Join(ds, ", "))
	for i, f := range frames {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString("\n    [")
		for y := range ch {
			if y > 0 {
				b.WriteByte(',')
			}
			b.WriteString("\n      [")
			for x := range cw {
				if x > 0 {
					b.WriteString(", ")
				}
				p := f.Pix[y*f.Stride+x*4 : y*f.Stride+x*4+4]
				c := doc.RGBA{R: p[0], G: p[1], B: p[2], A: p[3]}
				if p[3] == 0 {
					c = doc.RGBA{}
				}
				fmt.Fprintf(&b, "%q", color.Hex(c))
			}
			b.WriteByte(']')
		}
		b.WriteString("\n    ]")
	}
	b.WriteString("\n  ]\n}\n")
	_, err := io.WriteString(w, b.String())
	return err
}
