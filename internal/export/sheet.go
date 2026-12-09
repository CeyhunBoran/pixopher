package export

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"strconv"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// Sheet layouts.
const (
	SheetGrid = "grid"
	SheetRow  = "row"
	SheetCol  = "col"
)

// DefaultSheetCols is the most columns of a grid sheet when --cols is not
// given.
const DefaultSheetCols = 8

// Sheet lays frames, which all have the size of the first, out on one image
// and returns it with each frame's rect on it, in the order of frames. grid
// uses cols columns (DefaultSheetCols or fewer when not given, as many as
// there are frames at most); row is one row and col one column. There is no
// padding between cells, and the unused cells are transparent.
func Sheet(frames []*image.NRGBA, layout string, cols int) (*image.NRGBA, []image.Rectangle) {
	n := len(frames)
	fw, fh := frames[0].Rect.Dx(), frames[0].Rect.Dy()
	switch {
	case layout == SheetRow:
		cols = n
	case layout == SheetCol:
		cols = 1
	case cols < 1:
		cols = min(n, DefaultSheetCols)
	default:
		cols = min(cols, n)
	}
	rows := (n + cols - 1) / cols
	out := image.NewNRGBA(image.Rect(0, 0, cols*fw, rows*fh))
	rects := make([]image.Rectangle, n)
	for i, f := range frames {
		x, y := i%cols*fw, i/cols*fh
		rects[i] = image.Rect(x, y, x+fw, y+fh)
		for row := range fh {
			copy(out.Pix[(y+row)*out.Stride+x*4:], f.Pix[row*f.Stride:row*f.Stride+fw*4])
		}
	}
	return out, rects
}

// Atlas formats.
const (
	AtlasPixopher       = "pixopher"
	AtlasAseprite       = "aseprite"       // the JSON hash Aseprite writes
	AtlasAsepriteArray  = "aseprite-array" // the JSON array form
	asepriteFrameFormat = "%s %d.aseprite"
)

// SheetFrame is what the atlas says about one frame of a sheet.
type SheetFrame struct {
	Index      int // the frame's index in the document
	Rect       image.Rectangle
	DurationMS int
	Anchors    map[string]doc.Point // where each anchor is on this frame, from the frame's own corner, scaled
}

// Atlas returns the JSON that describes a sheet written as imageName (the
// file name) in the given format. name is the document's name, for Aseprite's
// frame names. Tags whose frames are not all on the sheet are left out, and
// the ones kept refer to positions in frames, not document indexes.
func Atlas(format, imageName, name string, size image.Point, scale int, frames []SheetFrame, tags []doc.Tag) ([]byte, error) {
	pos := map[int]int{}
	for i, f := range frames {
		pos[f.Index] = i
	}
	var kept []doc.Tag
	for _, t := range tags {
		from, ok1 := pos[t.From]
		to, ok2 := pos[t.To]
		if ok1 && ok2 {
			kept = append(kept, doc.Tag{Name: t.Name, From: from, To: to, Direction: t.Direction})
		}
	}
	var b bytes.Buffer
	str := func(s string) string { j, _ := json.Marshal(s); return string(j) }
	rect := func(r image.Rectangle) string {
		return fmt.Sprintf(`{"x": %d, "y": %d, "w": %d, "h": %d}`, r.Min.X, r.Min.Y, r.Dx(), r.Dy())
	}
	switch format {
	case AtlasPixopher:
		fmt.Fprintf(&b, "{\n  \"image\": %s,\n  \"size\": [%d, %d],\n  \"frame_size\": [%d, %d],\n  \"scale\": %d,\n  \"frames\": [",
			str(imageName), size.X, size.Y, frames[0].Rect.Dx(), frames[0].Rect.Dy(), scale)
		for i, f := range frames {
			if i > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, "\n    {\"index\": %d, \"rect\": [%d, %d, %d, %d], \"duration_ms\": %d, \"anchors\": {",
				f.Index, f.Rect.Min.X, f.Rect.Min.Y, f.Rect.Dx(), f.Rect.Dy(), f.DurationMS)
			for j, name := range doc.SortedKeys(f.Anchors) {
				if j > 0 {
					b.WriteString(", ")
				}
				fmt.Fprintf(&b, "%s: [%d, %d]", str(name), f.Anchors[name].X, f.Anchors[name].Y)
			}
			b.WriteString("}}")
		}
		b.WriteString("\n  ],\n  \"tags\": [")
		for i, t := range kept {
			if i > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, "\n    {\"name\": %s, \"from\": %d, \"to\": %d, \"direction\": %s}", str(t.Name), t.From, t.To, str(t.Direction))
		}
		if len(kept) > 0 {
			b.WriteString("\n  ")
		}
		b.WriteString("]\n}\n")
	case AtlasAseprite, AtlasAsepriteArray:
		entry := func(f SheetFrame) string {
			return fmt.Sprintf(`{"frame": %s, "rotated": false, "trimmed": false, "spriteSourceSize": %s, "sourceSize": {"w": %d, "h": %d}, "duration": %d}`,
				rect(f.Rect), rect(image.Rect(0, 0, f.Rect.Dx(), f.Rect.Dy())), f.Rect.Dx(), f.Rect.Dy(), f.DurationMS)
		}
		b.WriteString("{\n  \"frames\": ")
		hash := format == AtlasAseprite
		if hash {
			b.WriteString("{")
		} else {
			b.WriteString("[")
		}
		for i, f := range frames {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString("\n    ")
			if hash {
				fmt.Fprintf(&b, "%s: %s", str(fmt.Sprintf(asepriteFrameFormat, name, f.Index)), entry(f))
			} else {
				e := entry(f)
				fmt.Fprintf(&b, `{"filename": %s, %s`, str(fmt.Sprintf(asepriteFrameFormat, name, f.Index)), e[1:])
			}
		}
		if hash {
			b.WriteString("\n  },")
		} else {
			b.WriteString("\n  ],")
		}
		fmt.Fprintf(&b, "\n  \"meta\": {\n    \"app\": \"pixopher\",\n    \"version\": \"1\",\n    \"image\": %s,\n    \"format\": \"RGBA8888\",\n    \"size\": {\"w\": %d, \"h\": %d},\n    \"scale\": %s,\n    \"frameTags\": [",
			str(imageName), size.X, size.Y, str(strconv.Itoa(scale)))
		for i, t := range kept {
			if i > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, "\n      {\"name\": %s, \"from\": %d, \"to\": %d, \"direction\": %s}", str(t.Name), t.From, t.To, str(t.Direction))
		}
		if len(kept) > 0 {
			b.WriteString("\n    ")
		}
		b.WriteString("]\n  }\n}\n")
	default:
		return nil, fmt.Errorf("unknown atlas format %q", format)
	}
	return b.Bytes(), nil
}
