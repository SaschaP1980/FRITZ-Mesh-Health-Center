package discovery

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const clientFixture = `{
  "schema_version":"8.7","nodes":[
  {"uid":"m","mesh_role":"master","device_model":"FRITZ!Box 5690 Pro","device_mac_address":"02:00:00:00:00:01","node_interfaces":[
    {"uid":"a","type":"WLAN","mac_address":"02:00:00:00:00:11","opmode":"AP","current_channel":36,"current_channel_info":{"primary_freq":5180000,"channel_width":"80 MHz"},"node_links":[
      {"uid":"l","type":"WLAN","state":"CONNECTED","node_1_uid":"m","node_2_uid":"c","node_interface_1_uid":"a","node_interface_2_uid":"b","cur_data_rate_tx":585000,"cur_data_rate_rx":234000,"max_data_rate_tx":866000,"max_data_rate_rx":866000,"tx_rcpi":-73,"rx_rsni":255}
    ]}
  ]},
  {"uid":"c","mesh_role":"unknown","is_meshed":false,"device_mac_address":"02:00:00:00:00:02","device_friendly_name":"Fixture TV","ip_addresses":[{"value":"10.123.0.2"}],"node_interfaces":[
    {"uid":"b","type":"WLAN","mac_address":"02:00:00:00:00:12","opmode":"STATION","current_channel":36,"current_channel_info":{"primary_freq":5180000},"11k_friendly":true,"11v_friendly":"PRIVATE_INVALID_VALUE","phymodes":["ac"],"supported_streams_tx":[["80 MHz",2]]}
  ]}
]}`

func parseClientFixture(t *testing.T, raw string) *ClientSnapshot {
	t.Helper()
	key := make([]byte, 32)
	at := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	mesh, err := ParseMesh([]byte(raw), key, at)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := ParseClients([]byte(raw), key, mesh, mesh.Devices[0].ID, at)
	if err != nil {
		t.Fatal(err)
	}
	if len(mesh.Devices) != 1 {
		t.Fatal("client polluted infrastructure")
	}
	return snap
}

func TestClientSnapshotDirectionAndPrivacy(t *testing.T) {
	s := parseClientFixture(t, clientFixture)
	if len(s.Rows) != 1 || s.Rows[0].Name != "Fixture TV" || s.Rows[0].Band != "5 GHz" || !s.Rows[0].QueryReady {
		t.Fatal("unexpected client association")
	}
	r := &s.Rows[0]
	check := func(name, value, direction, state string) {
		t.Helper()
		for _, f := range r.Fields {
			if f.Field == name && f.Value == value && f.Direction == direction && f.State == state {
				return
			}
		}
		t.Fatalf("missing field %s", name)
	}
	check("cur_data_rate_tx", "585000", "ap_to_client", "reported")
	check("cur_data_rate_rx", "234000", "client_to_ap", "reported")
	check("tx_rcpi", "-73", "ap_to_client", "reported")
	check("rx_rsni", "", "client_to_ap", "unknown")
	check("peer_channel_width", "", "", "not_tested")
	check("11v_friendly", "", "client_interface", "unknown")
	check("supported_streams_tx", "2", "client_tx", "reported")
	q := ClientSelection{ID: r.ID, MasterID: s.MasterID, APID: r.APID, Band: r.Band, AssociationID: r.AssociationID}
	if s.Selected(q) != r {
		t.Fatal("exact scope not selected")
	}
	q.AssociationID = s.MasterID
	if s.Selected(q) != nil {
		t.Fatal("changed BSSID/STA scope accepted")
	}
	q.AssociationID = r.AssociationID
	q.Band = "2.4 GHz"
	if s.Selected(q) != nil {
		t.Fatal("changed band accepted")
	}
	if r.ObserveAssociation(map[string]string{"NewX_AVM-DE_ChannelWidth": "80"}, s.AcquiredAt) {
		t.Fatal("unconfirmed association accepted")
	}
	if !r.ObserveAssociation(map[string]string{"NewAssociatedDeviceAuthState": "1", "NewX_AVM-DE_ChannelWidth": "80", "NewX_AVM-DE_Speed": "585", "NewX_AVM-DE_SignalStrength": "73", "Unrecognized": "PRIVATE_INVALID_VALUE"}, s.AcquiredAt) {
		t.Fatal("valid association rejected")
	}
	check("peer_channel_width", "80", "", "verified_read")
	check("peer_speed_raw", "585", "", "verified_read")
	check("peer_signal_strength_raw", "73", "", "verified_read")
	b, err := json.Marshal(s)
	if err != nil || strings.Contains(string(b), "02:00:") || strings.Contains(string(b), "10.123.") || strings.Contains(string(b), "PRIVATE_INVALID_VALUE") {
		t.Fatal("private raw evidence escaped projection")
	}
}

