package ops

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// shapeSpec covers every value kind the parser supports.
var shapeSpec = Spec{
	Name: "shape", Group: "test", Summary: "test op", Mutates: true,
	Args: []ArgSpec{
		{Name: "at", Kind: KindPoint, Required: true},
		{Name: "box", Kind: KindRect, Required: true},
		{Name: "color", Kind: KindColor},
		{Name: "pad", Kind: KindInt, Default: "0"},
		{Name: "fill", Kind: KindBool, Flag: true},
		{Name: "smooth", Kind: KindBool, Flag: true, Default: "true"},
		{Name: "width", Short: "w", Kind: KindInt, Flag: true, Default: "1"},
		{Name: "dir", Kind: KindEnum, Flag: true, Enum: []string{"down", "right"}, Default: "down"},
		{Name: "size", Kind: KindSize, Flag: true},
		{Name: "clip", Kind: KindRect, Flag: true},
		{Name: "label", Kind: KindString, Flag: true},
	},
}

var repeatSpec = Spec{
	Name: "dots", Group: "test", Summary: "test op", Mutates: true,
	Args: []ArgSpec{
		{Name: "color", Kind: KindColor, Required: true},
		{Name: "at", Kind: KindPoint, Required: true, Repeat: true},
	},
}

func TestParse(t *testing.T) {
	tests := []struct {
		spec Spec
		in   string
		want Args
		line string
	}{
		{
			spec: shapeSpec,
			in:   "-2,-3 1,2 3x4",
			want: Args{"at": doc.Point{X: -2, Y: -3}, "box": doc.Rect{X: 1, Y: 2, W: 3, H: 4}, "pad": 0, "smooth": true, "width": 1, "dir": "down"},
			line: "shape -2,-3 1,2,3,4",
		},
		{
			spec: shapeSpec,
			in:   "--fill 0,0 -w 3 0,0,2,2 ink --smooth=false 2 --dir=right --size 8x8 --clip 1,1,2,2 --label it's",
			want: Args{
				"at": doc.Point{}, "box": doc.Rect{W: 2, H: 2}, "color": "ink", "pad": 2,
				"fill": true, "smooth": false, "width": 3, "dir": "right", "size": Size{W: 8, H: 8},
				"clip": doc.Rect{X: 1, Y: 1, W: 2, H: 2}, "label": "it's",
			},
			line: `shape 0,0 0,0,2,2 ink 2 --fill --smooth=false --width 3 --dir right --size 8,8 --clip 1,1,2,2 --label 'it'\''s'`,
		},
		{
			spec: shapeSpec,
			in:   "1,1 1,1,1,1 -- -x",
			want: Args{"at": doc.Point{X: 1, Y: 1}, "box": doc.Rect{X: 1, Y: 1, W: 1, H: 1}, "color": "-x", "pad": 0, "smooth": true, "width": 1, "dir": "down"},
			line: "shape -- 1,1 1,1,1,1 -x",
		},
		{
			spec: repeatSpec,
			in:   "ink 1,1 2,2 -3,4",
			want: Args{"color": "ink", "at": []doc.Point{{X: 1, Y: 1}, {X: 2, Y: 2}, {X: -3, Y: 4}}},
			line: "dots ink 1,1 2,2 -3,4",
		},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := Parse(tt.spec.Args, strings.Fields(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %#v\nwant %#v", got, tt.want)
			}
			if line := Format(tt.spec, got); line != tt.line {
				t.Fatalf("Format = %s, want %s", line, tt.line)
			}
		})
	}
}

// pairSpec has a two-member repeat group after a fixed positional.
// A rect or area positional takes the next token when it is a size, so the
// tests start the group with points that are not sizes (a 0 or a negative).
var pairSpec = Spec{
	Name: "pairs", Group: "test", Summary: "test op", Mutates: true,
	Args: []ArgSpec{
		{Name: "box", Kind: KindArea, Required: true},
		{Name: "at", Kind: KindPoint, Required: true, Repeat: true},
		{Name: "color", Kind: KindColor, Required: true, Repeat: true},
		{Name: "clip", Kind: KindArea, Flag: true},
	},
}

