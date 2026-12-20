package tr064

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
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

type reconnectFixtureTransport func(*http.Request) (*http.Response, error)

func (f reconnectFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestReadOnlyReconnectTrace(t *testing.T) {
	const mac = "02:11:22:33:44:55"
	const uid = "wlan" + mac
	ip := netip.MustParseAddr("10.123.0.22")
	base, _ := url.Parse("https://10.123.0.1:443")
	station := `{"UID":"wlan02:11:22:33:44:55","mac":"02:11:22:33:44:55","state":"5","is_remote":"0","is_ap":"0","is_repeater":"0"}`
	host := `{"UID":"landevice1","mac":"02:11:22:33:44:55","ip":"10.123.0.22","wlan_UIDs":["wlan02:11:22:33:44:55"],"active":"1","wlan_station_type":"default","static_dhcp":"0","blocked":"0","forwardrules_UIDs":"","ipv6firewallrules_UIDs":""}`
	edit := `{"pid":"edit_device","data":{"dev":{"UID":"landevice1","mac":"02:11:22:33:44:55","page":{"own":"0"},"isGuest":"0","devType":"wlan","ipv4":{"dhcp":{"alwaysSameIp":"0"}},"netAccess":{"kisi":{"isDeviceBlocked":"0","profiles":{"selected":"filtprof1"}},"portRules":{"ipv4":{"exposedHost":"0","rules":[],"igd":[]},"ipv6":{"rules":[]}}}}}}`
	var calls int
	s := &WebSession{client: &Client{base: base, http: &http.Client{Transport: reconnectFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method == http.MethodDelete {
			t.Fatal("diagnosis dispatched DELETE")
		}
		var body string
		switch r.URL.Path {
		case webLANList:
			body = `{"landevice":[` + host + `]}`
		case webWLANList:
			body = `{"wlanlist":[` + station + `]}`
		case webWLANList + "/" + uid:
			body = station
		case "/data.lua":
			if r.ParseForm() != nil {
				t.Fatal("bad fixture form")
			}
			switch r.Form.Get("page") {
			case "edit_device":
				body = edit
			case "wSet":
				body = `{"pid":"wSet","data":{"wlanSettings":{"MACFilter":"0"}}}`
			default:
				t.Fatal("unexpected page")
			}
		default:
			t.Fatal("unexpected path")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}}, sid: "0123456789abcdef"}
	trace := &ReconnectTrace{}
	ctx := WithReconnectTrace(context.Background(), trace, "master")
	p, err := s.QualifyReconnectClient(ctx, mac, netip.Addr{}, false, true)
	if err != nil || p == nil || p.ip != ip {
		t.Fatalf("fixture qualification without Mesh IPv4 failed: %v", err)
	}
	out := s.CheckReconnect(WithReconnectTrace(ctx, trace, "local_recheck"), p, true)
	if out.Reason != "reconnect_diagnostic_ready" || out.Attempted || s.reconnectUsed || calls != 12 {
		t.Fatalf("read-only result: %+v, calls=%d", out, calls)
	}
	var found bool
	for _, step := range trace.Steps {
		if step.Step == "station_selection" && step.Outcome == "pass" && step.Counts != nil && step.Counts.Active == 1 {
			found = true
		}
		if step.Outcome != "pass" {
			t.Fatalf("unexpected failure: %+v", step)
		}
	}
	raw, _ := json.Marshal(trace)
	if !found || strings.Contains(string(raw), mac) || strings.Contains(string(raw), s.sid) || strings.Contains(string(raw), ip.String()) {
		t.Fatal("missing counts or private evidence leaked")
	}
}

func TestReconnectTraceBoundAndPrivacy(t *testing.T) {
	trace := &ReconnectTrace{}
	ctx := WithReconnectTrace(context.Background(), trace, "master")
	TraceReconnect(ctx, "host_correlation", errors.New("private-address-10.123.0.22"))
	TraceReconnect(ctx, "private_step", nil)
	for i := 0; i < ReconnectTraceLimit+5; i++ {
		TraceReconnect(ctx, "station_selection", nil)
	}
	if len(trace.Steps) != ReconnectTraceLimit || !trace.Truncated || trace.Steps[0].Reason != "invalid_response" {
		t.Fatal("trace bound or safe error class failed")
	}
	raw, _ := json.Marshal(trace)
	if strings.Contains(string(raw), "private") {
		t.Fatal("private raw error or unapproved step leaked")
	}
}

func TestReconnectRemoteHostHistory(t *testing.T) {
	const mac = "02:11:22:33:44:55"
	const uid = "wlan" + mac + "-01234567"
	ip := netip.MustParseAddr("10.123.0.22")
	base, _ := url.Parse("https://10.123.0.1:443")
	station := `{"UID":"wlan02:11:22:33:44:55-01234567","mac":"02:11:22:33:44:55","state":"5","is_remote":"1","is_ap":"0","is_repeater":"0"}`
	host := `{"UID":"landevice1","mac":"02:11:22:33:44:55","ip":"10.123.0.22","wlan_UIDs":["wlan02:11:22:33:44:55","wlan02:11:22:33:44:55-01234567"],"active":"1","wlan_station_type":"default","static_dhcp":"0","blocked":"0","forwardrules_UIDs":"","ipv6firewallrules_UIDs":""}`
	edit := `{"pid":"edit_device","data":{"dev":{"UID":"landevice1","mac":"02:11:22:33:44:55","page":{"own":"0"},"isGuest":"0","devType":"wlan","ipv4":{"dhcp":{"alwaysSameIp":"0"}},"netAccess":{"kisi":{"isDeviceBlocked":"0","profiles":{"selected":"filtprof1"}},"portRules":{"ipv4":{"exposedHost":"0","rules":[],"igd":[]},"ipv6":{"rules":[]}}}}}}`
	inactive := `{"UID":"wlan02:11:22:33:44:55","mac":"02:11:22:33:44:55","state":"0","is_remote":"0","is_ap":"0","is_repeater":"0"}`
	var calls int
	s := &WebSession{client: &Client{base: base, http: &http.Client{Transport: reconnectFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method == http.MethodDelete {
			t.Fatal("diagnosis dispatched DELETE")
		}
		var body string
		switch r.URL.Path {
		case webLANList:
			body = `{"landevice":[` + host + `]}`
		case webWLANList:
			body = `{"wlanlist":[` + inactive + `,` + station + `]}`
		case webWLANList + "/" + uid:
			body = station
		case "/data.lua":
			if r.ParseForm() != nil {
				t.Fatal("bad fixture form")
			}
			switch r.Form.Get("page") {
			case "edit_device":
				body = edit
			case "wSet":
				body = `{"pid":"wSet","data":{"wlanSettings":{"MACFilter":"0"}}}`
			default:
				t.Fatal("unexpected page")
			}
		default:
			t.Fatal("unexpected path")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}}, sid: "0123456789abcdef"}
	trace := &ReconnectTrace{}
	ctx := WithReconnectTrace(context.Background(), trace, "master")
	p, err := s.QualifyReconnectClient(ctx, mac, ip, true, true)
	if err != nil {
		t.Fatalf("fixture qualification failed: %v", err)
	}
	if p == nil || p.uid != uid || !p.remote || s.reconnectUsed || calls != 5 {
		t.Fatal("remote qualification did not retain the active identity")
	}
}

func TestReconnectHostHistoryGuards(t *testing.T) {
	const mac = "02:11:22:33:44:55"
	const local = "wlan" + mac
	const uid = local + "-01234567"
	const unknown = local + "-89abcdef"
	ip := netip.MustParseAddr("10.123.0.22")
	history := map[string]bool{local: true}
	host := func(refs any) reconnectObject {
		return reconnectObject{"UID": "landevice1", "mac": mac, "ip": ip.String(), "wlan_UIDs": refs, "active": "1", "wlan_station_type": "default", "static_dhcp": "0", "blocked": "0", "forwardrules_UIDs": "", "ipv6firewallrules_UIDs": ""}
	}
	for _, tc := range []struct {
		name   string
		refs   any
		reason string
	}{
		{"active_only", []any{uid}, ""},
		{"historical_first", []any{local, uid}, ""},
		{"historical_last", []any{uid, local}, ""},
		{"zero", "", "host_wlan_uid_count"},
		{"missing_active", []any{local}, "host_wlan_uid_mismatch"},
		{"unknown", []any{uid, unknown}, "host_wlan_uid_unknown"},
		{"foreign", []any{uid, "wlan02:11:22:33:44:66"}, "host_wlan_uid_unknown"},
		{"duplicate", []any{uid, uid}, "host_wlan_uid_format"},
		{"malformed", []any{uid, "invalid"}, "host_wlan_uid_format"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stats := &HostUIDCounts{}
			row, err := reconnectHostWithHistory([]reconnectObject{host(tc.refs)}, mac, uid, ip, true, history, stats)
			if tc.reason == "" {
				if err != nil || row == nil || !stats.ActivePresent || stats.Active != 1 || stats.Unknown != 0 || stats.Total != stats.Active+stats.Inactive {
					t.Fatalf("valid references rejected: %v, %+v", err, stats)
				}
			} else if err == nil || err.Error() != tc.reason || row != nil {
				t.Fatalf("expected %s, got %v", tc.reason, err)
			}
		})
	}
	if _, err := reconnectHost([]reconnectObject{host([]any{uid, local})}, mac, uid, ip, true); err == nil {
		t.Fatal("strict local cardinality changed")
	}
	other := host([]any{local})
	other["UID"], other["mac"], other["ip"] = "landevice2", "02:11:22:33:44:66", "10.123.0.23"
	for _, rows := range [][]reconnectObject{{host([]any{uid, local}), other}, {other, host([]any{uid, local})}} {
		if _, err := reconnectHostWithHistory(rows, mac, uid, ip, true, history, nil); err == nil {
			t.Fatal("conflicting host reference accepted")
		}
	}
	for _, key := range []string{"active", "static_dhcp", "blocked", "wlan_station_type", "mac", "ip"} {
		row := host([]any{uid, local})
		row[key] = "unexpected"
		if _, err := reconnectHostWithHistory([]reconnectObject{row}, mac, uid, ip, true, history, nil); err == nil {
			t.Fatalf("host safety guard weakened: %s", key)
		}
	}
}

func TestReconnectHostUIDTracePrivacy(t *testing.T) {
	trace := &ReconnectTrace{}
	ctx := WithReconnectTrace(context.Background(), trace, "master")
	traceHostUIDs(ctx, preflightReject("host_wlan_uid_unknown"), &HostUIDCounts{Total: 3, Active: 1, Inactive: 1, Unknown: 1, ActivePresent: true, available: true})
	if len(trace.Steps) != 1 || trace.Steps[0].HostUIDs == nil || trace.Steps[0].HostUIDs.Unknown != 1 || trace.Steps[0].Outcome != "fail" {
		t.Fatal("missing host UID diagnostic")
	}
	raw, _ := json.Marshal(trace)
	if strings.Contains(string(raw), "available") || !strings.Contains(string(raw), `"host_uids":{"total":3,"active":1,"inactive":1,"unknown":1,"active_present":true}`) {
		t.Fatalf("unexpected anonymous host UID projection: %s", raw)
	}
}

func TestReconnectHostWithoutMeshIPv4(t *testing.T) {
	const mac = "02:11:22:33:44:55"
	const uid = "wlan" + mac
	host := func(address string) reconnectObject {
		return reconnectObject{"UID": "landevice1", "mac": mac, "ip": address, "wlan_UIDs": []any{uid}, "active": "1", "wlan_station_type": "default", "static_dhcp": "0", "blocked": "0", "forwardrules_UIDs": "", "ipv6firewallrules_UIDs": ""}
	}
	for _, address := range []string{"", "10.123.0.22"} {
		row := host(address)
		other := host("")
		other["UID"], other["mac"], other["wlan_UIDs"] = "landevice2", "02:11:22:33:44:66", []any{"wlan02:11:22:33:44:66"}
		if _, err := reconnectHost([]reconnectObject{row, other}, mac, uid, netip.Addr{}, true); err != nil {
			t.Fatalf("unique MAC/station rejected without Mesh IPv4: %v", err)
		}
		other["wlan_UIDs"] = []any{uid}
		if _, err := reconnectHost([]reconnectObject{row, other}, mac, uid, netip.Addr{}, true); err == nil {
			t.Fatal("conflicting station reference accepted")
		}
		other["wlan_UIDs"], other["ip"] = []any{"wlan02:11:22:33:44:66"}, address
		if address != "" {
			if _, err := reconnectHost([]reconnectObject{other, row}, mac, uid, netip.Addr{}, true); err == nil {
				t.Fatal("competing known host address accepted")
			}
		}
	}
	if _, err := reconnectHost([]reconnectObject{host("invalid")}, mac, uid, netip.Addr{}, true); err == nil {
		t.Fatal("invalid address treated as absent")
	}
	if _, err := reconnectHost([]reconnectObject{host("")}, mac, uid, netip.MustParseAddr("10.123.0.22"), true); err == nil {
		t.Fatal("known address mismatch accepted")
	}
}

func TestReconnectHistoricalIPReuse(t *testing.T) {
	const mac = "02:11:22:33:44:55"
	const old = "02:11:22:33:44:66"
	const uid = "wlan" + mac
	const oldUID = "wlan" + old
	const oldRemoteUID = oldUID + "-01234567"
	ip := netip.MustParseAddr("10.123.0.22")
	owner := reconnectObject{"UID": "landevice1", "mac": mac, "ip": ip.String(), "wlan_UIDs": uid, "active": "1", "wlan_station_type": "default", "static_dhcp": "0", "blocked": "0", "forwardrules_UIDs": "", "ipv6firewallrules_UIDs": ""}
	for _, tc := range []struct {
		name       string
		hostActive string
		state      string
		refs       string
		maclist    string
		want       bool
	}{
		{"inactive history", "0", "0", oldUID + "," + oldRemoteUID, old, true},
		{"active host", "1", "0", oldUID + "," + oldRemoteUID, old, false},
		{"active station", "0", "5", oldUID + "," + oldRemoteUID, old, false},
		{"unknown station state", "0", "unknown", oldUID, old, false},
		{"missing station evidence", "0", "0", oldUID + "-89abcdef", old, false},
		{"target reference", "0", "0", uid, old, false},
		{"target MAC alias", "0", "0", oldUID, old + "," + mac, false},
		{"malformed MAC list", "0", "0", oldUID, "invalid", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stale := reconnectObject{"UID": "landevice2", "mac": old, "maclist": tc.maclist, "ip": ip.String(), "active": tc.hostActive, "wlan_UIDs": tc.refs}
			stations := []reconnectObject{
				{"UID": oldUID, "mac": old, "state": tc.state, "is_ap": "0", "is_repeater": "0", "is_remote": "0"},
				{"UID": oldRemoteUID, "mac": old, "state": "0", "is_ap": "0", "is_repeater": "0", "is_remote": "0"},
				{"UID": uid, "mac": mac, "state": "5", "is_ap": "0", "is_repeater": "0", "is_remote": "0"},
			}
			for _, hosts := range [][]reconnectObject{{owner, stale}, {stale, owner}} {
				filtered, ignored := reconnectHistoricalIPHosts(hosts, stations, mac, uid, ip, nil)
				_, err := reconnectHost(filtered, mac, uid, ip, true)
				if tc.want != (ignored == 1 && err == nil) || !tc.want && err == nil {
					t.Fatalf("unexpected historical IP decision: ignored=%d err=%v", ignored, err)
				}
			}
		})
	}
}
