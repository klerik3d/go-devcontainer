package devcontainer

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func parseFixture(t *testing.T, name string) *DevContainer {
	t.Helper()
	d, err := ParseFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("ParseFile(%s): %v", name, err)
	}
	return d
}

func TestParseImage(t *testing.T) {
	d := parseFixture(t, "image.jsonc")

	if d.Name != "Sandbox" {
		t.Errorf("Name = %q", d.Name)
	}
	if got := d.Orchestration(); got != OrchestrationImage {
		t.Errorf("Orchestration = %v", got)
	}
	if len(d.ForwardPorts) != 2 {
		t.Fatalf("ForwardPorts = %v", d.ForwardPorts)
	}
	if p := d.ForwardPorts[0]; p.Port != 3000 || p.Host != "" {
		t.Errorf("ForwardPorts[0] = %+v", p)
	}
	if p := d.ForwardPorts[1]; p.Port != 5432 || p.Host != "db" {
		t.Errorf("ForwardPorts[1] = %+v", p)
	}
	if v, ok := d.RemoteEnv["UNSET_ME"]; !ok || v != nil {
		t.Errorf("RemoteEnv[UNSET_ME] = %v, present=%v; want explicit null", v, ok)
	}
	if len(d.Mounts) != 2 {
		t.Fatalf("Mounts = %v", d.Mounts)
	}
	if m := d.Mounts[0]; m.Type != "volume" || m.Source != "cache" || m.Target != "/cache" || m.Raw() == "" {
		t.Errorf("Mounts[0] = %+v", m)
	}
	if m := d.Mounts[1]; m.Type != "bind" || m.Raw() != "" {
		t.Errorf("Mounts[1] = %+v", m)
	}
	if !d.PostCreateCommand.IsShell() || d.PostCreateCommand.Shell != "npm install" {
		t.Errorf("PostCreateCommand = %+v", d.PostCreateCommand)
	}
	if got := d.PostStartCommand.Exec; len(got) != 2 || got[0] != "node" {
		t.Errorf("PostStartCommand = %+v", d.PostStartCommand)
	}
	if _, ok := d.Extra["x-agentTool"]; !ok {
		t.Errorf("Extra = %v; want x-agentTool preserved", d.Extra)
	}

	findings := d.Findings()
	if len(findings) != 2 {
		t.Fatalf("Findings = %+v; want customizations and x-agentTool", findings)
	}
	if f := findings[0]; f.Property != "customizations" || f.Level != LevelOpaque {
		t.Errorf("findings[0] = %+v", f)
	}
	if f := findings[1]; f.Property != "x-agentTool" || f.Level != LevelUnknown {
		t.Errorf("findings[1] = %+v", f)
	}
	if d.FullySupported() {
		t.Error("FullySupported = true; want false")
	}
}

func TestParseBuild(t *testing.T) {
	d := parseFixture(t, "build.json")

	if got := d.Orchestration(); got != OrchestrationDockerfile {
		t.Errorf("Orchestration = %v", got)
	}
	if d.Build == nil || d.Build.Dockerfile != "Dockerfile" || d.Build.Args["VARIANT"] != "1.23" {
		t.Fatalf("Build = %+v", d.Build)
	}
	if got := d.Build.CacheFrom; len(got) != 1 || got[0] != "ghcr.io/acme/cache" {
		t.Errorf("CacheFrom = %v", got)
	}
	if len(d.AppPort) != 1 || d.AppPort[0].Port != 8080 {
		t.Errorf("AppPort = %v", d.AppPort)
	}
	if d.HostRequirements == nil || d.HostRequirements.CPUs != 4 {
		t.Fatalf("HostRequirements = %+v", d.HostRequirements)
	}
	if gpu := d.HostRequirements.GPU; gpu == nil || !gpu.Optional || gpu.Required {
		t.Errorf("GPU = %+v", gpu)
	}
	cmd := d.OnCreateCommand
	if cmd == nil || cmd.Parallel == nil {
		t.Fatalf("OnCreateCommand = %+v", cmd)
	}
	if got := cmd.Parallel["install"]; got.Shell != "make deps" {
		t.Errorf("Parallel[install] = %+v", got)
	}
	if got := cmd.Parallel["lint"]; len(got.Exec) != 2 {
		t.Errorf("Parallel[lint] = %+v", got)
	}
	if d.WaitFor != WaitForOnCreateCommand {
		t.Errorf("WaitFor = %q", d.WaitFor)
	}
	if d.Privileged == nil || *d.Privileged {
		t.Errorf("Privileged = %v; want explicit false", d.Privileged)
	}

	findings := d.Findings()
	if len(findings) != 1 || findings[0].Property != "features" || findings[0].Level != LevelOpaque {
		t.Errorf("Findings = %+v; want a single opaque finding for features", findings)
	}
}

func TestParseCompose(t *testing.T) {
	d := parseFixture(t, "compose.jsonc")

	if got := d.Orchestration(); got != OrchestrationCompose {
		t.Errorf("Orchestration = %v", got)
	}
	if got := d.DockerComposeFile; len(got) != 2 || got[0] != "docker-compose.yml" {
		t.Errorf("DockerComposeFile = %v", got)
	}
	if d.Service != "app" || d.ShutdownAction != ShutdownStopCompose {
		t.Errorf("Service = %q, ShutdownAction = %q", d.Service, d.ShutdownAction)
	}
	if !d.FullySupported() {
		t.Errorf("Findings = %+v; want none", d.Findings())
	}
}

func TestParseErrors(t *testing.T) {
	for name, input := range map[string]string{
		"not json":        `{"name":`,
		"nested parallel": `{"postCreateCommand": {"a": {"b": "c"}}}`,
		"bad port string": `{"forwardPorts": ["db:notaport"]}`,
		"bad gpu string":  `{"hostRequirements": {"gpu": "maybe"}}`,
	} {
		if _, err := Parse([]byte(input)); err == nil {
			t.Errorf("%s: Parse succeeded; want error", name)
		}
	}
}

func TestMarshalConstructed(t *testing.T) {
	privileged := true
	d := &DevContainer{
		Name:              "constructed",
		Image:             "alpine",
		Privileged:        &privileged,
		Mounts:            []Mount{{Type: "volume", Source: "v", Target: "/v"}},
		PostCreateCommand: &Command{Exec: []string{"true"}},
	}
	data, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "constructed" || got.Mounts[0].Target != "/v" || len(got.PostCreateCommand.Exec) != 1 {
		t.Errorf("round trip of constructed value = %+v", got)
	}
}
