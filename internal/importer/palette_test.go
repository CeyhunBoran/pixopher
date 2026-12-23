package importer

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/golden"
)

func rgb(r, g, b uint8) doc.RGBA { return doc.RGBA{R: r, G: g, B: b, A: 255} }

var sample = []Swatch{{rgb(26, 28, 44), "ink"}, {rgb(177, 62, 83), "blood_red"}, {rgb(255, 255, 255), "white"}}

// TestWritePalette compares each format with a golden file, and reads it
// back: names survive where the format has them.
func TestWritePalette(t *testing.T) {
	for _, tt := range []struct {
		ext   string
		names bool
	}{{".hex", false}, {".gpl", true}, {".pal", false}, {".ase", true}, {".png", false}} {
		data, err := WritePalette("out"+tt.ext, "hero", sample)
		if err != nil {
			t.Fatal(err)
		}
		golden.Check(t, filepath.Join("testdata", "sample"+tt.ext), data)
		got, err := ReadPalette("in"+strings.ToUpper(tt.ext), data)
		if err != nil {
			t.Fatal(err)
		}
		want := make([]Swatch, len(sample))
		for i, s := range sample {
			if want[i] = s; !tt.names {
				want[i].Name = ""
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: read %v, want %v", tt.ext, got, want)
		}
	}
	glass := []Swatch{{Color: doc.RGBA{R: 200, G: 100, B: 50, A: 77}}}
	data, err := WritePalette("glass.png", "", glass)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ReadPalette("glass.png", data); err != nil || !reflect.DeepEqual(got, glass) {
		t.Errorf("a see-through color comes back as %v, %v", got, err)
	}
	if _, err := WritePalette("out.png", "", make([]Swatch, 257)); code(err) != errs.TooLarge {
		t.Errorf("writing 257 colors as an image: %v", err)
	}
	if _, err := WritePalette("out.aseprite", "", sample); code(err) != errs.UnsupportedFormat {
		t.Errorf("writing .aseprite: %v", err)
	}
}

func code(err error) errs.Code {
	if e, ok := errors.AsType[*errs.Error](err); ok {
		return e.Code
	}
	return ""
}

// aseprite builds a sprite file with one frame that holds chunks.
func aseprite(depth, hole int, chunks ...[]byte) []byte {
	le := binary.LittleEndian
	var body []byte
	for _, c := range chunks {
		body = append(le.AppendUint32(body, uint32(len(c)+4)), c...)
	}
	frame := le.AppendUint32(nil, uint32(len(body)+16))
	frame = le.AppendUint16(frame, asepriteFrame)
	frame = le.AppendUint16(frame, uint16(len(chunks)))
	frame = append(append(frame, make([]byte, 8)...), body...)
	h := make([]byte, 128)
	le.PutUint32(h, uint32(128+len(frame)))
	le.PutUint16(h[4:], asepriteMagic)
	le.PutUint16(h[6:], 1)
	le.PutUint16(h[12:], uint16(depth))
	h[28] = byte(hole)
	return append(h, frame...)
}

func newChunk() []byte {
	le := binary.LittleEndian
	c := le.AppendUint16(nil, asepritePalette)
	c = le.AppendUint32(c, 3)
	c = le.AppendUint32(c, 0)
	c = le.AppendUint32(c, 2)
	c = append(c, make([]byte, 8)...)
	c = append(c, 0, 0, 9, 9, 9, 255)
	c = append(c, 1, 0, 1, 2, 3, 128, 4, 0)
	c = append(c, "Glow"...)
	return append(c, 0, 0, 4, 5, 6, 255)
}

func oldChunk() []byte {
	return []byte{4, 0, 1, 0, 0, 2, 7, 7, 7, 8, 8, 8}
}

func TestReadPalette(t *testing.T) {
	c := func(cs ...doc.RGBA) []Swatch {
		var out []Swatch
		for _, x := range cs {
			out = append(out, Swatch{Color: x})
		}
		return out
	}
	aseHead := "ASEF\x00\x01\x00\x00\x00\x00\x00\x03"
	gray := "\x00\x01\x00\x00\x00\x0c\x00\x00Gray\x3f\x80\x00\x00\x00\x02"
	for _, tt := range []struct {
		name, path, data string
		want             []Swatch
	}{
		{"hex", "p.hex", "\ufeff; mine\r\n#1A1c2C\r\n\r\nff000080\n", c(rgb(26, 28, 44), doc.RGBA{R: 255, A: 128})},
		{"gpl", "p.GPL", "GIMP Palette\nName: x\nColumns: 4\n# c\n  0   0 255\tDeep  Blue!\n1 2 3\n4 5 6 Untitled\n7 8 9 070809\n",
			[]Swatch{{rgb(0, 0, 255), "deep_blue"}, {rgb(1, 2, 3), ""}, {rgb(4, 5, 6), ""}, {rgb(7, 8, 9), ""}}},
		{"gpl with alpha", "p.gpl", "GIMP Palette\nChannels: RGBA\n#\n1 2 3 128 Glow\n", []Swatch{{doc.RGBA{R: 1, G: 2, B: 3, A: 128}, "glow"}}},
		{"pal", "p.pal", "JASC-PAL\r\n0100\r\n2\r\n1 2 3\r\n4 5 6 0\r\n", c(rgb(1, 2, 3), doc.RGBA{R: 4, G: 5, B: 6})},
		{"ase with a group and gray", "p.ase", aseHead + "\xc0\x01\x00\x00\x00\x04\x00\x01\x00\x00" + gray + "\xc0\x02\x00\x00\x00\x00", c(rgb(255, 255, 255))},
		{"aseprite", "p.aseprite", string(aseprite(32, 0, oldChunk(), newChunk())),
			[]Swatch{{rgb(9, 9, 9), ""}, {doc.RGBA{R: 1, G: 2, B: 3, A: 128}, "glow"}, {rgb(4, 5, 6), ""}}},
		{"indexed aseprite", "p.ase", string(aseprite(8, 0, newChunk())),
			[]Swatch{{doc.RGBA{R: 9, G: 9, B: 9}, ""}, {doc.RGBA{R: 1, G: 2, B: 3, A: 128}, "glow"}, {rgb(4, 5, 6), ""}}},
		{"old aseprite", "p.ase", string(aseprite(32, 0, oldChunk())), c(rgb(7, 7, 7), rgb(8, 8, 8))},
	} {
		got, err := ReadPalette(tt.path, []byte(tt.data))
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %v, %v; want %v", tt.name, got, err, tt.want)
		}
	}
}

