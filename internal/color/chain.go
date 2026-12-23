package color

import (
	"cmp"
	"math"
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// What Chains takes for two shades of one color. Lightness, chroma and hue
// differences are OKLab values.
const (
	chainMinL   = 0.03 // the lighter one is at least this much lighter
	chainMaxL   = 0.30 // and at most this much
	chainMaxHue = 0.07 // how far apart the hues are, weighted by chroma
	chainMaxC   = 0.12 // how far apart the chromas are
	chainGray   = 0.04 // below this chroma a color is a gray
	chainMul    = 1.7  // what a difference of hue or chroma costs next to one of lightness
)

// Chains guesses which of the colors are shades of one another. Each chain it
// returns has two or more positions in list, dark to light, and a color is in
// one chain at most. Neighbors differ by at least minDE (DeltaE), and have
// close hues; see-through colors are left out. The chains are ordered by the
// position of their first color.
func Chains(list []doc.RGBA, minDE float64) [][]int {
	type link struct {
		from, to int
		cost     float64
	}
	labs, chroma := make([]Lab, len(list)), make([]float64, len(list))
	for i, c := range list {
		l := ToLab(c)
		labs[i], chroma[i] = l, math.Sqrt(float64(l.A*l.A)+float64(l.B*l.B))
	}
	var links []link
	for i, a := range labs {
		for j, b := range labs {
			dl := b.L - a.L
			if i == j || list[i].A != 255 || list[j].A != 255 || dl < chainMinL || dl > chainMaxL || DeltaE(list[i], list[j]) < minDE {
				continue
			}
			if (chroma[i] < chainGray) != (chroma[j] < chainGray) {
				continue
			}
			dc := chroma[i] - chroma[j]
			da, db := a.A-b.A, a.B-b.B
			hue := math.Sqrt(max(float64(da*da)+float64(db*db)-float64(dc*dc), 0))
			if hue > chainMaxHue || math.Abs(dc) > chainMaxC || chroma[i] >= chainGray && opposed(a, b) {
				continue
			}
			links = append(links, link{i, j, dl + float64(chainMul*(hue+math.Abs(dc)))})
		}
	}
	slices.SortFunc(links, func(x, y link) int {
		return cmp.Or(cmp.Compare(x.cost, y.cost), cmp.Compare(x.from, y.from), cmp.Compare(x.to, y.to))
	})
	// The cheapest links first. Each color gets one lighter and one darker
	// neighbor, and since a link always goes up in lightness there are no
	// loops.
	next, prev := make([]int, len(list)), make([]int, len(list))
	for i := range next {
		next[i], prev[i] = -1, -1
	}
	for _, l := range links {
		if next[l.from] < 0 && prev[l.to] < 0 && !drifts(labs, chroma, next, prev, l.from, l.to) {
			next[l.from], prev[l.to] = l.to, l.from
		}
	}
	var out [][]int
	for i := range list {
		if prev[i] >= 0 || next[i] < 0 {
			continue
		}
		var c []int
		for at := i; at >= 0; at = next[at] {
			c = append(c, at)
		}
		out = append(out, c)
	}
	return out
}

// drifts reports whether joining the chain that ends in from with the one that
// starts in to would put hues a right angle or more apart in one chain: each step can be small and
// still lead from a brown to a pink sky.
func drifts(labs []Lab, chroma []float64, next, prev []int, from, to int) bool {
	if chroma[from] < chainGray {
		return false
	}
	for i := from; i >= 0; i = prev[i] {
		for j := to; j >= 0; j = next[j] {
			if float64(labs[i].A*labs[j].A)+float64(labs[i].B*labs[j].B) <= 0 {
				return true
			}
		}
	}
	return false
}

// opposed reports whether two hues are more than 60 degrees apart, which the
// weighted difference doesn't show for pale colors.
func opposed(a, b Lab) bool {
	dot := float64(a.A*b.A) + float64(a.B*b.B)
	return dot <= 0 || float64(4*float64(dot*dot)) < float64((float64(a.A*a.A)+float64(a.B*a.B))*(float64(b.A*b.A)+float64(b.B*b.B)))
}
