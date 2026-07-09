package devcontainer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Substitution provides values for the ${...} variables the spec defines.
// Zero-valued fields leave their variables untouched, so a caller can
// substitute in stages (e.g. container-side variables only once the
// container exists).
type Substitution struct {
	LocalWorkspaceFolder     string
	ContainerWorkspaceFolder string
	// DevContainerID is the tool-specific stable container identity for
	// ${devcontainerId}; the spec leaves its derivation to the tool.
	DevContainerID string
	// LocalEnv resolves ${localEnv:VAR}. Defaults to os.LookupEnv.
	LocalEnv func(name string) (string, bool)
	// ContainerEnv resolves ${containerEnv:VAR}. There is no sensible
	// default; when nil, such variables are left untouched.
	ContainerEnv func(name string) (string, bool)
}

var variablePattern = regexp.MustCompile(`\$\{[^}]*\}`)

// Substitute expands spec-defined ${...} variables in every string value of
// the document, including values in Extra and Customizations. Variables the
// Substitution cannot resolve are left untouched.
func (d *DevContainer) Substitute(s Substitution) error {
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	var tree any
	if err := json.Unmarshal(data, &tree); err != nil {
		return err
	}
	tree = substituteTree(tree, s)
	data, err = json.Marshal(tree)
	if err != nil {
		return err
	}
	var out DevContainer
	if err := out.UnmarshalJSON(data); err != nil {
		return err
	}
	*d = out
	return nil
}

// Expand substitutes variables in a single string, for values that live
// outside a DevContainer document.
func (s Substitution) Expand(str string) string {
	return variablePattern.ReplaceAllStringFunc(str, func(match string) string {
		if v, ok := s.resolve(match[2 : len(match)-1]); ok {
			return v
		}
		return match
	})
}

func (s Substitution) resolve(expr string) (string, bool) {
	name, rest, _ := strings.Cut(expr, ":")
	switch name {
	case "localWorkspaceFolder":
		return s.LocalWorkspaceFolder, s.LocalWorkspaceFolder != ""
	case "localWorkspaceFolderBasename":
		return filepath.Base(s.LocalWorkspaceFolder), s.LocalWorkspaceFolder != ""
	case "containerWorkspaceFolder":
		return s.ContainerWorkspaceFolder, s.ContainerWorkspaceFolder != ""
	case "containerWorkspaceFolderBasename":
		return filepath.Base(s.ContainerWorkspaceFolder), s.ContainerWorkspaceFolder != ""
	case "devcontainerId":
		return s.DevContainerID, s.DevContainerID != ""
	case "localEnv", "containerEnv":
		lookup := s.LocalEnv
		if name == "localEnv" && lookup == nil {
			lookup = os.LookupEnv
		}
		if name == "containerEnv" {
			lookup = s.ContainerEnv
		}
		if lookup == nil {
			return "", false
		}
		variable, fallback, hasFallback := strings.Cut(rest, ":")
		if v, ok := lookup(variable); ok {
			return v, true
		}
		if hasFallback {
			return fallback, true
		}
		// The reference implementation expands missing variables to "".
		return "", true
	default:
		return "", false
	}
}

func substituteTree(node any, s Substitution) any {
	switch v := node.(type) {
	case string:
		return s.Expand(v)
	case []any:
		for i, item := range v {
			v[i] = substituteTree(item, s)
		}
		return v
	case map[string]any:
		for key, item := range v {
			v[key] = substituteTree(item, s)
		}
		return v
	default:
		return node
	}
}
