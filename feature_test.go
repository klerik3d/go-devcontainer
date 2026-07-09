package devcontainer

import (
	"encoding/json"
	"testing"
)

func TestParseFeatureRef(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want FeatureRef
	}{
		{
			"ghcr.io/devcontainers/features/go:1",
			FeatureRef{Kind: RefOCI, Registry: "ghcr.io", Path: "devcontainers/features/go", Version: "1"},
		},
		{
			"ghcr.io/devcontainers/features/go",
			FeatureRef{Kind: RefOCI, Registry: "ghcr.io", Path: "devcontainers/features/go"},
		},
		{
			"registry.example.com:5000/acme/tools:latest",
			FeatureRef{Kind: RefOCI, Registry: "registry.example.com:5000", Path: "acme/tools", Version: "latest"},
		},
		{
			"ghcr.io/acme/tools@sha256:0123abcd",
			FeatureRef{Kind: RefOCI, Registry: "ghcr.io", Path: "acme/tools", Digest: "sha256:0123abcd"},
		},
		{
			"GHCR.IO/Acme/Tools:2",
			FeatureRef{Kind: RefOCI, Registry: "ghcr.io", Path: "acme/tools", Version: "2"},
		},
		{"./local-feature", FeatureRef{Kind: RefLocal}},
		{"../shared/feature", FeatureRef{Kind: RefLocal}},
		{"https://example.com/f.tgz", FeatureRef{Kind: RefTarball}},
		{"docker-in-docker", FeatureRef{Kind: RefLegacy}},
	} {
		got, err := ParseFeatureRef(tt.in)
		if err != nil {
			t.Errorf("ParseFeatureRef(%q): %v", tt.in, err)
			continue
		}
		tt.want.Raw = tt.in
		if got != tt.want {
			t.Errorf("ParseFeatureRef(%q) = %+v; want %+v", tt.in, got, tt.want)
		}
	}

	for _, in := range []string{
		"",
		"ghcr.io/acme/tools:1@sha256:abc",
		"ghcr.io/acme/tools@md5:abc",
	} {
		if _, err := ParseFeatureRef(in); err == nil {
			t.Errorf("ParseFeatureRef(%q) succeeded; want error", in)
		}
	}
}

func TestFeatureRefIDAndResource(t *testing.T) {
	ref, err := ParseFeatureRef("ghcr.io/devcontainers/features/go:1")
	if err != nil {
		t.Fatal(err)
	}
	if ref.ID() != "go" {
		t.Errorf("ID = %q", ref.ID())
	}
	if ref.Resource() != "ghcr.io/devcontainers/features/go" {
		t.Errorf("Resource = %q", ref.Resource())
	}
}

func TestDecodeFeatureOptions(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want FeatureOptions
	}{
		{`{"version": "1.23", "installTools": true}`, FeatureOptions{"version": "1.23", "installTools": true}},
		{`"lts"`, FeatureOptions{"version": "lts"}},
		{`true`, FeatureOptions{}},
		{`{}`, FeatureOptions{}},
	} {
		got, err := DecodeFeatureOptions(json.RawMessage(tt.in))
		if err != nil {
			t.Errorf("DecodeFeatureOptions(%s): %v", tt.in, err)
			continue
		}
		if len(got) != len(tt.want) {
			t.Errorf("DecodeFeatureOptions(%s) = %v; want %v", tt.in, got, tt.want)
			continue
		}
		for k, v := range tt.want {
			if got[k] != v {
				t.Errorf("DecodeFeatureOptions(%s)[%s] = %v; want %v", tt.in, k, got[k], v)
			}
		}
	}

	for _, in := range []string{`{"opt": 42}`, `{"opt": ["a"]}`, `42`} {
		if _, err := DecodeFeatureOptions(json.RawMessage(in)); err == nil {
			t.Errorf("DecodeFeatureOptions(%s) succeeded; want error", in)
		}
	}
}

func TestParseFeatureManifest(t *testing.T) {
	f, err := ParseFeature([]byte(`{
		// A feature manifest with JSONC syntax.
		"id": "go",
		"version": "1.3.2",
		"name": "Go",
		"options": {
			"version": {"type": "string", "default": "latest", "proposals": ["latest", "1.23"]}
		},
		"containerEnv": {"GOROOT": "/usr/local/go"},
		"capAdd": ["SYS_PTRACE"],
		"postCreateCommand": "go version",
		"dependsOn": {"ghcr.io/devcontainers/features/common-utils": {}},
		"installsAfter": ["ghcr.io/devcontainers/features/git"],
		"customField": {"nested": 1},
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if f.ID != "go" || f.Version != "1.3.2" {
		t.Errorf("ID/Version = %q/%q", f.ID, f.Version)
	}
	if opt := f.Options["version"]; opt.Type != "string" || opt.Default != "latest" {
		t.Errorf("Options[version] = %+v", opt)
	}
	if f.PostCreateCommand == nil || f.PostCreateCommand.Shell != "go version" {
		t.Errorf("PostCreateCommand = %+v", f.PostCreateCommand)
	}
	if _, ok := f.DependsOn["ghcr.io/devcontainers/features/common-utils"]; !ok {
		t.Errorf("DependsOn = %v", f.DependsOn)
	}
	if _, ok := f.Extra["customField"]; !ok {
		t.Errorf("Extra = %v; want customField preserved", f.Extra)
	}

	// Round trip.
	out, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	f2, err := ParseFeature(out)
	if err != nil {
		t.Fatal(err)
	}
	if f2.ID != f.ID || len(f2.Extra) != len(f.Extra) || f2.Options["version"].Default != "latest" {
		t.Errorf("round trip = %+v", f2)
	}
}

func TestFeatureRefs(t *testing.T) {
	d, err := Parse([]byte(`{
		"features": {
			"ghcr.io/devcontainers/features/go:1": {"version": "1.23"},
			"./local": {}
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	refs, err := d.FeatureRefs()
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 2 {
		t.Fatalf("FeatureRefs = %v", refs)
	}
	if got := refs["ghcr.io/devcontainers/features/go:1"]; got.Kind != RefOCI || got.Version != "1" {
		t.Errorf("go ref = %+v", got)
	}
	if got := refs["./local"]; got.Kind != RefLocal {
		t.Errorf("local ref = %+v", got)
	}
}
