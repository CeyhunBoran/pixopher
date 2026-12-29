package ops

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/lint"
)

// aaDoc is a w x h document with a gray ramp, k (dark), 2, 3, 4, w (light),
// and a pure green g that is between nothing.
func aaDoc(t *testing.T, w, h int) *doc.Doc {
	t.Helper()
	d, err := doc.New(w, h)
	if err != nil {
		t.Fatal(err)
	}
	d.Palette = doc.Palette{Entries: d.Palette.Entries[:1]}
	run(t, d, "palette add k #101010 k", "palette add 2 #404040 s2", "palette add 3 #707070 s3",
		"palette add 4 #a0a0a0 s4", "palette add w #e0e0e0 w", "palette add g #00ff00 g", "ramp add gray k s2 s3 s4 w")
	return d
}

// drawRows draws rows of keys, "." for transparent.
func drawRows(t testing.TB, d *doc.Doc, art []string) {
	t.Helper()
	for y, r := range art {
		for x := range r {
			if r[x] == '.' {
				d.SetPixel(0, 0, x, y, doc.Transparent)
				continue
			}
			v, ok := d.Palette.ByKey(r[x : x+1])
			if !ok {
				t.Fatalf("no key %q", r[x])
			}
			d.SetPixel(0, 0, x, y, v)
		}
	}
}

func aaRows(d *doc.Doc) []string {
	out := make([]string, d.H)
	for y := range out {
		for x := range d.W {
			k := d.Palette.Entries[d.Pixel(0, 0, x, y)].Key
			if d.Pixel(0, 0, x, y) == doc.Transparent {
				k = "."
			}
			out[y] += k
		}
	}
	return out
}

