package discovery

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const extendedFixture = `{"schema_version":"8.7","nodes":[{"uid":"m","mesh_role":"master","device_model":"FRITZ!Box 5690 Pro","device_mac_address":"02:00:00:00:00:01","device_friendly_name":"private-fixture-alias","ip_addresses":[{"value":"10.123.0.1/24"}],"metrics":{"wan_counters":{"bytes":{"rx":9007199254740993,"tx":0}},"latency_measurement":{"status_code":"SUCCESS","rt_latency":1234}},"node_interfaces":[{"uid":"ap","type":"WLAN","mac_address":"02:00:00:00:01:01","current_channel":36,"current_channel_info":{"primary_freq":5180000,"channel_width":"80 MHz"},"radio_id":[1],"supported_streams_tx":[["80 MHz",2]],"anpi":255,"node_links":[{"uid":"l","type":"WLAN","state":"CONNECTED","node_1_uid":"m","node_2_uid":"s","node_interface_1_uid":"ap","node_interface_2_uid":"sta","max_data_rate_tx":866000,"cur_data_rate_rx":1000,"rx_rcpi":255}]}]},{"uid":"s","mesh_role":"slave","device_model":"FRITZ!Repeater 6000","device_mac_address":"02:00:00:00:00:02","ip_addresses":[{"value":"10.123.0.2/24"}],"node_interfaces":[{"uid":"sta","type":"WLAN","mac_address":"02:00:00:00:01:02","current_channel":36,"current_channel_info":{"primary_freq":5180000,"channel_width":"40 MHz"}}]}]}`

func captureExtendedFixture(t *testing.T, raw, address string) *ExtendedReport {
	t.Helper()
	key := make([]byte, 32)
	at := time.Now().UTC()
	mesh, err := ParseMesh([]byte(raw), key, at)
	if err != nil {
		t.Fatal(err)
	}
	r := NewExtendedReport()
	r.CaptureMesh([]byte(raw), mesh, key, address, "FRITZ!Box 5690 Pro", at, time.Millisecond)
	return r
}

func TestExtendedScopedFieldsAndPrivacy(t *testing.T) {
	r := captureExtendedFixture(t, extendedFixture, "10.123.0.1")
	if len(r.Devices) != 2 || len(r.PrivateNames) != 1 {
		t.Fatalf("unexpected evidence counts: %d / %d", len(r.Devices), len(r.PrivateNames))
	}
	master := r.BoundDevice("10.123.0.1", "FRITZ!Box 5690 Pro")
	find := func(field string) ExtendedField {
		for _, f := range r.Fields {
			if f.DeviceID == master && f.Field == field {
				return f
			}
		}
		t.Fatalf("missing field %s", field)
		return ExtendedField{}
	}
	for field, want := range map[string]string{"wan_bytes_rx": "9007199254740993", "wan_bytes_tx": "0", "latency_rtt": "1234", "radio_channel_width": "80 MHz", "max_data_rate_tx": "866000", "supported_streams_tx": "80 MHz: 2"} {
		if got := find(field); got.State != "reported" || got.Value != want {
			t.Errorf("%s: %+v", field, got)
		}
	}
	for _, field := range []string{"anpi", "rx_rcpi"} {
		if f := find(field); f.State != "unknown" || f.Value != "" {
			t.Errorf("sentinel exposed: %+v", f)
		}
	}
	peers := r.PeerTargets("10.123.0.1", "FRITZ!Box 5690 Pro", "02:00:00:00:01:01", "36")
	if len(peers) != 1 || peers[0].MAC != "02:00:00:00:01:02" || !r.BeginPeer(peers[0]) || r.BeginPeer(peers[0]) {
		t.Fatal("peer binding or duplicate prevention failed")
	}
	r.PeerResult(peers[0], "verified_read", "associated_peer_not_radio", "0", time.Now(), time.Millisecond)
	r.Finalize()
	if f := find("peer_channel_width"); f.State != "unknown" || f.Value != "" || f.Scope != "peer" {
		t.Fatalf("zero width reported: %+v", f)
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"private-fixture-alias", "10.123.0.", "02:00:00:"} {
		if strings.Contains(string(b), private) {
			t.Fatal("private evidence in safe export")
		}
	}
}

func TestExtendedRejectsUnboundMasterAndPeer(t *testing.T) {
	r := captureExtendedFixture(t, extendedFixture, "10.123.0.9")
	if r.MeshState != "unverified" || len(r.Fields) != 0 {
		t.Fatal("unbound master accepted")
	}
	r = captureExtendedFixture(t, extendedFixture, "10.123.0.1")
	if len(r.PeerTargets("10.123.0.1", "FRITZ!Box 5690 Pro", "02:00:00:00:01:09", "36")) != 0 || len(r.PeerTargets("10.123.0.1", "FRITZ!Repeater 6000", "02:00:00:00:01:01", "36")) != 0 {
		t.Fatal("unbound peer accepted")
	}
	r = captureExtendedFixture(t, strings.Replace(extendedFixture, `"mac_address":"02:00:00:00:01:02"`, `"mac_address":"02:00:00:00:01:01"`, 1), "10.123.0.1")
	if len(r.peers) != 0 {
		t.Fatal("duplicate interface MAC accepted")
	}
}

