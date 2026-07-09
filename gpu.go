package devcontainer

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// GPURequirements is the hostRequirements.gpu value. The spec allows
// true/false, the string "optional", or an object with minimum cores and
// memory (which implies the GPU is required).
type GPURequirements struct {
	Required bool
	Optional bool
	Cores    int
	Memory   string

	object bool // original JSON value was an object
}

func (g *GPURequirements) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return fmt.Errorf("devcontainer: empty gpu value")
	}
	*g = GPURequirements{}
	switch data[0] {
	case 't', 'f':
		return json.Unmarshal(data, &g.Required)
	case '"':
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		if s != "optional" {
			return fmt.Errorf("devcontainer: gpu must be a boolean, \"optional\", or an object, got %q", s)
		}
		g.Optional = true
		return nil
	case '{':
		var obj struct {
			Cores  int    `json:"cores"`
			Memory string `json:"memory"`
		}
		if err := json.Unmarshal(data, &obj); err != nil {
			return err
		}
		g.Required = true
		g.object = true
		g.Cores, g.Memory = obj.Cores, obj.Memory
		return nil
	default:
		return fmt.Errorf("devcontainer: gpu must be a boolean, \"optional\", or an object, got %s", data)
	}
}

func (g GPURequirements) MarshalJSON() ([]byte, error) {
	switch {
	case g.object || g.Cores > 0 || g.Memory != "":
		obj := make(map[string]any, 2)
		if g.Cores > 0 {
			obj["cores"] = g.Cores
		}
		if g.Memory != "" {
			obj["memory"] = g.Memory
		}
		return json.Marshal(obj)
	case g.Optional:
		return json.Marshal("optional")
	default:
		return json.Marshal(g.Required)
	}
}
