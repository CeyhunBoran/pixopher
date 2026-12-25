package lint

import (
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// withGlass adds two see-through colors to the fixture palette and returns
// their indices: glass at alpha 128 and haze at alpha 40.
func withGlass(d *doc.Doc) (glass, haze doc.Index) {
	d.Palette.Entries = append(d.Palette.Entries,
		doc.Entry{Key: "h", Name: "glass", Color: doc.RGBA{R: 0x60, G: 0xa0, B: 0xe0, A: 128}},
		doc.Entry{Key: "i", Name: "haze", Color: doc.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 40}})
	return doc.Index(d.Palette.Len() - 2), doc.Index(d.Palette.Len() - 1)
}

// put writes colors into the pixels being linted.
func put(in *Input, x, y int, v doc.Index) { in.Pix[y*in.Doc.W+x] = v }

func TestStrayAlpha(t *testing.T) {
	t.Run("positive: one finding per color, at its first pixel, with a count", func(t *testing.T) {
		d, in := grid(t, "a...", "....", "....")
		glass, haze := withGlass(d)
		put(in, 2, 1, glass)
		put(in, 3, 1, glass)
		put(in, 1, 2, glass)
		put(in, 0, 2, haze)
		fs := only(in, "stray-alpha")
		if got := ids(fs); !slices.Equal(got, []string{"stray-alpha@2,1", "stray-alpha@0,2"}) {
			t.Fatalf("findings %v", got)
		}
		if fs[0].Severity != Warn || fs[0].Message != `3 pixels use "glass", which is only 128/255 opaque` ||
			fs[1].Message != `1 pixel uses "haze", which is only 40/255 opaque` ||
			!strings.Contains(fs[0].Hint, "palette set h #60a0e0") || !strings.Contains(fs[0].Hint, "lint fix") {
			t.Errorf("findings %+v", fs)
		}
	})
	t.Run("negative: opaque, transparent and alpha-0 colors", func(t *testing.T) {
		d, in := grid(t, "abc.")
		d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: "h", Name: "clear", Color: doc.RGBA{R: 9, A: 0}})
		put(in, 3, 0, doc.Index(d.Palette.Len()-1))
		if got := ids(only(in, "stray-alpha")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("negative: a blended composite pixel is deliberate", func(t *testing.T) {
		d, in := grid(t, "a...")
		withGlass(d)
		put(in, 1, 0, Blended)
		if got := ids(only(in, "stray-alpha")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("a color used only elsewhere is not on these pixels", func(t *testing.T) {
		d, in := grid(t, "a...")
		glass, _ := withGlass(d)
		d.Frames = append(d.Frames, doc.Frame{DurationMS: 100})
		d.SetPixel(0, 1, 3, 0, glass) // on another frame, which the linted pixels are not
		if got := ids(only(in, "stray-alpha")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("a region counts only the pixels inside it", func(t *testing.T) {
		d, in := grid(t, "....", "....")
		glass, _ := withGlass(d)
		put(in, 0, 0, glass)
		put(in, 3, 1, glass)
		put(in, 2, 1, glass)
		in.Region = doc.Rect{X: 2, Y: 0, W: 2, H: 2}
		fs := only(in, "stray-alpha")
		if len(fs) != 1 || fs[0].At[0] != 2 || fs[0].At[1] != 1 || !strings.HasPrefix(fs[0].Message, "2 pixels") {
			t.Errorf("findings %+v", fs)
		}
	})
}

func sym(d *doc.Doc, mode string, ax, ay float64) {
	d.Symmetry = doc.Symmetry{Mode: mode, AxisX: ax, AxisY: ay}
}

func TestSymmetryBreak(t *testing.T) {
	t.Run("negative: symmetry off", func(t *testing.T) {
		_, in := grid(t, "ab..")
		if got := ids(only(in, "symmetry-break")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("negative: mirrored drawings, in every mode", func(t *testing.T) {
		for _, tc := range []struct {
			name, mode string
			ax, ay     float64
			rows       []string
		}{
			{"x, even width", doc.SymX, 2, 2, []string{"abba", ".cc."}},
			{"x, axis through a pixel", doc.SymX, 2.5, 1, []string{"ab.ba", "..c.."}},
			{"y", doc.SymY, 1.5, 2, []string{"a.b", "c..", "c..", "a.b"}},
			{"xy", doc.SymXY, 2.5, 2, []string{"ab.ba", "c...c", "c...c", "ab.ba"}},
		} {
			d, in := grid(t, tc.rows...)
			sym(d, tc.mode, tc.ax, tc.ay)
			if got := ids(only(in, "symmetry-break")); len(got) != 0 {
				t.Errorf("%s: findings %v", tc.name, got)
			}
		}
	})
	t.Run("positive: one pixel differs, reported once at the earlier pixel", func(t *testing.T) {
		d, in := grid(t, "ab.ca", "..c..")
		sym(d, doc.SymX, 2.5, 1)
		fs := only(in, "symmetry-break")
		if len(fs) != 1 || fs[0].Severity != Info || fs[0].At[0] != 1 || fs[0].At[1] != 0 ||
			fs[0].Message != `"skin_dark" here, but its mirror at 3,0 is "ink"` {
			t.Errorf("findings %+v", fs)
		}
	})
	t.Run("two steps of one ramp are shading, other colors are not", func(t *testing.T) {
		d, in := grid(t, "ab.ba", "bb.aa", "ca.aa")
		d.Ramps["skin"] = doc.Ramp{Steps: []doc.Index{2, 1}}
		d.Ramps["dark"] = doc.Ramp{Steps: []doc.Index{3, 2}}
		sym(d, doc.SymX, 2.5, 1)
		if got := ids(only(in, "symmetry-break")); !slices.Equal(got, []string{"symmetry-break@0,2"}) {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("positive: empty against color", func(t *testing.T) {
		d, in := grid(t, "...a")
		sym(d, doc.SymX, 2, 2)
		fs := only(in, "symmetry-break")
		if len(fs) != 1 || fs[0].At[0] != 0 || fs[0].Message != `empty here, but its mirror at 3,0 is "skin"` {
			t.Errorf("findings %+v", fs)
		}
	})
	t.Run("positive: xy compares across both axes", func(t *testing.T) {
		d, in := grid(t, "a..a", "....", "....", "a...")
		sym(d, doc.SymXY, 2, 2)
		fs := only(in, "symmetry-break")
		// (3,3) is the odd one out: each of the other three is reported against it.
		if got := ids(fs); !slices.Equal(got, []string{"symmetry-break@0,0", "symmetry-break@3,0", "symmetry-break@0,3"}) ||
			!strings.HasSuffix(fs[0].Message, `mirror at 3,3 is empty`) {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("nothing to compare: the axis, off the canvas and blended", func(t *testing.T) {
		d, in := grid(t, ".a.", ".a.")
		sym(d, doc.SymX, 1.5, 1) // x=1 is on the axis
		if got := ids(only(in, "symmetry-break")); len(got) != 0 {
			t.Errorf("on the axis: %v", got)
		}
		d, in = grid(t, "ab....")
		sym(d, doc.SymX, 1, 1) // the axis is at 1: x=0 mirrors to 1, x=2.. mirror off the canvas
		put(in, 0, 0, doc.Index(1))
		put(in, 1, 0, doc.Index(1))
		put(in, 4, 0, doc.Index(3)) // mirror at -3
		if got := ids(only(in, "symmetry-break")); len(got) != 0 {
			t.Errorf("off the canvas: %v", got)
		}
		d, in = grid(t, "a..b")
		sym(d, doc.SymX, 2, 2)
		put(in, 3, 0, Blended)
		if got := ids(only(in, "symmetry-break")); len(got) != 0 {
			t.Errorf("blended: %v", got)
		}
	})
	t.Run("a region lists only the pixels inside it", func(t *testing.T) {
		d, in := grid(t, "a..b", "a..b", "a..c")
		sym(d, doc.SymX, 2, 2)
		in.Region = doc.Rect{X: 0, Y: 2, W: 4, H: 1}
		if got := ids(only(in, "symmetry-break")); !slices.Equal(got, []string{"symmetry-break@0,2"}) {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("many breaks: the first few are listed and the rest summed up", func(t *testing.T) {
		rows := make([]string, 20)
		for i := range rows {
			rows[i] = "a..."
		}
		d, in := grid(t, rows...)
		sym(d, doc.SymX, 2, 10)
		fs := only(in, "symmetry-break")
		if len(fs) != symmetryListed+1 || fs[0].At != nil ||
			fs[0].Message != "20 pixels differ from their mirror image; only the first 16 get a finding" || fs[1].At == nil {
			t.Errorf("%d findings, first %+v", len(fs), fs[0])
		}
	})
}
