package render

// Flash is a set of canvas pixels the viewer highlights for a moment after a
// step changed them, so you see where the agent is drawing (D92). A nil
// *Flash is empty.
type Flash struct {
	w, h int
	on   []bool
	n    int
}

// NewFlash returns an empty flash for a w x h canvas.
func NewFlash(w, h int) *Flash { return &Flash{w: w, h: h, on: make([]bool, w*h)} }

// Add marks the pixel (x, y). Pixels off the canvas are ignored.
func (f *Flash) Add(x, y int) {
	if f == nil || x < 0 || y < 0 || x >= f.w || y >= f.h || f.on[y*f.w+x] {
		return
	}
	f.on[y*f.w+x] = true
	f.n++
}

// Has reports whether (x, y) is marked.
func (f *Flash) Has(x, y int) bool {
	return f != nil && x >= 0 && y >= 0 && x < f.w && y < f.h && f.on[y*f.w+x]
}

// Len is how many pixels are marked.
func (f *Flash) Len() int {
	if f == nil {
		return 0
	}
	return f.n
}

// flashColor is c pulled halfway toward white, or toward black when c is
// light, so the highlight shows on any color. The integer math keeps the
// bytes the same on every platform.
func flashColor(c [3]uint8) [3]uint8 {
	lum := (299*int(c[0]) + 587*int(c[1]) + 114*int(c[2])) / 1000
	target := 255
	if lum > 140 {
		target = 0
	}
	for i := range c {
		c[i] = uint8((int(c[i]) + target) / 2)
	}
	return c
}
