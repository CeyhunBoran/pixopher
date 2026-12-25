package lint

import (
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// stair draws a shallow line of c pixels, one row per step: row r has
// steps[r] pixels, and each row starts where the one above it ended plus
// one, so rows join by a diagonal move.
func stair(steps ...int) []string {
	w := 0
	for _, s := range steps {
		w += s
	}
	rows := make([]string, len(steps))
	x := 0
	for r, s := range steps {
		rows[r] = strings.Repeat(".", x) + strings.Repeat("c", s) + strings.Repeat(".", w-x-s)
		x += s
	}
	return rows
}

// transpose swaps the rows and columns of a grid: a shallow line becomes a
// steep one.
func transpose(rows []string) []string {
	out := make([]string, len(rows[0]))
	for x := range out {
		var b strings.Builder
		for _, r := range rows {
			b.WriteByte(r[x])
		}
		out[x] = b.String()
	}
	return out
}

// flip mirrors a grid left to right.
func flip(rows []string) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		b := []byte(r)
		slices.Reverse(b)
		out[i] = string(b)
	}
	return out
}

func TestJaggyLine(t *testing.T) {
	type tc struct {
		name string
		rows []string
		tol  int
		want []string
	}
	tests := []tc{
		{"negative: even steps", stair(3, 3, 3, 3, 3), 0, nil},
		{"negative: steps of two neighboring lengths", stair(3, 3, 2, 3, 3), 0, nil},
		{"negative: 4,3,4,3 alternation", stair(4, 3, 4, 3, 4, 3), 0, nil},
		{"negative: a curve whose steps grow", stair(1, 2, 3, 4, 5, 6), 0, nil},
		{"negative: a curve whose steps shrink then grow", stair(5, 3, 2, 1, 2, 3, 5), 0, nil},
		{"negative: one jump is a bend, not a bump", stair(3, 3, 3, 1, 1, 1), 0, nil},
		{"negative: a 45 degree line", stair(1, 1, 1, 1, 1), 0, nil},
		{"negative: three steps are too few to judge a long one", stair(2, 5, 2), 0, nil},
		{"negative: a long step at the end may be cut short", stair(3, 3, 3, 1), 0, nil},
		{"negative: a step that follows a cut-short one", stair(1, 4, 3, 3, 3), 0, nil},
		{"positive: a short step between long ones", stair(3, 3, 1, 3, 3), 0, []string{"jaggy-line@6,2"}},
		{"positive: a long step between short ones", stair(3, 3, 5, 3, 3), 0, []string{"jaggy-line@6,2"}},
		{"positive: a dip is judged against cut-short neighbors", stair(5, 1, 5), 0, []string{"jaggy-line@5,1"}},
		{"negative: a dent two steps wide is a shape, not a bump", stair(4, 4, 2, 2, 4, 4), 0, nil},
		{"positive: two separate bumps are two findings", stair(3, 3, 1, 3, 3, 5, 3, 3), 0, []string{"jaggy-line@6,2", "jaggy-line@13,5"}},
		{"positive: the line going the other way", flip(stair(3, 3, 1, 3, 3)), 0, []string{"jaggy-line@6,2"}},
		{"positive: a steep line", transpose(stair(3, 3, 1, 3, 3)), 0, []string{"jaggy-line@2,6"}},
		{"tolerance 1 flags a step of 2 between 4s", stair(4, 4, 2, 4, 4), 0, []string{"jaggy-line@8,2"}},
		{"tolerance 2 allows a step of 2 between 4s", stair(4, 4, 2, 4, 4), 2, nil},
		{"tolerance 2 still flags a step of 1 between 4s", stair(4, 4, 1, 4, 4), 2, []string{"jaggy-line@8,2"}},
		{"positive: a dip right after a bend", []string{"ccc.........cccc", "...ccc....cc....", "......cccc......"}, 0, []string{"jaggy-line@10,1"}},
		{"negative: the point of a V", []string{"...c......", "ccc.ccc...", ".......ccc"}, 0, nil},
		{"negative: a filled area is not a line", []string{"cccc", "cccc", "cccc", "cccc"}, 0, nil},
		{"negative: a line with a doubled corner is doubled-line's", []string{"ccc...", "..cc..", "...cc.", "....cc", "..c..."}, 0, nil},
		{"negative: a branching line", []string{"ccc.ccc", "..c.c..", "..ccc.."}, 0, nil},
		{"negative: a single pixel", []string{"...", ".c.", "..."}, 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, in := grid(t, tt.rows...)
			d.Lint.JaggyTolerance = tt.tol
			got := ids(only(in, "jaggy-line"))
			if !slices.Equal(got, tt.want) {
				t.Errorf("findings %v, want %v", got, tt.want)
			}
		})
	}
	t.Run("the message and the hint name the steps", func(t *testing.T) {
		_, in := grid(t, stair(3, 3, 1, 3, 3)...)
		fs := only(in, "jaggy-line")
		if len(fs) != 1 {
			t.Fatalf("findings %v", fs)
		}
		if want := `uneven step on a line of "ink": 1 px between steps of 3 and 3 px`; fs[0].Message != want {
			t.Errorf("message %q, want %q", fs[0].Message, want)
		}
		if want := "make this step about 3 px so the steps run 3, 3, 3;"; !strings.Contains(fs[0].Hint, want) {
			t.Errorf("hint %q lacks %q", fs[0].Hint, want)
		}
	})
	t.Run("a closed loop is read all the way round", func(t *testing.T) {
		// A loop with a bump in each of its four corners: the same quarter
		// mirrored, so a walk that starts anywhere must find all four.
		const cx, cy, w, h = 22, 8, 45, 17
		quarter := [][2]int{{22, 0}, {23, 0}, {24, 0}, {25, 0}, {26, 0}}
		for r, s := range [][2]int{{27, 3}, {30, 3}, {33, 1}, {34, 3}, {37, 3}} {
			for x := s[0]; x < s[0]+s[1]; x++ {
				quarter = append(quarter, [2]int{x, r + 1})
			}
		}
		quarter = append(quarter, [2]int{40, 6}, [2]int{40, 7}, [2]int{40, 8})
		grid2 := make([][]byte, h)
		for y := range grid2 {
			grid2[y] = []byte(strings.Repeat(".", w))
		}
		for _, p := range quarter {
			for _, q := range [][2]int{{p[0], p[1]}, {2*cx - p[0], p[1]}, {p[0], 2*cy - p[1]}, {2*cx - p[0], 2*cy - p[1]}} {
				grid2[q[1]][q[0]] = 'c'
			}
		}
		rows := make([]string, h)
		for y := range rows {
			rows[y] = string(grid2[y])
		}
		_, in := grid(t, rows...)
		want := []string{"jaggy-line@11,3", "jaggy-line@33,3", "jaggy-line@11,13", "jaggy-line@33,13"}
		if got := ids(only(in, "jaggy-line")); !slices.Equal(got, want) {
			t.Errorf("findings %v, want %v", got, want)
		}
	})
	t.Run("a closed loop of even steps has none", func(t *testing.T) {
		// An octagon-like outline.
		_, in := grid(t,
			"...ccc...",
			".cc...cc.",
			"c.......c",
			"c.......c",
			"c.......c",
			".cc...cc.",
			"...ccc...",
		)
		if got := ids(only(in, "jaggy-line")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("blended pixels end a line", func(t *testing.T) {
		_, in := grid(t, stair(3, 3, 1, 3, 3)...)
		in.Pix[2*len(in.Pix)/5+6] = Blended // the 1-px step
		if got := ids(only(in, "jaggy-line")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("two colors make two lines", func(t *testing.T) {
		rows := stair(3, 3, 1, 3, 3)
		rows[2] = strings.ReplaceAll(rows[2], "c", "d")
		_, in := grid(t, rows...)
		if got := ids(only(in, "jaggy-line")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
}

func TestDoubledLine(t *testing.T) {
	tests := []struct {
		name string
		rows []string
		want []string
	}{
		{"positive: a corner in a short line", []string{"cc.", ".c."}, []string{"doubled-line@1,0"}},
		{"positive: a line bending with a doubled pixel", []string{"ccc..", "..c..", "..cc."}, []string{"doubled-line@2,2"}},
		{"positive: a doubled corner before a diagonal", []string{"cc..", ".c..", "..c."}, []string{"doubled-line@1,0"}},
		{"positive: two corners in reading order", []string{"cc....", ".c..cc", ".....c"}, []string{"doubled-line@1,0", "doubled-line@5,1"}},
		{"negative: a pixel-perfect diagonal", []string{"c..", ".c.", "..c"}, nil},
		{"negative: a pixel-perfect shallow line", []string{"ccc...", "...ccc"}, nil},
		{"negative: a staircase of paired corners", []string{"cc....", ".cc...", "..cc..", "...cc."}, nil},
		{"negative: the corner of a box outline", []string{"cccc", "c..c", "c..c", "cccc"}, nil},
		{"negative: the corner of an open box", []string{"ccc", "..c", "..c"}, nil},
		{"negative: a T junction", []string{"ccc", ".c."}, nil},
		{"negative: a cross", []string{".c.", "ccc", ".c."}, nil},
		{"negative: a filled block", []string{"aaa", "aaa", "aaa"}, nil},
		{"negative: a 2x2 block, as symmetry forces", []string{"....", ".cc.", ".cc.", "...."}, nil},
		{"negative: the 2x2 cap of a thin ellipse", []string{".cccc.", "cc..cc", "cc..cc", ".cccc."}, nil},
		{"negative: transparent is not a line", []string{"...", "...", "..."}, nil},
		{"negative: two colors never make a corner together", []string{"cd.", ".c."}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, in := grid(t, tt.rows...)
			got := ids(only(in, "doubled-line"))
			if !slices.Equal(got, tt.want) {
				t.Errorf("findings %v, want %v", got, tt.want)
			}
		})
	}
	t.Run("the finding names the color and gives a fix", func(t *testing.T) {
		_, in := grid(t, "cc.", ".c.")
		fs := only(in, "doubled-line")
		if len(fs) != 1 || fs[0].Severity != Warn || fs[0].Message != `corner pixel of "ink" makes the line two pixels thick here` || fs[0].Hint == "" {
			t.Errorf("findings %+v", fs)
		}
	})
	t.Run("blended pixels are not lines", func(t *testing.T) {
		_, in := grid(t, "cc.", ".c.")
		in.Pix[1] = Blended
		if got := ids(only(in, "doubled-line")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("a blended pixel two away could hide a straight arm, so the corner is skipped", func(t *testing.T) {
		_, in := grid(t, "ccc", "..c", "..c")
		in.Pix[0] = Blended // the far end of the arm, where a shine pixel was blended in
		if got := ids(only(in, "doubled-line")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
		// With the same pixel simply not drawn, the corner is a real one.
		_, in = grid(t, ".cc", "..c", "..c")
		if got := ids(only(in, "doubled-line")); !slices.Equal(got, []string{"doubled-line@2,0"}) {
			t.Errorf("an arm that stops after one pixel is a real corner: %v", got)
		}
	})
}

// TestOpenCorner: a doubled corner can be cleared only when nothing is on
// the outside of the bend, and the hint says which it is.
func TestOpenCorner(t *testing.T) {
	for _, tt := range []struct {
		name string
		rows []string // the corner is at 1,1
		open bool
	}{
		{"a line on nothing", []string{"....", "cc..", ".c.."}, true},
		{"the other bend", []string{".c..", ".cc.", "...."}, true},
		{"color inside the bend", []string{"....", "cc..", "ac.."}, true},
		{"a band of shading around it", []string{"aa..", "acc.", ".c.."}, false},
		{"two colors around it", []string{".a..", "dcc.", ".c.."}, false},
		{"color on one side only", []string{"....", "cca.", ".c.."}, false},
		{"a branch of the line touches the corner", []string{"..c.", "cc..", ".c.."}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d, in := grid(t, tt.rows...)
			fs := only(in, "doubled-line")
			i := slices.IndexFunc(fs, func(f Finding) bool { return *f.At == [2]int{1, 1} })
			if i < 0 {
				t.Fatalf("no finding at 1,1: %v", ids(fs))
			}
			if got := OpenCorner(d, in.Pix, 1, 1); got != tt.open || strings.HasPrefix(fs[i].Hint, "clear it") != tt.open {
				t.Errorf("open %t, want %t; hint %q", got, tt.open, fs[i].Hint)
			}
		})
	}
}

// colorDoc is a document whose palette has just the given colors, named
// c0, c1, ..., with every one used by a pixel, so the palette rules see
// them.
func colorDoc(t *testing.T, hexes ...doc.RGBA) (*doc.Doc, *Input) {
	t.Helper()
	d, err := doc.New(len(hexes), 1)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range hexes {
		d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: string(rune('a' + i)), Name: "c" + string(rune('0'+i)), Color: c})
		d.SetPixel(0, 0, i, 0, doc.Index(i+1))
	}
	return d, &Input{Doc: d, Pix: d.Pixels(0, 0)}
}

func rgb(r, g, b byte) doc.RGBA { return doc.RGBA{R: r, G: g, B: b, A: 0xff} }

func TestNearDuplicateColor(t *testing.T) {
	t.Run("positive: two grays a shade apart", func(t *testing.T) {
		_, in := colorDoc(t, rgb(0x80, 0x80, 0x80), rgb(0x82, 0x82, 0x82), rgb(0xff, 0, 0))
		fs := only(in, "near-duplicate-color")
		if len(fs) != 1 {
			t.Fatalf("findings %+v", fs)
		}
		want := `"c0" (key a) and "c1" (key b) differ by only 0.67, under 3`
		if fs[0].Message != want || fs[0].At != nil || fs[0].Severity != Warn {
			t.Errorf("finding %+v, want message %q and no position", fs[0], want)
		}
		if !strings.Contains(fs[0].Hint, "palette rm b --replace a") {
			t.Errorf("hint %q", fs[0].Hint)
		}
	})
	t.Run("positive: pairs come in palette order", func(t *testing.T) {
		_, in := colorDoc(t, rgb(0x80, 0x80, 0x80), rgb(0x20, 0x40, 0x90), rgb(0x81, 0x81, 0x81), rgb(0x21, 0x41, 0x91))
		var got []string
		for _, f := range only(in, "near-duplicate-color") {
			before, _, _ := strings.Cut(f.Message, " differ")
			got = append(got, before)
		}
		want := []string{`"c0" (key a) and "c2" (key c)`, `"c1" (key b) and "c3" (key d)`}
		if !slices.Equal(got, want) {
			t.Errorf("pairs %q, want %q", got, want)
		}
	})
	for _, tt := range []struct {
		name  string
		a, b  doc.RGBA
		limit float64
		found bool
	}{
		{"negative: clearly different grays", rgb(0x80, 0x80, 0x80), rgb(0x90, 0x90, 0x90), 0, false},
		{"negative: a shade of difference that is above the default", rgb(0x80, 0x80, 0x80), rgb(0x8c, 0x8c, 0x8c), 0, false},
		{"positive: the same color under two names", rgb(9, 9, 9), rgb(9, 9, 9), 0, true},
		{"negative: black and white", rgb(0, 0, 0), rgb(255, 255, 255), 0, false},
		{"threshold: a looser limit flags more", rgb(0x80, 0x80, 0x80), rgb(0x90, 0x90, 0x90), 10, true},
		{"threshold: a tighter limit flags less", rgb(0x80, 0x80, 0x80), rgb(0x82, 0x82, 0x82), 0.5, false},
		{"negative: the same rgb at another alpha is a different color", rgb(9, 9, 9), doc.RGBA{R: 9, G: 9, B: 9, A: 0x80}, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d, in := colorDoc(t, tt.a, tt.b)
			d.Lint.NearDuplicateDE = tt.limit
			if got := len(only(in, "near-duplicate-color")) == 1; got != tt.found {
				t.Errorf("found = %v, want %v", got, tt.found)
			}
		})
	}
	t.Run("negative: colors nobody uses are unused-color's business", func(t *testing.T) {
		d, in := colorDoc(t, rgb(9, 9, 9), rgb(9, 9, 9))
		in.Pix[1] = 0
		d.SetPixel(0, 0, 1, 0, 0)
		if got := only(in, "near-duplicate-color"); len(got) != 0 {
			t.Errorf("findings %+v", got)
		}
	})
	t.Run("a pair in a ramp gets the hint that works for ramps", func(t *testing.T) {
		d, in := colorDoc(t, rgb(0x80, 0x80, 0x80), rgb(0x81, 0x81, 0x81))
		d.Ramps["gray"] = doc.Ramp{Steps: []doc.Index{1, 2}}
		fs := only(in, "near-duplicate-color")
		if len(fs) != 1 || !strings.Contains(fs[0].Hint, "palette set b") || strings.Contains(fs[0].Hint, "palette rm") {
			t.Errorf("findings %+v", fs)
		}
	})
	t.Run("transparent is never a color", func(t *testing.T) {
		_, in := grid(t, "a.")
		if got := only(in, "near-duplicate-color"); len(got) != 0 {
			t.Errorf("findings %+v", got)
		}
	})
}

func TestLowContrastRamp(t *testing.T) {
	ramp := func(t *testing.T, name string, cols ...doc.RGBA) (*doc.Doc, *Input) {
		d, in := colorDoc(t, cols...)
		steps := make([]doc.Index, len(cols))
		for i := range steps {
			steps[i] = doc.Index(i + 1)
		}
		d.Ramps[name] = doc.Ramp{Steps: steps}
		return d, in
	}
	t.Run("positive: two steps that look the same", func(t *testing.T) {
		_, in := ramp(t, "skin", rgb(0x40, 0x30, 0x30), rgb(0x80, 0x60, 0x60), rgb(0x86, 0x66, 0x66), rgb(0xe0, 0xc0, 0xc0))
		fs := only(in, "low-contrast-ramp")
		want := `ramp "skin": steps "c1" and "c2" differ by only 2.07, under 8`
		if len(fs) != 1 || fs[0].Message != want || fs[0].At != nil || fs[0].Severity != Warn {
			t.Fatalf("findings %+v, want one with message %q", fs, want)
		}
		if !strings.Contains(fs[0].Hint, "palette set c") || strings.Contains(fs[0].Hint, "ramp gen") {
			t.Errorf("hint %q", fs[0].Hint)
		}
	})
	for _, tt := range []struct {
		name string
		cols []doc.RGBA
		want int // findings
	}{
		{"positive: a subtle 4-step ramp with every step under the limit", []doc.RGBA{rgb(0x50, 0x50, 0x50), rgb(0x64, 0x64, 0x64), rgb(0x78, 0x78, 0x78), rgb(0x8c, 0x8c, 0x8c)}, 3},
		{"positive: a near-black pair is hard to tell apart", []doc.RGBA{rgb(0x10, 0x10, 0x10), rgb(0x18, 0x18, 0x18)}, 1},
		{"positive: a hue shift that keeps the lightness is still too close", []doc.RGBA{rgb(0x80, 0x60, 0x40), rgb(0x70, 0x68, 0x58)}, 1},
		{"negative: a hue-shifted ramp with similar lightness but a clear difference", []doc.RGBA{rgb(0x80, 0x60, 0x40), rgb(0x40, 0x70, 0x60)}, 0},
		{"negative: a ramp from near black to white", []doc.RGBA{rgb(0x10, 0x10, 0x10), rgb(0x60, 0x60, 0x60), rgb(0xb0, 0xb0, 0xb0), rgb(0xff, 0xff, 0xff)}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, in := ramp(t, "r", tt.cols...)
			if got := len(only(in, "low-contrast-ramp")); got != tt.want {
				t.Errorf("%d findings, want %d", got, tt.want)
			}
		})
	}
	t.Run("positive: ramps are visited by name", func(t *testing.T) {
		d, in := ramp(t, "zeta", rgb(0x80, 0x80, 0x80), rgb(0x81, 0x81, 0x81))
		d.Ramps["alpha"] = doc.Ramp{Steps: []doc.Index{1, 2}}
		var got []string
		for _, f := range only(in, "low-contrast-ramp") {
			before, _, _ := strings.Cut(f.Message, ":")
			got = append(got, before)
		}
		if want := []string{`ramp "alpha"`, `ramp "zeta"`}; !slices.Equal(got, want) {
			t.Errorf("ramps %q, want %q", got, want)
		}
	})
	t.Run("negative: steps well apart", func(t *testing.T) {
		_, in := ramp(t, "skin", rgb(0x40, 0x30, 0x30), rgb(0x80, 0x60, 0x60), rgb(0xe0, 0xc0, 0xc0))
		if got := only(in, "low-contrast-ramp"); len(got) != 0 {
			t.Errorf("findings %+v", got)
		}
	})
	t.Run("negative: only neighbors are compared", func(t *testing.T) {
		// c0 and c2 are close, but c1 sits between them in the ramp's order.
		_, in := ramp(t, "r", rgb(0x80, 0x80, 0x80), rgb(0x20, 0x20, 0x20), rgb(0x81, 0x81, 0x81))
		if got := only(in, "low-contrast-ramp"); len(got) != 0 {
			t.Errorf("findings %+v", got)
		}
	})
	t.Run("negative: a ramp of one step", func(t *testing.T) {
		_, in := ramp(t, "r", rgb(0x80, 0x80, 0x80))
		if got := only(in, "low-contrast-ramp"); len(got) != 0 {
			t.Errorf("findings %+v", got)
		}
	})
	t.Run("threshold: the limit comes from [lint]", func(t *testing.T) {
		d, in := ramp(t, "r", rgb(0x80, 0x80, 0x80), rgb(0xa0, 0xa0, 0xa0))
		if got := only(in, "low-contrast-ramp"); len(got) != 0 {
			t.Fatalf("findings with the default: %+v", got)
		}
		d.Lint.LowContrastDE = 20
		if got := only(in, "low-contrast-ramp"); len(got) != 1 {
			t.Errorf("findings with a looser limit: %+v", got)
		}
	})
	t.Run("a ramp is checked even when its colors have no pixels", func(t *testing.T) {
		d, in := ramp(t, "r", rgb(0x80, 0x80, 0x80), rgb(0x81, 0x81, 0x81))
		d.SetPixel(0, 0, 0, 0, 0)
		d.SetPixel(0, 0, 1, 0, 0)
		in.Pix = d.Pixels(0, 0)
		if got := only(in, "low-contrast-ramp"); len(got) != 1 {
			t.Errorf("findings %+v", got)
		}
	})
}
