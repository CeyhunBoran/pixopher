package ops

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// Data is free values on the document, a part, a region or an anchor, which
// a packed atlas passes on (docs/drawing.md#data-for-the-game-done).

func init() {
	for _, op := range []Op{dataSetOp{}, dataRmOp{}, dataListOp{}} {
		Default.Register(op)
	}
}

const dataOnHelp = "what it is on: doc, part:<name>, region:<name>, anchor:<name>, or part:<name>/<anchor> for an anchor of a part"

// dataArg resolves the argument on to a key of Doc.Data.
func dataArg(d *doc.Doc, on string) (string, error) {
	if on == doc.DataDoc {
		return on, nil
	}
	kind, name, _ := strings.Cut(on, ":")
	switch kind {
	case doc.DataPart:
		part, anchor, of := strings.Cut(name, "/")
		p, err := partArg(d, "on", part)
		if err != nil {
			return "", err
		}
		if _, ok := p.Anchors[anchor]; of && !ok {
			return "", unknownPartAnchor(p, part, anchor, "on")
		}
	case doc.DataRegion:
		if _, ok := d.Regions[name]; !ok {
			return "", unknownMarker(errs.UnknownRegion, "region", name, doc.SortedKeys(d.Regions), "on")
		}
	case doc.DataAnchor:
		if _, ok := d.Anchors[name]; !ok {
			return "", unknownMarker(errs.UnknownAnchor, "anchor", name, doc.SortedKeys(d.Anchors), "on")
		}
	default:
		return "", errs.New(errs.Usage, "data can't be on %q", on).
			WithHint("write doc, part:<name>, region:<name>, anchor:<name> or part:<name>/<anchor>").WithArg("on")
	}
	return on, nil
}

// jsonNumber is a number as JSON writes it, so that what looks like one to a
// person but not to JSON (007, .5, 1_000) stays text.
var jsonNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

// dataPair reads key=value. true, false and JSON numbers are what they look
// like; a value in double quotes is text, as in JSON; anything else is text.
func dataPair(s string) (string, any, error) {
	bad := func(format string, a ...any) *errs.Error { return errs.New(errs.Usage, format, a...).WithArg("value") }
	key, text, ok := strings.Cut(s, "=")
	if !ok {
		return "", nil, bad("%q is not a key=value pair", s).WithHint("for example: radius=24")
	}
	if !doc.ValidDataKey(key) {
		return "", nil, bad("invalid key %q", key).
			WithHint("keys are letters, digits and _, start with a letter or _, and are at most %d characters", doc.MaxNameLen)
	}
	var v any = text
	switch {
	case text == "true", text == "false":
		v = text == "true"
	case strings.HasPrefix(text, `"`):
		var q string
		if err := json.Unmarshal([]byte(text), &q); err != nil {
			return "", nil, bad("%s starts with a quote but is not a text in JSON form", text).
				WithHint(`for example: '%s="24"'`, key)
		}
		v = q
	case strings.HasPrefix(text, "["), strings.HasPrefix(text, "{"):
		// Kept free, in case lists are wanted one day.
		return "", nil, bad("a value can't be a list or an object").
			WithHint("use several keys, or quote it to store it as text: '%s=%s'", key, strconv.Quote(text))
	case jsonNumber.MatchString(text):
		if n, err := strconv.ParseInt(text, 10, 64); err == nil {
			v = n
		} else if f, err := strconv.ParseFloat(text, 64); err == nil {
			v = f
		} else {
			return "", nil, bad("the number %s doesn't fit", text).WithHint("quote it to store it as text: '%s=\"%s\"'", key, text)
		}
	}
	v, err := doc.DataValue(v)
	if err != nil {
		return "", nil, bad("%s: %s", key, err)
	}
	return key, v, nil
}

type dataSetOp struct{}

