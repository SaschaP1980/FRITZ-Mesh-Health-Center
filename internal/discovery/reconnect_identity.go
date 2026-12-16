package discovery

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

// ReconnectParentMACs uses only the same authenticated mesh payload already
// used for client selection, never a saved alias, IP or inferred MAC. The
// returned set stays in the synchronous reconnect operation, not Mesh,
// local evidence, history or a report. A negative conflict count denotes
// unqualified input, a positive count blocks the entire selected set.
func (m Mesh) ReconnectParentMACs(data, key []byte, apID string) (map[string]bool, int) {
	if len(data) == 0 || len(data) > 4<<20 || len(key) < 32 || apID == "" || m.Compatibility == "unverified_subset" {
		return nil, -1
	}
	model := ""
	for _, d := range m.Devices {
		if d.ID == apID && d.Role == "slave" {
			if model != "" {
				return nil, -1
			}
			model = d.Model
		}
	}
	stable := 0
	for _, d := range m.Identities {
		if d.ID == apID && d.Model == model {
			stable++
		}
	}
	if stable != 1 || model == "" || model == "unknown" || !uniqueReconnectIdentityJSON(data) {
		return nil, -1
	}
	var root struct {
		Schema string `json:"schema_version"`
		Nodes  []struct {
			UID        string `json:"uid"`
			Model      string `json:"device_model"`
			MAC        string `json:"device_mac_address"`
			Role       string `json:"mesh_role"`
			Meshed     *bool  `json:"is_meshed"`
			Interfaces []struct {
				UID string `json:"uid"`
				MAC string `json:"mac_address"`
			} `json:"node_interfaces"`
		} `json:"nodes"`
	}
	if json.Unmarshal(data, &root) != nil || root.Schema != m.Schema || len(root.Nodes) == 0 || len(root.Nodes) > 512 {
		return nil, -1
	}
	nodes := map[string]bool{}
	owners := map[string]string{}
	conflicts := map[string]bool{}
	claim := func(mac, uid string) {
		if mac == "" {
			return
		}
		if owner, ok := owners[mac]; ok && owner != uid {
			conflicts[mac] = true
		} else {
			owners[mac] = uid
		}
	}
	var selected map[string]bool
	interfaces := 0
	for _, n := range root.Nodes {
		interfaces += len(n.Interfaces)
		if n.UID == "" || nodes[n.UID] || interfaces > 4096 || len(n.Interfaces) > 512 {
			return nil, -1
		}
		nodes[n.UID] = true
		primary := aliasMAC(n.MAC)
		claim(primary, n.UID)
		isAP := primary != "" && Pseudonym(key, "mac", primary) == apID && n.Role == "slave" &&
			(n.Meshed == nil || *n.Meshed) && Product(n.Model) == model
		if isAP {
			if selected != nil {
				return nil, -1
			}
			selected = map[string]bool{primary: true}
		}
		seen := map[string]bool{}
		for _, i := range n.Interfaces {
			mac := aliasMAC(i.MAC)
			// Count every observed claim, including non-mesh nodes and
			// interfaces lacking a qualified UID. Do not authorize those.
			claim(mac, n.UID)
			if !isAP || i.UID == "" {
				continue
			}
			if seen[i.UID] {
				return nil, -1
			}
			seen[i.UID] = true
			if mac != "" {
				selected[mac] = true
			}
		}
	}
	if len(selected) == 0 || len(selected) > 512 {
		return nil, -1
	}
	count := 0
	for mac := range selected {
		if conflicts[mac] {
			count++
		}
	}
	if count != 0 {
		return nil, count
	}
	return selected, 0
}

// Prevent duplicate JSON keys (including case aliases accepted by Go's
// struct decoder) from hiding a competing identity. Bounds apply only to
// this reconnect-specific evidence parser, not passive mesh collection.
func uniqueReconnectIdentityJSON(data []byte) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	tokens := 0
	var read func(int) bool
	read = func(depth int) bool {
		tokens++
		if depth > 32 || tokens > 500000 {
			return false
		}
		t, err := d.Token()
		if err != nil {
			return false
		}
		switch t {
		case json.Delim('{'):
			keys := map[string]bool{}
			for d.More() {
				tokens++
				k, err := d.Token()
				key, ok := k.(string)
				if err != nil || !ok {
					return false
				}
				key = strings.ToLower(key)
				if keys[key] {
					return false
				}
				keys[key] = true
				if !read(depth + 1) {
					return false
				}
			}
			t, err := d.Token()
			return err == nil && t == json.Delim('}')
		case json.Delim('['):
			for d.More() {
				if !read(depth + 1) {
					return false
				}
			}
			t, err := d.Token()
			return err == nil && t == json.Delim(']')
		default:
			return true
		}
	}
	if !read(0) {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}
