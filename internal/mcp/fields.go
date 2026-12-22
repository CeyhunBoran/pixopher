package mcp

import (
	"bytes"
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// The fields of a tool come from the specs of the commands it runs: one
// field per argument, named after it with _ for -.

func fieldName(arg string) string { return strings.ReplaceAll(arg, "-", "_") }

func fieldNames(specs []ops.ArgSpec) []string {
	names := make([]string, len(specs))
	for i, a := range specs {
		names[i] = fieldName(a.Name)
	}
	return names
}

// fieldsOf are the arguments in specs without those named in skip.
func fieldsOf(specs []ops.ArgSpec, skip ...string) []ops.ArgSpec {
	var out []ops.ArgSpec
	for _, a := range specs {
		if !slices.Contains(skip, a.Name) {
			out = append(out, a)
		}
	}
	return out
}

// withHelp replaces the help of the arguments named in help, where the one
// for the command line doesn't fit.
func withHelp(specs []ops.ArgSpec, help map[string]string) []ops.ArgSpec {
	out := slices.Clone(specs)
	for i, a := range out {
		if h, ok := help[a.Name]; ok {
			out[i].Help = h
		}
	}
	return out
}

// schema is the JSON Schema of a tool's input.
type schema struct {
	Type       string     `json:"type"`
	Properties properties `json:"properties"`
	Required   []string   `json:"required,omitempty"`
	Additional bool       `json:"additionalProperties"`
}

// properties keeps its order in JSON, so the file comes first.
type properties []property

type property struct {
	name        string
	Type        string   `json:"type"`
	Description string   `json:"description,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Default     any      `json:"default,omitempty"`
}

func (ps properties) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, p := range ps {
		if i > 0 {
			b.WriteByte(',')
		}
		name, err := json.Marshal(p.name)
		if err != nil {
			return nil, err
		}
		body, err := json.Marshal(p)
		if err != nil {
			return nil, err
		}
		b.Write(name)
		b.WriteByte(':')
		b.Write(body)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

var flagText = regexp.MustCompile(`--([a-z][a-z-]*)`)

// flagsToFields puts the field's name where text names the flag of an
// argument in specs: all_frames for --all-frames. A flag that is in given,
// the text of the call, is the caller's own and stays.
func flagsToFields(text string, specs []ops.ArgSpec, given string) string {
	return flagText.ReplaceAllStringFunc(text, func(f string) string {
		if slices.ContainsFunc(specs, func(a ops.ArgSpec) bool { return a.Name == f[2:] }) && !strings.Contains(given, f) {
			return fieldName(f[2:])
		}
		return f
	})
}

func newSchema(specs []ops.ArgSpec) schema {
	s := schema{Type: "object", Properties: properties{}}
	for _, a := range specs {
		p := property{name: fieldName(a.Name), Type: "string", Description: flagsToFields(a.Help, specs, "")}
		switch a.Kind {
		case ops.KindInt:
			p.Type = "integer"
			if n, err := strconv.Atoi(a.Default); err == nil {
				p.Default = n
			}
		case ops.KindBool:
			p.Type = "boolean"
		case ops.KindEnum:
			p.Enum = a.Enum
		case ops.KindRect:
			p.Description += "; as x,y,w,h or %name"
		}
		if p.Type == "string" && a.Default != "" {
			p.Default = a.Default
		}
		if a.Required {
			s.Required = append(s.Required, p.name)
		}
		s.Properties = append(s.Properties, p)
	}
	return s
}

// input is what a call gave, by argument name, in the text form that the
// command line takes.
type input map[string]string

// readInput reads the arguments of a call. An optional field that is null or
// "" counts as not given, because some clients fill in every field.
func readInput(raw json.RawMessage, specs []ops.ArgSpec) (input, error) {
	in := input{}
	if len(bytes.TrimSpace(raw)) == 0 {
		return in, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var vals map[string]any
	if err := dec.Decode(&vals); err != nil {
		return nil, errs.New(errs.Usage, "the arguments are not a JSON object")
	}
	names := fieldNames(specs)
	for _, name := range sortedKeys(vals) {
		i := slices.Index(names, name)
		if i < 0 {
			return nil, errs.New(errs.Usage, "unknown field %q", name).WithHint("the fields are %s", strings.Join(names, ", "))
		}
		text, ok := fieldText(vals[name])
		if !ok {
			return nil, errs.New(errs.Usage, "%s has a value of the wrong type", name).
				WithHint("its type is %s", newSchema(specs[i : i+1]).Properties[0].Type).WithArg(specs[i].Name)
		}
		if text != "" || specs[i].Required && vals[name] != nil {
			in[specs[i].Name] = text
		}
	}
	return in, nil
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// fieldText is a JSON value as the command line would have it. A list is
// joined with commas, so [2,2,12,8] works for a rect.
func fieldText(v any) (string, bool) {
	switch v := v.(type) {
	case nil:
		return "", true
	case string:
		return v, true
	case bool:
		return strconv.FormatBool(v), true
	case json.Number:
		// 8.0 is the integer 8 in JSON.
		if f, err := v.Float64(); err == nil && f == math.Trunc(f) && math.Abs(f) < 1<<53 {
			return strconv.FormatInt(int64(f), 10), true
		}
		return v.String(), true
	case []any:
		parts := make([]string, len(v))
		for i, x := range v {
			if _, nested := x.([]any); nested || x == nil {
				return "", false
			}
			t, ok := fieldText(x)
			if !ok {
				return "", false
			}
			parts[i] = t
		}
		return strings.Join(parts, ","), true
	}
	return "", false
}

// args parses what in has for specs, with the checks and the errors of the
// command line.
func (in input) args(specs []ops.ArgSpec) (ops.Args, error) {
	var pos []string
	flags := map[string]string{}
	for _, a := range specs {
		text, ok := in[a.Name]
		switch {
		case !ok:
		case a.Flag:
			flags[a.Name] = text
		default:
			pos = append(pos, text)
		}
	}
	return ops.Build(specs, pos, flags)
}
