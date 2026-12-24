package doc

import (
	"math"
	"slices"
	"strconv"
)

// DefaultLight is the light direction of the ops that light pixels when
// neither the call nor the document names one.
const DefaultLight = "top-left"

// lightNames are the named light directions, 45 degrees apart, clockwise
// from the top.
var lightNames = []string{"top", "top-right", "right", "bottom-right", "bottom", "bottom-left", "left", "top-left"}

// LightNames returns the named light directions, clockwise from the top.
func LightNames() []string { return slices.Clone(lightNames) }

// ParseLight returns the canonical form of a light direction, the side the
// light comes from: a name such as "top-left", or whole degrees clockwise
// from the top (0..359). Degrees on a multiple of 45 become the name, so
// each direction has one form.
func ParseLight(s string) (string, bool) {
	if slices.Contains(lightNames, s) {
		return s, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 359 || s[0] == '+' || s[0] == '-' {
		return "", false
	}
	if n%45 == 0 {
		return lightNames[n/45], true
	}
	return strconv.Itoa(n), true
}

// LightVector returns the direction toward a canonical light, in 1/1024
// units, with x to the right and y down as on the canvas: top is (0, -1024).
func LightVector(light string) (x, y int) {
	deg := slices.Index(lightNames, light) * 45
	if deg < 0 {
		deg, _ = strconv.Atoi(light)
	}
	// Rounding whole degrees is far from a tie, so this is the same on
	// every platform.
	s, c := math.Sincos(float64(deg) * math.Pi / 180)
	return int(math.Round(s * 1024)), int(math.Round(-c * 1024))
}

// RampPos is where a palette entry sits in a ramp.
type RampPos struct {
	Name string // the ramp
	Step int    // the entry's step, 0 the darkest
	Ramp Ramp
}

// RampPositions maps each palette entry that is in a ramp to its position.
// An entry in several ramps takes the one whose base it is, because that is what
// a shape in it was filled with, and else the first by name. Twice in one ramp,
// it takes the darkest step there.
func (d *Doc) RampPositions() map[Index]RampPos {
	out := map[Index]RampPos{}
	for _, name := range SortedKeys(d.Ramps) {
		r := d.Ramps[name]
		if v := r.Steps[r.Base]; out[v].Name == "" {
			out[v] = RampPos{Name: name, Step: slices.Index(r.Steps, v), Ramp: r}
		}
	}
	for _, name := range SortedKeys(d.Ramps) {
		r := d.Ramps[name]
		for step, v := range r.Steps {
			if _, ok := out[v]; !ok {
				out[v] = RampPos{Name: name, Step: step, Ramp: r}
			}
		}
	}
	return out
}

// LightAt returns the light of the pixel (x, y): that of the first region
// light whose region holds it, with the region's name, or the document's own
// with no name. It is "" when there is none.
func (d *Doc) LightAt(x, y int) (light, region string) {
	for _, l := range d.Meta.RegionLights {
		if r := d.Regions[l.Region]; x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H {
			return l.Light, l.Region
		}
	}
	return d.Meta.Light, ""
}
