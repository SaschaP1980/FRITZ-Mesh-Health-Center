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

func TestReconnectReservedDHCPReadOnly(t *testing.T) {
	for _, tc := range []struct {
		name, host, ui string
		allowed        bool
	}{
		{"reserved", `"1"`, `"1"`, true},
		{"dynamic", `"0"`, `"0"`, true},
		{"boolean", "true", "true", true},
		{"mixed", `"1"`, "true", true},
		{"numeric", "1", "1", true},
		{"host_conflict", `"1"`, `"0"`, false},
		{"ui_conflict", `"0"`, `"1"`, false},
		{"host_missing", "", `"1"`, false},
		{"ui_missing", `"1"`, "", false},
		{"host_invalid", "2", `"1"`, false},
		{"ui_invalid", `"1"`, "2", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkReconnectDHCP(t, tc.host, tc.ui, tc.allowed, true)
		})
	}
}

func checkReconnectDHCP(t *testing.T, hostFlag, uiFlag string, allowed, strict bool) {
	const mac = "02:11:22:33:44:55"
	const uid = "wlan" + mac
	ip := netip.MustParseAddr("10.123.0.22")
	base, _ := url.Parse("https://10.123.0.1:443")
	station := `{"UID":"wlan02:11:22:33:44:55","mac":"02:11:22:33:44:55","state":"5","is_remote":"0","is_ap":"0","is_repeater":"0"}`
	host := `{"UID":"landevice1","mac":"02:11:22:33:44:55","ip":"10.123.0.22","wlan_UIDs":["wlan02:11:22:33:44:55"],"active":"1","wlan_station_type":"default","static_dhcp":"1","blocked":"0","forwardrules_UIDs":"","ipv6firewallrules_UIDs":""}`
	edit := `{"pid":"edit_device","data":{"dev":{"UID":"landevice1","mac":"02:11:22:33:44:55","page":{"own":"0"},"isGuest":"0","devType":"wlan","ipv4":{"dhcp":{"alwaysSameIp":"1"}},"netAccess":{"kisi":{"isDeviceBlocked":"0","profiles":{"selected":"filtprof1"}},"portRules":{"ipv4":{"exposedHost":"0","rules":[],"igd":[]},"ipv6":{"rules":[]}}}}}}`
	if hostFlag == "" {
		host = strings.Replace(host, `"static_dhcp":"1",`, "", 1)
	} else {
		host = strings.Replace(host, `"static_dhcp":"1"`, `"static_dhcp":`+hostFlag, 1)
	}
	if uiFlag == "" {
		edit = strings.Replace(edit, `"alwaysSameIp":"1"`, "", 1)
	} else {
		edit = strings.Replace(edit, `"alwaysSameIp":"1"`, `"alwaysSameIp":`+uiFlag, 1)
	}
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
	p, err := s.QualifyReconnectClient(ctx, mac, ip, false, strict)
	if !allowed {
		if err == nil || p != nil || s.reconnectUsed {
			t.Fatal("unsafe DHCP evidence qualified")
		}
		want := "reconnect_dhcp_evidence_conflicting"
		if hostFlag == "" || uiFlag == "" {
			want = "reconnect_dhcp_evidence_missing"
		} else if hostFlag == "2" || uiFlag == "2" || hostFlag == "null" {
			want = "reconnect_dhcp_evidence_invalid"
		}
		if err.Error() != want {
			t.Fatalf("DHCP rejection = %v, want %s", err, want)
		}
		return
	}
	if err != nil {
		t.Fatalf("fixture qualification failed: %v", err)
	}
	out := s.CheckReconnect(WithReconnectTrace(ctx, trace, "local_recheck"), p, strict)
	if out.Reason != "reconnect_diagnostic_ready" || out.Attempted || s.reconnectUsed || calls != 12 {
		t.Fatalf("read-only result: %+v, calls=%d", out, calls)
	}
}

func TestReconnectAPDHCPEvidence(t *testing.T) {
	t.Run("dynamic_null_host", func(t *testing.T) {
		checkReconnectDHCP(t, "null", `"0"`, false, false)
	})
	checkReconnectDHCP(t, "", `"0"`, true, false)
	t.Run("reserved", func(t *testing.T) {
		checkReconnectDHCP(t, `"1"`, `"1"`, true, false)
	})
	t.Run("reserved_missing_host", func(t *testing.T) {
		checkReconnectDHCP(t, "", `"1"`, false, false)
	})
	t.Run("dynamic_conflict", func(t *testing.T) {
		checkReconnectDHCP(t, `"0"`, `"1"`, false, false)
	})
}

