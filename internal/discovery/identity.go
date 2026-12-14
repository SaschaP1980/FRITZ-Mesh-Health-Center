package discovery

import (
	"encoding/json"
	"net"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// DeviceIdentity is local presentation evidence, never a recovery target or
// a sanitized report field. ID is exactly the existing MAC-domain pseudonym.
// The manufacturer-reported MAC is not proof of immutable physical hardware.
type DeviceIdentity struct {
	ID         string
	Model      string
	Name       string
	NameSource string
}

// ValidAliasName is shared by the manufacturer-name reader and local editor.
// Names are display metadata, not lookup or authorization keys.
func ValidAliasName(s string) bool {
	return s != "" && len(s) <= 100 && utf8.ValidString(s) && strings.TrimSpace(s) == s &&
		strings.IndexFunc(s, func(r rune) bool {
			return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == unicode.ReplacementChar
		}) < 0
}

type meshNames struct {
	friendly json.RawMessage
	device   json.RawMessage
}

func takeMeshNames(nodes []meshNode) map[string]meshNames {
	names := make(map[string]meshNames, len(nodes))
	for i := range nodes {
		n := &nodes[i]
		names[n.UID] = meshNames{friendly: n.FriendlyName, device: n.DeviceName}
		n.FriendlyName, n.DeviceName = nil, nil
	}
	return names
}

func aliasMAC(s string) string {
	m, err := net.ParseMAC(s)
	if err != nil || len(m) != 6 || m[0]&1 != 0 {
		return ""
	}
	var nonzero byte
	for _, b := range m {
		nonzero |= b
	}
	if nonzero == 0 {
		return ""
	}
	return strings.ToLower(m.String())
}

func reportedName(raw json.RawMessage) string {
	var name string
	if json.Unmarshal(raw, &name) != nil {
		return ""
	}
	name = strings.TrimSpace(name)
	if !ValidAliasName(name) {
		return ""
	}
	return name
}

// Never infer identity from an IP, name, model or graph position. The
// underlying Mesh parser already rejects duplicate mesh identities. Also
// withhold alias evidence if a MAC is shared by another raw node.
func meshIdentities(nodes []meshNode, ids map[string]string, key []byte, names map[string]meshNames) []DeviceIdentity {
	counts := map[string]int{}
	for _, n := range nodes {
		if mac := aliasMAC(n.MAC); mac != "" {
			counts[mac]++
		}
	}
	var out []DeviceIdentity
	for _, n := range nodes {
		id, mac := ids[n.UID], aliasMAC(n.MAC)
		product := Product(n.Model)
		if id == "" || mac == "" || counts[mac] != 1 || id != Pseudonym(key, "mac", mac) || product == "unknown" {
			continue
		}
		d := DeviceIdentity{ID: id, Model: product}
		// Prefer the explicit friendly display field over the technical
		// device name. A display-name collision is handled by the resolver.
		if name := reportedName(names[n.UID].friendly); name != "" {
			d.Name, d.NameSource = name, "device_friendly_name"
		} else if name := reportedName(names[n.UID].device); name != "" {
			d.Name, d.NameSource = name, "device_name"
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
