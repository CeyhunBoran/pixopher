package render

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"image"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
)

// The kitty graphics renderer draws the canvas as one image and puts it on
// the screen with Unicode placeholders (D95): the image is uploaded once as a
// virtual placement, and the text layer holds a grid of U+10EEEE cells whose
// foreground color is the image id. The terminal draws the image where it
// finds those cells, so the viewer's cell renderer keeps owning the screen
// and the header, the caption bar and the help row need no special care.

// KittyID is the id of the viewer's image. It is the foreground color of the
// placeholder cells, so it has to fit in 24 bits, and it is above 255 so that
// terminals do not read it as a palette color.
const KittyID = 0x505850

// KittyQueryID is the id of the 1x1 image the capability query sends.
const KittyQueryID = 31

// Terminal requests the viewer sends to find out what the terminal can do.
// A terminal answers them in order, so the primary device attributes reply
// (DA1, which every terminal gives) marks the end of the others: a graphics
// reply that has not come by then is not coming.
const (
	// KittyQuery asks the terminal to take a 1x1 RGB image without showing
	// it. A terminal with the graphics protocol answers `OK` under
	// KittyQueryID.
	KittyQuery = "\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\"
	// RequestCellSize asks for the size of a cell in pixels (`CSI 6 ; h ; w t`).
	RequestCellSize = "\x1b[16t"
)

// DefaultCell is the cell size in pixels that the viewer assumes until the
// terminal says what it is. The usual cell is about twice as tall as wide.
const (
	DefaultCellW = 8
	DefaultCellH = 16
)

// kittyChunk is the most base64 characters one escape sequence carries; the
// protocol allows no more than 4096.
const kittyChunk = 4096

// maxKittyCells is how many rows or columns the placeholder diacritics can
// number.
var maxKittyCells = func() int {
	n := 1
	for kitty.Diacritic(n) != kitty.Diacritic(0) {
		n++
	}
	return n
}()

// KittyFrame is the image of the part of the canvas on screen, and the cells
// it covers. It covers only the cells the canvas touches; the rest of the
// screen is left to the terminal.
type KittyFrame struct {
	Col, Row   int          // the top left cell
	Cols, Rows int          // the size in cells
	Img        *image.NRGBA // Cols*cw x Rows*ch pixels, transparent outside the canvas
}

// Kitty rasterizes the part of img that v shows on a screen of cols x rows
// cells of cw x ch pixels. The screen unit is one real pixel, so the zoom is
// a whole number of screen pixels per canvas pixel and edges are sharp at
// any zoom. Transparent canvas pixels show the background, as in Halfblock
// (the checker has the same squares, one cell row high), and the image is
// transparent outside the canvas. A canvas wider or taller than the
// placeholders can number is cut at the far edge. It reports false when no
// canvas pixel is on screen.
func Kitty(img *image.NRGBA, v View, bg Background, fl *Flash, cols, rows, cw, ch int) (KittyFrame, bool) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if cols < 1 || rows < 1 || cw < 1 || ch < 1 || w < 1 || h < 1 {
		return KittyFrame{}, false
	}
	uw, uh := cols*cw, rows*ch
	xs, ys := axis(w, v.Zoom, v.X, uw), axis(h, v.Zoom, v.Y, uh)
	x0, x1 := extent(xs)
	y0, y1 := extent(ys)
	if x0 < 0 || y0 < 0 {
		return KittyFrame{}, false
	}
	f := KittyFrame{Col: x0 / cw, Row: y0 / ch}
	f.Cols = min(x1/cw+1-f.Col, maxKittyCells)
	f.Rows = min(y1/ch+1-f.Row, maxKittyCells)
	iw, ih := f.Cols*cw, f.Rows*ch
	out := image.NewNRGBA(image.Rect(0, 0, iw, ih))
	for iy := range ih {
		uy := f.Row*ch + iy
		y := ys[uy]
		if y < 0 {
			continue
		}
		for ix := range iw {
			ux := f.Col*cw + ix
			x := xs[ux]
			if x < 0 {
				continue
			}
			c := pixelOver(img, x, y, bg.color(ux/cw, uy*2/ch), fl)
			o := (iy*iw + ix) * 4
			out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = c[0], c[1], c[2], 255
		}
	}
	f.Img = out
	return f, true
}

