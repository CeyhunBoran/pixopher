// Package importer reads files made by other programs. So far that is
// palette files (docs/palettes.md#palette-files-done), which it also writes.
package importer

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	imgcolor "image/color"
	"image/png"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// Swatch is one color of a palette file.
type Swatch struct {
	Color doc.RGBA
	Name  string // a valid entry name, or "" when the file has none
}

// MaxFile is the largest palette or image file that is read, in bytes.
const MaxFile = 32 << 20

// paletteExts are the extensions ReadPalette takes. The last two are only read.
var paletteExts = []string{".hex", ".gpl", ".pal", ".ase", ".aseprite", ".png"}

// IsPaletteFile reports whether path has the extension of a palette file.
func IsPaletteFile(path string) bool {
	return slices.Contains(paletteExts, strings.ToLower(filepath.Ext(path)))
}

// PaletteFormats lists the extensions WritePalette takes, for messages.
const PaletteFormats = PaletteFiles

// PaletteFiles lists the extensions ReadPalette takes, for messages.
const PaletteFiles = ".hex, .gpl, .pal, .ase or .png"

// ReadPalette reads the colors of a palette file, in file order. The
// extension of path picks the format; .ase is told apart by its first bytes,
// because Adobe's swatches and Aseprite's sprites share it.
func ReadPalette(path string, data []byte) ([]Swatch, error) {
	var (
		out []Swatch
		err error
	)
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".hex":
		out, err = readHex(data)
	case ".gpl":
		out, err = readGPL(data)
	case ".pal":
		out, err = readPAL(data)
	case ".ase", ".aseprite":
		switch {
		case bytes.HasPrefix(data, []byte("ASEF")):
			out, err = readASE(data)
		case len(data) >= 6 && binary.LittleEndian.Uint16(data[4:]) == asepriteMagic:
			out, err = readAseprite(data)
		default:
			err = errs.New(errs.UnsupportedFormat, "it is neither an Adobe swatch file nor an Aseprite sprite")
		}
	case ".png":
		out, err = readStrip(data)
	default:
		return nil, errs.New(errs.UnsupportedFormat, "can't read a palette from %q", path).
			WithHint("use a %s file", PaletteFiles)
	}
	if err == nil && len(out) == 0 {
		err = bad("it holds no colors")
	}
	if e, ok := errors.AsType[*errs.Error](err); ok {
		e.Message = fmt.Sprintf("can't read the palette %s: %s", path, e.Message)
	}
	return out, err
}

// maxStrip is how many colors a palette image has at most. More is a picture.
const maxStrip = 256

// readStrip reads a palette image: its colors in reading order, each once, so
// that one pixel per color and larger squares of color both work.
func readStrip(data []byte) ([]Swatch, error) {
	im, err := readImage(data, false)
	if err != nil {
		if _, ok := errors.AsType[*errs.Error](err); !ok {
			err = bad("%v", err)
		}
		return nil, err
	}
	var out []Swatch
	seen := map[doc.RGBA]bool{{}: true}
	for _, c := range im.Frames[0].Pix {
		if seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, Swatch{Color: c})
		if len(out) > maxStrip {
			return nil, errs.New(errs.TooLarge, "it has more than %d colors, so it is a picture and not a palette", maxStrip).
				WithHint("make a document of it with import and --palette quantize:16, then palette save")
		}
	}
	return out, nil
}

func bad(format string, a ...any) error { return errs.New(errs.ParseError, format, a...) }

// textLines returns the lines of a text file without line ends, surrounding
// space or a byte order mark.
func textLines(data []byte) []string {
	lines := strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return lines
}

// readHex reads one hex color per line, with or without a #. A line that
// starts with ; is a comment.
func readHex(data []byte) ([]Swatch, error) {
	var out []Swatch
	for i, l := range textLines(data) {
		if l == "" || l[0] == ';' {
			continue
		}
		h := strings.TrimPrefix(l, "#")
		c, err := color.ParseHex("#" + h)
		if err != nil || len(h) != 6 && len(h) != 8 {
			return nil, bad("line %d is not a color like ff8800: %.40q", i+1, l)
		}
		out = append(out, Swatch{Color: c})
	}
	return out, nil
}

