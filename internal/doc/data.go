package doc

import (
	"fmt"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Doc.Data holds free values that pixopher only passes on, for the program
// that uses an export: a light's radius on an anchor, the name of an
// animation on a part. It is keyed by what the values are on (see DataOn),
// then by the value's own name. A value is a string, a bool, an int64 or a
// float64 that isn't whole, so that each has one form.

// What data can be on besides the document itself.
const (
	DataDoc    = "doc"
	DataPart   = "part"
	DataRegion = "region"
	DataAnchor = "anchor"
)

// Limits of data.
const (
	MaxDataText = 1000
	MaxDataInt  = 1<<53 - 1 // the largest whole number that every JSON reader keeps
)

// DataOn is the key in Doc.Data of a named thing: "anchor:flame".
func DataOn(kind, name string) string { return kind + ":" + name }

// DataOnPartAnchor is the key in Doc.Data of an anchor of a part:
// "part:lamp/flame".
func DataOnPartAnchor(part, anchor string) string { return DataOn(DataPart, part+"/"+anchor) }

// HasDataTarget reports whether d has what the key on stands for.
func (d *Doc) HasDataTarget(on string) bool {
	if on == DataDoc {
		return true
	}
	kind, name, _ := strings.Cut(on, ":")
	ok := false
	switch kind {
	case DataPart:
		part, anchor, of := strings.Cut(name, "/")
		p, has := d.Parts[part]
		if ok = has; of {
			_, ok = p.Anchors[anchor]
		}
	case DataRegion:
		_, ok = d.Regions[name]
	case DataAnchor:
		_, ok = d.Anchors[name]
	}
	return ok
}

// ValidDataKey reports whether s can name a value: an ASCII identifier of at
// most MaxNameLen characters. Unlike other names it may be one of the words of
// the color syntax, such as name.
func ValidDataKey(s string) bool { return ValidName(s) || reservedWords[s] }

// DataValue returns v in the one form it is stored in, or an error that says
// what is wrong with it.
func DataValue(v any) (any, error) {
	switch v := v.(type) {
	case bool:
		return v, nil
	case string:
		switch {
		case !utf8.ValidString(v):
			return nil, fmt.Errorf("the text is not UTF-8")
		case utf8.RuneCountInString(v) > MaxDataText:
			return nil, fmt.Errorf("the text is longer than %d characters", MaxDataText)
		case strings.ContainsFunc(v, unicode.IsControl):
			return nil, fmt.Errorf("the text holds a line break or another control character")
		}
		return v, nil
	case int64:
		if v > MaxDataInt || v < -MaxDataInt {
			return nil, fmt.Errorf("%d is too large: a program that reads the JSON may round it", v)
		}
		return v, nil
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > MaxDataInt {
			return nil, fmt.Errorf("%v is not a number that fits", v)
		}
		if v == math.Trunc(v) {
			return int64(v), nil
		}
		return v, nil
	}
	return nil, fmt.Errorf("a value is a text, a number, true or false")
}

func (d *Doc) validateData() error {
	for _, on := range SortedKeys(d.Data) {
		if !d.HasDataTarget(on) {
			return invalid("data is on %q, which is not there", on).
				WithHint("data goes on doc, or on a part:, region: or anchor: of the document")
		}
		if len(d.Data[on]) == 0 {
			return invalid("data on %q is empty", on)
		}
		for _, k := range SortedKeys(d.Data[on]) {
			if !ValidDataKey(k) {
				return nameErr("data", k)
			}
			if v, err := DataValue(d.Data[on][k]); err != nil {
				return invalid("data %q on %q: %s", k, on, err)
			} else if v != d.Data[on][k] {
				return invalid("data %q on %q is not in its stored form", k, on)
			}
		}
	}
	return nil
}