func TestParseGroups(t *testing.T) {
	tests := []struct {
		in   string
		want Args
		line string
	}{
		{
			in:   "1,1 0,2 ink",
			want: Args{"box": doc.Rect{X: 1, Y: 1, W: 1, H: 1}, "at": []doc.Point{{X: 0, Y: 2}}, "color": []string{"ink"}},
			line: "pairs 1,1 0,2 ink",
		},
		{
			// x,y w,h takes the size; the group follows, interleaved.
			in: "0,0 3x2 1,1 ink -2,5 #ff8800 --clip 1,2,3,4",
			want: Args{
				"box": doc.Rect{W: 3, H: 2}, "at": []doc.Point{{X: 1, Y: 1}, {X: -2, Y: 5}},
				"color": []string{"ink", "#ff8800"}, "clip": doc.Rect{X: 1, Y: 2, W: 3, H: 4},
			},
			line: "pairs 0,0,3,2 1,1 ink -2,5 #ff8800 --clip 1,2,3,4",
		},
		{
			in:   "4,4,1,1 0,0 . --clip 7,7",
			want: Args{"box": doc.Rect{X: 4, Y: 4, W: 1, H: 1}, "at": []doc.Point{{}}, "color": []string{"."}, "clip": doc.Rect{X: 7, Y: 7, W: 1, H: 1}},
			line: "pairs 4,4 0,0 . --clip 7,7",
		},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := Parse(pairSpec.Args, strings.Fields(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %#v\nwant %#v", got, tt.want)
			}
			line := Format(pairSpec, got)
			if line != tt.line {
				t.Fatalf("Format = %s, want %s", line, tt.line)
			}
			back, err := Parse(pairSpec.Args, strings.Fields(line)[1:])
			if err != nil || !reflect.DeepEqual(back, got) {
				t.Fatalf("%s parsed back to %#v, %v", line, back, err)
			}
		})
	}
}

func TestParseGroupErrors(t *testing.T) {
	tests := []struct{ in, arg, msg string }{
		{"1,1", "at", "missing argument <at>"},
		{"1,1 0,2", "color", "missing argument <color> to complete the last group"},
		{"1,1 0,2 ink 3,3", "color", "missing argument <color> to complete the last group"},
		{"1,1 0,2 ink ink", "at", `bad point "ink" for at`},
		{"1,1 0,2 ink --clip 1,1 2,2", "color", "missing argument <color> to complete the last group"},
		{"1048577,0 0,2 ink", "box", `bad area "1048577,0" for box`},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			_, err := Parse(pairSpec.Args, strings.Fields(tt.in))
			var e *errs.Error
			if !errors.As(err, &e) || e.Code != errs.Usage || e.Arg != tt.arg || !strings.HasPrefix(e.Message, tt.msg) {
				t.Fatalf("got %v (%#v), want usage %q on %q", err, e, tt.msg, tt.arg)
			}
		})
	}
}

func TestFormatRoundTrip(t *testing.T) {
	// Format's output, split into tokens the way a shell would, parses back
	// to the same Args.
	a := Args{
		"at": doc.Point{X: 3, Y: -1}, "box": doc.Rect{X: -1, Y: 0, W: 5, H: 6}, "color": "skin+1", "pad": 4,
		"fill": true, "smooth": false, "width": 2, "dir": "right", "size": Size{W: 1, H: 9},
		"clip": doc.Rect{W: 1, H: 1}, "label": "#ff8800",
	}
	line := Format(shapeSpec, a)
	got, err := Parse(shapeSpec.Args, strings.Fields(line)[1:])
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, a) {
		t.Fatalf("%s parsed back to %#v", line, got)
	}
}

func TestFormatKeepsMiddleDefault(t *testing.T) {
	s := Spec{Name: "x", Group: "g", Summary: "s", Args: []ArgSpec{
		{Name: "a", Kind: KindInt, Default: "1"},
		{Name: "b", Kind: KindInt},
	}}
	if got := Format(s, Args{"a": 1, "b": 2}); got != "x 1 2" {
		t.Fatalf("got %q", got)
	}
	if got := Format(s, Args{"a": 1}); got != "x" {
		t.Fatalf("got %q", got)
	}
}