func TestClientSnapshotBandAndAmbiguity(t *testing.T) {
	bad := strings.Replace(clientFixture, "\"current_channel\":36,\"current_channel_info\":{\"primary_freq\":5180000},\"11k_friendly\"", "\"current_channel\":1,\"current_channel_info\":{\"primary_freq\":2412000},\"11k_friendly\"", 1)
	s := parseClientFixture(t, bad)
	if len(s.Rows) != 1 || s.Rows[0].Band != "unknown" || s.Rows[0].QueryReady {
		t.Fatal("conflicting channel context accepted")
	}
	duplicate := strings.Replace(clientFixture, "\"mac_address\":\"02:00:00:00:00:12\"", "\"mac_address\":\"02:00:00:00:00:11\"", 1)
	s = parseClientFixture(t, duplicate)
	if s.Rows[0].QueryReady {
		t.Fatal("shared interface MAC accepted")
	}
	disconnected := strings.Replace(clientFixture, "\"state\":\"CONNECTED\"", "\"state\":\"DISCONNECTED\"", 1)
	s = parseClientFixture(t, disconnected)
	if s.Rows[0].State == "observed" || s.Rows[0].QueryReady || len(s.Rows[0].Fields) != 0 {
		t.Fatal("disconnected association treated as observed")
	}
}

func TestClientRoleAndOptionalFields(t *testing.T) {
	optional := strings.Replace(clientFixture, `"mesh_role":"unknown","is_meshed":false,`, "", 1)
	if s := parseClientFixture(t, optional); len(s.Rows) != 1 || !s.Rows[0].QueryReady {
		t.Fatal("documented optional role lost the observed client")
	}
	meshed := strings.Replace(clientFixture, `"is_meshed":false`, `"is_meshed":true`, 1)
	if s := parseClientFixture(t, meshed); len(s.Rows) != 0 {
		t.Fatal("unknown meshed infrastructure included as client")
	}
	guest := strings.Replace(clientFixture, `"value":"10.123.0.2"`, `"value":"10.123.0.2","attributes":["GUEST"]`, 1)
	if s := parseClientFixture(t, guest); len(s.Rows) != 1 || s.Rows[0].QueryReady {
		t.Fatal("guest association was authorized for supplemental read")
	}
	mlo := strings.Replace(clientFixture, `"opmode":"STATION"`, `"opmode":"STATION","link_id":1`, 1)
	if s := parseClientFixture(t, mlo); len(s.Rows) != 1 || s.Rows[0].QueryReady {
		t.Fatal("unqualified MLO association allowed supplemental read")
	}
}

