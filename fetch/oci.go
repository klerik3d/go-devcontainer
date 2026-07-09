package fetch

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	devcontainer "github.com/klerik3d/go-devcontainer"
)

// Media types used by feature artifacts in OCI registries.
const (
	ociManifestType  = "application/vnd.oci.image.manifest.v1+json"
	featureLayerType = "application/vnd.devcontainers.layer.v1+tar"
	// metadataAnnotation carries the devcontainer-feature.json document
	// inside the OCI manifest, letting clients skip the blob download.
	metadataAnnotation = "dev.containers.metadata"
)

// maxBlobSize caps feature downloads; feature archives are small scripts,
// so anything beyond this is a broken or hostile artifact.
const maxBlobSize = 128 << 20

type ociManifest struct {
	Layers []struct {
		MediaType string `json:"mediaType"`
		Digest    string `json:"digest"`
		Size      int64  `json:"size"`
	} `json:"layers"`
	Annotations map[string]string `json:"annotations"`
}

func (c *Client) fetchOCI(ctx context.Context, ref devcontainer.FeatureRef) (*Fetched, error) {
	reference := ref.Digest
	if reference == "" {
		reference = ref.Version
	}
	if reference == "" {
		// Feature publishers tag every release as latest plus each semver
		// prefix, so version strings are usable as tags directly.
		reference = "latest"
	}

	manifestBody, err := c.get(ctx, ref.Registry,
		fmt.Sprintf("https://%s/v2/%s/manifests/%s", ref.Registry, ref.Path, reference),
		ociManifestType)
	if err != nil {
		return nil, fmt.Errorf("fetch: %s: manifest: %w", ref.Raw, err)
	}
	manifestDigest := "sha256:" + digestOf(manifestBody)
	if ref.Digest != "" && manifestDigest != ref.Digest {
		return nil, fmt.Errorf("fetch: %s: manifest digest is %s, reference pins %s", ref.Raw, manifestDigest, ref.Digest)
	}

	var manifest ociManifest
	if err := json.Unmarshal(manifestBody, &manifest); err != nil {
		return nil, fmt.Errorf("fetch: %s: manifest: %w", ref.Raw, err)
	}

	layer := -1
	for i, l := range manifest.Layers {
		if l.MediaType == featureLayerType {
			layer = i
			break
		}
	}
	if layer == -1 {
		if len(manifest.Layers) == 0 {
			return nil, fmt.Errorf("fetch: %s: manifest has no layers", ref.Raw)
		}
		layer = 0
	}

	blob, err := c.get(ctx, ref.Registry,
		fmt.Sprintf("https://%s/v2/%s/blobs/%s", ref.Registry, ref.Path, manifest.Layers[layer].Digest),
		"")
	if err != nil {
		return nil, fmt.Errorf("fetch: %s: layer: %w", ref.Raw, err)
	}
	if got := "sha256:" + digestOf(blob); got != manifest.Layers[layer].Digest {
		return nil, fmt.Errorf("fetch: %s: layer digest is %s, manifest says %s", ref.Raw, got, manifest.Layers[layer].Digest)
	}

	var feature *devcontainer.Feature
	if meta, ok := manifest.Annotations[metadataAnnotation]; ok {
		if feature, err = devcontainer.ParseFeature([]byte(meta)); err != nil {
			return nil, fmt.Errorf("fetch: %s: %s annotation: %w", ref.Raw, metadataAnnotation, err)
		}
	} else if feature, err = featureFromTar(bytes.NewReader(blob)); err != nil {
		return nil, fmt.Errorf("fetch: %s: %w", ref.Raw, err)
	}

	return &Fetched{
		Ref:       ref,
		Manifest:  feature,
		Resolved:  ref.Registry + "/" + ref.Path + "@" + manifestDigest,
		Version:   feature.Version,
		Integrity: manifestDigest,
		Tar:       blob,
	}, nil
}

// featureFromTar extracts and parses devcontainer-feature.json from a
// feature tar archive.
func featureFromTar(r io.Reader) (*devcontainer.Feature, error) {
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, errors.New("archive has no devcontainer-feature.json")
		}
		if err != nil {
			return nil, fmt.Errorf("archive: %w", err)
		}
		if strings.TrimPrefix(hdr.Name, "./") != "devcontainer-feature.json" {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(tr, maxBlobSize))
		if err != nil {
			return nil, fmt.Errorf("archive: %w", err)
		}
		return devcontainer.ParseFeature(data)
	}
}

func digestOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// get performs a GET against a registry, transparently handling the OCI
// distribution token flow on 401 responses.
func (c *Client) get(ctx context.Context, registry, url, accept string) ([]byte, error) {
	body, status, header, err := c.do(ctx, url, accept, "")
	if err != nil {
		return nil, err
	}
	if status == http.StatusUnauthorized {
		token, err := c.token(ctx, registry, header.Get("Www-Authenticate"))
		if err != nil {
			return nil, err
		}
		body, status, _, err = c.do(ctx, url, accept, token)
		if err != nil {
			return nil, err
		}
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("GET %s: status %d: %s", url, status, truncate(body))
	}
	return body, nil
}

func (c *Client) do(ctx context.Context, url, accept, token string) ([]byte, int, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, nil, err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBlobSize))
	if err != nil {
		return nil, 0, nil, err
	}
	return body, resp.StatusCode, resp.Header, nil
}

// token obtains a bearer token from the endpoint advertised in a
// WWW-Authenticate challenge, anonymously or with the client's credentials.
func (c *Client) token(ctx context.Context, registry, challenge string) (string, error) {
	realm, params := parseChallenge(challenge)
	if realm == "" {
		return "", fmt.Errorf("registry %s: unsupported auth challenge %q", registry, challenge)
	}
	url := realm
	sep := "?"
	for _, key := range []string{"service", "scope"} {
		if v, ok := params[key]; ok {
			url += sep + key + "=" + v
			sep = "&"
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	if c.Credentials != nil {
		if user, password, ok := c.Credentials(registry); ok {
			req.SetBasicAuth(user, password)
		}
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("registry %s: token endpoint: status %d: %s", registry, resp.StatusCode, truncate(body))
	}
	var tok struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &tok); err != nil {
		return "", fmt.Errorf("registry %s: token endpoint: %w", registry, err)
	}
	if tok.Token == "" {
		tok.Token = tok.AccessToken
	}
	if tok.Token == "" {
		return "", fmt.Errorf("registry %s: token endpoint returned no token", registry)
	}
	return tok.Token, nil
}

// parseChallenge extracts the realm and parameters from a Bearer
// WWW-Authenticate header value.
func parseChallenge(challenge string) (realm string, params map[string]string) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(challenge), "Bearer ")
	if !ok {
		return "", nil
	}
	params = make(map[string]string)
	for _, part := range strings.Split(rest, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		params[key] = strings.Trim(value, `"`)
	}
	return params["realm"], params
}

func truncate(body []byte) string {
	const max = 200
	if len(body) > max {
		return string(body[:max]) + "..."
	}
	return string(body)
}
