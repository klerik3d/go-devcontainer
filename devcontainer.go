package devcontainer

import "encoding/json"

// DevContainer models a devcontainer.json document.
//
// Properties not declared in this struct are preserved in Extra and are
// re-emitted on marshaling, so unknown or not-yet-supported configuration
// is never lost. Use Findings to learn which properties of a parsed file
// this library does not fully support.
type DevContainer struct {
	Schema string `json:"$schema,omitempty"`
	Name   string `json:"name,omitempty"`

	// Image-based configuration.
	Image string `json:"image,omitempty"`

	// Dockerfile-based configuration. Build is the modern form; DockerFile
	// and Context are the deprecated top-level equivalents.
	Build      *BuildOptions `json:"build,omitempty"`
	DockerFile string        `json:"dockerFile,omitempty"`
	Context    string        `json:"context,omitempty"`

	// Docker Compose-based configuration.
	DockerComposeFile StringList `json:"dockerComposeFile,omitempty"`
	Service           string     `json:"service,omitempty"`
	RunServices       []string   `json:"runServices,omitempty"`

	// Features are stored with their options left as raw JSON; feature
	// resolution and installation are out of scope for this library.
	Features                    map[string]json.RawMessage `json:"features,omitempty"`
	OverrideFeatureInstallOrder []string                   `json:"overrideFeatureInstallOrder,omitempty"`

	ForwardPorts         []PortSpec                `json:"forwardPorts,omitempty"`
	AppPort              PortList                  `json:"appPort,omitempty"`
	PortsAttributes      map[string]PortAttributes `json:"portsAttributes,omitempty"`
	OtherPortsAttributes *PortAttributes           `json:"otherPortsAttributes,omitempty"`

	ContainerEnv map[string]string `json:"containerEnv,omitempty"`
	// RemoteEnv values may be null, which asks the tool to unset a variable.
	RemoteEnv           map[string]*string `json:"remoteEnv,omitempty"`
	ContainerUser       string             `json:"containerUser,omitempty"`
	RemoteUser          string             `json:"remoteUser,omitempty"`
	UpdateRemoteUserUID *bool              `json:"updateRemoteUserUID,omitempty"`
	UserEnvProbe        UserEnvProbe       `json:"userEnvProbe,omitempty"`

	Mounts          []Mount `json:"mounts,omitempty"`
	WorkspaceFolder string  `json:"workspaceFolder,omitempty"`
	WorkspaceMount  string  `json:"workspaceMount,omitempty"`

	RunArgs         []string       `json:"runArgs,omitempty"`
	Init            *bool          `json:"init,omitempty"`
	Privileged      *bool          `json:"privileged,omitempty"`
	CapAdd          []string       `json:"capAdd,omitempty"`
	SecurityOpt     []string       `json:"securityOpt,omitempty"`
	OverrideCommand *bool          `json:"overrideCommand,omitempty"`
	ShutdownAction  ShutdownAction `json:"shutdownAction,omitempty"`

	InitializeCommand    *Command `json:"initializeCommand,omitempty"`
	OnCreateCommand      *Command `json:"onCreateCommand,omitempty"`
	UpdateContentCommand *Command `json:"updateContentCommand,omitempty"`
	PostCreateCommand    *Command `json:"postCreateCommand,omitempty"`
	PostStartCommand     *Command `json:"postStartCommand,omitempty"`
	PostAttachCommand    *Command `json:"postAttachCommand,omitempty"`
	WaitFor              WaitFor  `json:"waitFor,omitempty"`

	HostRequirements *HostRequirements `json:"hostRequirements,omitempty"`
	Secrets          map[string]Secret `json:"secrets,omitempty"`

	// Customizations are tool-specific by definition; the spec treats them
	// as opaque, and so does this library.
	Customizations map[string]json.RawMessage `json:"customizations,omitempty"`

	// AdditionalProperties is a spec-sanctioned bag for arbitrary extra data.
	AdditionalProperties map[string]json.RawMessage `json:"additionalProperties,omitempty"`

	// Extra holds properties that are not part of this struct. They survive
	// a parse/serialize round trip; a struct field always wins on conflict.
	Extra map[string]json.RawMessage `json:"-"`

	// present records the top-level property names seen during parsing,
	// which Findings uses to report on the actual document rather than the
	// struct's zero values.
	present map[string]bool
}

