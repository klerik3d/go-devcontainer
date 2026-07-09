package devcontainer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// PortSpec is one entry of forwardPorts or appPort: either a plain port
// number (8080) or a "host:port" string ("db:5432").
type PortSpec struct {
	Port int
	Host string // set only for the "host:port" string form

	str bool // original JSON value was a string
}

func (p PortSpec) String() string {
	if p.Host != "" {
		return p.Host + ":" + strconv.Itoa(p.Port)
	}
	return strconv.Itoa(p.Port)
}

func (p *PortSpec) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return fmt.Errorf("devcontainer: empty port value")
	}
	*p = PortSpec{}
	if data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		p.str = true
		host, port, found := strings.Cut(s, ":")
		if !found {
			host, port = "", s
		}
		n, err := strconv.Atoi(port)
		if err != nil {
			return fmt.Errorf("devcontainer: invalid port %q", s)
		}
		p.Host, p.Port = host, n
		return nil
	}
	return json.Unmarshal(data, &p.Port)
}

func (p PortSpec) MarshalJSON() ([]byte, error) {
	if p.Host != "" || p.str {
		return json.Marshal(p.String())
	}
	return json.Marshal(p.Port)
}

// PortList is the appPort value: a single port or an array of ports.
// A single-element list marshals back to the scalar form.
type PortList []PortSpec

func (l *PortList) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) > 0 && data[0] == '[' {
		return json.Unmarshal(data, (*[]PortSpec)(l))
	}
	var p PortSpec
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	*l = PortList{p}
	return nil
}

func (l PortList) MarshalJSON() ([]byte, error) {
	if len(l) == 1 {
		return json.Marshal(l[0])
	}
	return json.Marshal([]PortSpec(l))
}
