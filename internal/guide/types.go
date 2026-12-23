package guide

import (
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// typeDoc explains an argument kind: short is for one line of help, long is
// the whole syntax.
type typeDoc struct{ short, long string }

var typeDocs = map[ops.ArgKind]typeDoc{
	ops.KindString: {"text", "text; quote it when it has spaces"},
	ops.KindInt:    {"integer", "a whole number"},
	ops.KindBool:   {"flag", "a flag without a value; --name=false turns it off"},
	ops.KindEnum:   {"one of", "one of the listed words"},
	ops.KindPoint: {"point x,y",
		"x,y with 0,0 at the top left and no space after the comma; also @anchor, @anchor+1,-2, %region.center, or %region.tl (tr, bl, br, top, bottom, left, right)"},
	ops.KindSize: {"size w,h or wxh", "w,h or wxh, such as 12,8 or 12x8"},
	ops.KindRect: {"rect x,y,w,h or x,y w,h",
		"top-left and size (not two corners): x,y,w,h as one token or, for a positional, x,y w,h as two; also %region, or a point reference and a size (@anchor 2,2)"},
	ops.KindColor: {"color: key, name, ramp step, #hex or .",
		"a palette key (o), a palette name (ink), a ramp's base step (green), a step counted from dark (green:0) or from light (green:-1), a step next to the base (green+1 is lighter), #rgb, #rrggbb or #rrggbbaa (quote it in a shell), or . for transparent"},
	ops.KindGrid: {"letter grid",
		"rows of palette keys, joined by commas as one token (.oo.,oRRo,.oo.), on stdin, or in a script between a line ending in << and a line >>"},
	ops.KindArea: {"rect x,y,w,h or x,y w,h, or one pixel x,y",
		"a rect (top-left and size), or x,y alone for one pixel; also %region, @anchor, or @anchor and a size"},
	ops.KindHalfPoint: {"point x,y on pixel edges, whole or .5 (pixel x spans x..x+1)",
		"x,y where each number is whole or .5 and names pixel edges: pixel x spans x..x+1, so 8.5,8.5 is the center of pixel 8,8 and 8,8 is the corner between four pixels; also @anchor and %region.center"},
	ops.KindNumber: {"decimal number", "a decimal number with at most 4 digits after the point, such as 0.25"},
	ops.KindMask:   {"%region, or a layer name or index", "%region, or a layer's name or index for the pixels that layer has"},
	ops.KindFile:   {"file path", "the path of a file to read"},
}

// TypeText is the short form of what argument a takes: its kind, the words
// of an enum, and the words a rect may be replaced with.
func TypeText(a ops.ArgSpec) string {
	s := typeDocs[a.Kind].short
	switch {
	case a.Kind == ops.KindEnum:
		s += " " + strings.Join(a.Enum, ", ")
	case len(a.Enum) > 0:
		s += ", or " + strings.Join(a.Enum, ", ")
	}
	return s
}
