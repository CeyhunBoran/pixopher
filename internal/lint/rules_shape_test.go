package lint

import (
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

func TestSilhouetteNoise(t *testing.T) {
	bump := func(rows ...string) []string {
		_, in := grid(t, rows...)
		return ids(only(in, "silhouette-noise"))
	}
	t.Run("positive: a bump on the top and the bottom of a body five wide", func(t *testing.T) {
		top := []string{".......", "...a...", ".aaaaa.", ".aaaaa.", ".aaaaa.", "......."}
		bottom := []string{".......", ".aaaaa.", ".aaaaa.", ".aaaaa.", "...a...", "......."}
		if got := bump(top...); !slices.Equal(got, []string{"silhouette-noise@3,1"}) {
			t.Errorf("top: %v", got)
		}
		if got := bump(bottom...); !slices.Equal(got, []string{"silhouette-noise@3,4"}) {
			t.Errorf("bottom: %v", got)
		}
	})
	t.Run("positive: a bump on the left and right of a body five tall", func(t *testing.T) {
		left := []string{"......", "..aaa.", "..aaa.", ".aaaa.", "..aaa.", "..aaa.", "......"}
		right := []string{"......", ".aaa..", ".aaa..", ".aaaa.", ".aaa..", ".aaa..", "......"}
		if got := bump(left...); !slices.Equal(got, []string{"silhouette-noise@1,3"}) {
			t.Errorf("left: %v", got)
		}
		if got := bump(right...); !slices.Equal(got, []string{"silhouette-noise@4,3"}) {
			t.Errorf("right: %v", got)
		}
	})
	t.Run("positive: a hole, and its message", func(t *testing.T) {
		_, in := grid(t, "aaaaa", "aaaaa", "aa.aa", "aaaaa", "aaaaa")
		fs := only(in, "silhouette-noise")
		if len(fs) != 1 || fs[0].Severity != Info || *fs[0].At != [2]int{2, 2} || fs[0].Message != "single-pixel hole in the silhouette" {
			t.Fatalf("findings %+v", fs)
		}
	})
	t.Run("positive: the message names the side", func(t *testing.T) {
		_, in := grid(t, ".......", "...a...", ".aaaaa.", ".aaaaa.", ".aaaaa.", ".......")
		if fs := only(in, "silhouette-noise"); len(fs) != 1 || fs[0].Message != "single-pixel bump on the top edge of the silhouette" {
			t.Fatalf("findings %+v", fs)
		}
	})
	t.Run("positive: the color does not matter, and a blended pixel is solid", func(t *testing.T) {
		_, in := grid(t, "abcab", "dbcda", "ab.da", "cbadb", "abcda")
		put(in, 0, 0, Blended)
		put(in, 1, 1, Blended)
		if got := ids(only(in, "silhouette-noise")); !slices.Equal(got, []string{"silhouette-noise@2,2"}) {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("negative: the end of a line, a lone pixel, a narrow tip", func(t *testing.T) {
		for name, rows := range map[string][]string{
			"line end":   {".......", "..aaaaa", ".......", ".......", "......."},
			"vertical":   {"...a...", "...a...", "...a...", "...a...", "......."},
			"lone pixel": {".......", ".......", "...a...", ".......", "......."},
			"narrow tip": {".......", "...a...", "..aaa..", "..aaa..", "..aaa..", "......."},
			"two wide":   {".......", "..aa...", ".aaaaa.", ".aaaaa.", ".aaaaa.", "......."},
			"four wide":  {".......", "..a....", ".aaaa..", ".aaaa..", ".aaaa..", "......."},
			"a step":     {".......", "....aa.", ".aaaaa.", ".aaaaa.", ".aaaaa.", "......."},
		} {
			if got := bump(rows...); len(got) != 0 {
				t.Errorf("%s: findings %v", name, got)
			}
		}
	})
	t.Run("negative: a checkerboard, a hole at the canvas edge, diagonal holes, rings, a solid", func(t *testing.T) {
		for name, rows := range map[string][]string{
			"checker":     {"a.a.a", ".a.a.", "a.a.a", ".a.a.", "a.a.a"},
			"canvas edge": {"aaaaa", "aaaaa", ".aaaa", "aaaaa", "aaaaa"},
			"diagonal":    {"aaaaaa", "aa.aaa", "aaa.aa", "aaaaaa"},
			"notch":       {"aaaaa", "aaaaa", "aa.aa", "aaaaa", "aaaaa"},
			"ring":        {".....", ".aaa.", ".a.a.", ".aaa.", "....."},
			"big ring":    {"......", ".aaaa.", ".a..a.", ".a..a.", ".aaaa.", "......"},
			"thin wall":   {"aaaaa", "a.a.a", "aaaaa", "....."},
			"solid":       {"aaaaa", "aaaaa", "aaaaa"},
		} {
			got := bump(rows...)
			// Two holes whose corners touch have an empty pixel among each
			// other's neighbors, so neither is a hole; a hole in the middle of
			// a solid 5x5 is one.
			if name == "notch" {
				if !slices.Equal(got, []string{"silhouette-noise@2,2"}) {
					t.Errorf("%s: findings %v", name, got)
				}
				continue
			}
			if len(got) != 0 {
				t.Errorf("%s: findings %v", name, got)
			}
		}
	})
	t.Run("a region keeps only the findings inside it", func(t *testing.T) {
		_, in := grid(t, "..........", "...a......", ".aaaaa....", ".aaaaa....", ".aaaaa....", "..........", "...aaaaaaa", "...aaaaaaa", "...aaa.aaa", "...aaaaaaa", "...aaaaaaa")
		if got := ids(only(in, "silhouette-noise")); len(got) != 2 {
			t.Fatalf("findings %v", got)
		}
		in.Region = doc.Rect{X: 0, Y: 6, W: 9, H: 5}
		if got := ids(only(in, "silhouette-noise")); !slices.Equal(got, []string{"silhouette-noise@6,8"}) {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("a long list is capped, and a first finding gives the total", func(t *testing.T) {
		rows := make([]string, 0, 40)
		for range 40 {
			rows = append(rows, strings.Repeat("a", 22))
		}
		_, in := grid(t, rows...)
		for k := range 20 {
			put(in, 2+k, 2+k%2*2, doc.Transparent)
			put(in, 2+k, 10+k%2*2, doc.Transparent)
		}
		fs := only(in, "silhouette-noise")
		if len(fs) != symmetryListed+1 || fs[0].At != nil || !strings.HasPrefix(fs[0].Message, "36 single-pixel bumps and holes in the silhouette; only the first 16") {
			t.Fatalf("%d findings; first %+v", len(fs), fs[0])
		}
	})
}

// ring draws a document of size x size from f, which is given the offset of
// each pixel from the center and the pixel's distance to the edge of a disc
// of the given radius, and returns a letter or '.'.
func ring(t *testing.T, size int, r float64, f func(dx, dy int, depth float64) byte) *Input {
	t.Helper()
	rows := make([]string, size)
	c := size / 2
	for y := range size {
		var b strings.Builder
		for x := range size {
			dx, dy := x-c, y-c
			dist := float64(dx*dx + dy*dy)
			if dist > r*r {
				b.WriteByte('.')
				continue
			}
			b.WriteByte(f(dx, dy, r-sqrt(dist)))
		}
		rows[y] = b.String()
	}
	_, in := grid(t, rows...)
	return in
}

func sqrt(v float64) float64 {
	x := v
	for range 40 {
		if x == 0 {
			return 0
		}
		x = (x + v/x) / 2
	}
	return x
}

func TestOutlineGap(t *testing.T) {
	box := []string{
		"..........",
		".ccccccc..",
		".caaaaac..",
		".caaaaac..",
		".caaaaac..",
		".ccccccc..",
		"..........",
	}
	with := func(edits map[[2]int]byte) []string {
		out := slices.Clone(box)
		for p, ch := range edits {
			r := []byte(out[p[1]])
			r[p[0]] = ch
			out[p[1]] = string(r)
		}
		return out
	}
	gaps := func(rows []string) []Finding {
		_, in := grid(t, rows...)
		return only(in, "outline-gap")
	}
	t.Run("negative: a closed outline", func(t *testing.T) {
		if fs := gaps(box); len(fs) != 0 {
			t.Errorf("findings %v", ids(fs))
		}
	})
	t.Run("positive: fill showing through the outline", func(t *testing.T) {
		fs := gaps(with(map[[2]int]byte{{4, 1}: 'a'}))
		if len(fs) != 1 || fs[0].Severity != Warn || *fs[0].At != [2]int{4, 1} ||
			fs[0].Message != `gap in the "ink" outline: 1 pixel of "skin" touches the background` ||
			!strings.Contains(fs[0].Hint, "paint it ink") {
			t.Fatalf("findings %+v", fs)
		}
	})
	t.Run("positive: an outline pixel that is missing", func(t *testing.T) {
		if got := ids(gaps(with(map[[2]int]byte{{4, 1}: '.'}))); !slices.Equal(got, []string{"outline-gap@4,2"}) {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("positive: gaps of two and three pixels, and on a side", func(t *testing.T) {
		for name, e := range map[string]map[[2]int]byte{
			"two":   {{3, 1}: 'a', {4, 1}: 'a'},
			"three": {{2, 5}: 'a', {3, 5}: 'a', {4, 5}: 'a'},
			"side":  {{1, 3}: 'a'},
		} {
			fs := gaps(with(e))
			if len(fs) != 1 {
				t.Errorf("%s: findings %v", name, ids(fs))
			}
		}
	})
	t.Run("negative: a rounded corner keeps the outline connected", func(t *testing.T) {
		if got := ids(gaps(with(map[[2]int]byte{{7, 5}: 'a'}))); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("negative: a break of four is an open edge, not a gap", func(t *testing.T) {
		if got := ids(gaps(with(map[[2]int]byte{{2, 5}: 'a', {3, 5}: 'a', {4, 5}: 'a', {5, 5}: 'a'}))); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("negative: a shape cut by the canvas edge is open there", func(t *testing.T) {
		rows := []string{
			".ccccccc.",
			".caaaaac.",
			".caaaaac.",
			".caaaaac.",
			".caaaaac.",
		}
		if got := ids(gaps(rows)); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("negative: no outline, or a selective one", func(t *testing.T) {
		if got := ids(gaps([]string{"..........", ".aaaaaaa..", ".aaaaaaa..", ".aaabaaa..", ".aaaaaaa..", ".aaaaaaa..", ".........."})); len(got) != 0 {
			t.Errorf("a fill with a darker pixel on it: %v", got)
		}
		if got := ids(gaps([]string{"..........", ".ccbbddd..", ".caaaaad..", ".caaaaad..", ".bbbbddd..", ".........."})); len(got) != 0 {
			t.Errorf("an edge of mixed colors: %v", got)
		}
	})
	t.Run("negative: a rim light on a shape with no outline", func(t *testing.T) {
		if got := ids(gaps([]string{"..........", ".aaaaaaa..", ".aaaaaaa..", ".aaaaaag..", ".aaaaaaa..", ".aaaaaaa..", ".........."})); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("negative: a pixel too few to be an outline", func(t *testing.T) {
		if got := ids(gaps([]string{"...", ".c.", "..."})); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("a blended pixel next to the break makes it unjudgeable", func(t *testing.T) {
		_, in := grid(t, with(map[[2]int]byte{{4, 1}: 'a', {5, 1}: 'a'})...)
		put(in, 5, 1, Blended)
		if got := ids(only(in, "outline-gap")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("a region keeps only the gaps inside it", func(t *testing.T) {
		rows := with(map[[2]int]byte{{4, 1}: 'a', {1, 3}: 'a'})
		_, in := grid(t, rows...)
		if got := ids(only(in, "outline-gap")); len(got) != 2 {
			t.Fatalf("findings %v", got)
		}
		in.Region = doc.Rect{X: 0, Y: 0, W: 10, H: 2}
		if got := ids(only(in, "outline-gap")); !slices.Equal(got, []string{"outline-gap@4,1"}) {
			t.Errorf("findings %v", got)
		}
	})
}

func TestShadingRules(t *testing.T) {
	// The ramp, dark to light: c (ink), b (skin_dark), a (skin), g (gold).
	rings := func(_, _ int, depth float64) byte {
		switch {
		case depth < 2:
			return 'c'
		case depth < 4:
			return 'b'
		case depth < 6:
			return 'a'
		}
		return 'g'
	}
	t.Run("pillow-shading positive: rings of a ramp on every side", func(t *testing.T) {
		in := ring(t, 23, 10, rings)
		fs := only(in, "pillow-shading")
		if len(fs) != 1 || fs[0].Severity != Info || !strings.HasPrefix(fs[0].Message, `3 shading rings follow the silhouette on every side: "ink", "skin_dark", "skin"`) {
			t.Fatalf("findings %+v", fs)
		}
		if got := ids(only(in, "banding")); len(got) != 0 {
			t.Errorf("banding fires on rings: %v", got)
		}
	})
	t.Run("pillow-shading positive: light outside and dark inside is the same thing", func(t *testing.T) {
		in := ring(t, 23, 10, func(dx, dy int, depth float64) byte {
			return map[byte]byte{'c': 'g', 'b': 'a', 'a': 'b', 'g': 'c'}[rings(dx, dy, depth)]
		})
		if got := ids(only(in, "pillow-shading")); len(got) != 1 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("banding positive: bands along the bottom edge only", func(t *testing.T) {
		in := ring(t, 23, 10, func(dx, dy int, depth float64) byte {
			if dy <= 0 {
				return 'g'
			}
			return rings(dx, dy, depth)
		})
		fs := only(in, "banding")
		if len(fs) != 1 || fs[0].Severity != Info || !strings.HasPrefix(fs[0].Message, "3 color bands run parallel to the edge:") {
			t.Fatalf("findings %+v", fs)
		}
		if got := ids(only(in, "pillow-shading")); len(got) != 0 {
			t.Errorf("pillow-shading fires on bands: %v", got)
		}
	})
	t.Run("negative: outline and fill, and outline, fill and one ring", func(t *testing.T) {
		for name, f := range map[string]func(dx, dy int, depth float64) byte{
			"flat": func(_, _ int, _ float64) byte { return 'a' },
			"outlined": func(_, _ int, depth float64) byte {
				if depth < 2 {
					return 'c'
				}
				return 'a'
			},
			"one ring": func(_, _ int, depth float64) byte {
				if depth < 2 {
					return 'c'
				}
				if depth < 4 {
					return 'b'
				}
				return 'a'
			},
		} {
			in := ring(t, 23, 10, f)
			if got := ids(Run(in, []string{"banding", "pillow-shading"})); len(got) != 0 {
				t.Errorf("%s: findings %v", name, got)
			}
		}
	})
	t.Run("negative: cel shading with a shadow on one side and a highlight on the other", func(t *testing.T) {
		in := ring(t, 23, 10, func(dx, dy int, depth float64) byte {
			switch {
			case depth < 2:
				return 'c'
			case dx+dy > 4 && depth < 5:
				return 'b'
			case dx+dy < -4 && depth < 6:
				return 'g'
			}
			return 'a'
		})
		if got := ids(Run(in, []string{"banding", "pillow-shading"})); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("negative: three colors that are not in a ramp order", func(t *testing.T) {
		in := ring(t, 23, 10, func(_, _ int, depth float64) byte {
			switch {
			case depth < 2:
				return 'b'
			case depth < 4:
				return 'c'
			case depth < 6:
				return 'a'
			}
			return 'g'
		})
		if got := ids(Run(in, []string{"banding", "pillow-shading"})); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("negative: a small shape is not judged", func(t *testing.T) {
		in := ring(t, 7, 3, rings)
		if got := ids(Run(in, []string{"banding", "pillow-shading"})); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("negative: a shape that fills the canvas has no edge", func(t *testing.T) {
		rows := make([]string, 12)
		for i := range rows {
			rows[i] = strings.Repeat("a", 12)
		}
		_, in := grid(t, rows...)
		if got := ids(Run(in, []string{"banding", "pillow-shading"})); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
	t.Run("a region keeps only findings inside it", func(t *testing.T) {
		in := ring(t, 23, 10, rings)
		in.Region = doc.Rect{X: 0, Y: 20, W: 23, H: 3}
		if got := ids(only(in, "pillow-shading")); len(got) != 0 {
			t.Errorf("findings %v", got)
		}
	})
}

func TestLightInconsistency(t *testing.T) {
	// The ramp is skin_dark, skin, gold (b, a, g), with its base in the
	// middle.
	lit := func(t *testing.T, light string, rows ...string) []string {
		t.Helper()
		d, in := grid(t, rows...)
		d.Meta.Light = light
		d.Ramps["skin"] = doc.Ramp{Steps: []doc.Index{2, 1, 7}, Base: 1}
		return ids(only(in, "light-inconsistency"))
	}
	ball := []string{
		"......",
		".ggaa.",
		".ggaa.",
		".aabb.",
		".aabb.",
		"......",
	}
	if got := lit(t, "bottom-right", ball...); !slices.Equal(got, []string{"light-inconsistency@1,1"}) {
		t.Errorf("light from the far side: %v", got)
	}
	for _, light := range []string{"", "top-left", "top", "left", "top-right", "bottom-left"} {
		if got := lit(t, light, ball...); len(got) != 0 {
			t.Errorf("light %q: %v", light, got)
		}
	}
	// A light material low on a sprite is no highlight: its ramp has nothing
	// else to compare with.
	if got := lit(t, "top", "aaa", "aaa", "aaa", "ggg"); len(got) != 1 {
		t.Errorf("light below, one ramp: %v", got)
	}
	if got := lit(t, "top", "ddd", "ddd", "ddd", "ggg"); len(got) != 0 {
		t.Errorf("a light material below another: %v", got)
	}
	// Fewer than three light pixels are a detail.
	if got := lit(t, "top", "aaa", "aaa", "aaa", "agg"); len(got) != 0 {
		t.Errorf("two light pixels: %v", got)
	}

	// The same ball beside itself, one of them inside a region with its own
	// light: each is judged by its light, joined to the other or not.
	two := func(t *testing.T, light, own string, rows ...string) []string {
		t.Helper()
		d, in := grid(t, rows...)
		d.Meta.Light = light
		d.Regions["r"] = doc.Rect{X: 5, W: 5, H: 6}
		d.Meta.RegionLights = []doc.RegionLight{{Region: "r", Light: own}}
		d.Ramps["skin"] = doc.Ramp{Steps: []doc.Index{2, 1, 7}, Base: 1}
		return ids(only(in, "light-inconsistency"))
	}
	apart := []string{
		"..........",
		".ggaa.aagg",
		".ggaa.aagg",
		".aabb.bbaa",
		".aabb.bbaa",
		"..........",
	}
	joined := slices.Clone(apart)
	for y := 1; y <= 4; y++ {
		joined[y] = joined[y][:5] + "a" + joined[y][6:]
	}
	for name, rows := range map[string][]string{"apart": apart, "joined": joined} {
		if got := two(t, "top-left", "top-right", rows...); len(got) != 0 {
			t.Errorf("%s, each lit from its side: %v", name, got)
		}
		if got := two(t, "top-left", "bottom-left", rows...); !slices.Equal(got, []string{"light-inconsistency@8,1"}) {
			t.Errorf("%s, the region's light on the wrong side: %v", name, got)
		}
		if got := two(t, "", "bottom-left", rows...); !slices.Equal(got, []string{"light-inconsistency@8,1"}) {
			t.Errorf("%s, only the region has a light: %v", name, got)
		}
	}
}

// A lit run of a selective outline is a lighter step of the outline's ramp
// that is still darker than what is inside it: no gap. The same run in a
// shape whose inside is that color shows the fill, and is one.
func TestOutlineGapSkipsSelectiveOutlines(t *testing.T) {
	check := func(t *testing.T, inside byte, want int) {
		t.Helper()
		rows := []string{
			"..........",
			".cccbbccc.",
			".c******c.",
			".c******c.",
			".c******c.",
			".cccccccc.",
			"..........",
		}
		for i := range rows {
			rows[i] = strings.ReplaceAll(rows[i], "*", string(inside))
		}
		d, in := grid(t, rows...)
		// ink, skin_dark, skin
		d.Ramps["skin"] = doc.Ramp{Steps: []doc.Index{3, 2, 1}, Base: 1}
		if got := ids(only(in, "outline-gap")); len(got) != want {
			t.Errorf("findings %v, want %d", got, want)
		}
	}
	check(t, 'a', 0)
	check(t, 'b', 1)
}