func TestReconnectDHCPAgreement(t *testing.T) {
	proof := func(host, ui any) *ReconnectProof {
		return &ReconnectProof{
			mac:    "02:11:22:33:44:55",
			ip:     netip.MustParseAddr("10.123.0.22"),
			host:   reconnectObject{"static_dhcp": host},
			device: reconnectObject{"ipv4": reconnectObject{"dhcp": reconnectObject{"alwaysSameIp": ui}}},
		}
	}
	for _, tc := range []struct {
		name string
		a, b *ReconnectProof
		want bool
	}{
		{"dynamic", proof("0", "0"), proof("0", "0"), true},
		{"dynamic_ap_exception", proof("0", "0"), &ReconnectProof{mac: "02:11:22:33:44:55", ip: netip.MustParseAddr("10.123.0.22"), host: reconnectObject{}, device: reconnectObject{"ipv4": reconnectObject{"dhcp": reconnectObject{"alwaysSameIp": "0"}}}}, true},
		{"dynamic_ap_null", proof("0", "0"), proof(nil, "0"), false},
		{"dynamic_ap_invalid", proof("0", "0"), proof("2", "0"), false},
		{"dynamic_ap_conflict", proof("0", "0"), proof("1", "0"), false},
		{"dynamic_master_conflict", proof("1", "0"), proof("0", "0"), false},
		{"dynamic_master_missing", proof(nil, "0"), proof("0", "0"), false},
		{"reserved", proof("1", "1"), proof(true, true), true},
		{"reserved_dynamic", proof("1", "1"), proof("0", "0"), false},
		{"dynamic_reserved", proof("0", "0"), proof("1", "1"), false},
		{"reserved_missing_host", proof("1", "1"), proof(nil, "1"), false},
		{"missing_ui", proof("1", "1"), proof("1", nil), false},
		{"missing_proof", proof("1", "1"), nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.a.MatchesDHCP(tc.b); got != tc.want {
				t.Fatalf("DHCP agreement = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestReconnectReservedSettingsDigest(t *testing.T) {
	for _, tc := range []struct {
		name, before, after string
	}{
		{"profile", "filtprof1", "filtprof2"},
		{"display_name", "synthetic-before", "synthetic-after"},
		{"dns_name", "synthetic-before", "synthetic-after"},
		{"ip", "10.123.0.22", "10.123.0.23"},
		{"dhcp", "1", "0"},
		{"dynamic_ip", "10.123.0.22", "10.123.0.23"},
		{"station_uid", "wlan02:11:22:33:44:55", "wlan02:11:22:33:44:55-12345678"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, _ := url.Parse("https://10.123.0.1:443")
			value := tc.before
			s := &WebSession{client: &Client{base: base, http: &http.Client{Transport: reconnectFixtureTransport(func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodDelete {
					t.Fatal("settings read dispatched DELETE")
				}
				if r.ParseForm() != nil {
					t.Fatal("bad fixture form")
				}
				body := `{"pid":"wSet","data":{"wlanSettings":{"MACFilter":"0"}}}`
				if r.Form.Get("page") == "edit_device" {
					body = `{"pid":"edit_device","data":{"dev":{"UID":"landevice1","mac":"02:11:22:33:44:55","page":{"own":"0"},"isGuest":"0","devType":"wlan","ipv4":{"dhcp":{"alwaysSameIp":"1"}},"name":{"displayName":"display","dnsName":"dns"},"netAccess":{"kisi":{"isDeviceBlocked":"0","profiles":{"selected":"filtprof1"}},"portRules":{"ipv4":{"exposedHost":"0","rules":[],"igd":[]},"ipv6":{"rules":[]}}}}}}`
					switch tc.name {
					case "profile":
						body = strings.Replace(body, "filtprof1", value, 1)
					case "display_name":
						body = strings.Replace(body, `"display"`, `"`+value+`"`, 1)
					case "dns_name":
						body = strings.Replace(body, `"dns"`, `"`+value+`"`, 1)
					case "dhcp":
						body = strings.Replace(body, `"alwaysSameIp":"1"`, `"alwaysSameIp":"`+value+`"`, 1)
					case "dynamic_ip":
						body = strings.Replace(body, `"alwaysSameIp":"1"`, `"alwaysSameIp":"0"`, 1)
					}
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
			})}}, sid: "0123456789abcdef"}
			host := reconnectObject{"UID": "landevice1", "static_dhcp": "1", "ip": "10.123.0.22"}
			if tc.name == "dynamic_ip" {
				host["static_dhcp"] = "0"
			}
			if tc.name == "station_uid" {
				host["wlan_UIDs"] = []any{value}
			}
			var protectedBefore, protectedAfter [32]byte
			_, before, err := s.reconnectSettings(context.Background(), host, "02:11:22:33:44:55", true, &protectedBefore)
			if err != nil {
				t.Fatal(err)
			}
			value = tc.after
			if tc.name == "ip" || tc.name == "dynamic_ip" {
				host["ip"] = value
			}
			if tc.name == "dhcp" {
				host["static_dhcp"] = value
			}
			if tc.name == "station_uid" {
				host["wlan_UIDs"] = []any{value}
			}
			_, after, err := s.reconnectSettings(context.Background(), host, "02:11:22:33:44:55", true, &protectedAfter)
			runtimeOnly := tc.name == "dynamic_ip" || tc.name == "station_uid"
			if err != nil || before == after || (protectedBefore == protectedAfter) != runtimeOnly || s.reconnectUsed {
				t.Fatalf("protected settings change not detected: %v", err)
			}
		})
	}
}

func TestReconnectDHCPAgreementTracePrivacy(t *testing.T) {
	trace := &ReconnectTrace{}
	ctx := WithReconnectTrace(context.Background(), trace, "ap")
	TraceReconnect(ctx, "dhcp_agreement", nil)
	TraceReconnect(ctx, "dhcp_agreement", errors.New("reconnect_dhcp_evidence_conflicting"))
	const secret = "synthetic-private-02:11:22:33:44:55-10.123.0.22"
	TraceReconnect(ctx, "dhcp_agreement", errors.New(secret))
	TraceReconnect(ctx, secret, nil)
	if len(trace.Steps) != 3 || trace.Steps[0].Outcome != "pass" || trace.Steps[1].Outcome != "fail" || trace.Steps[1].Reason != "reconnect_dhcp_evidence_conflicting" || trace.Steps[2].Outcome != "fail" {
		t.Fatal("unexpected DHCP trace classification")
	}
	data, err := json.Marshal(trace)
	if err != nil || strings.Contains(string(data), "synthetic-private") || strings.Contains(string(data), "02:11:22:33:44:55") || strings.Contains(string(data), "10.123.0.22") {
		t.Fatal("private evidence in DHCP trace")
	}
}

func TestReconnectDHCPAgreementEvidence(t *testing.T) {
	trace := &ReconnectTrace{}
	ctx := WithReconnectTrace(context.Background(), trace, "ap")
	master := &ReconnectProof{host: reconnectObject{"static_dhcp": "1"}, device: reconnectObject{"ipv4": reconnectObject{"dhcp": reconnectObject{"alwaysSameIp": true}}}}
	ap := &ReconnectProof{host: reconnectObject{}, device: reconnectObject{"ipv4": reconnectObject{"dhcp": reconnectObject{"alwaysSameIp": "0"}}}}
	TraceReconnectDHCPAgreement(ctx, master, ap, errors.New("reconnect_dhcp_evidence_conflicting"))
	data, err := json.Marshal(trace)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"master_host":"reserved"`, `"master_ui":"reserved"`, `"ap_host":"missing"`, `"ap_ui":"dynamic"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("missing normalized evidence %s", want)
		}
	}
	ap.host["static_dhcp"] = nil
	ap.device = reconnectObject{"ipv4": reconnectObject{"dhcp": reconnectObject{"alwaysSameIp": "synthetic-private"}}}
	TraceReconnectDHCPAgreement(ctx, master, ap, errors.New("reconnect_dhcp_evidence_conflicting"))
	data, err = json.Marshal(trace)
	if err != nil || strings.Contains(string(data), "synthetic-private") || !strings.Contains(string(data), `"ap_host":"invalid"`) || !strings.Contains(string(data), `"ap_ui":"invalid"`) {
		t.Fatal("invalid evidence classification or privacy failure")
	}
}

func TestReconnectDHCPRoleReadAllowlist(t *testing.T) {
	const service = "urn:dslforum-org:service:LANHostConfigManagement:1"
	for _, tc := range []struct {
		service, action string
		want            bool
	}{
		{service, "GetInfo", true},
		{service, "GetDHCPServerEnable", false},
		{service, "SetDHCPServerEnable", false},
		{service, "SetDHCPRelay", false},
		{service, "SetIPInterface", false},
		{service, "GetUnknown", false},
		{"urn:dslforum-org:service:LANHostConfigManagement:2", "GetInfo", false},
	} {
		t.Run(tc.service+"/"+tc.action, func(t *testing.T) {
			if got := ReadAllowed(tc.service, tc.action); got != tc.want {
				t.Fatalf("read allowed = %v, want %v", got, tc.want)
			}
		})
	}
}
