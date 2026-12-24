package discovery

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestWatchOptInScopeAndPrivacy(t *testing.T) {
	key := make([]byte, 32)
	at := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	read := func(raw string, scope []WatchIdentity) *WatchSnapshot {
		t.Helper()
		mesh, err := ParseMesh([]byte(raw), key, at)
		if err != nil {
			t.Fatal(err)
		}
		s, err := ParseWatchedClients([]byte(raw), key, mesh, mesh.Devices[0].ID, at, scope)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	manual := parseClientFixture(t, clientFixture)
	if !manual.Rows[0].WatchEligible {
		t.Fatal("qualified WLAN cannot opt in")
	}
	id := WatchIdentity{MasterID: manual.MasterID, ClientID: manual.Rows[0].ID}
	if read(clientFixture, nil) != nil {
		t.Fatal("default OFF violated")
	}
	raw := strings.Replace(clientFixture, "\n]}", ",{\"uid\":\"iot\",\"device_mac_address\":\"02:00:00:00:00:03\",\"device_friendly_name\":\"UNSELECTED_IOT\"}\n]}", 1)
	s := read(raw, []WatchIdentity{id})
	if s == nil || len(s.Rows) != 1 || s.Rows[0].ClientID != id.ClientID || s.Rows[0].State != "observed" || s.Rows[0].Band != "5 GHz" {
		t.Fatal("selected client missing")
	}
	if s.Rows[0].IPv4 != "10.123.0.2" {
		t.Fatal("qualified local IPv4 missing")
	}
	b, _ := json.Marshal(s)
	for _, private := range []string{"Fixture TV", "UNSELECTED_IOT", "02:00:", "10.123.", "diagnostic_address", "association_id", "PRIVATE_INVALID_VALUE"} {
		if strings.Contains(string(b), private) {
			t.Fatalf("private evidence leaked: %s", private)
		}
	}
	if read(raw, []WatchIdentity{{MasterID: "dev-" + strings.Repeat("a", 24), ClientID: id.ClientID}}) != nil {
		t.Fatal("different mesh inherited opt-in")
	}
	changed := strings.ReplaceAll(clientFixture, "\"current_channel\":36", "\"current_channel\":1")
	changed = strings.ReplaceAll(changed, "5180000", "2412000")
	changed = strings.ReplaceAll(changed, "80 MHz", "20 MHz")
	changed = strings.ReplaceAll(changed, "10.123.0.2", "10.123.0.22")
	if s := read(changed, []WatchIdentity{id}); s.Rows[0].State != "observed" || s.Rows[0].Band != "2.4 GHz" || s.Rows[0].ClientID != id.ClientID || s.Rows[0].IPv4 != "10.123.0.22" {
		t.Fatal("same identity not correlated after band/IP change")
	}
	duplicate := strings.Replace(raw, "02:00:00:00:00:03", "02:00:00:00:00:02", 1)
	if s := read(duplicate, []WatchIdentity{id}); s.Rows[0].State != "unknown" || len(s.Rows[0].Fields) != 0 || s.Rows[0].APID != "" || s.Rows[0].IPv4 != "" {
		t.Fatal("ambiguous identity produced an observation")
	}
	disconnected := strings.Replace(clientFixture, "CONNECTED", "DISCONNECTED", 1)
	if s := read(disconnected, []WatchIdentity{id}); s.Rows[0].State != "unknown" || len(s.Rows[0].Fields) != 0 {
		t.Fatal("missing connection produced an observation")
	}
	lan := strings.ReplaceAll(clientFixture, `"type":"WLAN"`, `"type":"LAN"`)
	if s := read(lan, []WatchIdentity{id}); s.Rows[0].State != "observed" || s.Rows[0].Medium != "LAN" {
		t.Fatal("qualified LAN unavailable")
	} else {
		for _, f := range s.Rows[0].Fields {
			if strings.Contains(f.Field, "rcpi") || strings.Contains(f.Field, "rsni") {
				t.Fatal("WLAN metric on LAN")
			}
		}
	}
	if ValidWatchScope([]WatchIdentity{id, id}) {
		t.Fatal("duplicate profile accepted")
	}
}

func TestWatchConnectivityEvidence(t *testing.T) {
	key := make([]byte, 32)
	base := parseClientFixture(t, clientFixture)
	scope := []WatchIdentity{{MasterID: base.MasterID, ClientID: base.Rows[0].ID}}
	disconnected := strings.Replace(clientFixture, "CONNECTED", "DISCONNECTED", 1)
	for _, tc := range []struct{ name, raw, expected string }{
		{"connected", clientFixture, "online"},
		{"disconnected", disconnected, "offline"},
		{"unknown link", strings.Replace(clientFixture, "CONNECTED", "UNKNOWN", 1), "unknown"},
		{"unidentified endpoint", strings.Replace(disconnected, `"node_interface_2_uid":"b"`, `"node_interface_2_uid":"missing"`, 1), "unknown"},
		{"second unknown interface", strings.Replace(disconnected, `"supported_streams_tx":[["80 MHz",2]]}`, `"supported_streams_tx":[["80 MHz",2]]},{"uid":"second","type":"WLAN","mac_address":"02:00:00:00:00:13","opmode":"STATION"}`, 1), "unknown"},
		{"reconnected", strings.Replace(disconnected, "DISCONNECTED", "CONNECTED", 1), "online"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mesh, err := ParseMesh([]byte(tc.raw), key, base.AcquiredAt)
			if err != nil {
				t.Fatal(err)
			}
			s, err := ParseWatchedClients([]byte(tc.raw), key, mesh, base.MasterID, base.AcquiredAt, scope)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := json.Marshal(s.Rows[0])
			var result map[string]any
			_ = json.Unmarshal(b, &result)
			if result["connectivity"] != tc.expected {
				t.Fatalf("connectivity: got %v want %s", result["connectivity"], tc.expected)
			}
		})
	}
}
