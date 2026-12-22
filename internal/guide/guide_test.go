package guide

import (
	"strings"
	"testing"

	_ "github.com/CeyhunBoran/pixopher/internal/golden" // registers -update
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

func TestEveryTypeIsExplained(t *testing.T) {
	for k := ops.ArgKind(0); k.String() != "unknown"; k++ {
		if d := typeDocs[k]; d.short == "" || d.long == "" {
			t.Errorf("type %s has no explanation", k)
		}
	}
}

func TestFind(t *testing.T) {
	entry := func(name string) Entry {
		return Entry{Spec: ops.Spec{Name: name, Group: "g", Summary: "s"}}
	}
	c := New([]Entry{entry("rect"), entry("lint"), entry("lint fix"), entry("layer add"), entry("layer rm")}, nil)
	for _, tc := range []struct{ in, want string }{
		{"", "layer add,layer rm,lint,lint fix,rect"},
		{"rect", "rect"},
		{"layer", "layer add,layer rm"},
		{"layer add", "layer add"},
		{"layer rect", "layer add,layer rm,rect"},
		{"lint", "lint"},
		{"lint fix lint", "lint fix,lint"},
		{"rect rect", "rect"},
	} {
		es, err := c.Find(strings.Fields(tc.in))
		if err != nil {
			t.Errorf("Find(%q): %v", tc.in, err)
			continue
		}
		names := make([]string, len(es))
		for i, e := range es {
			names[i] = e.Spec.Name
		}
		if got := strings.Join(names, ","); got != tc.want {
			t.Errorf("Find(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
	for in, hint := range map[string]string{
		"rext":   `did you mean "rect"?`,
		"zzzzzz": "`pxo guide` lists the commands",
	} {
		if _, err := c.Find([]string{in}); err == nil {
			t.Errorf("Find(%q) found something", in)
		}
		if got := c.Unknown(in).Hint; got != hint {
			t.Errorf("Unknown(%q) hints %q, want %q", in, got, hint)
		}
	}
}

func TestEscape(t *testing.T) {
	for in, want := range map[string]string{
		"index or tag:<name>); default": "index or `tag:<name>`); default",
		"the only *.pxo here":           "the only `*.pxo` here",
		"a rev from `pxo log <n>`, ok":  "a rev from `pxo log <n>`, ok",
		"plain":                         "plain",
	} {
		if got := escape(in); got != want {
			t.Errorf("escape(%q) = %q, want %q", in, got, want)
		}
	}
}