func TestAAShapes(t *testing.T) {
	for _, tt := range []struct {
		name     string
		in, want []string
	}{
		{"a dark line on a light ground", []string{
			"wwwwwwwwwww", "wwwwwwwwwww", "wkkkwwwwwww", "wwwwkkkwwww", "wwwwwwwkkkw", "wwwwwwwwwww", "wwwwwwwwwww",
		}, []string{
			"wwwwwwwwwww", "wwwwwwwwwww", "wkkk3wwwwww", "www3kkk3www", "wwwwww3kkkw", "wwwwwwwwwww", "wwwwwwwwwww",
		}},
		{"a light line on a dark ground", []string{
			"kkkkkkkkkkk", "kkkkkkkkkkk", "kwwwkkkkkkk", "kkkkwwwkkkk", "kkkkkkkkkkk", "kkkkkkkkkkk",
		}, []string{
			"kkkkkkkkkkk", "kkkkkkkkkkk", "kwww3kkkkkk", "kkk3wwwkkkk", "kkkkkkkkkkk", "kkkkkkkkkkk",
		}},
		{"only the lighter of two areas", []string{
			"wwwwwwwww", "wwwwwwwww", "kkkwwwwww", "kkkkkkwww", "kkkkkkkkk", "kkkkkkkkk",
		}, []string{
			"wwwwwwwww", "wwwwwwwww", "kkk3wwwww", "kkkkkk3ww", "kkkkkkkkk", "kkkkkkkkk",
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := aaDoc(t, len(tt.in[0]), len(tt.in))
			drawRows(t, d, tt.in)
			run(t, d, "aa")
			if got := aaRows(d); !slices.Equal(got, tt.want) {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

// TestAAKeeps: what aa must not touch.
func TestAAKeeps(t *testing.T) {
	for name, art := range map[string][]string{
		"45 degrees":        {"kwwwww", "wkwwww", "wwkwww", "wwwkww", "wwwwkw", "wwwwwk"},
		"square corners":    {"kkkkkkk", "kwwwwwk", "kwwwwwk", "kwwwwwk", "kkkkkkk"},
		"a slim box":        {"kkkkkkk", "kwwwwwk", "kwwwwwk", "kkkkkkk"},
		"a glint":           {"kkkkkk", "kkkkkk", "kkwwkk", "kkwwkk", "kkkkkk", "kkkkkk"},
		"eyes":              {"wwwwwwww", "wwwwwwww", "wkkwwkkw", "wwwwwwww", "wwwwwwww"},
		"a dot":             {"kkkkkkkk", "kkkwwkkk", "kkwwwwkk", "kkwwwwkk", "kkkwwkkk", "kkkkkkkk"},
		"steps of 2":        {"wwwwwwwwww", "wkkwwwwwww", "wwwkkwwwww", "wwwwwkkwww", "wwwwwwwkkw", "wwwwwwwwww"},
		"a T":               {"wwwwwww", "wwwwwww", "wwkkkww", "wwwkwww", "wwwkwww", "wwwkwww"},
		"a plus":            {"wwwwwwww", "wwwkwwww", "wwwkwwww", "wkkkkkww", "wwwkwwww", "wwwkwwww", "wwwwwwww"},
		"a cut corner":      {"wkkkkkw", "kwwwwwk", "kwwwwwk", "kwwwwwk", "wkkkkkw"},
		"a checkerboard":    {"kwkwkw", "wkwkwk", "kwkwkw", "wkwkwk"},
		"the outside":       {"........", "kkk.....", "kkkkkk..", "kkkkkkkk"},
		"neighbors in ramp": {"wwwwwwwww", "wwwwwwwww", "444wwwwww", "444444www", "444444444"},
	} {
		t.Run(name, func(t *testing.T) {
			d := aaDoc(t, len(art[0]), len(art))
			drawRows(t, d, art)
			run(t, d, "aa")
			if got := aaRows(d); !slices.Equal(got, art) {
				t.Errorf("changed to\n%s", strings.Join(got, "\n"))
			}
		})
	}
}

// aaScenes are drawings with many edges, on a 24x24 canvas.
var aaScenes = map[string][]string{
	"ball":   {"circle 12,12 10 s3", "circle 9,9 5 w", "outline --color k"},
	"thick":  {"circle 12,12 10 s3", "outline --color k --corners"},
	"curves": {"rect 0,0 24,24 w", "line 1,2 22,9 k", "line 2,4 9,22 s2", "ellipse 14,16 8,5 s3", "ellipse 14,16 8,5 k --outline"},
	"night":  {"rect 0,0 24,24 k", "ellipse 12,12 10,6 w --outline", "circle 12,12 4 s4"},
}

// TestAATurnedAndTwice: aa does the same to a drawing that is mirrored or
// turned, and a second call finds nothing left to soften.
func TestAATurnedAndTwice(t *testing.T) {
	for name, lines := range aaScenes {
		for _, turn := range []string{"flip h", "flip v", "rotate 90"} {
			a, b := aaDoc(t, 24, 24), aaDoc(t, 24, 24)
			run(t, a, lines...)
			run(t, b, lines...)
			if n := run(t, a, "aa"); n == 0 {
				t.Fatalf("%s: nothing softened", name)
			}
			run(t, a, turn)
			run(t, b, turn)
			run(t, b, "aa")
			if x, y := aaRows(a), aaRows(b); !slices.Equal(x, y) {
				t.Errorf("%s, %s: aa first\n%s\naa last\n%s", name, turn, strings.Join(x, "\n"), strings.Join(y, "\n"))
			}
			if n := run(t, b, "aa"); n != 0 {
				t.Errorf("%s: a second aa changed %d pixels", name, n)
			}
		}
	}
}

// TestAALint: softening a lit sprite gives lint nothing new to find.
func TestAALint(t *testing.T) {
	for _, shape := range []string{"circle 16,16 12 coral", "ellipse 16,16 13,8 coral", "poly 16,3 29,28 3,28 coral"} {
		for _, outline := range []string{"outline --color ink", "outline --selective"} {
			d := fixture(t, "default")
			run(t, d, "resize 32x32", shape, outline, "shade --light top-left", "highlight")
			count := func() map[string]int {
				out := map[string]int{}
				for _, f := range lint.Run(&lint.Input{Doc: d, Pix: d.Pixels(0, 0)}, nil) {
					out[f.Rule]++
				}
				return out
			}
			before := count()
			if n := run(t, d, "aa"); n == 0 && outline == "outline --color ink" && shape[0] != 'p' {
				t.Errorf("%s, %s: nothing softened", shape, outline)
			}
			for rule, n := range count() {
				if n > before[rule] {
					t.Errorf("%s, %s: %d findings of %s, %d before", shape, outline, n, rule, before[rule])
				}
			}
		}
	}
}

func TestAAColors(t *testing.T) {
	stairs := func(d *doc.Doc, dark, light string) {
		run(t, d, "rect 0,0 11,7 "+light, "px 1,2 "+dark+" 2,2 "+dark+" 3,2 "+dark+" 4,3 "+dark+" 5,3 "+dark+" 6,3 "+dark)
	}
	soften := func(d *doc.Doc) (string, string) {
		ctx := NewCtx(d, 0, 0)
		runLines(t, ctx, "aa")
		return aaRows(d)[2][4:5], strings.Join(ctx.Warnings(), "\n")
	}

	// The palette has a color between two that share no ramp.
	d := aaDoc(t, 11, 7)
	run(t, d, "ramp rm gray")
	stairs(d, "k", "w")
	if got, w := soften(d); got != "3" || w != "" {
		t.Errorf("from the palette: %s, %q", got, w)
	}

	// An ink outline takes a step from the ramp of the color inside it.
	d = fixture(t, "default")
	run(t, d, "resize 32x32", "circle 16,16 12 coral", "outline --color ink")
	before := aaRows(d)
	run(t, d, "aa")
	red, _ := d.Palette.ByName("red")
	turned := 0
	for y, r := range aaRows(d) {
		for x := range r {
			if r[x] != before[y][x] {
				turned++
				if got := d.Pixel(0, 0, x, y); got != red {
					t.Errorf("(%d,%d) is %s, want red", x, y, d.Palette.Entries[got].Name)
				}
			}
		}
	}
	if turned == 0 {
		t.Error("an ink outline around coral: nothing softened")
	}

	// Nothing lies between, and the hint works.
	d = aaDoc(t, 11, 7)
	stairs(d, "k", "g")
	got, w := soften(d)
	if got != "g" || !strings.HasPrefix(w, "aa left the steps between k and g: the palette has no color halfway; add one like #") {
		t.Fatalf("no middle: %s, %q", got, w)
	}
	_, rest, _ := strings.Cut(w, "#")
	hex := "#" + rest[:6]
	run(t, d, "palette add m "+hex+" m")
	if got, w := soften(d); got != "m" || w != "" {
		t.Errorf("with %s added: %s, %q", hex, got, w)
	}

	// A mask without a step says nothing.
	d = aaDoc(t, 11, 7)
	stairs(d, "k", "g")
	ctx := NewCtx(d, 0, 0)
	runLines(t, ctx, "region set box 8,0 2,2", "aa --mask %box")
	if w := ctx.Warnings(); len(w) != 0 {
		t.Errorf("outside the mask: %q", w)
	}
}

// TestAASeam: in tile mode a step at the seam is softened like any other.
func TestAASeam(t *testing.T) {
	soften := func(x int) int {
		d := tileDoc(t, "xy")
		run(t, d, "rect 0,0 16,16 white", fmt.Sprintf("line %d,5 %d,8 ink", x, x+13))
		return run(t, d, "aa")
	}
	if in, over := soften(1), soften(9); in == 0 || in != over {
		t.Errorf("%d pixels inside the tile, %d across the seam", in, over)
	}
}
