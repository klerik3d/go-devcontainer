package devcontainer

import "testing"

func testSubstitution() Substitution {
	return Substitution{
		LocalWorkspaceFolder:     "/home/me/projects/app",
		ContainerWorkspaceFolder: "/workspaces/app",
		DevContainerID:           "abc123",
		LocalEnv: func(name string) (string, bool) {
			if name == "HOME" {
				return "/home/me", true
			}
			return "", false
		},
	}
}

func TestExpand(t *testing.T) {
	s := testSubstitution()
	for _, tt := range []struct{ in, want string }{
		{"${localWorkspaceFolder}/src", "/home/me/projects/app/src"},
		{"${localWorkspaceFolderBasename}", "app"},
		{"${containerWorkspaceFolder}", "/workspaces/app"},
		{"${containerWorkspaceFolderBasename}", "app"},
		{"${devcontainerId}", "abc123"},
		{"${localEnv:HOME}/bin", "/home/me/bin"},
		{"${localEnv:MISSING}", ""},
		{"${localEnv:MISSING:fallback}", "fallback"},
		// containerEnv has no resolver here: left untouched.
		{"${containerEnv:PATH}", "${containerEnv:PATH}"},
		// Unknown variables are left untouched.
		{"${somethingElse}", "${somethingElse}"},
		{"no variables", "no variables"},
		{"a ${devcontainerId} b ${devcontainerId}", "a abc123 b abc123"},
	} {
		if got := s.Expand(tt.in); got != tt.want {
			t.Errorf("Expand(%q) = %q; want %q", tt.in, got, tt.want)
		}
	}
}

func TestExpandZeroContext(t *testing.T) {
	// Unset fields must leave their variables untouched for later stages.
	var s Substitution
	s.LocalEnv = func(string) (string, bool) { return "", false }
	for _, in := range []string{
		"${localWorkspaceFolder}",
		"${containerWorkspaceFolder}",
		"${devcontainerId}",
	} {
		if got := s.Expand(in); got != in {
			t.Errorf("Expand(%q) = %q; want untouched", in, got)
		}
	}
}

func TestSubstituteDocument(t *testing.T) {
	d, err := Parse([]byte(`{
		"image": "alpine",
		"containerEnv": {"WORKDIR": "${containerWorkspaceFolder}"},
		"mounts": ["source=${localWorkspaceFolder}/.cache,target=/cache,type=bind"],
		"x-custom": "${devcontainerId}"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Substitute(testSubstitution()); err != nil {
		t.Fatal(err)
	}
	if got := d.ContainerEnv["WORKDIR"]; got != "/workspaces/app" {
		t.Errorf("containerEnv.WORKDIR = %q", got)
	}
	if got := d.Mounts[0].Source; got != "/home/me/projects/app/.cache" {
		t.Errorf("mounts[0].Source = %q", got)
	}
	// Substitution must reach preserved unknown properties too.
	if got := string(d.Extra["x-custom"]); got != `"abc123"` {
		t.Errorf("Extra[x-custom] = %s", got)
	}
}