func (dataSetOp) Spec() Spec {
	return Spec{
		Name: "data set", Group: "markers", Mutates: true,
		Summary: "Keep values for the program that uses the art, such as a light's radius; a packed atlas passes them on",
		Args: []ArgSpec{
			{Name: "on", Kind: KindString, Required: true, Help: dataOnHelp},
			{Name: "value", Kind: KindString, Required: true, Repeat: true,
				Help: `key=value; a number, true and false are kept as such, and '"24"' in double quotes is text`},
		},
		Examples: []string{"data set anchor:flame radius=24 anim=flicker", "data set part:lamp solid=true", "data set part:lamp/flame radius=24", "data set doc 'title=\"Old mill\"'"},
	}
}

func (dataSetOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	on, err := dataArg(d, args.String("on"))
	if err != nil {
		return err
	}
	pairs, _ := args["value"].([]string)
	seen := map[string]bool{}
	for _, p := range pairs {
		k, v, err := dataPair(p)
		if err != nil {
			return err
		}
		if seen[k] {
			return errs.New(errs.Usage, "%q is given twice", k).WithArg("value")
		}
		seen[k] = true
		if d.Data[on] == nil {
			d.Data[on] = map[string]any{}
		}
		d.Data[on][k] = v
	}
	return nil
}

type dataRmOp struct{}

func (dataRmOp) Spec() Spec {
	return Spec{
		Name: "data rm", Group: "markers", Mutates: true,
		Summary: "Remove values, or all that something has",
		Args: []ArgSpec{
			{Name: "on", Kind: KindString, Required: true, Help: dataOnHelp},
			{Name: "key", Kind: KindString, Repeat: true, Help: "the keys to remove (default: all of them)"},
		},
		Examples: []string{"data rm anchor:flame anim", "data rm part:lamp"},
	}
}

func (dataRmOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	on, err := dataArg(d, args.String("on"))
	if err != nil {
		return err
	}
	has := doc.SortedKeys(d.Data[on])
	if len(has) == 0 {
		return errs.New(errs.Usage, "%s has no data", on).WithHint("data list shows what has").WithArg("on")
	}
	keys, _ := args["key"].([]string)
	for _, k := range keys {
		if !slices.Contains(has, k) {
			e := errs.New(errs.Usage, "%s has no value %q", on, k).WithArg("key")
			if best := color.Closest(k, has); best != "" {
				return e.WithHint("did you mean %q?", best)
			}
			return e.WithHint("it has %s", strings.Join(has, ", "))
		}
	}
	for _, k := range keys {
		delete(d.Data[on], k)
	}
	if len(keys) == 0 || len(d.Data[on]) == 0 {
		delete(d.Data, on)
	}
	return nil
}

type dataListOp struct{}

func (dataListOp) Spec() Spec {
	return Spec{
		Name: "data list", Group: "markers",
		Summary:  "List the values kept for the program that uses the art",
		Examples: []string{"data list", "data list --json"},
	}
}

// DataListReport is the result of data list. Its JSON form is the --json
// output of `pxo data list` (docs/cli.md#parts-regions-anchors-done).
type DataListReport struct {
	Data []DataInfo `json:"data"` // sorted by on
}

// DataInfo is the values on one thing.
type DataInfo struct {
	On     string         `json:"on"`
	Values map[string]any `json:"values"`
}

func (dataListOp) Observe(d *doc.Doc, _ Args) (Report, error) {
	r := DataListReport{Data: []DataInfo{}}
	for _, on := range doc.SortedKeys(d.Data) {
		r.Data = append(r.Data, DataInfo{On: on, Values: d.Data[on]})
	}
	return &r, nil
}

// Text is the human form: one line for each thing that has data, with its
// values in JSON.
//
//	anchor:flame  anim="flicker" radius=24
func (r *DataListReport) Text() string {
	if len(r.Data) == 0 {
		return "no data\n"
	}
	width := 0
	for _, i := range r.Data {
		width = max(width, len(i.On))
	}
	var b strings.Builder
	for _, i := range r.Data {
		fmt.Fprintf(&b, "%-*s ", width, i.On)
		for _, k := range doc.SortedKeys(i.Values) {
			fmt.Fprintf(&b, " %s=%s", k, DataJSON(i.Values[k]))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// DataJSON is a value of Doc.Data in JSON.
func DataJSON(v any) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(errors.Join(errors.New("a data value is a text, a number or a bool"), err))
	}
	return strings.TrimSpace(b.String())
}
