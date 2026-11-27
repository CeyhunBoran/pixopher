package fx

// GradientStep returns the ramp step, 0..steps-1, for position t of a
// gradient that is length pixels long, sampled at the pixel's center.
// Without a pattern, the steps are bands of (nearly) equal width:
// floor((t+0.5)*steps/length). With a pattern, each pixel between two
// band centers dithers between their steps by its distance to them, so
// the whole gradient is a smooth ordered dither. (x, y) is the pixel on
// the canvas, for the pattern's threshold.
func GradientStep(t, length, steps int, p *Pattern, x, y int) int {
	if steps <= 1 {
		return 0
	}
	num := int64(2*t+1) * int64(steps) // position in steps, times 2*length
	den := int64(2 * length)
	if p == nil {
		return min(int(num/den), steps-1)
	}
	// u = num/den - 0.5: the position measured from step 0's band center.
	u := num - int64(length)
	if u <= 0 {
		return 0
	}
	k, r := u/den, u%den
	if k >= int64(steps-1) {
		return steps - 1
	}
	if p.Second(x, y, r, den) {
		k++
	}
	return int(k)
}
