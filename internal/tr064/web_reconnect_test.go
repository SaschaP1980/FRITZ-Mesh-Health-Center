package tr064

import (
	"context"
	"net/netip"
	"testing"
)

func TestReconnectStationZeroMLD(t *testing.T) {
	const mac = "02:11:22:33:44:55"
	for _, scope := range []struct {
		name, uid, remoteFlag string
		remote                bool
	}{
		{"local", "wlan" + mac, "0", false},
		{"remote", "wlan" + mac + "-01234567", "1", true},
	} {
		t.Run(scope.name, func(t *testing.T) {
			good := func() reconnectObject {
				return reconnectObject{"UID": scope.uid, "mac": mac, "state": "5", "is_remote": scope.remoteFlag, "is_ap": "0", "is_repeater": "0", "mld_mac_addr": "00:00:00:00:00:00", "mlo_mode": "0"}
			}
			t.Run("zero_sentinel", func(t *testing.T) {
				row := good()
				got, err := reconnectStation([]reconnectObject{row}, mac, scope.remote)
				if err != nil {
					t.Fatalf("CP4 zero MLD sentinel rejected: %v", err)
				}
				if got["UID"] != scope.uid || got["mld_mac_addr"] != "00:00:00:00:00:00" {
					t.Fatal("station identity or raw evidence changed")
				}
			})
			for _, tc := range []struct {
				name, key string
				value     any
			}{
				{"real_mld", "mld_mac_addr", "02:11:22:33:44:66"},
				{"same_mld", "mld_mac_addr", mac},
				{"broadcast", "mld_mac_addr", "ff:ff:ff:ff:ff:ff"},
				{"noncanonical_zero", "mld_mac_addr", "00-00-00-00-00-00"},
				{"malformed", "mld_mac_addr", "invalid"},
				{"whitespace", "mld_mac_addr", " "},
				{"non_scalar", "mld_mac_addr", []any{}},
				{"non_string", "mld_mac_addr", false},
				{"active_mlo", "mlo_mode", "1"},
				{"unknown_mlo", "mlo_mode", "unknown"},
				{"ap", "is_ap", "1"},
				{"repeater", "is_repeater", "1"},
				{"inactive", "state", "0"},
				{"wrong_uid", "UID", "wlan02:11:22:33:44:66"},
				{"wrong_mac", "mac", "02:11:22:33:44:66"},
				{"missing_remote", "is_remote", nil},
			} {
				t.Run(tc.name, func(t *testing.T) {
					row := good()
					row[tc.key] = tc.value
					if _, err := reconnectStation([]reconnectObject{row}, mac, scope.remote); err == nil {
						t.Fatal("unsafe station accepted with zero MLD sentinel")
					}
				})
			}
			t.Run("duplicate", func(t *testing.T) {
				if _, err := reconnectStation([]reconnectObject{good(), good()}, mac, scope.remote); err == nil {
					t.Fatal("duplicate station accepted")
				}
			})
		})
	}
}

func TestReconnectRemoteStationOrder(t *testing.T) {
	const mac = "02:11:22:33:44:55"
	const uid = "wlan" + mac + "-01234567"
	active := func() reconnectObject {
		return reconnectObject{"UID": uid, "mac": mac, "state": "5", "is_remote": "1", "is_ap": "0", "is_repeater": "0", "mld_mac_addr": "00:00:00:00:00:00", "mlo_mode": "0"}
	}
	inactive := func() reconnectObject {
		r := active()
		r["UID"], r["state"] = "wlan"+mac+"-89abcdef", "0"
		return r
	}
	for _, localHistory := range []bool{false, true} {
		for _, reverse := range []bool{false, true} {
			r := inactive()
			if localHistory {
				r["UID"], r["is_remote"] = "wlan"+mac, "0"
			}
			rows := []reconnectObject{r, active()}
			if reverse {
				rows[0], rows[1] = rows[1], rows[0]
			}
			got, err := reconnectStation(rows, mac, true)
			if err != nil || got["UID"] != uid || got["state"] != "5" {
				t.Errorf("remote history local=%t reverse=%t: active station rejected: %v", localHistory, reverse, err)
			}
		}
	}
	for _, tc := range []struct {
		name, key string
		value     any
	}{
		{"unknown_state", "state", "2"},
		{"missing_state", "state", nil},
		{"boolean_state", "state", false},
		{"active_duplicate", "state", "5"},
		{"wrong_mac", "mac", "02:11:22:33:44:66"},
		{"wrong_uid", "UID", "wlan02:11:22:33:44:66-89abcdef"},
		{"duplicate_uid", "UID", uid},
		{"mld", "mld_mac_addr", mac},
		{"mlo", "mlo_mode", "1"},
		{"ap", "is_ap", "1"},
		{"repeater", "is_repeater", "1"},
		{"unknown_scope", "is_remote", nil},
		{"scope_conflict", "is_remote", "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := inactive()
			r[tc.key] = tc.value
			for _, rows := range [][]reconnectObject{{r, active()}, {active(), r}} {
				if _, err := reconnectStation(rows, mac, true); err == nil {
					t.Fatal("unsafe historical or competing station accepted")
				}
			}
		})
	}
	if _, err := reconnectStation([]reconnectObject{inactive()}, mac, true); err == nil {
		t.Fatal("inactive-only station accepted")
	}
	local := active()
	local["UID"], local["is_remote"] = "wlan"+mac, "0"
	if _, err := reconnectStation([]reconnectObject{local, inactive()}, mac, false); err == nil {
		t.Fatal("direct/local dispatch uniqueness weakened")
	}
}