func TestQuote(t *testing.T) {
	for in, want := range map[string]string{
		"ink":       "ink",
		"#ff8800":   "#ff8800",
		"skin:-1":   "skin:-1",
		"":          "''",
		"#":         "'#'",
		"two words": "'two words'",
		"it's":      `'it'\''s'`,
	} {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		in, arg, msg string
	}{
		{"", "at", "missing argument <at>"},
		{"1,1", "box", "missing argument <box>"},
		{"1;1 0,0,1,1", "at", `bad point "1;1" for at`},
		{"1,1 0,0,0,1", "box", `bad rect "0,0,0,1" for box`},
		{"1,1 0,0 0,1", "box", `bad rect "0,0 0,1" for box`},
		{"1,1 0,0", "box", `bad rect "0,0" for box`},
		{"1,1 0,0,1,1 ink x", "pad", `bad int "x" for pad`},
		{"1,1 0,0,1,1 ink 1 extra", "", `unexpected argument "extra"`},
		{"1,1 0,0,1,1 --dir up", "dir", `bad dir "up"`},
		{"1,1 0,0,1,1 --nope", "", "unknown flag --nope"},
		{"1,1 0,0,1,1 -q=1", "", "unknown flag -q"},
		{"1,1 0,0,1,1 --width", "width", "--width needs a int value"},
		{"1,1 0,0,1,1 -w 1 --width 2", "width", "--width is given twice"},
		{"1,1 0,0,1,1 --fill=maybe", "fill", `bad bool "maybe" for fill`},
		{"1,1 0,0,1,1 --size 0x4", "size", `bad size "0x4" for size`},
		{"1,1 0,0,1,1 --clip 0,0", "clip", `bad rect "0,0" for clip`},
		{"1,1 0,0,1,1 ''", "color", "empty color for color"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			toks := strings.Fields(tt.in)
			for i, s := range toks {
				if s == "''" {
					toks[i] = ""
				}
			}
			_, err := Parse(shapeSpec.Args, toks)
			e, ok := errors.AsType[*errs.Error](err)
			if !ok {
				t.Fatalf("err = %v, want *errs.Error", err)
			}
			if e.Code != errs.Usage || e.Arg != tt.arg || e.Message != tt.msg {
				t.Fatalf("got %s %q arg %q, want usage %q arg %q", e.Code, e.Message, e.Arg, tt.msg, tt.arg)
			}
		})
	}
}

// A center takes halves and a radius doesn't, so the hint has to say it.
func TestParseSizeHint(t *testing.T) {
	_, err := Parse(ellipseOp{}.Spec().Args, []string{"8,10.5", "4,3.5", "ink"})
	e, ok := errors.AsType[*errs.Error](err)
	if !ok || e.Code != errs.Usage || e.Arg != "radius" || !strings.Contains(e.Hint, "whole numbers of at least 1") {
		t.Fatalf("err = %v, want a usage error for radius that asks for whole numbers", err)
	}
}

func TestParseRepeatNeedsOne(t *testing.T) {
	if _, err := Parse(repeatSpec.Args, []string{"ink"}); errs.CodeOf(err) != errs.Usage {
		t.Fatalf("err = %v", err)
	}
}

// TestParseGrid: a grid is one token, rows joined by commas; an empty
// token is a usage error, and the shape is the op's to check.
func TestParseGrid(t *testing.T) {
	specs := []ArgSpec{{Name: "g", Kind: KindGrid, Required: true}}
	a, err := Parse(specs, []string{"ab,c"})
	if err != nil || a.String("g") != "ab,c" {
		t.Fatalf("got %v, %v", a, err)
	}
	_, err = Parse(specs, []string{""})
	if e, _ := errors.AsType[*errs.Error](err); e == nil || e.Code != errs.Usage || e.Arg != "g" {
		t.Fatalf("err = %#v", err)
	}
	if _, err = Parse(specs, nil); !Missing(err, "g") {
		t.Fatalf("Missing(%v) = false", err)
	}
}