func TestClientMissingAssociationAndLANApplicability(t *testing.T) {
	disconnected := strings.Replace(clientFixture, `"state":"CONNECTED"`, `"state":"DISCONNECTED"`, 1)
	s := parseClientFixture(t, disconnected)
	if len(s.Rows) != 1 || s.Rows[0].State != "association_missing" || s.Rows[0].QueryReady {
		t.Fatal("CP5.1: absent connected link must not be classified as ambiguous")
	}
	lan := strings.ReplaceAll(clientFixture, `"type":"WLAN"`, `"type":"LAN"`)
	s = parseClientFixture(t, lan)
	if len(s.Rows) != 1 || s.Rows[0].Medium != "LAN" || s.Rows[0].State != "observed" || s.Rows[0].QueryReady {
		t.Fatal("CP5.1: LAN association lost")
	}
	for _, f := range s.Rows[0].Fields {
		if f.Field == "peer_channel_width" || f.Field == "negotiated_standard" || f.Field == "active_streams_tx" || f.Field == "wmm" {
			t.Fatal("CP5.1: WLAN-only placeholders on LAN")
		}
	}
}

func TestCP52AssociationReasonEvidence(t *testing.T) {
	s := parseClientFixture(t, strings.Replace(clientFixture, `"opmode":"STATION"`, `"opmode":"STATION","link_id":1`, 1))
	b, err := json.Marshal(s.Rows[0])
	if err != nil || s.Rows[0].QueryReady || !strings.Contains(string(b), "mlo_scope_unqualified") {
		t.Fatal("CP5.2: blocked association lacks concrete safe reason")
	}
}

func TestCP53MLOSeparateRoleEvidence(t *testing.T) {
	s := parseClientFixture(t, strings.Replace(clientFixture, `"opmode":"STATION"`, `"opmode":"STATION","link_id":1`, 1))
	b, err := json.Marshal(s.Rows[0])
	if err != nil || s.Rows[0].QueryReady || !strings.Contains(string(b), "client_link_id_present") || !strings.Contains(string(b), "ap_link_id_absent") {
		t.Fatal("CP5.3: distinguish AP and client MLO link-ID evidence without weakening gate")
	}
}

func TestAD01LocalAddressBinding(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		want bool
	}{
		{"unique", clientFixture, true},
		{"duplicate owner", strings.Replace(clientFixture, `"mesh_role":"master",`, `"mesh_role":"master","ip_addresses":[{"value":"10.123.0.2/24"}],`, 1), false},
		{"multiple", strings.Replace(clientFixture, `{"value":"10.123.0.2"}`, `{"value":"10.123.0.2"},{"value":"10.123.0.3"}`, 1), false},
		{"public", strings.Replace(clientFixture, "10.123.0.2", "192.0.2.2", 1), false},
		{"broadcast-like", strings.Replace(clientFixture, "10.123.0.2", "10.123.0.255", 1), false},
		{"guest", strings.Replace(clientFixture, `{"value":"10.123.0.2"}`, `{"value":"10.123.0.2","attributes":["GUEST"]}`, 1), false},
		{"management", strings.Replace(clientFixture, `{"value":"10.123.0.2"}`, `{"value":"10.123.0.2","attributes":["MANAGEMENT"]}`, 1), false},
		{"mlo", strings.Replace(clientFixture, `"opmode":"STATION"`, `"opmode":"STATION","link_id":1`, 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := parseClientFixture(t, tc.raw)
			r := s.Rows[0]
			if r.TestReady != tc.want || r.DiagnosticAddress.IsValid() != tc.want {
				t.Fatal("incorrect active test address binding")
			}
			b, err := json.Marshal(s)
			if err != nil || strings.Contains(string(b), "10.123.") || strings.Contains(string(b), "192.0.2.") {
				t.Fatal("active address escaped local projection")
			}
		})
	}
}

