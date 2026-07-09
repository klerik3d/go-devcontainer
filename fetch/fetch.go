// Package fetch downloads Dev Container features from OCI registries,
// HTTPS tarballs, and local paths, and resolves a configuration's feature
// dependency closure into installation order.
//
// It fetches and verifies artifacts but does not install them: running a
// feature's install.sh inside a container is the consuming tool's job.
package fetch

import (
	"context"
	"fmt"
	"net/http"

	devcontainer "github.com/klerik3d/go-devcontainer"
)

// Client fetches features. The zero value is usable: http.DefaultClient,
// anonymous registry access, and local references resolved against the
// current directory.
type Client struct {
	// HTTP is the client used for all requests; nil means http.DefaultClient.
	HTTP *http.Client
	// Credentials optionally supplies a username and password for a
	// registry host; anonymous token auth is used otherwise.
	Credentials func(registry string) (user, password string, ok bool)
	// BaseDir anchors local ("./...") feature references; typically the
	// directory containing devcontainer.json.
	BaseDir string
}

// Fetched is one downloaded feature.
type Fetched struct {
	Ref      devcontainer.FeatureRef
	Manifest *devcontainer.Feature
	// Resolved is the digest-pinned reference ("registry/path@sha256:..."),
	// empty for tarball and local features. Version is the exact version
	// from the feature manifest. Integrity is the sha256-prefixed digest of
	// the fetched artifact, suitable for a lockfile entry; empty for local
	// features.
	Resolved  string
	Version   string
	Integrity string
	// Tar is the feature archive (containing devcontainer-feature.json and
	// install.sh): a tar for OCI features, the raw download (usually a
	// gzipped tar) for tarball features, nil for local features.
	Tar []byte
}

// LockfileEntry converts the fetched feature into its lockfile pin.
func (f *Fetched) LockfileEntry() devcontainer.LockfileEntry {
	return devcontainer.LockfileEntry{
		Version:   f.Version,
		Resolved:  f.Resolved,
		Integrity: f.Integrity,
	}
}

// Fetch downloads a single feature.
func (c *Client) Fetch(ctx context.Context, ref devcontainer.FeatureRef) (*Fetched, error) {
	switch ref.Kind {
	case devcontainer.RefOCI:
		return c.fetchOCI(ctx, ref)
	case devcontainer.RefTarball:
		return c.fetchTarball(ctx, ref)
	case devcontainer.RefLocal:
		return c.fetchLocal(ref)
	default:
		return nil, fmt.Errorf("fetch: %q is a legacy feature identifier, which the spec no longer supports", ref.Raw)
	}
}

// Verify checks a fetched feature against its lockfile pin.
func Verify(f *Fetched, entry devcontainer.LockfileEntry) error {
	if entry.Integrity != "" && f.Integrity != entry.Integrity {
		return fmt.Errorf("fetch: %s: integrity mismatch: lockfile has %s, fetched %s", f.Ref.Raw, entry.Integrity, f.Integrity)
	}
	if entry.Version != "" && f.Version != "" && f.Version != entry.Version {
		return fmt.Errorf("fetch: %s: version mismatch: lockfile has %s, fetched %s", f.Ref.Raw, entry.Version, f.Version)
	}
	return nil
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}
