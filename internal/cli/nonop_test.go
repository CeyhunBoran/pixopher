package cli

import (
	"slices"
	"strings"
	"testing"
)

// nonOpCommands is every top-level command that is not generated from the
// op registry (D153). A new entry needs a decision that says which of the
// three reasons applies; anything that only reads or changes the document
// through Apply or Observe is an op and belongs in internal/ops.
var nonOpCommands = []string{
	"checkpoint", "export", "log", "look", "redo", "replay", "restore", "run", "serve", "undo", "use", "version", "watch",
}

func TestNonOpCommandsAreListed(t *testing.T) {
	st := &state{cfg: testConfig(nil)}
	root := newRoot(BuildInfo{}, st)
	generated := map[string]bool{}
	for _, op := range st.cfg.ops.All() {
		generated[strings.Fields(op.Spec().Name)[0]] = true
	}
	var got []string
	for _, c := range root.Commands() {
		if !generated[c.Name()] {
			got = append(got, c.Name())
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, nonOpCommands) {
		t.Fatalf("commands outside the op registry = %v, want %v (D153: add a decision before adding one)", got, nonOpCommands)
	}
}