// TestFormatGrid: a grid call with a legend and --opaque reads back from
// its canonical line to the same arguments.
func TestFormatGrid(t *testing.T) {
	op, _ := Default.Lookup("grid")
	spec := op.Spec()
	a, err := Parse(spec.Args, []string{"--opaque", "-2,3", "..s*,_Ss.", "--legend", "s=skin S=#ff0000"})
	if err != nil {
		t.Fatal(err)
	}
	line := Format(spec, a)
	if want := `grid -2,3 '..s*,_Ss.' --legend 's=skin S=#ff0000' --opaque`; line != want {
		t.Fatalf("Format = %s, want %s", line, want)
	}
	again, err := Parse(spec.Args, quoteFields(strings.TrimPrefix(line, "grid ")))
	if err != nil || !reflect.DeepEqual(again, a) {
		t.Fatalf("read back %v, %v; want %v", again, err, a)
	}
}

// TestGridText: rows are trimmed, blank edge lines dropped, and a comma in
// a row is an error naming the row.
func TestGridText(t *testing.T) {
	got, err := GridText("\n  ..oo..\r\n\t.oRRo.\n\n..oo..  \n\n")
	if err != nil || got != "..oo..,.oRRo.,,..oo.." {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := GridText(" \n\n"); errs.CodeOf(err) != errs.Usage {
		t.Fatalf("empty: err = %v", err)
	}
	_, err = GridText("ab\na,b")
	if e, _ := errors.AsType[*errs.Error](err); e == nil || e.Code != errs.InvalidColor || e.Details != (gridPos{Row: 2}) {
		t.Fatalf("comma: err = %#v", err)
	}
}

func TestFormatDashPositional(t *testing.T) {
	// A positional that looks like a flag goes after `--`; a negative
	// number does not count.
	s := Spec{Name: "x", Group: "g", Summary: "s", Args: []ArgSpec{
		{Name: "name", Kind: KindString, Required: true},
		{Name: "at", Kind: KindPoint},
		{Name: "fill", Kind: KindBool, Flag: true},
	}}
	for _, tt := range []struct {
		args Args
		line string
	}{
		{Args{"name": "-glow", "at": doc.Point{X: 1, Y: 2}, "fill": true}, "x --fill -- -glow 1,2"},
		{Args{"name": "-glow"}, "x -- -glow"},
		{Args{"name": "glow", "at": doc.Point{X: -1, Y: -2}, "fill": true}, "x glow -1,-2 --fill"},
	} {
		line := Format(s, tt.args)
		if line != tt.line {
			t.Errorf("Format = %q, want %q", line, tt.line)
			continue
		}
		got, err := Parse(s.Args, strings.Fields(line)[1:])
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, tt.args) {
			t.Errorf("%s parsed back to %#v", line, got)
		}
	}
}

// pathSpec has a repeat group with a minimum followed by a fixed tail,
// like polyline and poly.
var pathSpec = Spec{
	Name: "path", Group: "test", Summary: "test op", Mutates: true,
	Args: []ArgSpec{
		{Name: "point", Kind: KindHalfPoint, Required: true, Repeat: true, Min: 2},
		{Name: "color", Kind: KindColor, Required: true},
		{Name: "level", Kind: KindNumber, Flag: true, Default: "0.5"},
	},
}

