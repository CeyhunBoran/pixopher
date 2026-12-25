package pxofile

import (
	"reflect"

	"github.com/BurntSushi/toml"
)

// unknownKeys returns the keys that a rawFile has no field for, in the order of
// the file. The TOML library matches a field's name in any case, so that `Cels`
// would fill the same field as `cels`, and which of the two stays is random.
func unknownKeys(keys []toml.Key) []string {
	fields := map[reflect.Type]map[string]reflect.Type{}
	var out []string
	for _, k := range keys {
		t := reflect.TypeFor[rawFile]()
		for _, part := range k {
			for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
				t = t.Elem()
			}
			if t.Kind() == reflect.Map {
				t = t.Elem() // the name is the user's
				continue
			}
			if t.Kind() != reflect.Struct {
				break // free-form, checked where it is read
			}
			if fields[t] == nil {
				fields[t] = map[string]reflect.Type{}
				for _, f := range reflect.VisibleFields(t) {
					if tag := f.Tag.Get("toml"); tag != "" {
						fields[t][tag] = f.Type
					}
				}
			}
			next, ok := fields[t][part]
			if !ok {
				out = append(out, k.String())
				break
			}
			t = next
		}
	}
	return out
}
