package devcontainer

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// MetadataLabel is the container image label that carries dev container
// metadata contributed by prebuilds and features.
const MetadataLabel = "devcontainer.metadata"

// MetadataEntry is one element of the devcontainer.metadata image label:
// a partial dev container configuration, optionally tagged with the ID of
// the feature that contributed it.
type MetadataEntry struct {
	// ID names the contributing feature; empty for entries that came from
	// the image's own devcontainer.json.
	ID     string
	Config DevContainer
}

func (e *MetadataEntry) UnmarshalJSON(data []byte) error {
	if err := e.Config.UnmarshalJSON(data); err != nil {
		return err
	}
	if raw, ok := e.Config.Extra["id"]; ok {
		if err := json.Unmarshal(raw, &e.ID); err != nil {
			return fmt.Errorf("devcontainer: metadata entry id: %w", err)
		}
		delete(e.Config.Extra, "id")
		if len(e.Config.Extra) == 0 {
			e.Config.Extra = nil
		}
	}
	return nil
}

// ParseImageMetadata decodes the value of the devcontainer.metadata image
// label, which is either a single configuration object or an array of them.
func ParseImageMetadata(label []byte) ([]MetadataEntry, error) {
	std, err := standardize(label)
	if err != nil {
		return nil, err
	}
	std = []byte(strings.TrimSpace(string(std)))
	if len(std) > 0 && std[0] == '{' {
		var e MetadataEntry
		if err := json.Unmarshal(std, &e); err != nil {
			return nil, fmt.Errorf("devcontainer: metadata label: %w", err)
		}
		return []MetadataEntry{e}, nil
	}
	var entries []MetadataEntry
	if err := json.Unmarshal(std, &entries); err != nil {
		return nil, fmt.Errorf("devcontainer: metadata label: %w", err)
	}
	return entries, nil
}

// MergedConfiguration is the effective configuration obtained by merging
// image metadata layers with a devcontainer.json, per the spec's image
// metadata merge logic. Lifecycle hooks become lists because every layer's
// hooks run, in layer order.
type MergedConfiguration struct {
	Name string

	Init       bool
	Privileged bool

	CapAdd      []string
	SecurityOpt []string
	Entrypoints []string
	Mounts      []Mount

	ContainerEnv map[string]string
	RemoteEnv    map[string]*string

	ContainerUser       string
	RemoteUser          string
	UpdateRemoteUserUID *bool
	UserEnvProbe        UserEnvProbe

	ForwardPorts         []PortSpec
	PortsAttributes      map[string]PortAttributes
	OtherPortsAttributes *PortAttributes

	WorkspaceFolder string
	OverrideCommand *bool
	ShutdownAction  ShutdownAction
	WaitFor         WaitFor

	OnCreateCommands      []Command
	UpdateContentCommands []Command
	PostCreateCommands    []Command
	PostStartCommands     []Command
	PostAttachCommands    []Command

	HostRequirements *HostRequirements

	// Customizations collects each layer's contribution per tool, in layer
	// order; interpreting them stays tool-specific.
	Customizations map[string][]json.RawMessage
}

