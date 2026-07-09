package devcontainer

import (
	"encoding/json"
	"reflect"
	"strings"
)

// knownJSONFields returns the set of JSON property names declared by T's
// struct tags. Fields tagged "-" and unexported fields are excluded.
func knownJSONFields[T any]() map[string]bool {
	t := reflect.TypeOf((*T)(nil)).Elem()
	known := make(map[string]bool, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" { // unexported
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		switch name {
		case "-":
			continue
		case "":
			name = f.Name
		}
		known[name] = true
	}
	return known
}

// marshalWithExtra marshals v and merges extra properties into the result.
// Properties produced by v win over same-named entries in extra.
func marshalWithExtra(v any, extra map[string]json.RawMessage) ([]byte, error) {
	base, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if len(extra) == 0 {
		return base, nil
	}
	var merged map[string]json.RawMessage
	if err := json.Unmarshal(base, &merged); err != nil {
		return nil, err
	}
	for name, raw := range extra {
		if _, ok := merged[name]; !ok {
			merged[name] = raw
		}
	}
	return json.Marshal(merged)
}
