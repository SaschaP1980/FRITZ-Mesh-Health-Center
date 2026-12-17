package discovery

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestReconnectParentMACOwnership(t *testing.T) {
	const primary = "02:10:20:30:40:50"
	const radioA = "02:10:20:30:40:61"
	const radioB = "02:10:20:30:40:72"
	const foreign = "02:10:20:30:40:83"
	key := []byte(strings.Repeat("k", 32))
	const fixture = `{"schema_version":"9.5","nodes":[{"uid":"master","device_model":"FRITZ!Box 5690 Pro","device_mac_address":"02:00:00:00:00:01","mesh_role":"master"},{"uid":"ap","device_model":"FRITZ!Repeater 6000","device_mac_address":"02:10:20:30:40:50","mesh_role":"slave","is_meshed":true,"node_interfaces":[{"uid":"radio-a","type":"WLAN","mac_address":"02:10:20:30:40:61"},{"uid":"radio-b","type":"WLAN","mac_address":"02:10:20:30:40:72"}]},{"uid":"other","device_mac_address":"02:10:20:30:40:83","mesh_role":"unknown","node_interfaces":[]}]}`
	for _, tc := range []struct {
		name      string
		change    func([]map[string]any)
		want      int
		conflicts int
	}{
		{"reported_interfaces", nil, 3, 0},
		{"same_node_primary_repeat", func(n []map[string]any) {
			n[1]["node_interfaces"] = append(n[1]["node_interfaces"].([]any), map[string]any{"uid": "lan", "mac_address": primary})
		}, 3, 0},
		{"foreign_node_mac", func(n []map[string]any) { n[2]["device_mac_address"] = radioA }, 0, 1},
		{"foreign_interface_mac", func(n []map[string]any) {
			n[2]["node_interfaces"] = []any{map[string]any{"uid": "foreign", "mac_address": radioB}}
		}, 0, 1},
		{"foreign_claim_of_primary", func(n []map[string]any) {
			n[2]["node_interfaces"] = []any{map[string]any{"uid": "foreign", "mac_address": primary}}
		}, 0, 1},
		{"unknown_interface_identity", func(n []map[string]any) {
			n[1]["node_interfaces"].([]any)[0].(map[string]any)["uid"] = ""
		}, 2, 0},
		{"duplicate_interface_uid", func(n []map[string]any) {
			n[1]["node_interfaces"].([]any)[1].(map[string]any)["uid"] = "radio-a"
		}, 0, -1},
		{"invalid_interface_mac", func(n []map[string]any) {
			n[1]["node_interfaces"].([]any)[0].(map[string]any)["mac_address"] = "not-a-mac"
		}, 2, 0},
		{"missing_interface_mac", func(n []map[string]any) {
			delete(n[1]["node_interfaces"].([]any)[0].(map[string]any), "mac_address")
		}, 2, 0},
		{"malformed_field", func(n []map[string]any) {
			n[2]["node_interfaces"] = []any{map[string]any{"uid": "foreign", "mac_address": []any{radioA}}}
		}, 0, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var root struct {
				Schema string           `json:"schema_version"`
				Nodes  []map[string]any `json:"nodes"`
			}
			if err := json.Unmarshal([]byte(fixture), &root); err != nil {
				t.Fatal(err)
			}
			if tc.change != nil {
				tc.change(root.Nodes)
			}
			raw, _ := json.Marshal(root)
			mesh, err := ParseMesh(raw, key, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			owner, ok := any(mesh).(interface {
				ReconnectParentMACs([]byte, []byte, string) (map[string]bool, int)
			})
			if !ok {
				t.Fatal("CP9 explicit mesh MAC ownership unavailable")
			}
			before, err := json.Marshal(mesh)
			if err != nil {
				t.Fatal(err)
			}
			macs, conflicts := owner.ReconnectParentMACs(raw, key, Pseudonym(key, "mac", primary))
			if len(macs) != tc.want || conflicts != tc.conflicts || tc.want > 0 && !macs[primary] || macs[foreign] || macs["02:10:20:30:40:51"] {
				t.Fatal("unexpected MAC ownership or conflict classification")
			}
			if tc.want == 3 && (!macs[radioA] || !macs[radioB]) {
				t.Fatal("explicit interface MACs not retained")
			}
			if unknown, _ := owner.ReconnectParentMACs(raw, key, Pseudonym(key, "mac", foreign)); len(unknown) != 0 {
				t.Fatal("non-mesh node authorized")
			}
			encoded, err := json.Marshal(mesh)
			// The existing local mesh projection includes node MACs, including
			// the foreign-node fixture. CP9 must not change that projection
			// or add its interface MAC evidence to it.
			if err != nil || string(encoded) != string(before) {
				t.Fatal("CP9 altered the existing mesh projection")
			}
			if tc.want == 3 && (strings.Contains(string(encoded), radioA) || strings.Contains(string(encoded), radioB)) {
				t.Fatal("private interface MACs leaked into existing mesh projection")
			}
		})
	}
}

func TestReconnectIdentityRejectsDuplicateKeys(t *testing.T) {
	for _, raw := range []string{
		`{"nodes":[{"uid":"ap","uid":"other"}]}`,
		`{"nodes":[{"uid":"ap","node_interfaces":[{"mac_address":"02:00:00:00:00:01","MAC_ADDRESS":"02:00:00:00:00:02"}]}]}`,
		`{"nodes":[]}{"nodes":[]}`,
	} {
		if uniqueReconnectIdentityJSON([]byte(raw)) {
			t.Fatal("ambiguous identity JSON accepted")
		}
	}
	if !uniqueReconnectIdentityJSON([]byte(`{"nodes":[{"uid":"ap","node_interfaces":[{"uid":"one","mac_address":"02:00:00:00:00:01"}]}]}`)) {
		t.Fatal("unambiguous identity JSON rejected")
	}
}