// extent is the first and last index of m that maps to a canvas pixel, or
// -1, -1 when none does.
func extent(m []int) (first, last int) {
	first, last = -1, -1
	for i, p := range m {
		if p < 0 {
			continue
		}
		if first < 0 {
			first = i
		}
		last = i
	}
	return first, last
}

// KittyUpload is the escape sequence that sends f to the terminal as image
// id, with a virtual placement of f.Cols x f.Rows cells for the placeholders
// to show (a=T,U=1). Sending an id again replaces the image, so an update is
// one more upload and the placeholder cells stay where they are. The pixels
// are zlib-compressed (o=z), which shrinks flat pixel art to a few hundred
// bytes. With tmux the sequence is wrapped in tmux's passthrough.
func KittyUpload(id int, f KittyFrame, tmux bool) string {
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	_, _ = zw.Write(f.Img.Pix) // a bytes.Buffer does not fail
	_ = zw.Close()
	return kittyTransmit(id, f, z.Bytes(), true, tmux)
}

// kittyTransmit splits data (the image's RGBA bytes, zlib-compressed when
// compressed is set) into chunks and wraps each in a graphics command. Only
// the first chunk has the image's keys.
func kittyTransmit(id int, f KittyFrame, data []byte, compressed, tmux bool) string {
	enc := base64.StdEncoding.EncodeToString(data)
	var sb strings.Builder
	for first := true; first || enc != ""; first = false {
		n := min(len(enc), kittyChunk)
		chunk := enc[:n]
		enc = enc[n:]
		more := "m=0"
		if enc != "" {
			more = "m=1"
		}
		var opts []string
		if first {
			opts = []string{"a=T", "U=1", "f=32",
				"s=" + strconv.Itoa(f.Img.Rect.Dx()), "v=" + strconv.Itoa(f.Img.Rect.Dy()),
				"i=" + strconv.Itoa(id),
				"c=" + strconv.Itoa(f.Cols), "r=" + strconv.Itoa(f.Rows), "q=2"}
			if compressed {
				opts = append(opts, "o=z")
			}
		}
		sb.WriteString(wrapTmux(ansi.KittyGraphics([]byte(chunk), append(opts, more)...), tmux))
	}
	return sb.String()
}

// KittyDelete is the escape sequence that deletes image id and frees its
// data, so no image is left on the terminal when the viewer ends.
func KittyDelete(id int, tmux bool) string {
	return wrapTmux(ansi.KittyGraphics(nil, "a=d", "d=I", "i="+strconv.Itoa(id), "q=2"), tmux)
}

func wrapTmux(seq string, tmux bool) string {
	if tmux {
		return ansi.TmuxPassthrough(seq)
	}
	return seq
}

// KittyRows is the text layer for f: rows lines, with the placeholder cells
// where the image goes and nothing elsewhere. Every cell names its row and
// column with a diacritic, so the terminal needs no state between cells and
// the viewer's cell renderer can redraw any of them alone. The foreground
// color is the image id, so it has to reach the terminal as 24-bit color.
func KittyRows(id int, f KittyFrame, rows int) []string {
	out := make([]string, rows)
	fg := "\x1b[38;2;" + strconv.Itoa(id>>16&255) + ";" + strconv.Itoa(id>>8&255) + ";" +
		strconv.Itoa(id&255) + "m"
	var sb strings.Builder
	for r := range min(f.Rows, max(rows-f.Row, 0)) {
		sb.Reset()
		sb.WriteString(strings.Repeat(" ", f.Col))
		sb.WriteString(fg)
		for c := range f.Cols {
			sb.WriteRune(kitty.Placeholder)
			sb.WriteRune(kitty.Diacritic(r))
			sb.WriteRune(kitty.Diacritic(c))
		}
		sb.WriteString("\x1b[0m")
		out[f.Row+r] = sb.String()
	}
	return out
}
