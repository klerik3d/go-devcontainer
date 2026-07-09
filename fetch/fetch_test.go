package fetch

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	devcontainer "github.com/klerik3d/go-devcontainer"
)

func featureTar(t *testing.T, manifest string) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for name, content := range map[string]string{
		"./devcontainer-feature.json": manifest,
		"./install.sh":                "#!/bin/sh\necho installing\n",
	} {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(content))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// fakeRegistry serves a minimal OCI distribution API with bearer-token
// auth for a set of features keyed by repository path.
type fakeRegistry struct {
	t *testing.T
	// manifests and blobs are filled by add.
	manifests map[string][]byte // "path/reference" -> manifest JSON
	blobs     map[string][]byte // "path/digest" -> blob
	server    *httptest.Server
}

func newFakeRegistry(t *testing.T) *fakeRegistry {
	r := &fakeRegistry{t: t, manifests: map[string][]byte{}, blobs: map[string][]byte{}}
	r.server = httptest.NewTLSServer(http.HandlerFunc(r.handle))
	t.Cleanup(r.server.Close)
	return r
}

func (r *fakeRegistry) host() string { return strings.TrimPrefix(r.server.URL, "https://") }

// add publishes a feature under path with the given tag, optionally
// embedding the manifest in the metadata annotation. Returns the manifest
// digest.
func (r *fakeRegistry) add(path, tag, featureJSON string, annotate bool) string {
	blob := featureTar(r.t, featureJSON)
	blobDigest := "sha256:" + hexDigest(blob)
	manifest := map[string]any{
		"schemaVersion": 2,
		"mediaType":     ociManifestType,
		"layers": []map[string]any{{
			"mediaType": featureLayerType,
			"digest":    blobDigest,
			"size":      len(blob),
		}},
	}
	if annotate {
		manifest["annotations"] = map[string]string{metadataAnnotation: featureJSON}
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		r.t.Fatal(err)
	}
	r.manifests[path+"/"+tag] = data
	r.manifests[path+"/sha256:"+hexDigest(data)] = data
	r.blobs[path+"/"+blobDigest] = blob
	return "sha256:" + hexDigest(data)
}