// BuildOptions configures a Dockerfile build ("build" property).
type BuildOptions struct {
	Dockerfile string            `json:"dockerfile,omitempty"`
	Context    string            `json:"context,omitempty"`
	Target     string            `json:"target,omitempty"`
	Args       map[string]string `json:"args,omitempty"`
	CacheFrom  StringList        `json:"cacheFrom,omitempty"`
	Options    []string          `json:"options,omitempty"`
}

// PortAttributes describes how a forwarded port should be handled.
type PortAttributes struct {
	Label            string        `json:"label,omitempty"`
	Protocol         string        `json:"protocol,omitempty"`
	OnAutoForward    OnAutoForward `json:"onAutoForward,omitempty"`
	RequireLocalPort *bool         `json:"requireLocalPort,omitempty"`
	ElevateIfNeeded  *bool         `json:"elevateIfNeeded,omitempty"`
}

// Secret describes a recommended secret (environment variable) and its
// metadata. The spec only conveys recommendations; values are never stored.
type Secret struct {
	Description      string `json:"description,omitempty"`
	DocumentationURL string `json:"documentationUrl,omitempty"`
}

// HostRequirements declares minimum host hardware for the container.
type HostRequirements struct {
	CPUs    int              `json:"cpus,omitempty"`
	Memory  string           `json:"memory,omitempty"`
	Storage string           `json:"storage,omitempty"`
	GPU     *GPURequirements `json:"gpu,omitempty"`
}

// UserEnvProbe selects the shell used to probe user environment variables.
type UserEnvProbe string

const (
	ProbeNone                  UserEnvProbe = "none"
	ProbeLoginShell            UserEnvProbe = "loginShell"
	ProbeLoginInteractiveShell UserEnvProbe = "loginInteractiveShell"
	ProbeInteractiveShell      UserEnvProbe = "interactiveShell"
)

// ShutdownAction describes what happens to the container when the tool
// disconnects.
type ShutdownAction string

const (
	ShutdownNone          ShutdownAction = "none"
	ShutdownStopContainer ShutdownAction = "stopContainer"
	ShutdownStopCompose   ShutdownAction = "stopCompose"
)

// WaitFor names the lifecycle command a tool should wait for before
// connecting.
type WaitFor string

const (
	WaitForInitializeCommand    WaitFor = "initializeCommand"
	WaitForOnCreateCommand      WaitFor = "onCreateCommand"
	WaitForUpdateContentCommand WaitFor = "updateContentCommand"
	WaitForPostCreateCommand    WaitFor = "postCreateCommand"
	WaitForPostStartCommand     WaitFor = "postStartCommand"
)

// OnAutoForward describes the action taken when a port is auto-forwarded.
type OnAutoForward string

const (
	AutoForwardNotify          OnAutoForward = "notify"
	AutoForwardOpenBrowser     OnAutoForward = "openBrowser"
	AutoForwardOpenBrowserOnce OnAutoForward = "openBrowserOnce"
	AutoForwardOpenPreview     OnAutoForward = "openPreview"
	AutoForwardSilent          OnAutoForward = "silent"
	AutoForwardIgnore          OnAutoForward = "ignore"
)

// UnmarshalJSON decodes a (standard) JSON document, routing unknown
// properties into Extra and recording which properties were present.
func (d *DevContainer) UnmarshalJSON(data []byte) error {
	type plain DevContainer
	var p plain
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	*d = DevContainer(p)
	d.present = make(map[string]bool, len(all))
	known := knownJSONFields[DevContainer]()
	for name, raw := range all {
		d.present[name] = true
		if !known[name] {
			if d.Extra == nil {
				d.Extra = make(map[string]json.RawMessage)
			}
			d.Extra[name] = raw
		}
	}
	return nil
}

// MarshalJSON encodes the document, merging Extra back in. A struct field
// wins over an Extra entry with the same name.
func (d DevContainer) MarshalJSON() ([]byte, error) {
	type plain DevContainer
	return marshalWithExtra(plain(d), d.Extra)
}
