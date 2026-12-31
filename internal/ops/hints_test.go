package ops

import (
	"errors"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// TestNextStepHints checks the hints that say what to type instead.
func TestNextStepHints(t *testing.T) {
	for _, tt := range []struct{ line, hint string }{
		{"variant add n --swap blue=warm --swap warm=blue", "put them all in one value: --swap 'leaves=snow bark=stone'"},
		{"variant add n --set ink=#000 --set red=#111", "put them all in one value: --set 'shine=#94b0c2 ink=#000'"},
		{"variant add autumn-night --set ink=#000", `did you mean "autumn_night"? names are letters`},
		{"layer add left.arm", `did you mean "left_arm"? names are letters`},
		{"layer add 9-lives", "names are letters"},
		{"ramp gen blue #c02840", "it has 4 steps; use it (--if-missing keeps it instead of failing), or pick another name"},
	} {
		t.Run(tt.line, func(t *testing.T) {
			c, err := call(t, tt.line)
			if err == nil {
				err = Run(NewCtx(fixture(t, "default"), 0, 0), c)
			}
			e, ok := errors.AsType[*errs.Error](err)
			if !ok {
				t.Fatalf("got %v", err)
			}
			if !strings.HasPrefix(e.Hint, tt.hint) {
				t.Errorf("got %v with the hint %q, want %q", err, e.Hint, tt.hint)
			}
		})
	}
}
