package fetch

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"

	devcontainer "github.com/klerik3d/go-devcontainer"
)

func (c *Client) fetchTarball(ctx context.Context, ref devcontainer.FeatureRef) (*Fetched, error) {
	body, err := c.get(ctx, "", ref.Raw, "")
	if err != nil {
		return nil, fmt.Errorf("fetch: %s: %w", ref.Raw, err)
	}

	var archive io.Reader = bytes.NewReader(body)
	if len(body) >= 2 && body[0] == 0x1f && body[1] == 0x8b {
		gz, err := gzip.NewReader(archive)
		if err != nil {
			return nil, fmt.Errorf("fetch: %s: %w", ref.Raw, err)
		}
		defer gz.Close()
		archive = gz
	}
	feature, err := featureFromTar(archive)
	if err != nil {
		return nil, fmt.Errorf("fetch: %s: %w", ref.Raw, err)
	}

	return &Fetched{
		Ref:       ref,
		Manifest:  feature,
		Version:   feature.Version,
		Integrity: "sha256:" + digestOf(body),
		Tar:       body,
	}, nil
}
