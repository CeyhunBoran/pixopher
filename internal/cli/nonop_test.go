package cli

import (
	"slices"
	"testing"
)

// nonOpCommands is every command, in a group or not, that is not generated from the
// op registry. A new entry needs a decision that says which of the
// four reasons applies; anything that only reads or changes the document
// through Apply or Observe is an op and belongs in internal/ops.
var nonOpCommands = []string{
	"checkpoint", "completion bash", "completion fish", "completion powershell", "completion zsh", "docs", "export", "guide", "log", "look", "mcp", "palette library", "palette save", "redo", "replay", "restore", "run", "schema", "serve", "tileset autotile", "undo", "use", "version", "watch",
}

func TestNonOpCommandsAreListed(t *testing.T) {
	st := &state{cfg: testConfig(nil)}
	root := newRoot(BuildInfo{}, st)
	generated := map[string]bool{}
	for _, op := range st.cfg.ops.All() {
		generated[op.Spec().Name] = true
	}
	var got []string
	for _, c := range root.Commands() {
		names := []string{c.Name()}
		if c.HasSubCommands() {
			names = nil
			for _, sub := range c.Commands() {
				names = append(names, c.Name()+" "+sub.Name())
			}
		}
		for _, name := range names {
			if !generated[name] {
				got = append(got, name)
			}
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, nonOpCommands) {
		t.Fatalf("commands outside the op registry = %v, want %v (add a decision before adding one)", got, nonOpCommands)
	}
}
