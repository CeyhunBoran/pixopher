package history

import (
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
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