// channels reads n decimal numbers from 0 to 255.
func channels(fields []string, n int) ([]uint8, bool) {
	if len(fields) < n {
		return nil, false
	}
	out := make([]uint8, n)
	for i := range out {
		v, err := strconv.ParseUint(fields[i], 10, 8)
		if err != nil {
			return nil, false
		}
		out[i] = uint8(v)
	}
	return out, true
}

// readGPL reads a GIMP palette: a header, then "R G B name" lines, or
// "R G B A name" when the header has "Channels: RGBA", which Aseprite writes.
func readGPL(data []byte) ([]Swatch, error) {
	lines := textLines(data)
	if lines[0] != "GIMP Palette" {
		return nil, bad("it doesn't start with \"GIMP Palette\"")
	}
	var out []Swatch
	n := 3
	for i, l := range lines[1:] {
		if v, ok := strings.CutPrefix(l, "Channels:"); ok && strings.TrimSpace(v) == "RGBA" {
			n = 4
		}
		if l == "" || l[0] == '#' || len(out) == 0 && (strings.HasPrefix(l, "Name:") || strings.HasPrefix(l, "Columns:") || strings.HasPrefix(l, "Channels:")) {
			continue
		}
		f := strings.Fields(l)
		c, ok := channels(f, n)
		if !ok {
			return nil, bad("line %d is not \"red green blue name\": %.40q", i+2, l)
		}
		s := Swatch{Color: doc.RGBA{R: c[0], G: c[1], B: c[2], A: 255}, Name: EntryName(strings.Join(f[n:], " "))}
		if n == 4 {
			s.Color.A = c[3]
		}
		out = append(out, s)
	}
	return out, nil
}

// readPAL reads a JASC palette: "JASC-PAL", "0100", the number of colors and
// one "R G B" line each, with an alpha that some programs add.
func readPAL(data []byte) ([]Swatch, error) {
	if bytes.HasPrefix(data, []byte("RIFF")) {
		return nil, errs.New(errs.UnsupportedFormat, "it is a Microsoft RIFF palette, and only JASC .pal files can be read").
			WithHint("save it as .gpl or .hex")
	}
	lines := textLines(data)
	if len(lines) < 3 || lines[0] != "JASC-PAL" {
		return nil, bad("it doesn't start with JASC-PAL")
	}
	var out []Swatch
	for i, l := range lines[3:] {
		if l == "" {
			continue
		}
		f := strings.Fields(l)
		n := min(max(len(f), 3), 4)
		c, ok := channels(f, n)
		if !ok {
			return nil, bad("line %d is not \"red green blue\": %.40q", i+4, l)
		}
		s := Swatch{Color: doc.RGBA{R: c[0], G: c[1], B: c[2], A: 255}}
		if n == 4 {
			s.Color.A = c[3]
		}
		out = append(out, s)
	}
	if n, err := strconv.Atoi(lines[2]); err != nil || n != len(out) {
		return nil, bad("it says it has %.20q colors, and there are %d", lines[2], len(out))
	}
	return out, nil
}

// cursor reads a binary file. A read past the end sets short and gives zeros.
type cursor struct {
	b     []byte
	order binary.ByteOrder
	short bool
}

func (c *cursor) take(n int) []byte {
	if n < 0 || n > len(c.b) {
		c.short = true
		c.b = nil
		return make([]byte, min(max(n, 0), 64))
	}
	out := c.b[:n]
	c.b = c.b[n:]
	return out
}

func (c *cursor) u8() int  { return int(c.take(1)[0]) }
func (c *cursor) u16() int { return int(c.order.Uint16(c.take(2))) }
func (c *cursor) u32() int { return int(c.order.Uint32(c.take(4))) }

// unit reads a float from 0 to 1 as a channel.
func (c *cursor) unit() uint8 {
	v := float64(math.Float32frombits(c.order.Uint32(c.take(4))))
	if !(v > 0) { // NaN too
		return 0
	}
	return uint8(math.Round(min(v, 1) * 255))
}