func TestReadPaletteErrors(t *testing.T) {
	for _, tt := range []struct {
		path, data string
		code       errs.Code
		msg        string
	}{
		{"p.hex", "red\n", errs.ParseError, "line 1 is not a color"},
		{"p.hex", "#fff\n", errs.ParseError, "line 1 is not a color"},
		{"p.hex", "", errs.ParseError, "it holds no colors"},
		{"p.gpl", "1 2 3\n", errs.ParseError, `it doesn't start with "GIMP Palette"`},
		{"p.gpl", "GIMP Palette\n1 2 300\n", errs.ParseError, "line 2 is not"},
		{"p.pal", "RIFF....PAL data", errs.UnsupportedFormat, "RIFF"},
		{"p.pal", "JASC-PAL\n0100\n3\n1 2 3\n", errs.ParseError, `it says it has "3" colors, and there are 1`},
		{"p.pal", "JASC-PAL", errs.ParseError, "it doesn't start with JASC-PAL"},
		{"p.ase", "hello", errs.UnsupportedFormat, "neither"},
		{"p.ase", "ASEF\x00\x01\x00\x00\xff\xff\xff\xff", errs.ParseError, "ends early"},
		{"p.ase", "ASEF\x00\x01\x00\x00\x00\x00\x00\x01\x00\x01\x00\x00\x00\x06\x00\x00CMYK", errs.UnsupportedFormat, `"CMYK"`},
		{"p.txt", "", errs.UnsupportedFormat, "can't read a palette from"},
		{"p.png", "", errs.UnsupportedFormat, "it is not a PNG"},
	} {
		_, err := ReadPalette(tt.path, []byte(tt.data))
		if code(err) != tt.code || !strings.Contains(err.Error(), tt.msg) {
			t.Errorf("%s %q: got %v, want %s %q", tt.path, tt.data, err, tt.code, tt.msg)
		}
	}
}

// TestReadBroken: a binary file that is cut or changed anywhere is an error
// or other colors, never a panic or a long wait.
func TestReadBroken(_ *testing.T) {
	ase, _ := WritePalette("p.ase", "", sample)
	for _, data := range [][]byte{ase, aseprite(8, 0, oldChunk(), newChunk())} {
		for i := range data {
			_, _ = ReadPalette("p.ase", data[:i])
			for _, v := range []byte{0, 1, 0x7f, 0xff} {
				b := bytes.Clone(data)
				b[i] = v
				_, _ = ReadPalette("p.ase", b)
			}
		}
	}
}

func FuzzReadPalette(f *testing.F) {
	for _, ext := range []string{".hex", ".gpl", ".pal", ".ase"} {
		data, _ := WritePalette("p"+ext, "", sample)
		f.Add("p"+ext, data)
	}
	f.Add("p.ase", aseprite(8, 0, oldChunk(), newChunk()))
	f.Fuzz(func(t *testing.T, path string, data []byte) {
		got, err := ReadPalette(path, data)
		if err != nil {
			return
		}
		for _, s := range got {
			if s.Name != "" && !doc.ValidName(s.Name) {
				t.Fatalf("invalid name %q", s.Name)
			}
		}
	})
}

func TestUnit(t *testing.T) {
	for v, want := range map[float32]uint8{0: 0, 1: 255, 2: 255, -1: 0, 0.5: 128, float32(math.NaN()): 0} {
		c := cursor{b: binary.BigEndian.AppendUint32(nil, math.Float32bits(v)), order: binary.BigEndian}
		if got := c.unit(); got != want {
			t.Errorf("unit(%v) = %d, want %d", v, got, want)
		}
	}
}