func TestParseTail(t *testing.T) {
	tests := []struct {
		in   string
		want Args
		line string
	}{
		{
			in:   "1,2 3.5,-0.5 ink",
			want: Args{"point": []HalfPoint{{X2: 2, Y2: 4}, {X2: 7, Y2: -1}}, "color": "ink", "level": Number(5000)},
			line: "path 1,2 3.5,-0.5 ink",
		},
		{
			in:   "--level 0.2500 1.0,2.5 -3.5,0 0,0 #ff0000 --",
			want: Args{"point": []HalfPoint{{X2: 2, Y2: 5}, {X2: -7}, {}}, "color": "#ff0000", "level": Number(2500)},
			line: "path 1,2.5 -3.5,0 0,0 #ff0000 --level 0.25",
		},
		{
			in:   "0,0 1,1 ink --level 1",
			want: Args{"point": []HalfPoint{{}, {X2: 2, Y2: 2}}, "color": "ink", "level": Number(10000)},
			line: "path 0,0 1,1 ink --level 1",
		},
		{
			in:   "0,0 1,1 ink --level -0.0625",
			want: Args{"point": []HalfPoint{{}, {X2: 2, Y2: 2}}, "color": "ink", "level": Number(-625)},
			line: "path 0,0 1,1 ink --level -0.0625",
		},
		{
			// A color that looks like a flag goes after --.
			in:   "0,0 1,1 -- -x",
			want: Args{"point": []HalfPoint{{}, {X2: 2, Y2: 2}}, "color": "-x", "level": Number(5000)},
			line: "path -- 0,0 1,1 -x",
		},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := Parse(pathSpec.Args, strings.Fields(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %#v\nwant %#v", got, tt.want)
			}
			line := Format(pathSpec, got)
			if line != tt.line {
				t.Fatalf("Format = %s, want %s", line, tt.line)
			}
			back, err := Parse(pathSpec.Args, strings.Fields(line)[1:])
			if err != nil || !reflect.DeepEqual(back, got) {
				t.Fatalf("%s parsed back to %#v, %v", line, back, err)
			}
		})
	}
}

func TestParseTailErrors(t *testing.T) {
	tests := []struct{ in, arg, msg string }{
		{"", "point", "missing argument <point>"},
		{"ink", "point", "missing argument <point>"},
		{"1,1 ink", "point", "need at least 2 <point>, got 1"},
		{"1,1 2,2", "point", "need at least 2 <point>, got 1"},
		{"1,1 2,x ink", "point", `bad halfpoint "2,x" for point`},
		{"1.25,1 2,2 ink", "point", `bad halfpoint "1.25,1" for point`},
		{".5,1 2,2 ink", "point", `bad halfpoint ".5,1" for point`},
		{"1,1,1 2,2 ink", "point", `bad halfpoint "1,1,1" for point`},
		{"1048576.5,0 2,2 ink", "point", `bad halfpoint "1048576.5,0" for point`},
		{"0,0 2,2 ink --level 0.12345", "level", `bad number "0.12345" for level`},
		{"0,0 2,2 ink --level .5", "level", `bad number ".5" for level`},
		{"0,0 2,2 ink --level 1e3", "level", `bad number "1e3" for level`},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			_, err := Parse(pathSpec.Args, strings.Fields(tt.in))
			var e *errs.Error
			if !errors.As(err, &e) || e.Code != errs.Usage || e.Arg != tt.arg || !strings.HasPrefix(e.Message, tt.msg) {
				t.Fatalf("got %v (%#v), want usage %q on %q", err, e, tt.msg, tt.arg)
			}
		})
	}
	_, err := Parse(pathSpec.Args, []string{"1,1", "ink"})
	if e, _ := errors.AsType[*errs.Error](err); e == nil || e.Hint != "the form is <point> <point> [<point> ...] <color>" {
		t.Fatalf("hint: %v", err)
	}
}

func TestHalfAndNumberText(t *testing.T) {
	for v2, want := range map[int]string{0: "0", 1: "0.5", -1: "-0.5", 33: "16.5", -4: "-2", -7: "-3.5"} {
		if got := formatHalf(v2); got != want {
			t.Errorf("formatHalf(%d) = %q, want %q", v2, got, want)
		}
		if back, ok := parseHalf(want); !ok || back != v2 {
			t.Errorf("parseHalf(%q) = %d, %t", want, back, ok)
		}
	}
	for n, want := range map[Number]string{0: "0", 5000: "0.5", 625: "0.0625", -12500: "-1.25", 30000: "3"} {
		if got := formatNumber(n); got != want {
			t.Errorf("formatNumber(%d) = %q, want %q", n, got, want)
		}
		if back, ok := parseNumber(want); !ok || back != n {
			t.Errorf("parseNumber(%q) = %d, %t", want, back, ok)
		}
	}
}