const (
	aseColor = 0x0001 // the block type of a color; groups are ignored
	aseRGB   = "RGB "
	aseGray  = "Gray"
)

// readASE reads an Adobe Swatch Exchange file, big-endian: "ASEF", a
// version, and blocks of a type, a length and data.
func readASE(data []byte) ([]Swatch, error) {
	c := &cursor{b: data[4:], order: binary.BigEndian}
	c.u32() // version
	n := c.u32()
	var out []Swatch
	for range n {
		kind, size := c.u16(), c.u32()
		b := &cursor{b: c.take(size), order: binary.BigEndian}
		if c.short {
			return nil, bad("it ends early")
		}
		if kind != aseColor {
			continue
		}
		units := make([]uint16, 0, 16)
		for range b.u16() {
			if b.short {
				break
			}
			units = append(units, uint16(b.u16()))
		}
		s := Swatch{Name: EntryName(strings.TrimRight(string(utf16.Decode(units)), "\x00")), Color: doc.RGBA{A: 255}}
		switch model := string(b.take(4)); model {
		case aseRGB:
			s.Color.R, s.Color.G, s.Color.B = b.unit(), b.unit(), b.unit()
		case aseGray:
			v := b.unit()
			s.Color.R, s.Color.G, s.Color.B = v, v, v
		default:
			if !b.short {
				return nil, errs.New(errs.UnsupportedFormat, "it has a %q color, and only RGB and Gray can be read", strings.TrimSpace(model)).
					WithHint("save it with RGB colors")
			}
		}
		if b.short {
			return nil, bad("a color ends early")
		}
		out = append(out, s)
	}
	return out, nil
}

const (
	asepriteMagic    = 0xA5E0
	asepriteFrame    = 0xF1FA
	asepritePalette  = 0x2019
	asepriteOld      = 0x0004
	asepriteMaxColor = 1 << 16
)

// readAseprite reads the palette of the first frame of an Aseprite sprite,
// little-endian: a 128-byte header, then a frame header and its chunks. The
// old palette chunk only counts when there is no new one.
func readAseprite(data []byte) ([]Swatch, error) {
	c := &cursor{b: data, order: binary.LittleEndian}
	h := &cursor{b: c.take(128), order: binary.LittleEndian}
	h.take(12)
	indexed := h.u16() == 8
	h.take(14)
	hole := h.u8() // the entry that is transparent in an indexed sprite
	size := c.u32()
	f := &cursor{b: c.take(size - 4), order: binary.LittleEndian}
	magic, oldCount := f.u16(), f.u16()
	f.take(4)
	count := f.u32()
	if c.short || f.short || magic != asepriteFrame {
		return nil, bad("its first frame is broken")
	}
	if count == 0 {
		count = oldCount
	}
	var fresh, old []Swatch
	for range count {
		size, kind := f.u32(), f.u16()
		b := &cursor{b: f.take(size - 6), order: binary.LittleEndian}
		if f.short {
			return nil, bad("it ends early")
		}
		switch kind {
		case asepritePalette:
			b.take(4)
			from, to := b.u32(), b.u32()
			b.take(8)
			if to < from || to >= asepriteMaxColor {
				return nil, bad("its palette is broken")
			}
			for i := from; i <= to && !b.short; i++ {
				flags := b.u16()
				p := b.take(4)
				s := Swatch{Color: doc.RGBA{R: p[0], G: p[1], B: p[2], A: p[3]}}
				if flags&1 != 0 {
					s.Name = EntryName(string(b.take(b.u16())))
				}
				if indexed && i == hole {
					s.Color.A = 0
				}
				fresh = append(fresh, s)
			}
		case asepriteOld:
			for range b.u16() {
				if b.short {
					break
				}
				b.take(1) // entries to skip: none in a first frame
				n := b.u8()
				if n == 0 {
					n = 256
				}
				for range n {
					p := b.take(3)
					s := Swatch{Color: doc.RGBA{R: p[0], G: p[1], B: p[2], A: 255}}
					if indexed && len(old) == hole {
						s.Color.A = 0
					}
					old = append(old, s)
				}
			}
		}
		if b.short {
			return nil, bad("its palette ends early")
		}
	}
	if fresh != nil {
		return fresh, nil
	}
	return old, nil
}

