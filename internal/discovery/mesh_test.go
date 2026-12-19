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

func TestModelNormalizationExactKnownAliases(t *testing.T) {
	for _, raw := range []string{"FRITZ!Box 7590", "FRITZ!Box 7590 (UI)", "AVM FRITZ!Box 7590", "FRITZ!Box  7590"} {
		if got := Product(raw); got != "FRITZ!Box 7590" {
			t.Errorf("known product spelling %q normalized to %q", raw, got)
		}
	}
	for _, raw := range []string{"FRITZ!Box 7590 private-name", "FRITZ!Box 7590 192.168.1.1", "unknown"} {
		if Product(raw) != "unknown" {
			t.Fatal("unreviewed model accepted")
		}
	}
}

func TestMesh95InvalidChannelContext(t *testing.T) {
	raw := []byte(`{"schema_version":"9.5","nodes":[{"uid":"master","mesh_role":"master","device_model":"FRITZ!Box 5690 Pro","node_interfaces":[{"uid":"invalid","type":"WLAN","current_channel":0,"channel_utilization":0,"current_channel_info":{"primary_freq":null,"channel_width":"80 MHz"}},{"uid":"valid","type":"WLAN","current_channel":36,"channel_utilization":0,"current_channel_info":{"primary_freq":5180000,"channel_width":"80 MHz"}}]}]}`)
	m, err := ParseMesh(raw, make([]byte, 32), time.Now())
	if err != nil || m.Schema != "9.5" || len(m.Devices) != 1 {
		t.Fatalf("schema: %v", err)
	}
	invalid := Pseudonym(make([]byte, 32), "interface", "master|invalid")
	valid := Pseudonym(make([]byte, 32), "interface", "master|valid")
	checked := false
	for _, c := range m.Devices[0].Capabilities {
		if c.Instance == invalid && c.Status == "verified_read" {
			t.Errorf("invalid channel context marked verified: %s", c.Field)
		}
		if c.Instance == valid && c.Field == "channel_utilization" && c.Status == "verified_read" && c.Value != nil && *c.Value == 0 {
			checked = true
		}
	}
	if !checked {
		t.Fatal("valid zero utilization not retained")
	}
}

func TestMeshRadioAssociationsAndPairedLinkContext(t *testing.T) {
	raw := []byte(`{"schema_version":"9.5","future_field":true,"nodes":[{"uid":"m","mesh_role":"master","device_model":"FRITZ!Box 5690 Pro","node_interfaces":[{"uid":"ap","type":"WLAN","radio_id":[1],"opmode":"AP","current_channel":36,"current_channel_info":{"primary_freq":5180000},"node_links":[{"uid":"l","type":"WLAN","state":"CONNECTED","node_1_uid":"m","node_2_uid":"s","node_interface_1_uid":"ap","node_interface_2_uid":"sta","cur_data_rate_tx":2000,"cur_data_rate_rx":1000}]},{"uid":"guest","type":"WLAN","radio_id":[1],"opmode":"AP_GUEST"}]},{"uid":"s","mesh_role":"slave","device_model":"FRITZ!Box 7590 (UI)","node_interfaces":[{"uid":"sta","type":"WLAN","radio_id":[3],"opmode":"STATION","current_channel":36,"current_channel_info":{"primary_freq":5180000}}]}]}`)
	m, err := ParseMesh(raw, make([]byte, 32), time.Now())
	if err != nil || m.Compatibility != "observed_subset" {
		t.Fatalf("compatibility: %v", err)
	}
	radioCount := map[string]int{}
	pairCount := 0
	for _, d := range m.Devices {
		for _, c := range d.Capabilities {
			if c.Field == "current_channel" && d.Role == "master" && c.Interface != nil {
				for _, id := range c.Interface.RadioIDs {
					radioCount[id]++
				}
			}
			if c.Field == "current_link_rate_tx" {
				if c.PeerID == "" || c.Interface == nil || c.LinkMedium != "WLAN" || c.Value == nil {
					t.Fatal("paired link context missing")
				}
				want := 2000.0
				if d.Role == "slave" {
					want = 1000
				}
				if *c.Value != want {
					t.Fatal("direction swapped incorrectly")
				}
				pairCount++
			}
		}
	}
	if pairCount != 2 || len(radioCount) != 1 {
		t.Fatal("link or radio grouping incorrect")
	}
	for _, count := range radioCount {
		if count != 2 {
			t.Fatal("logical interfaces not retained")
		}
	}
}

func TestDuplicateLinkConflictingRatesRemainUnknown(t *testing.T) {
	a, b := 1000.0, 2000.0
	conflict := map[string]bool{}
	l := mergeLink(meshLink{RateRX: &a}, meshLink{RateRX: &b}, conflict)
	l = mergeLink(l, meshLink{RateRX: &a}, conflict)
	if l.RateRX != nil || !conflict["rx"] {
		t.Fatal("conflicting observation silently selected")
	}
}

func TestMeshSchemaCompatibilityAllowlist(t *testing.T) {
	for _, tc := range []struct {
		version string
		want    string
	}{
		{"8.7", "documented_subset"},
		{"9.5", "observed_subset"},
		{"9.6", "observed_subset"},
		{"9.6.1", "unverified_subset"},
		{"9.7", "unverified_subset"},
		{"10.0", "unverified_subset"},
		{"", "unverified_subset"},
		{"invalid", "unverified_subset"},
	} {
		if got := SchemaCompatibility(tc.version); got != tc.want {
			t.Errorf("schema %q: compatibility = %q, want %q", tc.version, got, tc.want)
		}
	}
}
