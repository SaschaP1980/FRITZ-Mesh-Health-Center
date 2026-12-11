package discovery

import (
	"strings"
	"testing"
	"time"
)

func TestMeshTwoRepeatersAndMissingMetrics(t *testing.T) {
	raw := `{"schema_version":"8.7","nodes":[{"uid":"m","device_model":"FRITZ!Box 5690 Pro","device_mac_address":"02:00:00:00:00:01","mesh_role":"master","node_interfaces":[{"uid":"i1","type":"WLAN","node_links":[{"uid":"l1","type":"WLAN","state":"CONNECTED","node_1_uid":"m","node_2_uid":"a","cur_data_rate_rx":1000,"cur_data_rate_tx":2000,"tx_rcpi":255},{"uid":"l2","type":"LAN","state":"CONNECTED","node_1_uid":"m","node_2_uid":"b"}]}]},{"uid":"a","device_model":"FRITZ!Repeater 6000","device_mac_address":"02:00:00:00:00:02","mesh_role":"slave","ip_addresses":[{"value":"10.123.0.2/24"}]},{"uid":"b","device_model":"FRITZ!Repeater 6000","device_mac_address":"02:00:00:00:00:03","mesh_role":"slave"}]}`
	m, e := ParseMesh([]byte(raw), make([]byte, 32), time.Now())
	if e != nil || len(m.Devices) != 3 || len(m.Candidates) != 1 {
		t.Fatalf("mesh result %v", e)
	}
	seen := map[string]bool{}
	for _, d := range m.Devices {
		if seen[d.ID] {
			t.Fatal("duplicate id")
		}
		seen[d.ID] = true
		if d.Role == "slave" && (d.ParentID == "" || d.ParentEvidence != "inferred_unique_shortest_path") {
			t.Fatal("parent")
		}
		if strings.Contains(d.ID, "02:") {
			t.Fatal("MAC leak")
		}
		for _, c := range d.Capabilities {
			if c.Field == "rcpi" && d.Role == "slave" && c.Value != nil {
				t.Fatal("sentinel should be missing")
			}
		}
	}
}
func TestMeshRejectsDuplicates(t *testing.T) {
	_, e := ParseMesh([]byte(`{"nodes":[{"uid":"m","mesh_role":"master"},{"uid":"m","mesh_role":"slave"}]}`), make([]byte, 32), time.Now())
	if e == nil {
		t.Fatal("duplicate accepted")
	}
}
