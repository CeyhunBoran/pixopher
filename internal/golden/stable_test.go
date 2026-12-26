package golden

import (
	"slices"
	"testing"
)

func TestCompareFacts(t *testing.T) {
	gone, added := CompareFacts([]string{"b 1", "a", "c"}, []string{"a", "b 2", "c", "d", "d"})
	if !slices.Equal(gone, []string{"b 1"}) || !slices.Equal(added, []string{"b 2", "d"}) {
		t.Errorf("gone %q, added %q", gone, added)
	}
}

func TestShape(t *testing.T) {
	got, err := Shape("x", []byte(`{"ok":true,"at":[1,2],"r":{"head":{"n":"s"},"jaw":{"n":"s"}},"l":[{"a":null},{"a":1}]}`), ".r")
	want := []string{
		"x .at list", "x .at[] number", "x .l list", "x .l[] object", "x .l[].a null", "x .l[].a number",
		"x .ok bool", "x .r object", "x .r.* object", "x .r.*.n string",
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q, %v", got, err)
	}
}