func TestExtendedLocalMLDAliasRequiresConcreteServiceChannel(t *testing.T) {
	raw := strings.Replace(extendedFixture, `"node_interfaces":[{"uid":"ap"`, `"node_interfaces":[{"uid":"aggregate","type":"WLAN","mac_address":"02:00:00:00:01:01","opmode":"AP_MLD"},{"uid":"ap"`, 1)
	r := captureExtendedFixture(t, raw, "10.123.0.1")
	if got := r.PeerTargets("10.123.0.1", "FRITZ!Box 5690 Pro", "02:00:00:00:01:01", "40"); len(got) != 0 {
		t.Fatal("mismatched service channel accepted")
	}
	if got := r.PeerTargets("10.123.0.1", "FRITZ!Box 5690 Pro", "02:00:00:00:01:01", "36"); len(got) != 1 || got[0].MAC != "02:00:00:00:01:02" {
		t.Fatalf("concrete AP endpoint not resolved: %v", len(got))
	}
	if got := r.PeerTargets("10.123.0.2", "FRITZ!Repeater 6000", "02:00:00:00:01:02", "36"); len(got) != 0 {
		t.Fatal("ambiguous remote MLD MAC accepted")
	}
	r.Finalize()
	candidate := false
	for _, f := range r.Fields {
		if f.Field == "peer_identity_diagnostic" && f.Limit == "remote_mld_alias_candidate" && f.State == "not_tested" && f.Value == "" {
			candidate = true
		}
	}
	if !candidate {
		t.Fatal("missing diagnostic-only MLD alias classification")
	}
	for _, f := range r.Fields {
		if f.Field == "peer_channel_width" && f.State == "not_tested" && f.DeviceID == r.BoundDevice("10.123.0.2", "FRITZ!Repeater 6000") && f.Limit == "peer_mac_ambiguous" {
			return
		}
	}
	t.Fatal("missing explicit peer ambiguity reason")
}

func TestExtendedRejectsConcreteDuplicateAndChannelMismatch(t *testing.T) {
	for _, raw := range []string{
		strings.Replace(extendedFixture, `"node_interfaces":[{"uid":"ap"`, `"node_interfaces":[{"uid":"duplicate","type":"WLAN","mac_address":"02:00:00:00:01:01","opmode":"AP","current_channel":36,"current_channel_info":{"primary_freq":5180000}},{"uid":"ap"`, 1),
		strings.Replace(extendedFixture, `"primary_freq":5180000,"channel_width":"40 MHz"`, `"primary_freq":5200000,"channel_width":"40 MHz"`, 1),
	} {
		r := captureExtendedFixture(t, raw, "10.123.0.1")
		if len(r.peers) != 0 {
			t.Fatal("ambiguous endpoint accepted")
		}
	}
	r := captureExtendedFixture(t, extendedFixture, "10.123.0.1")
	if len(r.PeerTargets("10.123.0.1", "FRITZ!Box 5690 Pro", "02:00:00:00:01:01", "")) != 0 {
		t.Fatal("missing service channel accepted")
	}
	r.Finalize()
	for _, f := range r.Fields {
		if f.Field == "peer_channel_width" && f.DeviceID == r.BoundDevice("10.123.0.1", "FRITZ!Box 5690 Pro") && f.Limit == "service_channel_missing_or_mismatch" {
			return
		}
	}
	t.Fatal("missing service channel reason")
}

func TestExtendedLatencyReportedAge(t *testing.T) {
	key := make([]byte, 32)
	at := time.UnixMilli(1800000000000).UTC()
	for _, tc := range []struct {
		stamp, want, state string
	}{
		{"1799999996000", "4000", "reported"},
		{"1800000000001", "", "unknown"},
		{"0", "", "unknown"},
	} {
		raw := strings.Replace(extendedFixture, `"rt_latency":1234`, `"rt_latency":1234,"timestamp":`+tc.stamp, 1)
		mesh, err := ParseMesh([]byte(raw), key, at)
		if err != nil {
			t.Fatal(err)
		}
		r := NewExtendedReport()
		r.CaptureMesh([]byte(raw), mesh, key, "10.123.0.1", "FRITZ!Box 5690 Pro", at, time.Millisecond)
		found := false
		for _, f := range r.Fields {
			if f.DeviceID == r.BoundDevice("10.123.0.1", "FRITZ!Box 5690 Pro") && f.Field == "latency_reported_age" {
				found = true
				if f.State != tc.state || f.Value != tc.want || f.Limit != "clock_alignment_unverified" {
					t.Fatalf("unexpected timestamp age: %+v", f)
				}
			}
		}
		if !found {
			t.Fatal("age evidence missing")
		}
	}
}