func TestReconnectStationDiagnostic(t *testing.T) {
	const mac = "02:11:22:33:44:55"
	for _, tc := range []struct {
		key, value, check, actual string
	}{
		{"mld_mac_addr", "00-00-00-00-00-00", "mld_mac_addr", "nonempty_unqualified"},
		{"mld_mac_addr", "02:11:22:33:44:66", "mld_mac_addr", "valid_mac_present"},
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

func TestReconnectStationMatchingCounts(t *testing.T) {
	const mac = "02:11:22:33:44:55"
	active := reconnectObject{"UID": "wlan" + mac + "-01234567", "mac": mac, "state": "5", "is_remote": "1", "is_ap": "0", "is_repeater": "0"}
	inactive := reconnectObject{"UID": "wlan" + mac, "mac": mac, "state": "0", "is_remote": "0", "is_ap": "0", "is_repeater": "0"}
	other := reconnectObject{"UID": "wlan" + mac + "-89abcdef", "mac": mac, "state": "2"}
	unrelated := reconnectObject{"UID": "wlan02:11:22:33:44:66", "mac": "02:11:22:33:44:66", "state": "5"}
	want := StationMatchCounts{Matching: 3, Active: 1, Inactive: 1, OtherState: 1, Local: 1, Remote: 1, UnknownScope: 1, Unqualified: 1}
	for _, rows := range [][]reconnectObject{{inactive, unrelated, active, other}, {other, active, unrelated, inactive}} {
		_, err := reconnectStation(rows, mac, true)
		d, ok := err.(*StationQualificationError)
		if !ok || d.Counts == nil || *d.Counts != want {
			t.Fatalf("unexpected matching-set counts: %#v", err)
		}
	}
	_, err := reconnectStation([]reconnectObject{inactive}, mac, true)
	d, ok := err.(*StationQualificationError)
	if !ok || d.Check != "state" || d.Actual != "0" || d.Counts == nil || d.Counts.Active != 0 || d.Counts.Inactive != 1 {
		t.Fatal("inactive-only evidence not classified")
	}
}

func TestReconnectPreflightSpecificReasons(t *testing.T) {
	const mac = "02:11:22:33:44:55"
	const uid = "wlan" + mac
	ip := netip.MustParseAddr("10.123.0.22")
	row := reconnectObject{"UID": "landevice1", "mac": mac, "ip": ip.String(), "wlan_UIDs": []any{uid, uid + "-01234567"}, "active": "1", "wlan_station_type": "default"}
	if _, err := reconnectHost([]reconnectObject{row}, mac, uid, ip, true); err == nil || err.Error() != "host_wlan_uid_count" {
		t.Errorf("host rejection lost: %v", err)
	}
	if _, err := reconnectRows([]byte(`{"wlanlist":[{"UID":"wlan02:11:22:33:44:55"},{"UID":"wlan02:11:22:33:44:55"}]}`), "wlanlist", false); err == nil || err.Error() != "list_duplicate_uid" {
		t.Errorf("list rejection lost: %v", err)
	}
}
