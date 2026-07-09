package devcontainer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/tailscale/hujson"
)

// TestRoundTrip verifies losslessness: for every fixture, parsing and
// re-marshaling yields a document semantically identical to the input
// (same properties, same values, original polymorphic forms kept).
func TestRoundTrip(t *testing.T) {
	entries, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		t.Run(entry.Name(), func(t *testing.T) {
			input, err := os.ReadFile(filepath.Join("testdata", entry.Name()))
			if err != nil {
				t.Fatal(err)
			}
			d, err := Parse(input)
			if err != nil {
				t.Fatal(err)
			}
			output, err := json.Marshal(d)
			if err != nil {
				t.Fatal(err)
			}

			std, err := hujson.Standardize(input)
			if err != nil {
				t.Fatal(err)
			}
			var want, got any
			if err := json.Unmarshal(std, &want); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(output, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(want, got) {
				t.Errorf("round trip mismatch:\n input: %s\noutput: %s", std, output)
			}
		})
	}
}
