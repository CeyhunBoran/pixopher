package command

import (
	"slices"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/guide"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/script"
)

// TestOutsideScripts: a script knows by name every command that is no op, so
// that it can say where to run it.
func TestOutsideScripts(t *testing.T) {
	var names []string
	for _, e := range Catalog(ops.Default).Entries {
		if e.Kind == guide.Command {
			names = append(names, e.Spec.Name)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, script.Outside) {
		t.Errorf("the commands are %q, and script.Outside is %q", names, script.Outside)
	}
}
