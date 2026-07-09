package devcontainer

import (
	"encoding/json"
	"testing"
)

func TestParseImageMetadata(t *testing.T) {
	entries, err := ParseImageMetadata([]byte(`[
		{"id": "ghcr.io/devcontainers/features/docker-in-docker:2", "privileged": true, "capAdd": ["SYS_PTRACE"]},
		{"remoteUser": "vscode", "postCreateCommand": "welcome"}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %v", entries)
	}
	if entries[0].ID != "ghcr.io/devcontainers/features/docker-in-docker:2" {
		t.Errorf("entries[0].ID = %q", entries[0].ID)
	}
	if entries[0].Config.Privileged == nil || !*entries[0].Config.Privileged {
		t.Errorf("entries[0].Privileged = %v", entries[0].Config.Privileged)
	}
	if _, leaked := entries[0].Config.Extra["id"]; leaked {
		t.Error("id leaked into Extra")
	}
	if entries[1].ID != "" || entries[1].Config.RemoteUser != "vscode" {
		t.Errorf("entries[1] = %+v", entries[1])
	}

	single, err := ParseImageMetadata([]byte(`{"remoteUser": "node"}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(single) != 1 || single[0].Config.RemoteUser != "node" {
		t.Errorf("single = %+v", single)
	}
}

func TestMerge(t *testing.T) {
	boolp := func(b bool) *bool { return &b }
	layer1 := &DevContainer{
		Privileged:        boolp(true),
		CapAdd:            []string{"SYS_PTRACE"},
		ContainerEnv:      map[string]string{"A": "1", "B": "layer1"},
		RemoteUser:        "root",
		Mounts:            []Mount{{Type: "volume", Source: "v1", Target: "/data"}},
		PostCreateCommand: &Command{Shell: "layer1.sh"},
		ForwardPorts:      []PortSpec{{Port: 3000}},
		HostRequirements:  &HostRequirements{CPUs: 2, Memory: "4gb"},
		Customizations:    map[string]json.RawMessage{"vscode": json.RawMessage(`{"a":1}`)},
	}
	layer2 := &DevContainer{
		Init:              boolp(true),
		Privileged:        boolp(false), // cannot undo an earlier true
		CapAdd:            []string{"SYS_PTRACE", "NET_ADMIN"},
		ContainerEnv:      map[string]string{"B": "layer2", "C": "3"},
		RemoteUser:        "vscode",
		Mounts:            []Mount{{Type: "volume", Source: "v2", Target: "/data"}},
		PostCreateCommand: &Command{Shell: "layer2.sh"},
		ForwardPorts:      []PortSpec{{Port: 3000}, {Port: 8080}},
		HostRequirements:  &HostRequirements{CPUs: 4, Memory: "512mb"},
		Customizations:    map[string]json.RawMessage{"vscode": json.RawMessage(`{"b":2}`)},
	}

	m := Merge(layer1, layer2)

	if !m.Privileged || !m.Init {
		t.Errorf("Privileged/Init = %v/%v; want booleans ORed", m.Privileged, m.Init)
	}
	if len(m.CapAdd) != 2 {
		t.Errorf("CapAdd = %v; want union", m.CapAdd)
	}
	if m.ContainerEnv["B"] != "layer2" || m.ContainerEnv["A"] != "1" || m.ContainerEnv["C"] != "3" {
		t.Errorf("ContainerEnv = %v", m.ContainerEnv)
	}
	if m.RemoteUser != "vscode" {
		t.Errorf("RemoteUser = %q; want last wins", m.RemoteUser)
	}
	if len(m.Mounts) != 1 || m.Mounts[0].Source != "v2" {
		t.Errorf("Mounts = %v; want later layer to win per target", m.Mounts)
	}
	if len(m.PostCreateCommands) != 2 || m.PostCreateCommands[0].Shell != "layer1.sh" {
		t.Errorf("PostCreateCommands = %v; want all layers' hooks in order", m.PostCreateCommands)
	}
	if len(m.ForwardPorts) != 2 {
		t.Errorf("ForwardPorts = %v; want dedup union", m.ForwardPorts)
	}
	if m.HostRequirements.CPUs != 4 || m.HostRequirements.Memory != "4gb" {
		t.Errorf("HostRequirements = %+v; want per-field max", m.HostRequirements)
	}
	if got := m.Customizations["vscode"]; len(got) != 2 {
		t.Errorf("Customizations = %v; want both layers collected", m.Customizations)
	}
}

func TestMergeGPU(t *testing.T) {
	optional := &DevContainer{HostRequirements: &HostRequirements{GPU: &GPURequirements{Optional: true}}}
	required := &DevContainer{HostRequirements: &HostRequirements{GPU: &GPURequirements{Required: true, Cores: 2, Memory: "8gb", object: true}}}

	m := Merge(optional, required)
	gpu := m.HostRequirements.GPU
	if !gpu.Required || gpu.Optional || gpu.Cores != 2 {
		t.Errorf("GPU = %+v; want required to dominate optional", gpu)
	}

	// Merge must not mutate its inputs' GPU when the accumulator starts nil.
	if optional.HostRequirements.GPU.Required {
		t.Error("input layer mutated")
	}
}

func TestParseByteSize(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want int64
	}{
		{"8gb", 8 << 30},
		{"512mb", 512 << 20},
		{"1tb", 1 << 40},
		{"64kb", 64 << 10},
		{"1024", 1024},
		{"", 0},
		{"junk", 0},
	} {
		if got := parseByteSize(tt.in); got != tt.want {
			t.Errorf("parseByteSize(%q) = %d; want %d", tt.in, got, tt.want)
		}
	}
}
