package devcontainer

import (
	"fmt"
	"os"

	"github.com/tailscale/hujson"
)

// standardize converts JSONC (comments, trailing commas) to standard JSON.
func standardize(data []byte) ([]byte, error) {
	std, err := hujson.Standardize(data)
	if err != nil {
		return nil, fmt.Errorf("devcontainer: invalid JSONC: %w", err)
	}
	return std, nil
}

// Parse decodes a devcontainer.json document. Comments and trailing commas
// (JSONC), which the spec permits, are accepted.
func Parse(data []byte) (*DevContainer, error) {
	std, err := standardize(data)
	if err != nil {
		return nil, err
	}
	var d DevContainer
	if err := d.UnmarshalJSON(std); err != nil {
		return nil, fmt.Errorf("devcontainer: %w", err)
	}
	return &d, nil
}

// ParseFile reads and decodes a devcontainer.json file.
func ParseFile(path string) (*DevContainer, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}
