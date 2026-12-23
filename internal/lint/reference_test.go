package lint

import (
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// A reference is not linted. Its colors still count as used, because a tidy
// palette would take them away from it.
func TestReferenceUse(t *testing.T) {
	d, _ := grid(t, "aa", "aa")
	ref := doc.NewLayer("ref")
	ref.Reference = true
	d.Layers = append(d.Layers, ref)
	d.SetPixel(1, 0, 0, 0, 2)
	if art := usage(d, false); art[1] == 0 || art[2] != 0 {
		t.Errorf("the art uses %v", art)
	}
	if all := usage(d, true); all[1] == 0 || all[2] == 0 {
		t.Errorf("the document uses %v", all)
	}
}
