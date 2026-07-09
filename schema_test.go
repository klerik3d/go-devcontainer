package devcontainer

import (
	"encoding/json"
	"os"
	"testing"
)

// schemaProperties extracts every top-level configuration property name
// from the vendored schema. It records the keys of each "properties"
// object without descending into the property sub-schemas, so nested
// options (build.args, features' legacy entries, ...) are not collected.
func schemaProperties(t *testing.T, file string, skipDefinitions map[string]bool) map[string]bool {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var root any
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}

	props := make(map[string]bool)
	var walk func(node any)
	walk = func(node any) {
		switch v := node.(type) {
		case map[string]any:
			for key, value := range v {
				switch key {
				case "properties":
					if m, ok := value.(map[string]any); ok {
						for name := range m {
							props[name] = true
						}
					}
				case "definitions":
					if m, ok := value.(map[string]any); ok {
						for name, def := range m {
							if !skipDefinitions[name] {
								walk(def)
							}
						}
					}
				default:
					walk(value)
				}
			}
		case []any:
			for _, item := range v {
				walk(item)
			}
		}
	}
	walk(root)
	return props
}

// TestRegistryCoversSchema is the spec-drift tripwire: when the vendored
// schema is updated and brings new properties, this test fails until each
// one is added to the support registry (and, normally, the struct).
func TestRegistryCoversSchema(t *testing.T) {
	// Mount and buildOptions describe nested values referenced from inside
	// top-level properties, not top-level properties themselves.
	props := schemaProperties(t, "schema/devContainer.base.schema.json",
		map[string]bool{"Mount": true, "buildOptions": true})
	if len(props) == 0 {
		t.Fatal("no properties extracted from schema")
	}
	for name := range props {
		if _, ok := registry[name]; !ok {
			t.Errorf("schema property %q is missing from the support registry", name)
		}
	}
	for name := range registry {
		if !props[name] {
			t.Errorf("registry entry %q is not in the schema (stale?)", name)
		}
	}
}

// TestStructCoversRegistry ensures every registered property has a typed
// struct field, so nothing registered can end up in Extra.
func TestStructCoversRegistry(t *testing.T) {
	fields := knownJSONFields[DevContainer]()
	for name := range registry {
		if !fields[name] {
			t.Errorf("registry entry %q has no DevContainer struct field", name)
		}
	}
}

// TestFeatureCoversSchema is the drift tripwire for the feature manifest
// schema: every top-level property must be a Feature struct field.
func TestFeatureCoversSchema(t *testing.T) {
	props := schemaProperties(t, "schema/devContainerFeature.schema.json",
		map[string]bool{"Mount": true})
	// The options sub-schema nests its variants in definitions-free oneOf
	// branches; drop the option descriptor keys collected from them.
	for _, nested := range []string{"default", "description", "type", "enum", "proposals"} {
		delete(props, nested)
	}
	if len(props) == 0 {
		t.Fatal("no properties extracted from feature schema")
	}
	fields := knownJSONFields[Feature]()
	for name := range props {
		if !fields[name] {
			t.Errorf("feature schema property %q has no Feature struct field", name)
		}
	}
}
