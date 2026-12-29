package history

import (
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

func TestRestoreView(t *testing.T) {
	d, err := doc.New(4, 4)
	if err != nil {
		t.Fatal(err)
	}
	d.Layers = append(d.Layers, doc.Layer{Name: "top", Opacity: 255})
	cases := []struct {
		name          string
		cur, want, to doc.View
		got           doc.View
	}{
		{"nobody touched it: back to the step's before value",
			doc.View{ActiveLayer: "top"}, doc.View{ActiveLayer: "top"}, doc.View{},
			doc.View{}},
		{"changed since: kept",
			doc.View{ActiveLayer: "top", OnionBefore: 2}, doc.View{ActiveLayer: "top"}, doc.View{},
			doc.View{OnionBefore: 2}},
		{"each setting is judged on its own",
			doc.View{ActiveLayer: "top"}, doc.View{}, doc.View{OnionAfter: 1},
			doc.View{ActiveLayer: "top", OnionAfter: 1}},
		{"a layer the document lacks falls back",
			doc.View{ActiveLayer: "gone", SoloLayer: "gone"}, doc.View{ActiveLayer: "x"}, doc.View{},
			doc.View{}},
		{"a frame the document lacks falls back to the last",
			doc.View{ActiveFrame: 3}, doc.View{ActiveFrame: 1}, doc.View{},
			doc.View{ActiveFrame: 0}},
	}
	for _, tt := range cases {
		if got := restoreView(d, tt.cur, tt.want, tt.to); got != tt.got {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.got)
		}
	}
}

// TestViewOnly: what the text of the headers says is what comparing the parsed
// ones without their view settings would.
func TestViewOnly(t *testing.T) {
	base := func() *doc.Doc {
		d, err := doc.New(4, 4)
		if err != nil {
			t.Fatal(err)
		}
		d.Layers = append(d.Layers, doc.Layer{Name: "top", Visible: true, Opacity: 255, Blend: doc.DefaultBlend})
		d.Frames = append(d.Frames, doc.Frame{DurationMS: 100})
		return d
	}
	view := func(d *doc.Doc) {
		d.SetView(doc.View{ActiveLayer: "top", ActiveFrame: 1, SoloLayer: "top", OnionBefore: 1, OnionAfter: 2})
	}
	light := func(d *doc.Doc) { d.Meta.Light = "top" }
	title := func(d *doc.Doc) { d.Meta.Title = "x\n\n[meta]\nactive_frame = 1" }
	region := func(d *doc.Doc) { d.Regions = map[string]doc.Rect{"active_frame": {W: 1, H: 1}} }
	for name, tt := range map[string]struct {
		both, step []func(*doc.Doc)
		want       bool
	}{
		"view, no other meta":   {nil, []func(*doc.Doc){view}, true},
		"view next to a light":  {[]func(*doc.Doc){light}, []func(*doc.Doc){view}, true},
		"view next to a title":  {[]func(*doc.Doc){title}, []func(*doc.Doc){view}, true},
		"view next to a region": {[]func(*doc.Doc){region}, []func(*doc.Doc){view}, true},
		"light":                 {nil, []func(*doc.Doc){light}, false},
		"view and light":        {nil, []func(*doc.Doc){view, light}, false},
		"title":                 {nil, []func(*doc.Doc){title}, false},
		"region":                {[]func(*doc.Doc){view}, []func(*doc.Doc){region}, false},
	} {
		before := base()
		for _, f := range tt.both {
			f(before)
		}
		after := before.Header()
		for _, f := range tt.step {
			f(after)
		}
		for _, m := range []*doc.MetaDelta{{Before: before, After: after}, {Before: after, After: before}} {
			snaps, err := pxofile.EncodeMeta(m)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if got := viewOnly(pxofile.Entry{Undo: pxofile.Undo{Meta: snaps}}, map[string]bool{}); got != tt.want {
				t.Errorf("%s: %v, want %v", name, got, tt.want)
			}
			// One that can't be read is a step like any other.
			snaps[0].Before = strings.Replace(snaps[0].Before, "size", "newer", 1)
			snaps[0].After = strings.Replace(snaps[0].After, "size", "newer", 1)
			if viewOnly(pxofile.Entry{Undo: pxofile.Undo{Meta: snaps}}, map[string]bool{}) {
				t.Errorf("%s: view-only though its headers can't be read", name)
			}
		}
	}
}
