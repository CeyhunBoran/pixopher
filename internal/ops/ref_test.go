package ops

import (
	"reflect"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// refSpec has one argument of each kind that takes references, and a
// repeated point.
var refSpec = Spec{
	Name: "refs", Group: "test", Summary: "test op", Mutates: true,
	Args: []ArgSpec{
		{Name: "at", Kind: KindPoint, Required: true},
		{Name: "box", Kind: KindRect, Required: true},
		{Name: "area", Kind: KindArea, Required: true},
		{Name: "center", Kind: KindHalfPoint, Required: true},
		{Name: "clip", Kind: KindRect, Flag: true},
		{Name: "spot", Kind: KindArea, Flag: true},
	},
}

// TestRefFormatRoundTrip: every reference form parses and formats back to
// its canonical text, and a canonical line parses back to the same Args.
func TestRefFormatRoundTrip(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"@eye %head %head @eye", "refs @eye %head %head @eye"},
		{"@eye+1,-2 @eye 2,3 %head.tl 4,4 %head.center", "refs @eye+1,-2 @eye 2,3 %head.tl 4,4 %head.center"},
		{"@eye+0,0 %head %head.br+0,0 @eye+-1,0", "refs @eye %head %head.br @eye-1,0"},
		{"@eye-1,-1 %h %h.top+1,1 %h.left-2,0", "refs @eye-1,-1 %h %h.top+1,1 %h.left-2,0"},
		{"1,2 3,4,5,6 7,8 0.5,1 --clip %head --spot @eye", "refs 1,2 3,4,5,6 7,8 0.5,1 --clip %head --spot @eye"},
		{"%r.bottom %r @a 0,0 --spot %r.right+0,1", "refs %r.bottom %r @a 0,0 --spot %r.right+0,1"},
	} {
		a, err := Parse(refSpec.Args, strings.Fields(tt.in))
		if err != nil {
			t.Fatalf("%s: %v", tt.in, err)
		}
		line := Format(refSpec, a)
		if line != tt.want {
			t.Errorf("%s formats as %q, want %q", tt.in, line, tt.want)
		}
		b, err := Parse(refSpec.Args, strings.Fields(line)[1:])
		if err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s parsed back to %#v, want %#v", line, b, a)
		}
	}
}

// TestRefRepeat: a repeated point with references formats back as written
// and resolves to a []doc.Point.
func TestRefRepeat(t *testing.T) {
	a, err := Parse(repeatSpec.Args, strings.Fields("ink 1,1 @eye %head.br-1,0 2,2"))
	if err != nil {
		t.Fatal(err)
	}
	if got := Format(repeatSpec, a); got != "dots ink 1,1 @eye %head.br-1,0 2,2" {
		t.Fatalf("got %q", got)
	}
	d := refDoc(t)
	r, err := Resolve(d, 0, repeatSpec, a)
	if err != nil {
		t.Fatal(err)
	}
	want := []doc.Point{{X: 1, Y: 1}, {X: 3, Y: 4}, {X: 6, Y: 4}, {X: 2, Y: 2}}
	if got := r["at"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("resolved to %#v, want %#v", got, want)
	}
	if _, ok := a["at"].([]any); !ok {
		t.Fatalf("Resolve changed the caller's Args: %#v", a["at"])
	}
}

// refDoc is an 8x8 document with the region head (2,1 6,4) and the
// anchor eye (3,4), which frame 1 moves to 5,5.
func refDoc(t *testing.T) *doc.Doc {
	t.Helper()
	d, err := doc.New(8, 8)
	if err != nil {
		t.Fatal(err)
	}
	d.Regions["head"] = doc.Rect{X: 2, Y: 1, W: 6, H: 4}
	d.Anchors["eye"] = doc.Point{X: 3, Y: 4}
	d.Frames = append(d.Frames, doc.Frame{DurationMS: 100, Anchors: map[string]doc.Point{"eye": {X: 5, Y: 5}}})
	return d
}

// TestResolve checks each reference's value for each kind of argument,
// in frame 0 and in frame 1, which moves the anchor.
func TestResolve(t *testing.T) {
	d := refDoc(t)
	for _, tt := range []struct {
		frame int
		in    string
		want  Args
	}{
		{0, "@eye %head @eye %head.center", Args{
			"at": doc.Point{X: 3, Y: 4}, "box": doc.Rect{X: 2, Y: 1, W: 6, H: 4},
			"area": doc.Rect{X: 3, Y: 4, W: 1, H: 1}, "center": HalfPoint{X2: 10, Y2: 6},
		}},
		{1, "@eye @eye 2,2 @eye+1,0 3,1 @eye", Args{
			"at": doc.Point{X: 5, Y: 5}, "box": doc.Rect{X: 5, Y: 5, W: 2, H: 2},
			"area": doc.Rect{X: 6, Y: 5, W: 3, H: 1}, "center": HalfPoint{X2: 11, Y2: 11},
		}},
		// Named points are pixels inside the region; in a half point,
		// the middle ones take the region's exact middle (D85).
		{0, "%head.tl %head.tl 1,1 %head.br %head.top", Args{
			"at": doc.Point{X: 2, Y: 1}, "box": doc.Rect{X: 2, Y: 1, W: 1, H: 1},
			"area": doc.Rect{X: 7, Y: 4, W: 1, H: 1}, "center": HalfPoint{X2: 10, Y2: 3},
		}},
		{0, "%head.tr %head %head.bl %head.left+1,0", Args{
			"at": doc.Point{X: 7, Y: 1}, "box": doc.Rect{X: 2, Y: 1, W: 6, H: 4},
			"area": doc.Rect{X: 2, Y: 4, W: 1, H: 1}, "center": HalfPoint{X2: 7, Y2: 6},
		}},
		{0, "%head.bottom %head %head.right %head.bottom-1,0", Args{
			"at": doc.Point{X: 5, Y: 4}, "box": doc.Rect{X: 2, Y: 1, W: 6, H: 4},
			"area": doc.Rect{X: 7, Y: 3, W: 1, H: 1}, "center": HalfPoint{X2: 8, Y2: 9},
		}},
		{0, "%head.center+1,1 %head %head.br %head.br", Args{
			"at": doc.Point{X: 6, Y: 4}, "box": doc.Rect{X: 2, Y: 1, W: 6, H: 4},
			"area": doc.Rect{X: 7, Y: 4, W: 1, H: 1}, "center": HalfPoint{X2: 15, Y2: 9},
		}},
	} {
		a, err := Parse(refSpec.Args, strings.Fields(tt.in))
		if err != nil {
			t.Fatalf("%s: %v", tt.in, err)
		}
		got, err := Resolve(d, tt.frame, refSpec, a)
		if err != nil {
			t.Fatalf("%s: %v", tt.in, err)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("frame %d %s resolved to %#v, want %#v", tt.frame, tt.in, got, tt.want)
		}
	}
}

// TestResolveNoRefs: Args without references come back as they are.
func TestResolveNoRefs(t *testing.T) {
	a := Args{"at": doc.Point{X: 1, Y: 1}}
	got, err := Resolve(refDoc(t), 0, refSpec, a)
	if err != nil {
		t.Fatal(err)
	}
	if reflect.ValueOf(got).Pointer() != reflect.ValueOf(a).Pointer() {
		t.Fatal("Resolve copied Args without references")
	}
}
