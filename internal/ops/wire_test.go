package ops_test

import (
	"maps"
	"reflect"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/script"
)

// A server gets each call as its canonical line (D133), so reading that line
// again must give the same call.
func TestCanonicalLinesReadBack(t *testing.T) {
	for _, line := range ops.CaseLines() {
		c, err := script.ParseCall(line, ops.Default)
		if err != nil {
			t.Errorf("%s: %v", line, err)
			continue
		}
		again, err := script.ParseCall(c.Line, ops.Default)
		if err != nil {
			t.Errorf("%s: canonical %q: %v", line, c.Line, err)
			continue
		}
		// A canonical line leaves out a bool flag given as false. No op asks
		// whether a bool flag was given, only for its value.
		unset := func(_ string, v any) bool { return v == false }
		maps.DeleteFunc(c.Args, unset)
		maps.DeleteFunc(again.Args, unset)
		if again.Line != c.Line || !reflect.DeepEqual(again.Args, c.Args) {
			t.Errorf("%s: canonical %q reads back as %q\n%#v\n%#v", line, c.Line, again.Line, c.Args, again.Args)
		}
	}
}
