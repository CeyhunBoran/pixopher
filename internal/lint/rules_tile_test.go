package lint

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// scroll is `shift dx,dy --wrap`.
func scroll(rows []string, dx, dy int) []string {
	w, h := len(rows[0]), len(rows)
	out := make([]string, h)
	for y := range h {
		r := rows[((y-dy)%h+h)%h]
		k := ((-dx)%w + w) % w
		out[y] = r[k:] + r[:k]
	}
	return out
}

// tileInput is grid in a tile mode, with a light and the ramp skin_dark, skin,
// gold (b, a, g) with its base in the middle.
func tileInput(t *testing.T, mode, light string, rows []string) *Input {
	t.Helper()
	d, in := grid(t, rows...)
	d.Meta.Tile, d.Meta.Light = mode, light
	d.Ramps["skin"] = doc.Ramp{Steps: []doc.Index{2, 1, 7}, Base: 1}
	return in
}

// disc is a disc of radius r in the middle of a w x h canvas.
func disc(w, h int, r float64, f func(dx, dy int, depth float64) byte) []string {
	rows := make([]string, h)
	for y := range h {
		var b strings.Builder
		for x := range w {
			dx, dy := x-w/2, y-h/2
			depth := r - sqrt(float64(dx*dx+dy*dy))
			if depth < 0 {
				b.WriteByte('.')
				continue
			}
			b.WriteByte(f(dx, dy, depth))
		}
		rows[y] = b.String()
	}
	return rows
}

