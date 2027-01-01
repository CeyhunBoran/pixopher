package ops

import (
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// TestSourceWarnings: what another document's colors became is said once in a
// step, and so is what a copy loses.
func TestSourceWarnings(t *testing.T) {
	const ink = "colors of house.pxo that have the same name or ramp step here, but look different: ink #101018 -> ink #1a1c2c"
	const wood = "colors of house.pxo without a match here became the closest: wood_dark #5a3a22 -> ink #1a1c2c, wood #8a5a34 -> liquid_dark #b13e53, wood_light #b8824e -> liquid #ef7d57; --add-colors adds them instead"
	for _, tt := range []struct {
		fixture string
		lines   []string
		want    []string
	}{
		{"potion", []string{"stamp house.pxo:door 1,1", "stamp house.pxo:door 8,8"}, []string{ink, wood}},
		{"potion", []string{"stamp house.pxo:door 1,1 --add-colors"}, []string{ink}},
		{"potion", []string{"part sync house.pxo"}, []string{"no part here is from house.pxo, so nothing changed; part list says where parts are from"}},
		{"data", []string{"part import house.pxo:lamp --name bubble --replace"}, []string{ink,
			"colors of house.pxo without a match here became the closest: glow #ff00aa80 -> liquid_dark #b13e53; --add-colors adds them instead",
			`part "bubble" lost what it doesn't have in house.pxo: anchor foot, anchor top, id on part:bubble, solid on part:bubble, step on part:bubble/foot`}},
		{"copies", []string{"part sync house.pxo --add-colors"}, []string{ink,
			`part "lamp" lost what it doesn't have in house.pxo: anchor hook, mine on part:lamp, own on part:lamp/light`,
			"parts that are no longer in house.pxo and stay as they are: roof"}},
		{"potion", []string{"palette sync house.pxo"}, []string{"6 colors of house.pxo without a match here: pane_dark, white, wood_dark, wood, wood_light, glow"}},
		{"blank", []string{"palette sync house.pxo"}, []string{"no color here has the name or ramp step of one in house.pxo, so nothing changed"}},
	} {
		ctx := NewCtx(fixture(t, tt.fixture), 0, 0)
		for _, line := range tt.lines {
			c, err := call(t, line)
			if err == nil {
				err = Run(ctx, c)
			}
			if err != nil {
				t.Fatalf("%s: %v", line, err)
			}
		}
		if got := ctx.Warnings(); !slices.Equal(got, tt.want) {
			t.Errorf("%s: %s\nwarns\n  %s\nwant\n  %s", tt.fixture, tt.lines, strings.Join(got, "\n  "), strings.Join(tt.want, "\n  "))
		}
	}
}

// TestSourcePayload: a call carries only what it needs of the other document,
// and a line parsed again takes it back in (as a server does).
func TestSourcePayload(t *testing.T) {
	c, err := call(t, "stamp house.pxo:lamp 1,1")
	if err != nil {
		t.Fatal(err)
	}
	data := Payload(c)
	if s := string(data); !strings.Contains(s, "[parts.lamp]") || strings.Contains(s, "parts.door") || strings.Contains(s, "part:door") {
		t.Errorf("the payload is\n%s", s)
	}
	spec := c.Op.Spec()
	args, err := Parse(spec.Args, strings.Fields(c.Line)[1:])
	if err != nil {
		t.Fatal(err)
	}
	again := Call{Op: c.Op, Args: args, Line: c.Line}
	if err := Run(NewCtx(fixture(t, "potion"), 0, 0), again); err == nil || !strings.Contains(err.Error(), "was not read") {
		t.Errorf("without the payload: %v", err)
	}
	SetPayload(again, data)
	var docs [2]*doc.Doc
	for i, c := range []Call{c, again} {
		docs[i] = fixture(t, "potion")
		if err := Run(NewCtx(docs[i], 0, 0), c); err != nil {
			t.Fatal(err)
		}
	}
	if a, b := serialize(t, docs[0]), serialize(t, docs[1]); string(a) != string(b) {
		t.Errorf("one draws\n%s\nand the other\n%s", a, b)
	}
}
