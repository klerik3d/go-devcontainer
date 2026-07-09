package devcontainer

import (
	"encoding/json"
	"fmt"
	"strings"
)

// RefKind classifies where a feature reference points.
type RefKind int

const (
	// RefOCI is a feature distributed through an OCI registry, e.g.
	// "ghcr.io/devcontainers/features/go:1".
	RefOCI RefKind = iota
	// RefTarball is a feature distributed as a direct HTTPS tarball URL.
	RefTarball
	// RefLocal is a feature in the local file tree ("./..." or "../...").
	RefLocal
	// RefLegacy is a deprecated short identifier ("docker-in-docker") from
	// the pre-OCI era; the spec no longer supports these.
	RefLegacy
)

func (k RefKind) String() string {
	switch k {
	case RefOCI:
		return "oci"
	case RefTarball:
		return "tarball"
	case RefLocal:
		return "local"
	default:
		return "legacy"
	}
}

// FeatureRef is a parsed feature identifier as used in the keys of the
// "features" object and of a feature's "dependsOn".
type FeatureRef struct {
	Kind RefKind
	// Raw is the identifier exactly as written.
	Raw string

	// OCI form. Registry is the host (e.g. "ghcr.io"), Path the remaining
	// repository path with the feature ID as its last segment
	// (e.g. "devcontainers/features/go").
	Registry string
	Path     string
	// Version is the OCI tag; empty means "latest" per spec. Digest is set
	// instead when the reference pins "@sha256:...".
	Version string
	Digest  string
}

// ID returns the feature's short identifier: the last path segment for OCI
// references, and the raw value otherwise.
func (r FeatureRef) ID() string {
	if r.Kind == RefOCI {
		if i := strings.LastIndexByte(r.Path, '/'); i >= 0 {
			return r.Path[i+1:]
		}
		return r.Path
	}
	return r.Raw
}

// Resource returns the version-independent identity of the reference
// (registry and path for OCI, the raw value otherwise). InstallOrder
// matches dependsOn and installsAfter entries by Resource.
func (r FeatureRef) Resource() string {
	if r.Kind == RefOCI {
		return r.Registry + "/" + r.Path
	}
	return r.Raw
}

// ParseFeatureRef parses a feature identifier.
func ParseFeatureRef(raw string) (FeatureRef, error) {
	switch {
	case raw == "":
		return FeatureRef{}, fmt.Errorf("devcontainer: empty feature reference")
	case strings.HasPrefix(raw, "./") || strings.HasPrefix(raw, "../"):
		return FeatureRef{Kind: RefLocal, Raw: raw}, nil
	case strings.HasPrefix(raw, "https://"):
		return FeatureRef{Kind: RefTarball, Raw: raw}, nil
	case !strings.Contains(raw, "/"):
		return FeatureRef{Kind: RefLegacy, Raw: raw}, nil
	}

	ref := FeatureRef{Kind: RefOCI, Raw: raw}
	rest := raw
	if at := strings.Index(rest, "@"); at >= 0 {
		ref.Digest = rest[at+1:]
		rest = rest[:at]
		if !strings.HasPrefix(ref.Digest, "sha256:") {
			return FeatureRef{}, fmt.Errorf("devcontainer: feature %q: invalid digest %q", raw, ref.Digest)
		}
	}
	// A ':' after the last '/' is the version tag; earlier ones belong to
	// a registry host:port.
	if colon := strings.LastIndex(rest, ":"); colon > strings.LastIndex(rest, "/") {
		ref.Version = rest[colon+1:]
		rest = rest[:colon]
	}
	registry, path, _ := strings.Cut(rest, "/")
	if registry == "" || path == "" {
		return FeatureRef{}, fmt.Errorf("devcontainer: invalid feature reference %q", raw)
	}
	// OCI repository names are case-insensitive and canonically lowercase.
	ref.Registry = strings.ToLower(registry)
	ref.Path = strings.ToLower(path)
	if ref.Version != "" && ref.Digest != "" {
		return FeatureRef{}, fmt.Errorf("devcontainer: feature %q: cannot have both a version tag and a digest", raw)
	}
	return ref, nil
}

// FeatureRefs parses the keys of the document's "features" object.
// The returned map is keyed by the raw identifier as written.
func (d *DevContainer) FeatureRefs() (map[string]FeatureRef, error) {
	if len(d.Features) == 0 {
		return nil, nil
	}
	refs := make(map[string]FeatureRef, len(d.Features))
	for raw := range d.Features {
		ref, err := ParseFeatureRef(raw)
		if err != nil {
			return nil, err
		}
		refs[raw] = ref
	}
	return refs, nil
}

