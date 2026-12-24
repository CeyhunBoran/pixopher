package lint

import (
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

func seamIDs(t *testing.T, mode string, rows ...string) []string {
	t.Helper()
	d, in := grid(t, rows...)
	d.Meta.Tile = mode
	return ids(only(in, "seam"))
}

var (
	bricks = []string{
		"aaaaaaaaaaaa",
		"abbbbbabbbbb",
		"abbbbbabbbbb",
		"abbbbbabbbbb",
		"aaaaaaaaaaaa",
		"bbbabbbbbabb",
		"bbbabbbbbabb",
		"bbbabbbbbabb",
	}
	// a disk around the corner, whole when the tile repeats
	corner = []string{
		"bbb......bbb",
		"bb........bb",
		"b..........b",
		"............",
		"............",
		"............",
		"............",
		"b..........b",
		"bb........bb",
		"bbb......bbb",
		"bbb......bbb",
		"bbb......bbb",
	}
	wave = []string{
		"cccccccccccc",
		"cccccccccccc",
		"aacccccccaaa",
		"ccaacccaaccc",
		"cccca  acccc",
		"cccccaaccccc",
		"cccccccccccc",
		"cccccccccccc",
	}
)

func TestSeamPassesTiles(t *testing.T) {
	for name, rows := range map[string][]string{
		"flat":   {"aaaa", "aaaa", "aaaa", "aaaa"},
		"empty":  {"....", "....", "....", "...."},
		"bricks": bricks,
		// the same joint is inside, but over the left and right edge
		"lit bricks": {"cccccca", "bbbbbba", "bbbbbba", "aaaaaaa", "ccacccc", "bbabbbb", "bbabbbb", "aaaaaaa"},
		"corner":     corner,
		"stripes":    {"aaaabbbb", "aaaabbbb", "aaaabbbb", "aaaabbbb"},
		"checker":    {"aabb", "aabb", "bbaa", "bbaa"},
		"wave":       wave,
		"specks":     {"acaaacaa", "aaaaaaaa", "caaacaac", "aaaaaaaa", "aacaaaaa", "aaaaaaca", "aaaaaaaa", "aaacaaaa"},
	} {
		for i := range rows {
			rows[i] = strings.ReplaceAll(rows[i], " ", "a")
		}
		if got := seamIDs(t, doc.TileXY, rows...); len(got) != 0 {
			t.Errorf("%s: findings %v", name, got)
		}
	}
}

func TestSeamFindsBreaks(t *testing.T) {
	for name, tt := range map[string]struct {
		mode string
		rows []string
		want []string
	}{
		"gradient": {"x", []string{"aabbccdd", "aabbccdd", "aabbccdd", "aabbccdd"}, []string{"seam@7,0"}},
		"cut disk": {"x", []string{"........", "bb......", "bbb.....", "bbbb....", "bbbb....", "bbb.....", "bb......", "........"}, []string{"seam@7,1"}},
		// The line leaves at row 4 and comes back at row 6, and turns inside.
		"line jumps": {"x", []string{"cccccccccccc", "cccccccccccc", "aaaaaaaaaaaa", "cccccccccccc",
			"ccccccaaaaaa", "ccccccaccccc", "aaaaaaaccccc", "cccccccccccc"}, []string{"seam@11,4", "seam@11,6"}},
		"top bottom": {"xy", []string{"cccc", "cccc", "aaaa", "aaaa", "bbbb", "bbbb"}, []string{"seam@0,5"}},
		"ground":     {"x", []string{"cccc", "cccc", "aaaa", "aaaa", "bbbb", "bbbb"}, nil},
		"off":        {"", []string{"aabbccdd", "aabbccdd"}, nil},
	} {
		if got := seamIDs(t, tt.mode, tt.rows...); !slices.Equal(got, tt.want) {
			t.Errorf("%s: findings %v, want %v", name, got, tt.want)
		}
	}
}

// TestDoubledLineAcrossTheSeam: a corner pixel at an edge that repeats is
// judged with the line on the other side.
func TestDoubledLineAcrossTheSeam(t *testing.T) {
	d, in := grid(t, "........", "aa.....a", "a.......", "a.......", "........")
	if got := ids(only(in, "doubled-line")); !slices.Equal(got, []string{"doubled-line@0,1"}) {
		t.Errorf("off tile mode: findings %v", got)
	}
	d.Meta.Tile = "x"
	if got := ids(only(in, "doubled-line")); len(got) != 0 {
		t.Errorf("findings %v", got)
	}
}
