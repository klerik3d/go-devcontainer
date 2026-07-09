package devcontainer

import (
	"encoding/json"
	"fmt"
)

// Lockfile models devcontainer-lock.json, which pins each feature
// reference to an exact resolved artifact.
type Lockfile struct {
	Features map[string]LockfileEntry `json:"features"`

	Extra map[string]json.RawMessage `json:"-"`
}

// LockfileEntry pins one feature: the exact version that was resolved, the
// digest-pinned reference, and the integrity (manifest digest) to verify a
// re-download against.
type LockfileEntry struct {
	Version   string `json:"version,omitempty"`
	Resolved  string `json:"resolved,omitempty"`
	Integrity string `json:"integrity,omitempty"`
}

// ParseLockfile decodes a devcontainer-lock.json document.
func ParseLockfile(data []byte) (*Lockfile, error) {
	std, err := standardize(data)
	if err != nil {
		return nil, err
	}
	var l Lockfile
	if err := l.UnmarshalJSON(std); err != nil {
		return nil, fmt.Errorf("devcontainer: lockfile: %w", err)
	}
	return &l, nil
}

func (l *Lockfile) UnmarshalJSON(data []byte) error {
	type plain Lockfile
	var p plain
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	*l = Lockfile(p)
	known := knownJSONFields[Lockfile]()
	for name, raw := range all {
		if !known[name] {
			if l.Extra == nil {
				l.Extra = make(map[string]json.RawMessage)
			}
			l.Extra[name] = raw
		}
	}
	return nil
}

func (l Lockfile) MarshalJSON() ([]byte, error) {
	type plain Lockfile
	return marshalWithExtra(plain(l), l.Extra)
}