func (r *fakeRegistry) handle(w http.ResponseWriter, req *http.Request) {
	if req.URL.Path == "/token" {
		fmt.Fprint(w, `{"token": "test-token"}`)
		return
	}
	if req.Header.Get("Authorization") != "Bearer test-token" {
		w.Header().Set("Www-Authenticate",
			fmt.Sprintf(`Bearer realm="%s/token",service="registry"`, r.server.URL))
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	rest, ok := strings.CutPrefix(req.URL.Path, "/v2/")
	if !ok {
		http.NotFound(w, req)
		return
	}
	if i := strings.Index(rest, "/manifests/"); i >= 0 {
		if m, ok := r.manifests[rest[:i]+"/"+rest[i+len("/manifests/"):]]; ok {
			w.Header().Set("Content-Type", ociManifestType)
			w.Write(m)
			return
		}
	}
	if i := strings.Index(rest, "/blobs/"); i >= 0 {
		if b, ok := r.blobs[rest[:i]+"/"+rest[i+len("/blobs/"):]]; ok {
			w.Write(b)
			return
		}
	}
	http.NotFound(w, req)
}

func hexDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (r *fakeRegistry) client() *Client {
	return &Client{HTTP: r.server.Client()}
}

func mustRef(t *testing.T, raw string) devcontainer.FeatureRef {
	t.Helper()
	ref, err := devcontainer.ParseFeatureRef(raw)
	if err != nil {
		t.Fatal(err)
	}
	return ref
}

func TestFetchOCI(t *testing.T) {
	reg := newFakeRegistry(t)
	digest := reg.add("acme/features/go", "1", `{"id": "go", "version": "1.2.3"}`, false)

	f, err := reg.client().Fetch(context.Background(), mustRef(t, reg.host()+"/acme/features/go:1"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Manifest.ID != "go" || f.Version != "1.2.3" {
		t.Errorf("Manifest = %+v, Version = %q", f.Manifest, f.Version)
	}
	if f.Integrity != digest {
		t.Errorf("Integrity = %q; want %q", f.Integrity, digest)
	}
	if want := reg.host() + "/acme/features/go@" + digest; f.Resolved != want {
		t.Errorf("Resolved = %q; want %q", f.Resolved, want)
	}
	if len(f.Tar) == 0 {
		t.Error("Tar is empty")
	}

	// Digest-pinned fetch of the same artifact.
	pinned, err := reg.client().Fetch(context.Background(), mustRef(t, reg.host()+"/acme/features/go@"+digest))
	if err != nil {
		t.Fatal(err)
	}
	if pinned.Integrity != digest {
		t.Errorf("pinned Integrity = %q", pinned.Integrity)
	}

	// Verify against a lockfile entry.
	if err := Verify(f, f.LockfileEntry()); err != nil {
		t.Errorf("Verify: %v", err)
	}
	if err := Verify(f, devcontainer.LockfileEntry{Integrity: "sha256:different"}); err == nil {
		t.Error("Verify with wrong integrity succeeded")
	}
}

func TestFetchOCIAnnotation(t *testing.T) {
	reg := newFakeRegistry(t)
	reg.add("acme/features/node", "latest", `{"id": "node", "version": "2.0.0"}`, true)

	f, err := reg.client().Fetch(context.Background(), mustRef(t, reg.host()+"/acme/features/node"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Manifest.ID != "node" || f.Version != "2.0.0" {
		t.Errorf("Manifest = %+v", f.Manifest)
	}
}

func TestFetchTarball(t *testing.T) {
	tarBytes := featureTar(t, `{"id": "tarred", "version": "0.1.0"}`)
	var gzipped bytes.Buffer
	gz := gzip.NewWriter(&gzipped)
	gz.Write(tarBytes)
	gz.Close()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Write(gzipped.Bytes())
	}))
	t.Cleanup(server.Close)

	c := &Client{HTTP: server.Client()}
	f, err := c.Fetch(context.Background(), mustRef(t, server.URL+"/feature.tgz"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Manifest.ID != "tarred" || f.Resolved != "" || f.Integrity == "" {
		t.Errorf("Fetched = %+v", f)
	}
}

func TestFetchLocal(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "my-feature")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "devcontainer-feature.json"),
		[]byte(`{"id": "local", "version": "0.0.1"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	c := &Client{BaseDir: base}
	f, err := c.Fetch(context.Background(), mustRef(t, "./my-feature"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Manifest.ID != "local" || f.Tar != nil || f.Integrity != "" {
		t.Errorf("Fetched = %+v", f)
	}

	if _, err := c.Fetch(context.Background(), mustRef(t, "../outside")); err == nil {
		t.Error("escaping local reference succeeded; want error")
	}
}

func TestFetchLegacy(t *testing.T) {
	var c Client
	if _, err := c.Fetch(context.Background(), mustRef(t, "docker-in-docker")); err == nil {
		t.Error("legacy identifier succeeded; want error")
	}
}

func TestResolveFeatures(t *testing.T) {
	reg := newFakeRegistry(t)
	host := reg.host()
	// app dependsOn base; base installsAfter utils; utils standalone.
	reg.add("acme/f/app", "1", fmt.Sprintf(
		`{"id": "app", "version": "1.0.0", "dependsOn": {"%s/acme/f/base:2": {"flavor": "full"}}}`, host), false)
	reg.add("acme/f/base", "2", fmt.Sprintf(
		`{"id": "base", "version": "2.0.0", "installsAfter": ["%s/acme/f/utils"]}`, host), true)
	reg.add("acme/f/utils", "latest", `{"id": "utils", "version": "3.0.0"}`, false)

	config, err := devcontainer.Parse([]byte(fmt.Sprintf(`{
		"image": "alpine",
		"features": {
			"%s/acme/f/app:1": {},
			"%s/acme/f/utils": "3"
		}
	}`, host, host)))
	if err != nil {
		t.Fatal(err)
	}

	resolved, err := reg.client().ResolveFeatures(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, f := range resolved {
		ids = append(ids, f.Manifest.ID)
	}
	// utils first (installsAfter hint), then base (dependency), then app.
	if len(ids) != 3 || ids[0] != "utils" || ids[1] != "base" || ids[2] != "app" {
		t.Fatalf("order = %v", ids)
	}
	// Options: from devcontainer.json for utils ("3" shorthand), from the
	// dependsOn entry for base.
	for _, f := range resolved {
		switch f.Manifest.ID {
		case "utils":
			if f.Options["version"] != "3" {
				t.Errorf("utils options = %v", f.Options)
			}
		case "base":
			if f.Options["flavor"] != "full" {
				t.Errorf("base options = %v", f.Options)
			}
		}
	}

	lock := Lockfile(resolved)
	if len(lock.Features) != 3 {
		t.Errorf("lockfile = %+v", lock.Features)
	}
	entry, ok := lock.Features[host+"/acme/f/app:1"]
	if !ok || entry.Version != "1.0.0" || !strings.HasPrefix(entry.Integrity, "sha256:") {
		t.Errorf("lockfile app entry = %+v (present=%v)", entry, ok)
	}

	// The lockfile round-trips through the core parser.
	data, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := devcontainer.ParseLockfile(data)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Features[host+"/acme/f/app:1"] != entry {
		t.Errorf("lockfile round trip = %+v", parsed.Features)
	}
}