// TestTilesReadRepeated: where the canvas is cut makes no difference to a
// tile, so scrolling the art can't change what a rule finds in it.
func TestTilesReadRepeated(t *testing.T) {
	ball := func(dx, _ int, _ float64) byte { // lit from the left
		switch {
		case dx < -2:
			return 'g'
		case dx > 2:
			return 'b'
		}
		return 'a'
	}
	rings := func(_, _ int, depth float64) byte { return "cbbaag"[min(int(depth/1.2), 5)] }
	onGround := func(rows []string) []string {
		out := slices.Clone(rows)
		for i := range out {
			out[i] = strings.ReplaceAll(out[i], ".", "f")
		}
		return out
	}
	// A line all the way across a tile, which meets itself in the next copy.
	across := func(steps ...int) []string {
		w := 0
		for _, s := range steps {
			w += s
		}
		rows := make([]string, len(steps))
		x := 0
		for y, s := range steps {
			rows[y] = strings.Repeat(".", x) + strings.Repeat("c", s) + strings.Repeat(".", w-x-s)
			x += s
		}
		return rows
	}
	box := []string{
		"............",
		"............",
		"..cccccccc..",
		"..caaaaaac..",
		"..caaaaaac..",
		"..caaaaaac..",
		"..cccccccc..",
		"............",
		"............",
	}
	edit := func(rows []string, x, y int, s string) []string {
		out := slices.Clone(rows)
		out[y] = out[y][:x] + s + out[y][x+len(s):]
		return out
	}
	solid := func(rows []string) []string {
		out := slices.Clone(rows)
		for i := range out {
			out[i] = strings.ReplaceAll(out[i], "c", "a")
		}
		return out
	}
	for _, tt := range []struct {
		name, rule, light string
		rows              []string
		want              int
	}{
		{"ball lit from its side", "light-inconsistency", "left", disc(18, 14, 5.5, ball), 0},
		{"ball lit from the far side", "light-inconsistency", "right", disc(18, 14, 5.5, ball), 1},
		{"stone in the ground lit from its side", "light-inconsistency", "left", onGround(disc(18, 14, 5.5, ball)), 0},
		{"stone in the ground lit from the far side", "light-inconsistency", "right", onGround(disc(18, 14, 5.5, ball)), 1},
		{"strip lit from above", "light-inconsistency", "top", []string{"......", "gggggg", "aaaaaa", "aaaaaa", "bbbbbb", "......"}, 0},
		{"strip lit from below", "light-inconsistency", "bottom", []string{"......", "gggggg", "aaaaaa", "aaaaaa", "bbbbbb", "......"}, 1},
		{"strip lit along itself", "light-inconsistency", "left", []string{"......", "aaaggg", "bbaggg", "......"}, 0},

		{"closed outline", "outline-gap", "", box, 0},
		{"gap", "outline-gap", "", edit(box, 4, 2, "aa"), 1},
		{"open edge", "outline-gap", "", edit(box, 3, 2, "aaaa"), 0},
		{"lit part of a selective outline", "outline-gap", "", func() []string {
			out := slices.Clone(box)
			for i := range out {
				out[i] = strings.NewReplacer("c", "b", "a", "g").Replace(out[i])
			}
			return edit(out, 4, 2, "aa")
		}(), 0},

		{"even line", "jaggy-line", "", append(across(3, 3, 2, 3, 3), strings.Repeat(".", 14), strings.Repeat(".", 14)), 0},
		{"uneven line", "jaggy-line", "", append(across(3, 3, 1, 3, 3), strings.Repeat(".", 13), strings.Repeat(".", 13)), 1},
		{"even line that repeats", "jaggy-line", "", across(3, 3, 2, 3, 3), 0},
		{"uneven line that repeats", "jaggy-line", "", across(3, 3, 1, 3, 3), 1},
		{"long step in a line that repeats", "jaggy-line", "", across(3, 3, 5, 3, 3), 1},
		{"edge of a thick shape", "jaggy-line", "", []string{
			"..........", "........c.", "........c.", "........c.", ".......c..", "...cccc...", "...cccc...", "...cccc...", "...ccc....", "...ccc....", ".........."}, 0},

		{"line that turns", "jaggy-line", "", []string{"........", "cccc....", "....cc..", ".......c", "......c.", "........"}, -1},
		{"ring", "jaggy-line", "", []string{"...........", "...ccccc...", "..c.....c..", ".c.......c.", ".c.......c.", "..c.....c..", "...c.ccc...", "....c......", "..........."}, -1},

		{"clean body", "silhouette-noise", "", solid(box), 0},
		{"bump", "silhouette-noise", "", edit(solid(box), 5, 1, "a"), 1},
		{"hole", "silhouette-noise", "", edit(solid(box), 5, 4, "."), 1},

		{"rings", "pillow-shading", "", disc(20, 18, 7, rings), 1},
		{"rings", "banding", "", disc(20, 18, 7, rings), 0},
		{"rings cut off on one side", "pillow-shading", "", func() []string {
			rows := disc(20, 18, 7, rings)
			for i := range rows {
				rows[i] = "......." + rows[i][7:]
			}
			return rows
		}(), 0},
		{"ball lit from its side", "pillow-shading", "", disc(18, 14, 5.5, ball), 0},
		{"tube", "pillow-shading", "", []string{"........", "cccccccc", "bbbbbbbb", "aaaaaaaa", "gggggggg", "gggggggg", "aaaaaaaa", "bbbbbbbb", "cccccccc", "........"}, 1},
		{"tube", "banding", "", []string{"........", "cccccccc", "bbbbbbbb", "aaaaaaaa", "gggggggg", "gggggggg", "aaaaaaaa", "bbbbbbbb", "cccccccc", "........"}, 0},
	} {
		for _, mode := range []string{doc.TileXY, doc.TileX, doc.TileY} {
			w, h := len(tt.rows[0]), len(tt.rows)
			switch {
			case mode != doc.TileXY && strings.Contains(tt.name, "that repeats"), mode == doc.TileY && tt.name == "strip lit along itself":
				continue // it is another picture when it repeats one way only
			case mode == doc.TileX:
				h = 1
			case mode == doc.TileY:
				w = 1
			}
			wrong := map[int][]string{}
			if tt.want < 0 { // whatever it is unscrolled, and it is the same everywhere
				tt.want = len(only(tileInput(t, mode, tt.light, tt.rows), tt.rule))
			}
			for dy := range h {
				for dx := range w {
					in := tileInput(t, mode, tt.light, scroll(tt.rows, dx, dy))
					if got := len(only(in, tt.rule)); got != tt.want {
						wrong[got] = append(wrong[got], fmt.Sprintf("%d,%d", dx, dy))
					}
				}
			}
			for got, at := range wrong {
				t.Errorf("%s: %s: tile %s: %d findings, want %d, scrolled by %d of %d, such as %s",
					tt.rule, tt.name, mode, got, tt.want, len(at), w*h, strings.Join(at[:min(4, len(at))], " "))
			}
		}
	}
}