func TestReconnectEligibilityWithoutIPv4(t *testing.T) {
	for _, tc := range []struct {
		name      string
		addresses string
		want      bool
	}{
		{"missing", "[]", true},
		{"IPv6 only", `[{"value":"fd00::2"}]`, true},
		{"valid IPv4", `[{"value":"10.123.0.2"}]`, true},
		{"conflicting IPv4", `[{"value":"10.123.0.2"},{"value":"10.123.0.3"}]`, false},
		{"management", `[{"value":"10.123.0.2","attributes":["MANAGEMENT"]}]`, false},
		{"guest", `[{"value":"fd00::2","attributes":["GUEST"]}]`, false},
		{"invalid", `[{"value":"invalid"}]`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := strings.Replace(clientFixture, `"device_mac_address":"02:00:00:00:00:02"`, `"device_mac_address":"02:00:00:00:00:12"`, 1)
			raw = strings.Replace(raw, `[{"value":"10.123.0.2"}]`, tc.addresses, 1)
			s := parseClientFixture(t, raw)
			if len(s.Rows) != 1 || s.Rows[0].ReconnectEligible != tc.want {
				t.Fatalf("unexpected reconnect eligibility: %+v", s.Rows)
			}
			if tc.name == "missing" && s.Rows[0].TestReady {
				t.Fatal("missing IP enabled ping testing")
			}
		})
	}
}

func TestClientMLDMonitoringScope(t *testing.T) {
	regular := strings.Replace(clientFixture, `"opmode":"AP","current_channel"`, `"opmode":"AP","mld_mac_address":"02:00:00:00:00:11","link_id":0,"current_channel"`, 1)
	aggregate := `,{"uid":"aggregate","type":"WLAN","mac_address":"02:00:00:00:00:11","opmode":"AP_MLD"}`
	raw := strings.Replace(regular, "\n  ]},", aggregate+"\n  ]},", 1)
	for _, tc := range []struct {
		name, raw string
		want      bool
	}{
		{"explicit same-node affiliation", raw, true},
		{"missing affiliation", strings.Replace(raw, `"mld_mac_address":"02:00:00:00:00:11",`, "", 1), false},
		{"wrong affiliation", strings.Replace(raw, `"mld_mac_address":"02:00:00:00:00:11"`, `"mld_mac_address":"02:00:00:00:00:99"`, 1), false},
		{"two ordinary APs", strings.Replace(raw, "AP_MLD", "AP", 1), false},
		{"duplicate UID", strings.Replace(raw, `"uid":"aggregate"`, `"uid":"a"`, 1), false},
		{"client MLO", strings.Replace(raw, `"opmode":"STATION"`, `"opmode":"STATION","link_id":1`, 1), false},
		{"guest", strings.Replace(raw, `"value":"10.123.0.2"`, `"value":"10.123.0.2","attributes":["GUEST"]`, 1), false},
		{"no connected link", strings.Replace(raw, "CONNECTED", "DISCONNECTED", 1), false},
		{"missing AP link ID", strings.Replace(raw, `"link_id":0,`, "", 1), false},
		{"invalid channel", strings.Replace(raw, `"current_channel":36`, `"current_channel":0`, 1), false},
		{"missing link endpoint", strings.Replace(raw, `"node_interface_2_uid":"b"`, `"node_interface_2_uid":"absent"`, 1), false},
		{"duplicate client interface MAC", strings.Replace(raw, `"uid":"aggregate","type":"WLAN","mac_address":"02:00:00:00:00:11"`, `"uid":"aggregate","type":"WLAN","mac_address":"02:00:00:00:00:12"`, 1), false},
		{"UID change within snapshot", strings.ReplaceAll(strings.ReplaceAll(raw, `"a"`, `"ap-new"`), `"b"`, `"client-new"`), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := parseClientFixture(t, tc.raw)
			if len(s.Rows) != 1 {
				t.Fatal("unexpected candidate count")
			}
			row := s.Rows[0]
			if tc.name == "missing affiliation" && row.Connectivity != "online" {
				t.Fatal("explicit mesh connection lost")
			}
			if row.WatchEligible != tc.want {
				t.Fatalf("watch eligibility %v want %v", row.WatchEligible, tc.want)
			}
			if row.QueryReady || row.ReconnectEligible {
				t.Fatal("MLD association unexpectedly authorizes query or reconnect")
			}
		})
	}
}
