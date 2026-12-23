package color

import (
	"math"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// hueWord is the word for the hues up to a limit, in degrees of OKLCH, and
// the lightness range in which the word stands alone: below it a color is
// dark_, above it light_. Each word has its own range because the eye does:
// a plain yellow is lighter than a plain blue.
type hueWord struct {
	upTo   float64
	word   string
	lo, hi float64
}

var hueWords = []hueWord{
	{8, "pink", 0.55, 0.80},
	{35, "red", 0.45, 0.70},
	{75, "orange", 0.62, 0.82},
	{115, "yellow", 0.75, 0.98},
	{138, "lime", 0.65, 0.93},
	{165, "green", 0.48, 0.88},
	{215, "teal", 0.48, 0.80},
	{282, "blue", 0.42, 0.72},
	{325, "purple", 0.38, 0.70},
	{360, "pink", 0.55, 0.80},
}

// Name describes a color in words that make a palette entry name: a hue,
// with dark_ or light_ in front when it is darker or lighter than the plain
// color of that hue, or black, gray and white. A see-through color gets
// clear_ in front. Several colors can have one name. The names end up in
// documents, so changing the limits here changes what new documents hold.
func Name(c doc.RGBA) string {
	n := opaqueName(c)
	if c.A < 255 {
		return "clear_" + n
	}
	return n
}

// Hue is the last word of Name: the hue without dark_ or light_, or gray for
// black, gray and white.
func Hue(c doc.RGBA) string {
	n := opaqueName(c)
	n = n[strings.LastIndexByte(n, '_')+1:]
	if n == "black" || n == "white" {
		return "gray"
	}
	return n
}

func opaqueName(c doc.RGBA) string {
	lab := ToLab(c)
	chroma := math.Sqrt(float64(lab.A*lab.A) + float64(lab.B*lab.B))
	switch {
	case lab.L < 0.13 || lab.L < 0.22 && chroma < 0.03:
		return "black"
	case chroma < 0.025:
		return grayName(lab.L)
	}
	hue := math.Atan2(lab.B, lab.A) * 180 / math.Pi
	if hue < 0 {
		hue += 360
	}
	w := hueWords[len(hueWords)-1]
	for _, h := range hueWords {
		if hue < h.upTo {
			w = h
			break
		}
	}
	switch {
	// Dark orange, dark yellow and light red have words of their own, and
	// between purple and pink the dark colors read as purple.
	case hue > 300 && hue < 345 && lab.L < 0.55:
		return shade(lab.L, hueWord{word: "purple", lo: 0.38, hi: 1})
	case w.word == "orange" && lab.L < w.lo:
		return shade(lab.L, hueWord{word: "brown", lo: 0.38, hi: 1})
	case w.word == "yellow" && lab.L < w.lo:
		return shade(lab.L, hueWord{word: "olive", lo: 0.45, hi: 1})
	case w.word == "red" && lab.L > w.hi:
		return shade(lab.L, hueWord{word: "pink", lo: 0, hi: 0.85})
	case w.word == "yellow" && lab.L > 0.82 && chroma < 0.14:
		return "light_yellow" // cream: pale, not bright
	}
	return shade(lab.L, w)
}

func grayName(l float64) string {
	switch {
	case l < 0.42:
		return "dark_gray"
	case l < 0.75:
		return "gray"
	case l < 0.93:
		return "light_gray"
	}
	return "white"
}

func shade(l float64, w hueWord) string {
	switch {
	case l < w.lo:
		return "dark_" + w.word
	case l > w.hi:
		return "light_" + w.word
	}
	return w.word
}
