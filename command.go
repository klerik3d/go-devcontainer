package devcontainer

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Command is a lifecycle command. The spec allows three JSON forms:
//
//	"npm install"                      — run in a shell
//	["npm", "install"]                 — run directly, no shell
//	{"server": "npm start", ...}       — named commands, run in parallel
//
// Exactly one of Shell, Exec, or Parallel is meaningful; the original form
// is reproduced on marshaling. Values inside Parallel may only use the
// string or array forms.
type Command struct {
	Shell    string
	Exec     []string
	Parallel map[string]Command
}

// IsShell reports whether the command uses the shell (string) form.
// The empty string is a valid, if useless, shell command.
func (c Command) IsShell() bool { return c.Exec == nil && c.Parallel == nil }

func (c *Command) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return fmt.Errorf("devcontainer: empty command value")
	}
	*c = Command{}
	switch data[0] {
	case '"':
		return json.Unmarshal(data, &c.Shell)
	case '[':
		return json.Unmarshal(data, &c.Exec)
	case '{':
		if err := json.Unmarshal(data, &c.Parallel); err != nil {
			return err
		}
		for name, sub := range c.Parallel {
			if sub.Parallel != nil {
				return fmt.Errorf("devcontainer: parallel command %q: nested objects are not allowed", name)
			}
		}
		return nil
	default:
		return fmt.Errorf("devcontainer: command must be a string, array, or object, got %s", data)
	}
}

func (c Command) MarshalJSON() ([]byte, error) {
	switch {
	case c.Parallel != nil:
		return json.Marshal(c.Parallel)
	case c.Exec != nil:
		return json.Marshal(c.Exec)
	default:
		return json.Marshal(c.Shell)
	}
}