// TestTinyTilesDontPanic: rules look farther than these canvases are wide.
func TestTinyTilesDontPanic(t *testing.T) {
	for _, rows := range [][]string{{"a"}, {"ab"}, {"a", "."}, {"c.", ".c"}, {"ggg", "aab", "b.a"}, {"cccccc"}, {".c.c.c", "c.c.c."}, {"c", "c", "c", "c", "c"}} {
		for _, mode := range []string{doc.TileX, doc.TileY, doc.TileXY} {
			Run(tileInput(t, mode, "top-left", rows), nil)
		}
	}
}

// randomArt is lines, rings and blobs of the fixture colors.
func randomArt(rng *rand.Rand, w, h int) []string {
	g := make([][]byte, h)
	for y := range g {
		g[y] = []byte(strings.Repeat(".", w))
	}
	put := func(x, y int, c byte) { g[(y%h+h)%h][(x%w+w)%w] = c }
	for range 1 + rng.IntN(4) {
		c := "abcg"[rng.IntN(4)]
		x, y := rng.IntN(w), rng.IntN(h)
		if rng.IntN(3) == 0 {
			r := 1 + rng.IntN(6)
			for dy := -r; dy <= r; dy++ {
				for dx := -r; dx <= r; dx++ {
					if d := dx*dx + dy*dy; d <= r*r {
						put(x+dx, y+dy, "cbag"[min((r*r-d)/9, 3)])
					}
				}
			}
			continue
		}
		dy := 1 - 2*rng.IntN(2)
		for range 2 + rng.IntN(6) {
			for range 1 + rng.IntN(4) {
				put(x, y, c)
				x++
			}
			if rng.IntN(5) == 0 {
				dy = -dy
			}
			y += dy
		}
	}
	out := make([]string, h)
	for y := range g {
		out[y] = string(g[y])
	}
	return out
}

// TestRandomTilesReadRepeated is TestTilesReadRepeated on random art.
func TestRandomTilesReadRepeated(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	rules := []string{"jaggy-line", "doubled-line", "outline-gap", "silhouette-noise", "banding", "pillow-shading", "light-inconsistency"}
	count := func(in *Input) map[string]int {
		n := map[string]int{}
		for _, f := range Run(in, rules) {
			n[f.Rule]++
		}
		return n
	}
	found := map[string]int{}
	for range 6000 {
		rows := randomArt(rng, 3+rng.IntN(14), 3+rng.IntN(14))
		light := []string{"left", "top-left", "bottom"}[rng.IntN(3)]
		dx, dy := rng.IntN(len(rows[0])), rng.IntN(len(rows))
		moved := scroll(rows, dx, dy)
		a, b := count(tileInput(t, doc.TileXY, light, rows)), count(tileInput(t, doc.TileXY, light, moved))
		for _, r := range rules {
			found[r] += a[r]
			if a[r] != b[r] {
				t.Fatalf("%s: %d findings, and %d scrolled by %d,%d:\n%s", r, a[r], b[r], dx, dy, strings.Join(rows, "\n"))
			}
		}
	}
	for _, r := range rules {
		if found[r] == 0 {
			t.Errorf("no findings of %s in all the art", r)
		}
	}
}
