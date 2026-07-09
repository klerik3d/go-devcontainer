package devcontainer

import "sort"

// Level describes how completely this library handles a devcontainer.json
// property.
type Level int

const (
	// LevelUnknown marks a property that is not part of the Dev Container
	// schema this library was built against. It is preserved in Extra.
	LevelUnknown Level = iota
	// LevelOpaque marks a spec property that is recognized and preserved
	// but whose contents this library deliberately does not interpret.
	LevelOpaque
	// LevelFull marks a property that is completely modeled.
	LevelFull
)

func (l Level) String() string {
	switch l {
	case LevelOpaque:
		return "opaque"
	case LevelFull:
		return "full"
	default:
		return "unknown"
	}
}

// property support registry. Every property of the vendored schema MUST
// appear here; TestRegistryCoversSchema enforces that, so a schema update
// cannot silently introduce an unhandled property.
var registry = map[string]struct {
	Level Level
	Note  string
}{
	"$schema":                     {LevelFull, ""},
	"name":                        {LevelFull, ""},
	"image":                       {LevelFull, ""},
	"build":                       {LevelFull, ""},
	"dockerFile":                  {LevelFull, "deprecated in favor of build.dockerfile"},
	"context":                     {LevelFull, "deprecated in favor of build.context"},
	"dockerComposeFile":           {LevelFull, "parsed; compose orchestration is up to the consuming tool"},
	"service":                     {LevelFull, ""},
	"runServices":                 {LevelFull, ""},
	"features":                    {LevelOpaque, "feature options are kept as raw JSON; resolution and installation are not implemented"},
	"overrideFeatureInstallOrder": {LevelFull, "only meaningful to tools that install features"},
	"forwardPorts":                {LevelFull, ""},
	"appPort":                     {LevelFull, ""},
	"portsAttributes":             {LevelFull, ""},
	"otherPortsAttributes":        {LevelFull, ""},
	"containerEnv":                {LevelFull, ""},
	"remoteEnv":                   {LevelFull, ""},
	"containerUser":               {LevelFull, ""},
	"remoteUser":                  {LevelFull, ""},
	"updateRemoteUserUID":         {LevelFull, ""},
	"userEnvProbe":                {LevelFull, ""},
	"mounts":                      {LevelFull, ""},
	"workspaceFolder":             {LevelFull, ""},
	"workspaceMount":              {LevelFull, ""},
	"runArgs":                     {LevelFull, ""},
	"init":                        {LevelFull, ""},
	"privileged":                  {LevelFull, ""},
	"capAdd":                      {LevelFull, ""},
	"securityOpt":                 {LevelFull, ""},
	"overrideCommand":             {LevelFull, ""},
	"shutdownAction":              {LevelFull, ""},
	"initializeCommand":           {LevelFull, ""},
	"onCreateCommand":             {LevelFull, ""},
	"updateContentCommand":        {LevelFull, ""},
	"postCreateCommand":           {LevelFull, ""},
	"postStartCommand":            {LevelFull, ""},
	"postAttachCommand":           {LevelFull, ""},
	"waitFor":                     {LevelFull, ""},
	"hostRequirements":            {LevelFull, "parsed; enforcement is up to the consuming tool"},
	"secrets":                     {LevelFull, "metadata only per spec; secret values are never handled"},
	"customizations":              {LevelOpaque, "tool-specific by definition; kept as raw JSON"},
	"additionalProperties":        {LevelOpaque, "free-form metadata; kept as raw JSON"},
}

// PropertyLevel reports how this library handles the named top-level
// property, with an explanatory note for anything short of full support.
func PropertyLevel(name string) (Level, string) {
	s, ok := registry[name]
	if !ok {
		return LevelUnknown, "not part of the Dev Container schema this library was built against"
	}
	return s.Level, s.Note
}

// Finding flags a property of a parsed document that this library does not
// fully model.
type Finding struct {
	Property string
	Level    Level
	Note     string
}

// Findings lists the properties present in the parsed document that this
// library does not fully model: spec properties it stores opaquely and
// properties unknown to the spec schema. An empty result means every
// property in the document is fully supported.
func (d *DevContainer) Findings() []Finding {
	var out []Finding
	for name := range d.present {
		if level, note := PropertyLevel(name); level < LevelFull {
			out = append(out, Finding{Property: name, Level: level, Note: note})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Property < out[j].Property })
	return out
}

// FullySupported reports whether every property in the parsed document is
// fully modeled by this library.
func (d *DevContainer) FullySupported() bool { return len(d.Findings()) == 0 }

// Orchestration identifies which container orchestration form a
// configuration uses.
type Orchestration int

const (
	OrchestrationNone Orchestration = iota
	OrchestrationImage
	OrchestrationDockerfile
	OrchestrationCompose
)

func (o Orchestration) String() string {
	switch o {
	case OrchestrationImage:
		return "image"
	case OrchestrationDockerfile:
		return "dockerfile"
	case OrchestrationCompose:
		return "compose"
	default:
		return "none"
	}
}

// Orchestration reports the orchestration form of the configuration.
// OrchestrationNone is valid: the spec allows configurations that rely on
// the tool's default image.
func (d *DevContainer) Orchestration() Orchestration {
	switch {
	case len(d.DockerComposeFile) > 0:
		return OrchestrationCompose
	case d.Build != nil || d.DockerFile != "":
		return OrchestrationDockerfile
	case d.Image != "":
		return OrchestrationImage
	default:
		return OrchestrationNone
	}
}
