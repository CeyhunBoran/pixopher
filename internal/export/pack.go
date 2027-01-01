package export

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// SheetPacked is the layout of Pack: pictures of any size, close together.
const SheetPacked = "packed"

// packTries is how many sheet widths Pack compares.
const packTries = 24

// Pack places pictures of the given sizes on one sheet, with padding pixels
// around each one, and returns the size of the sheet and where each picture
// goes, in the order of sizes. An empty picture takes no room and is at 0,0.
// No side is over limit unless the pictures don't fit otherwise. Nothing is
// turned. The result depends on sizes alone, so it is the same everywhere.
func Pack(sizes []image.Point, padding, limit int) (image.Point, []image.Point) {
	order := make([]int, 0, len(sizes))
	area, widest := 0, 0
	for i, s := range sizes {
		if s.X == 0 || s.Y == 0 {
			continue
		}
		order = append(order, i)
		area += (s.X + padding) * (s.Y + padding)
		widest = max(widest, s.X+padding)
	}
	at := make([]image.Point, len(sizes))
	if len(order) == 0 {
		return image.Pt(1, 1), at // an image has at least one pixel
	}
	// Tall pictures first leave the fewest gaps.
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Or(cmp.Compare(sizes[b].Y, sizes[a].Y), cmp.Compare(sizes[b].X, sizes[a].X))
	})
	side := int(math.Sqrt(float64(area)))
	var best image.Point
	for try := range packTries {
		// From a square that everything would just fill to one twice as wide.
		w := max(widest, side+side*try/(packTries-1))
		if try > 0 && w+padding > limit {
			break
		}
		size, places := packInto(sizes, order, padding, w)
		if try == 0 || betterSheet(size, best, limit) {
			best, at = size, places
		}
	}
	return best, at
}

// betterSheet reports whether a sheet of size a is better than one of size b:
// within limit, then smaller, then closer to a square.
func betterSheet(a, b image.Point, limit int) bool {
	over := func(p image.Point) int { return max(0, max(p.X, p.Y)-limit) }
	return cmp.Or(
		cmp.Compare(over(a), over(b)),
		cmp.Compare(a.X*a.Y, b.X*b.Y),
		cmp.Compare(max(a.X, a.Y), max(b.X, b.Y))) < 0
}

// packInto places the pictures in order, each as high up as it fits and then
// as far left, on a sheet whose inside is w wide. skyline is the lower edge of
// what is placed, left to right.
func packInto(sizes []image.Point, order []int, padding, w int) (image.Point, []image.Point) {
	type step struct{ x, y, w int }
	skyline := []step{{0, 0, w}}
	at := make([]image.Point, len(sizes))
	var used image.Point
	for _, i := range order {
		pw, ph := sizes[i].X+padding, sizes[i].Y+padding
		bestI, bestY := -1, 0
		for s := range skyline {
			if skyline[s].x+pw > w {
				break
			}
			y := 0
			for t, left := s, pw; left > 0; t++ {
				y = max(y, skyline[t].y)
				left -= skyline[t].w
			}
			if bestI < 0 || y < bestY {
				bestI, bestY = s, y
			}
		}
		x := skyline[bestI].x
		at[i] = image.Pt(x+padding, bestY+padding)
		used = image.Pt(max(used.X, x+pw), max(used.Y, bestY+ph))
		// The picture covers the steps below it, the last one maybe in part.
		end := bestI
		for end < len(skyline) && skyline[end].x+skyline[end].w <= x+pw {
			end++
		}
		if end < len(skyline) && skyline[end].x < x+pw {
			cut := x + pw - skyline[end].x
			skyline[end].x += cut
			skyline[end].w -= cut
		}
		skyline = slices.Replace(skyline, bestI, end, step{x, bestY + ph, pw})
	}
	return used.Add(image.Pt(padding, padding)), at
}

// PackedSprite is what the atlas says about one picture of a packed sheet.
// All of it is scaled.
type PackedSprite struct {
	Name   string
	Rect   image.Rectangle // on the sheet, without the clear edges cut off
	Offset image.Point     // where Rect's corner is in the whole picture
	Source image.Point     // the size of the whole picture

	DurationMS int  // of the frame it shows
	Animated   bool // one of several frames

	Anchors    map[string]doc.Point // from the corner of the whole picture
	Data       map[string]any
	AnchorData map[string]map[string]any // for the anchors that have some
}

// PackedTags are the animations of one document on a packed sheet. Their
// frames are those after the slash in the names of its sprites.
type PackedTags struct {
	Doc  string
	Tags []doc.Tag
}

// VariantImage is the sheet of one variant.
type VariantImage struct{ Variant, Image string }

