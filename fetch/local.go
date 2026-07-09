package fetch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	devcontainer "github.com/klerik3d/go-devcontainer"
)

func (c *Client) fetchLocal(ref devcontainer.FeatureRef) (*Fetched, error) {
	dir := filepath.Join(c.BaseDir, filepath.FromSlash(ref.Raw))
	if c.BaseDir != "" {
		// The spec requires local features to live alongside the
		// configuration; refuse references escaping the base directory.
		base, err := filepath.Abs(c.BaseDir)
		if err != nil {
			return nil, err
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		if abs != base && !strings.HasPrefix(abs, base+string(filepath.Separator)) {
			return nil, fmt.Errorf("fetch: %s: local feature escapes the configuration directory", ref.Raw)
		}
	}

	data, err := os.ReadFile(filepath.Join(dir, "devcontainer-feature.json"))
	if err != nil {
		return nil, fmt.Errorf("fetch: %s: %w", ref.Raw, err)
	}
	feature, err := devcontainer.ParseFeature(data)
	if err != nil {
		return nil, fmt.Errorf("fetch: %s: %w", ref.Raw, err)
	}
	return &Fetched{
		Ref:      ref,
		Manifest: feature,
		Version:  feature.Version,
	}, nil
}
