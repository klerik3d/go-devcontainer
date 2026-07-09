package devcontainer

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Mount is one entry of the mounts array: either an object with type,
// source, and target, or a Docker CLI --mount string such as
// "source=vol,target=/data,type=volume".
//
// For the string form the original text is kept and re-emitted verbatim on
// marshaling (it may carry options this struct does not model, e.g.
// "readonly"); Type, Source, and Target are parsed from it best-effort for
// convenient reading.
type Mount struct {
	Type   string `json:"type,omitempty"`
	Source string `json:"source,omitempty"`
	Target string `json:"target,omitempty"`

	raw string // original --mount string form, empty for the object form
}

// Raw returns the original --mount string if the mount was written in
// string form, and "" if it was an object.
func (m Mount) Raw() string { return m.raw }

func (m *Mount) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	*m = Mount{}
	if len(data) > 0 && data[0] == '"' {
		if err := json.Unmarshal(data, &m.raw); err != nil {
			return err
		}
		for _, part := range strings.Split(m.raw, ",") {
			key, value, _ := strings.Cut(part, "=")
			switch strings.TrimSpace(key) {
			case "type":
				m.Type = value
			case "source", "src":
				m.Source = value
			case "target", "dst", "destination":
				m.Target = value
			}
		}
		return nil
	}
	type plain Mount
	return json.Unmarshal(data, (*plain)(m))
}

func (m Mount) MarshalJSON() ([]byte, error) {
	if m.raw != "" {
		return json.Marshal(m.raw)
	}
	type plain Mount
	return json.Marshal(plain(m))
}
