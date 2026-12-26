package golden

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Stable checks facts, one line of text each, against the baseline at path:
// the part of the public interface that docs/stability.md promises. A fact
// that is gone fails, because something was removed, renamed or changed. A new
// one fails too until -update adds it, so that it is kept from then on.
//
// -update never takes a line out. Before 1.0, a break that is meant is made by
// deleting its lines by hand; after it, that needs a new major version.
func Stable(t testing.TB, path string, facts []string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && (!os.IsNotExist(err) || !*Update) {
		t.Fatalf("%v (run go test -update to create it)", err)
	}
	var base []string
	if len(data) > 0 {
		base = strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n"), "\n")
	}
	gone, added := CompareFacts(base, facts)
	if len(gone) > 0 {
		t.Errorf("%s: this breaks what docs/stability.md promises; gone or changed:\n  %s", path, strings.Join(gone, "\n  "))
	}
	if len(added) == 0 {
		return
	}
	if !*Update {
		t.Errorf("%s: new, run go test -update to promise it from now on:\n  %s", path, strings.Join(added, "\n  "))
		return
	}
	all := slices.Concat(base, added)
	slices.Sort(all)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(all, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// CompareFacts returns the lines of base that facts lacks, and the other way
// around, each sorted and once.
func CompareFacts(base, facts []string) (gone, added []string) {
	minus := func(a, b []string) []string {
		has := map[string]bool{}
		for _, s := range b {
			has[s] = true
		}
		var out []string
		for _, s := range a {
			if !has[s] {
				has[s] = true
				out = append(out, s)
			}
		}
		slices.Sort(out)
		return out
	}
	return minus(base, facts), minus(facts, base)
}

// Shape returns a fact per key of the JSON in data: prefix, the path to the
// key, and the type of its value. Lists add [] to the path. An object whose
// keys are names from a document, not part of the interface, is listed in maps
// by its path, and its keys are written as *.
func Shape(prefix string, data []byte, maps ...string) ([]string, error) {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	var out []string
	var walk func(path string, v any)
	walk = func(path string, v any) {
		kind := "null"
		switch v := v.(type) {
		case map[string]any:
			kind = "object"
			for k, e := range v {
				if slices.Contains(maps, path) {
					k = "*"
				}
				walk(path+"."+k, e)
			}
		case []any:
			kind = "list"
			for _, e := range v {
				walk(path+"[]", e)
			}
		case string:
			kind = "string"
		case float64:
			kind = "number"
		case bool:
			kind = "bool"
		}
		if path != "" {
			out = append(out, fmt.Sprintf("%s %s %s", prefix, path, kind))
		}
	}
	walk("", v)
	slices.Sort(out)
	return slices.Compact(out), nil
}
