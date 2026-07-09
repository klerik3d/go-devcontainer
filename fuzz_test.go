package devcontainer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func FuzzParse(f *testing.F) {
	entries, err := os.ReadDir("testdata")
	if err != nil {
		f.Fatal(err)
	}
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join("testdata", entry.Name()))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"appPort": "x:1", "mounts": ["a=b"], "hostRequirements": {"gpu": true}}`))

	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Parse(data)
		if err != nil {
			return
		}
		out, err := json.Marshal(d)
		if err != nil {
			t.Fatalf("parsed but failed to marshal: %v\ninput: %q", err, data)
		}
		if _, err := Parse(out); err != nil {
			t.Fatalf("marshaled output does not re-parse: %v\noutput: %q", err, out)
		}
	})
}
