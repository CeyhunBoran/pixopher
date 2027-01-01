package pxofile

import (
	"strings"
	"testing"
)

// TestData: the values of [data] keep their types, a hand edit gets the
// stored form, and data on something that isn't there is refused.
func TestData(t *testing.T) {
	const head = "pixopher = 1\nsize = [4, 4]\n[anchors]\np = [1, 1]\n"
	d := mustParse(t, []byte(head+"[data]\n\"anchor:p\" = { on = true, x = -0.25, c = 24.0, s = \"24\", name = \"a \\\"b\\\"\" }\ndoc = {}\n"))
	out := string(mustSerialize(t, d))
	const want = "\n[data]\n\"anchor:p\" = { c = 24, name = \"a \\\"b\\\"\", on = true, s = \"24\", x = -0.25 }\n"
	if !strings.Contains(out, want) {
		t.Errorf("no %q in\n%s", want, out)
	}
	if again := string(mustSerialize(t, mustParse(t, []byte(out)))); again != out {
		t.Errorf("not stable:\n%s", again)
	}
	for bad, msg := range map[string]string{
		`"anchor:q" = { a = 1 }`: "which is not there",
		`"layer:p" = { a = 1 }`:  "which is not there",
		`"part:p/q" = { a = 1 }`: "which is not there",
		`doc = { a = [1, 2] }`:   "a value is a text, a number, true or false",
		`doc = { a = nan }`:      "not a number that fits",
		`doc = { "a b" = 1 }`:    "invalid data name",
		`doc = { a = "x\ny" }`:   "line break",
	} {
		if _, err := Parse([]byte(head + "[data]\n" + bad + "\n")); err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

// TestPartAnchors: a part's anchors come before its grid, also outside it, and
// a place that makes no sense is refused.
func TestPartAnchors(t *testing.T) {
	const head = "pixopher = 1\nsize = [4, 4]\n[parts.p]\n"
	const grid = "grid = \"\"\"\n.\n\"\"\"\n"
	out := string(mustSerialize(t, mustParse(t, []byte(head+grid+"anchors = { foot = [0, 3], a = [-2, 0] }\n"))))
	if want := "[parts.p]\nanchors = { a = [-2, 0], foot = [0, 3] }\ngrid = "; !strings.Contains(out, want) {
		t.Errorf("no %q in\n%s", want, out)
	}
	for _, bad := range []string{"{ foot = [0] }", "{ foot = [0, 1025] }", "{ none = [0, 0] }"} {
		if _, err := Parse([]byte(head + grid + "anchors = " + bad + "\n")); err == nil {
			t.Errorf("anchors = %s parsed", bad)
		}
	}
}

// TestPartFrom: where a copied part is from comes first, and is never a path.
func TestPartFrom(t *testing.T) {
	const head = "pixopher = 1\nsize = [4, 4]\n[parts.p]\n"
	const grid = "grid = \"\"\"\n.\n\"\"\"\n"
	out := string(mustSerialize(t, mustParse(t, []byte(head+grid+"anchors = { a = [0, 0] }\nfrom = \"my house.pxo:door\"\n"))))
	if want := "[parts.p]\nfrom = \"my house.pxo:door\"\nanchors = "; !strings.Contains(out, want) {
		t.Errorf("no %q in\n%s", want, out)
	}
	for _, bad := range []string{"door", "house.pxo", "house.pxo:", "house:door", ".pxo:door", "a/house.pxo:door", `a\\house.pxo:door`, "house.pxo:two doors", `a\nb.pxo:door`} {
		if _, err := Parse([]byte(head + grid + "from = \"" + bad + "\"\n")); err == nil || !strings.Contains(err.Error(), "is not a file name and a part") {
			t.Errorf("from = %q: %v", bad, err)
		}
	}
}
