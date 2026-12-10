package raster

import "math"

// DistanceSquared returns, for every pixel of a w x h grid, the squared
// distance to the nearest pixel that empty reports (an exact Euclidean
// distance transform), or nil when there is none. Only pixels of the grid are
// asked, so the edge of the grid is not itself empty: a caller that wants it
// to be passes a grid with a margin.
func DistanceSquared(w, h int, empty func(x, y int) bool) []int {
	const inf = 1 << 30
	col := make([]int, h)
	g := make([]int, w*h)
	found := false
	for x := range w {
		best := inf
		for y := range h {
			switch {
			case empty(x, y):
				best, found = 0, true
			case best < inf:
				best++
			}
			col[y] = best
		}
		best = inf
		for y := h - 1; y >= 0; y-- {
			switch {
			case empty(x, y):
				best = 0
			case best < inf:
				best++
			}
			col[y] = min(col[y], best)
		}
		for y := range h {
			if col[y] >= inf {
				g[y*w+x] = inf
			} else {
				g[y*w+x] = col[y] * col[y]
			}
		}
	}
	if !found {
		return nil
	}
	out := make([]int, w*h)
	vs := make([]int, w)
	zs := make([]float64, w+1)
	for y := range h {
		row := g[y*w : (y+1)*w]
		// The lower envelope of the parabolas of the finite columns.
		k := -1
		for q := range w {
			if row[q] >= inf {
				continue
			}
			if k < 0 {
				k = 0
				vs[0], zs[0], zs[1] = q, math.Inf(-1), math.Inf(1)
				continue
			}
			for {
				p := vs[k]
				s := float64((row[q]+q*q)-(row[p]+p*p)) / float64(2*q-2*p)
				if s > zs[k] {
					k++
					vs[k], zs[k], zs[k+1] = q, s, math.Inf(1)
					break
				}
				k-- // zs[0] is -Inf, so k never drops below 0
			}
		}
		k = 0
		for x := range w {
			for float64(x) > zs[k+1] {
				k++
			}
			dx := x - vs[k]
			out[y*w+x] = dx*dx + row[vs[k]]
		}
	}
	return out
}