// FeatureOptions holds the option values of one entry of the "features" or
// "dependsOn" objects: option name to string or boolean.
type FeatureOptions map[string]any

// DecodeFeatureOptions interprets the raw JSON value of one entry of the
// "features" object. Besides the object form, the spec's reference
// implementation accepts two shorthands, which are normalized here: a bare
// string sets the "version" option, and a bare boolean requests the
// feature with default options.
func DecodeFeatureOptions(raw json.RawMessage) (FeatureOptions, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var any_ any
	if err := json.Unmarshal(raw, &any_); err != nil {
		return nil, err
	}
	switch v := any_.(type) {
	case map[string]any:
		for name, value := range v {
			switch value.(type) {
			case string, bool:
			default:
				return nil, fmt.Errorf("devcontainer: feature option %q must be a string or boolean, got %T", name, value)
			}
		}
		return FeatureOptions(v), nil
	case string:
		return FeatureOptions{"version": v}, nil
	case bool:
		// "true" means install with defaults.
		return FeatureOptions{}, nil
	default:
		return nil, fmt.Errorf("devcontainer: feature options must be an object, string, or boolean, got %T", v)
	}
}

// Feature models a devcontainer-feature.json manifest. Unknown properties
// are preserved in Extra, mirroring DevContainer.
type Feature struct {
	ID               string `json:"id,omitempty"`
	Version          string `json:"version,omitempty"`
	Name             string `json:"name,omitempty"`
	Description      string `json:"description,omitempty"`
	DocumentationURL string `json:"documentationURL,omitempty"`
	LicenseURL       string `json:"licenseURL,omitempty"`

	Keywords   []string                 `json:"keywords,omitempty"`
	Options    map[string]FeatureOption `json:"options,omitempty"`
	Deprecated bool                     `json:"deprecated,omitempty"`
	LegacyIDs  []string                 `json:"legacyIds,omitempty"`

	// Contributions merged into the container configuration.
	ContainerEnv   map[string]string          `json:"containerEnv,omitempty"`
	Privileged     *bool                      `json:"privileged,omitempty"`
	Init           *bool                      `json:"init,omitempty"`
	CapAdd         []string                   `json:"capAdd,omitempty"`
	SecurityOpt    []string                   `json:"securityOpt,omitempty"`
	Entrypoint     string                     `json:"entrypoint,omitempty"`
	Mounts         []Mount                    `json:"mounts,omitempty"`
	Customizations map[string]json.RawMessage `json:"customizations,omitempty"`

	OnCreateCommand      *Command `json:"onCreateCommand,omitempty"`
	UpdateContentCommand *Command `json:"updateContentCommand,omitempty"`
	PostCreateCommand    *Command `json:"postCreateCommand,omitempty"`
	PostStartCommand     *Command `json:"postStartCommand,omitempty"`
	PostAttachCommand    *Command `json:"postAttachCommand,omitempty"`

	// DependsOn are hard dependencies (installed first, pulled into the
	// closure); InstallsAfter are soft ordering hints among features that
	// happen to be present.
	DependsOn     map[string]json.RawMessage `json:"dependsOn,omitempty"`
	InstallsAfter []string                   `json:"installsAfter,omitempty"`

	Extra map[string]json.RawMessage `json:"-"`
}

// FeatureOption describes one entry of a feature manifest's "options".
type FeatureOption struct {
	Type        string   `json:"type,omitempty"` // "string" or "boolean"
	Default     any      `json:"default,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Proposals   []string `json:"proposals,omitempty"`
	Description string   `json:"description,omitempty"`
}

// ParseFeature decodes a devcontainer-feature.json manifest (JSONC allowed).
func ParseFeature(data []byte) (*Feature, error) {
	std, err := standardize(data)
	if err != nil {
		return nil, err
	}
	var f Feature
	if err := f.UnmarshalJSON(std); err != nil {
		return nil, fmt.Errorf("devcontainer: %w", err)
	}
	return &f, nil
}

func (f *Feature) UnmarshalJSON(data []byte) error {
	type plain Feature
	var p plain
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	*f = Feature(p)
	known := knownJSONFields[Feature]()
	for name, raw := range all {
		if !known[name] {
			if f.Extra == nil {
				f.Extra = make(map[string]json.RawMessage)
			}
			f.Extra[name] = raw
		}
	}
	return nil
}

func (f Feature) MarshalJSON() ([]byte, error) {
	type plain Feature
	return marshalWithExtra(plain(f), f.Extra)
}
