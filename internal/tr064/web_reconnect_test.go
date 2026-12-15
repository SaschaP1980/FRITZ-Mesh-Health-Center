package tr064

import (
	"context"
	"testing"
)

func TestReconnectStationDiagnostic(t *testing.T) {
	const mac = "02:11:22:33:44:55"
	for _, tc := range []struct {
		key, value, check, actual string
	}{
		{"mld_mac_addr", "00:00:00:00:00:00", "mld_mac_addr", "zero_mac"},
		{"is_remote", "1", "is_remote", "1"},
		{"state", "0", "state", "0"},
		{"is_ap", "1", "is_ap", "1"},
		{"is_repeater", "1", "is_repeater", "1"},
		{"mlo_mode", "private-raw-value", "mlo_mode", "other"},
		{"UID", "wlan02:11:22:33:44:66", "station_uid", "mismatched"},
	} {
		row := reconnectObject{"UID": "wlan" + mac, "mac": mac, "state": "5", "is_remote": "0", "is_ap": "0", "is_repeater": "0"}
		row[tc.key] = tc.value
		_, err := reconnectStation([]reconnectObject{row}, mac, false)
		d, ok := err.(*StationQualificationError)
		if !ok || d.Check != tc.check || d.Actual != tc.actual || d.Expected == "" {
			t.Fatalf("diagnostic mismatch for %s: %#v", tc.key, err)
		}
	}
}

func TestReconnectStationIdentityGuards(t *testing.T) {
	const mac = "02:11:22:33:44:55"
	const uid = "wlan02:11:22:33:44:55"
	good := func() reconnectObject {
		return reconnectObject{"UID": uid, "mac": mac, "state": "5", "is_remote": "0", "is_ap": "0", "is_repeater": "0"}
	}
	if _, err := reconnectStation([]reconnectObject{good()}, mac, false); err != nil {
		t.Fatal(err)
	}
	for key, bad := range map[string]any{"is_remote": "1", "is_ap": "1", "is_repeater": "1", "mld_mac_addr": "02:11:22:33:44:66", "mlo_mode": "1", "state": "0", "UID": "wlan02:11:22:33:44:66"} {
		row := good()
		row[key] = bad
		if _, err := reconnectStation([]reconnectObject{row}, mac, false); err == nil {
			t.Fatalf("unsafe %s accepted", key)
		}
	}
	if _, err := reconnectStation([]reconnectObject{good(), good()}, mac, false); err == nil {
		t.Fatal("duplicate accepted")
	}
	if _, err := reconnectRows([]byte(`{"wlanlist":[{"UID":"wlan02:11:22:33:44:55","UID":"wlan02:11:22:33:44:66"}]}`), "wlanlist", false); err == nil {
		t.Fatal("duplicate JSON field accepted")
	}
	s := &WebSession{}
	called := false
	if out := s.ExecuteReconnect(context.Background(), &ReconnectProof{session: s, remote: true}, true, func() bool { called = true; return true }); called || out.Attempted {
		t.Fatal("remote proof authorized dispatch")
	}
}