// PackedAtlas is the JSON for sheets that share one layout, one for each
// variant. In an Aseprite format, which has room for one image, that is the
// first, and it has no anchors, data or tags.
func PackedAtlas(format string, images []VariantImage, size image.Point, scale int, sprites []PackedSprite, tags []PackedTags) []byte {
	var b bytes.Buffer
	if format != AtlasPixopher {
		asepritePacked(&b, format == AtlasAseprite, images[0].Image, size, scale, sprites)
		return b.Bytes()
	}
	b.WriteString("{\n")
	if len(images) == 1 {
		fmt.Fprintf(&b, "  \"image\": %s,\n", jsonText(images[0].Image))
	} else {
		b.WriteString("  \"images\": {")
		for i, v := range images {
			fmt.Fprintf(&b, "%s\n    %s: %s", comma(i), jsonText(v.Variant), jsonText(v.Image))
		}
		b.WriteString("\n  },\n")
	}
	fmt.Fprintf(&b, "  \"size\": [%d, %d],\n  \"scale\": %d,\n  \"sprites\": {", size.X, size.Y, scale)
	for i, s := range sprites {
		fmt.Fprintf(&b, "%s\n    %s: {\"rect\": [%d, %d, %d, %d], \"offset\": [%d, %d], \"source_size\": [%d, %d]", comma(i), jsonText(s.Name),
			s.Rect.Min.X, s.Rect.Min.Y, s.Rect.Dx(), s.Rect.Dy(), s.Offset.X, s.Offset.Y, s.Source.X, s.Source.Y)
		if s.Animated {
			fmt.Fprintf(&b, ", \"duration_ms\": %d", s.DurationMS)
		}
		b.WriteString(", \"anchors\": {")
		for j, name := range doc.SortedKeys(s.Anchors) {
			fmt.Fprintf(&b, "%s%s: [%d, %d]", list(j), jsonText(name), s.Anchors[name].X, s.Anchors[name].Y)
		}
		b.WriteString("}")
		if len(s.Data) > 0 {
			b.WriteString(", \"data\": ")
			writeData(&b, s.Data)
		}
		if len(s.AnchorData) > 0 {
			b.WriteString(", \"anchor_data\": {")
			for j, name := range doc.SortedKeys(s.AnchorData) {
				fmt.Fprintf(&b, "%s%s: ", list(j), jsonText(name))
				writeData(&b, s.AnchorData[name])
			}
			b.WriteString("}")
		}
		b.WriteString("}")
	}
	b.WriteString("\n  }")
	if len(tags) > 0 {
		b.WriteString(",\n  \"tags\": {")
		for i, d := range tags {
			fmt.Fprintf(&b, "%s\n    %s: [", comma(i), jsonText(d.Doc))
			for j, t := range d.Tags {
				fmt.Fprintf(&b, "%s{\"name\": %s, \"from\": %d, \"to\": %d, \"direction\": %s}", list(j), jsonText(t.Name), t.From, t.To, jsonText(t.Direction))
			}
			b.WriteString("]")
		}
		b.WriteString("\n  }")
	}
	b.WriteString("\n}\n")
	return b.Bytes()
}

func asepritePacked(b *bytes.Buffer, hash bool, imageName string, size image.Point, scale int, sprites []PackedSprite) {
	open, end := "[", "]"
	if hash {
		open, end = "{", "}"
	}
	fmt.Fprintf(b, "{\n  \"frames\": %s", open)
	for i, s := range sprites {
		if hash {
			fmt.Fprintf(b, "%s\n    %s: {", comma(i), jsonText(s.Name))
		} else {
			fmt.Fprintf(b, "%s\n    {\"filename\": %s, ", comma(i), jsonText(s.Name))
		}
		fmt.Fprintf(b, `"frame": {"x": %d, "y": %d, "w": %d, "h": %d}, "rotated": false, "trimmed": %t, `,
			s.Rect.Min.X, s.Rect.Min.Y, s.Rect.Dx(), s.Rect.Dy(), s.Rect.Size() != s.Source)
		fmt.Fprintf(b, `"spriteSourceSize": {"x": %d, "y": %d, "w": %d, "h": %d}, "sourceSize": {"w": %d, "h": %d}, "duration": %d}`,
			s.Offset.X, s.Offset.Y, s.Rect.Dx(), s.Rect.Dy(), s.Source.X, s.Source.Y, s.DurationMS)
	}
	fmt.Fprintf(b, "\n  %s,\n  \"meta\": {\n    \"app\": \"pixopher\",\n    \"version\": \"1\",\n    \"image\": %s,\n    \"format\": \"RGBA8888\",\n    \"size\": {\"w\": %d, \"h\": %d},\n    \"scale\": %s,\n    \"frameTags\": []\n  }\n}\n",
		end, jsonText(imageName), size.X, size.Y, jsonText(strconv.Itoa(scale)))
}

func writeData(b *bytes.Buffer, data map[string]any) {
	b.WriteString("{")
	for i, k := range doc.SortedKeys(data) {
		v, _ := json.Marshal(data[k])
		fmt.Fprintf(b, "%s%s: %s", list(i), jsonText(k), v)
	}
	b.WriteString("}")
}

func jsonText(s string) string { j, _ := json.Marshal(s); return string(j) }

// comma and list separate the items of a JSON list, before the one at i:
// with a line for each, and on one line.
func comma(i int) string {
	if i == 0 {
		return ""
	}
	return ","
}

func list(i int) string {
	if i == 0 {
		return ""
	}
	return ", "
}