// EntryName turns the name a file gives a color into a palette entry name:
// lowercase words joined by _. It returns "" when nothing is left that says
// more than the color itself, such as "Untitled", a hex code or a number.
func EntryName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "_"):
			b.WriteByte('_')
		}
	}
	n := b.String()
	n = strings.TrimRight(n[:min(len(n), doc.MaxNameLen)], "_")
	hex := strings.Trim(n, "0123456789abcdef") == "" && (len(n) == 6 || len(n) == 8)
	if n == "untitled" || strings.HasPrefix(n, "index_") || strings.HasPrefix(n, doc.AutoPrefix) || hex || !doc.ValidName(n) {
		return ""
	}
	return n
}

// KeepsAlpha reports whether the palette file at path holds see-through colors.
// Of the formats, only the image has a place for alpha that other programs read.
func KeepsAlpha(path string) bool { return strings.ToLower(filepath.Ext(path)) == ".png" }

// IsPaletteOutput reports whether path can only be meant as a palette, and not
// as a picture, which .png can be too.
func IsPaletteOutput(path string) bool {
	return slices.Contains([]string{".hex", ".gpl", ".pal", ".ase"}, strings.ToLower(filepath.Ext(path)))
}

// WritePalette writes colors as the format that path's extension names. The
// name is the title of formats that have one. Alpha is lost, except where
// KeepsAlpha.
func WritePalette(path, name string, colors []Swatch) ([]byte, error) {
	var b bytes.Buffer
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".hex":
		for _, s := range colors {
			fmt.Fprintf(&b, "%02x%02x%02x\n", s.Color.R, s.Color.G, s.Color.B)
		}
	case ".gpl":
		fmt.Fprintf(&b, "GIMP Palette\nName: %s\nColumns: 0\n#\n", name)
		for _, s := range colors {
			fmt.Fprintf(&b, "%3d %3d %3d\t%s\n", s.Color.R, s.Color.G, s.Color.B, s.Name)
		}
	case ".pal":
		// Programs that read JASC palettes expect Windows line ends.
		fmt.Fprintf(&b, "JASC-PAL\r\n0100\r\n%d\r\n", len(colors))
		for _, s := range colors {
			fmt.Fprintf(&b, "%d %d %d\r\n", s.Color.R, s.Color.G, s.Color.B)
		}
	case ".ase":
		be := binary.BigEndian
		out := append([]byte("ASEF"), 0, 1, 0, 0)
		out = be.AppendUint32(out, uint32(len(colors)))
		for _, s := range colors {
			title := append(utf16.Encode([]rune(s.Name)), 0)
			out = be.AppendUint16(out, aseColor)
			out = be.AppendUint32(out, uint32(2+2*len(title)+4+3*4+2))
			out = be.AppendUint16(out, uint16(len(title)))
			for _, u := range title {
				out = be.AppendUint16(out, u)
			}
			out = append(out, aseRGB...)
			for _, v := range []uint8{s.Color.R, s.Color.G, s.Color.B} {
				out = be.AppendUint32(out, math.Float32bits(float32(v)/255))
			}
			out = be.AppendUint16(out, 2) // a normal color, not a global or spot one
		}
		return out, nil
	case ".png":
		if len(colors) > maxStrip {
			return nil, errs.New(errs.TooLarge, "a palette image has at most %d colors, not %d", maxStrip, len(colors)).
				WithHint("use .hex, .gpl, .pal or .ase")
		}
		strip := image.NewNRGBA(image.Rect(0, 0, len(colors), 1))
		for i, s := range colors {
			strip.SetNRGBA(i, 0, imgcolor.NRGBA(s.Color))
		}
		if err := png.Encode(&b, strip); err != nil {
			return nil, &errs.Error{Code: errs.IO, Message: err.Error()}
		}
	default:
		return nil, errs.New(errs.UnsupportedFormat, "can't save a palette to %q: unknown format %q", path, ext).
			WithHint("use %s", PaletteFormats)
	}
	return b.Bytes(), nil
}