// Merge applies the spec's image metadata merge logic to configuration
// layers given in order: image metadata entries first, the user's
// devcontainer.json last. Booleans OR, lists union, maps merge with later
// layers winning per key, scalars take the last non-empty value, and every
// layer's lifecycle hooks are kept.
func Merge(layers ...*DevContainer) *MergedConfiguration {
	m := &MergedConfiguration{}
	seenMountTargets := make(map[string]int)
	for _, l := range layers {
		if l == nil {
			continue
		}
		if l.Name != "" {
			m.Name = l.Name
		}
		m.Init = m.Init || (l.Init != nil && *l.Init)
		m.Privileged = m.Privileged || (l.Privileged != nil && *l.Privileged)
		m.CapAdd = appendUnique(m.CapAdd, l.CapAdd)
		m.SecurityOpt = appendUnique(m.SecurityOpt, l.SecurityOpt)

		for _, mount := range l.Mounts {
			// A later layer's mount replaces an earlier one with the same
			// target; order is that of first appearance.
			if mount.Target != "" {
				if i, ok := seenMountTargets[mount.Target]; ok {
					m.Mounts[i] = mount
					continue
				}
				seenMountTargets[mount.Target] = len(m.Mounts)
			}
			m.Mounts = append(m.Mounts, mount)
		}

		m.ContainerEnv = mergeMap(m.ContainerEnv, l.ContainerEnv)
		m.RemoteEnv = mergeMap(m.RemoteEnv, l.RemoteEnv)

		if l.ContainerUser != "" {
			m.ContainerUser = l.ContainerUser
		}
		if l.RemoteUser != "" {
			m.RemoteUser = l.RemoteUser
		}
		if l.UpdateRemoteUserUID != nil {
			m.UpdateRemoteUserUID = l.UpdateRemoteUserUID
		}
		if l.UserEnvProbe != "" {
			m.UserEnvProbe = l.UserEnvProbe
		}

		for _, p := range l.ForwardPorts {
			if !containsPort(m.ForwardPorts, p) {
				m.ForwardPorts = append(m.ForwardPorts, p)
			}
		}
		m.PortsAttributes = mergeMap(m.PortsAttributes, l.PortsAttributes)
		if l.OtherPortsAttributes != nil {
			m.OtherPortsAttributes = l.OtherPortsAttributes
		}

		if l.WorkspaceFolder != "" {
			m.WorkspaceFolder = l.WorkspaceFolder
		}
		if l.OverrideCommand != nil {
			m.OverrideCommand = l.OverrideCommand
		}
		if l.ShutdownAction != "" {
			m.ShutdownAction = l.ShutdownAction
		}
		if l.WaitFor != "" {
			m.WaitFor = l.WaitFor
		}

		m.OnCreateCommands = appendCommand(m.OnCreateCommands, l.OnCreateCommand)
		m.UpdateContentCommands = appendCommand(m.UpdateContentCommands, l.UpdateContentCommand)
		m.PostCreateCommands = appendCommand(m.PostCreateCommands, l.PostCreateCommand)
		m.PostStartCommands = appendCommand(m.PostStartCommands, l.PostStartCommand)
		m.PostAttachCommands = appendCommand(m.PostAttachCommands, l.PostAttachCommand)

		m.HostRequirements = mergeHostRequirements(m.HostRequirements, l.HostRequirements)

		for tool, raw := range l.Customizations {
			if m.Customizations == nil {
				m.Customizations = make(map[string][]json.RawMessage)
			}
			m.Customizations[tool] = append(m.Customizations[tool], raw)
		}
	}
	return m
}

func appendUnique(dst, src []string) []string {
	for _, s := range src {
		found := false
		for _, existing := range dst {
			if existing == s {
				found = true
				break
			}
		}
		if !found {
			dst = append(dst, s)
		}
	}
	return dst
}

func mergeMap[V any](dst, src map[string]V) map[string]V {
	if len(src) == 0 {
		return dst
	}
	if dst == nil {
		dst = make(map[string]V, len(src))
	}
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func appendCommand(dst []Command, c *Command) []Command {
	if c != nil {
		dst = append(dst, *c)
	}
	return dst
}

func containsPort(ports []PortSpec, p PortSpec) bool {
	for _, existing := range ports {
		if existing.Port == p.Port && existing.Host == p.Host {
			return true
		}
	}
	return false
}

// mergeHostRequirements takes the maximum of each requirement. The result
// never aliases b, so later merges cannot mutate an input layer.
func mergeHostRequirements(a, b *HostRequirements) *HostRequirements {
	if b == nil {
		return a
	}
	if a == nil {
		merged := *b
		if b.GPU != nil {
			gpu := *b.GPU
			merged.GPU = &gpu
		}
		return &merged
	}
	if b.CPUs > a.CPUs {
		a.CPUs = b.CPUs
	}
	if parseByteSize(b.Memory) > parseByteSize(a.Memory) {
		a.Memory = b.Memory
	}
	if parseByteSize(b.Storage) > parseByteSize(a.Storage) {
		a.Storage = b.Storage
	}
	a.GPU = mergeGPU(a.GPU, b.GPU)
	return a
}

func mergeGPU(a, b *GPURequirements) *GPURequirements {
	if b == nil {
		return a
	}
	if a == nil {
		merged := *b
		return &merged
	}
	a.Required = a.Required || b.Required
	a.Optional = (a.Optional || b.Optional) && !a.Required
	if b.Cores > a.Cores {
		a.Cores = b.Cores
	}
	if parseByteSize(b.Memory) > parseByteSize(a.Memory) {
		a.Memory = b.Memory
	}
	a.object = a.object || b.object
	return a
}

// parseByteSize parses the spec's size strings ("8gb", "512mb"); a bare
// number is bytes. Unparsable values compare as 0.
func parseByteSize(s string) int64 {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return 0
	}
	mult := int64(1)
	for suffix, m := range map[string]int64{
		"tb": 1 << 40, "gb": 1 << 30, "mb": 1 << 20, "kb": 1 << 10,
	} {
		if strings.HasSuffix(s, suffix) {
			mult, s = m, strings.TrimSuffix(s, suffix)
			break
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return n * mult
}
