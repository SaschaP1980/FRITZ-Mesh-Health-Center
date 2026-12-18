package tr064

import (
	"context"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

func TestReconnectDHCPRoleRead(t *testing.T) {
	const service = "urn:dslforum-org:service:LANHostConfigManagement:1"
	const control = "/upnp/control/lanhostconfigmgm"
	const scpd = "/lanhostconfigmgmSCPD.xml"
	const action = "<action><name>GetInfo</name><argumentList><argument><name>NewDHCPServerEnable</name><direction>out</direction></argument><argument><name>NewDHCPRelay</name><direction>out</direction></argument></argumentList></action>"
	for _, tc := range []struct {
		name, trust, path, actions, server, relay string
		services, posts                           int
		wantServer, want                          bool
	}{
		{"master", "https_pinned", control, action, "1", "0", 1, 1, true, true},
		{"ap", "https_pki", control, action, "false", "false", 1, 1, false, true},
		{"master_disabled", "https_pinned", control, action, "0", "0", 1, 1, true, false},
		{"ap_enabled", "https_pinned", control, action, "1", "0", 1, 1, false, false},
		{"relay_enabled", "https_pinned", control, action, "1", "1", 1, 1, true, false},
		{"missing_server", "https_pinned", control, action, "", "0", 1, 1, true, false},
		{"invalid_relay", "https_pinned", control, action, "1", "2", 1, 1, true, false},
		{"missing_service", "https_pinned", control, action, "1", "0", 0, 0, true, false},
		{"duplicate_service", "https_pinned", control, action, "1", "0", 2, 0, true, false},
		{"wrong_control", "https_pinned", "/upnp/control/hosts", action, "1", "0", 1, 0, true, false},
		{"wrong_action", "https_pinned", control, strings.ReplaceAll(action, "GetInfo", "SetDHCPServerEnable"), "1", "0", 1, 0, true, false},
		{"input", "https_pinned", control, strings.Replace(action, "out", "in", 1), "1", "0", 1, 0, true, false},
		{"duplicate_action", "https_pinned", control, action + action, "1", "0", 1, 0, true, false},
		{"http", "http", control, action, "1", "0", 1, 0, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, _ := url.Parse("https://10.123.0.1:49443")
			posts := 0
			c := &Client{base: base, trustMode: tc.trust, http: &http.Client{Transport: reconnectFixtureTransport(func(r *http.Request) (*http.Response, error) {
				var body string
				switch {
				case r.Method == http.MethodGet && r.URL.Path == scpd:
					body = "<scpd><actionList>" + tc.actions + "</actionList></scpd>"
				case r.Method == http.MethodPost && r.URL.Path == control && r.Header.Get("SOAPAction") == `"`+service+`#GetInfo"`:
					posts++
					body = `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:GetInfoResponse xmlns:u="` + service + `"><NewDHCPServerEnable>` + tc.server + `</NewDHCPServerEnable><NewDHCPRelay>` + tc.relay + `</NewDHCPRelay></u:GetInfoResponse></s:Body></s:Envelope>`
				default:
					t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
			})}}
			d := DeviceDescription{UDN: "synthetic-udn"}
			for i := 0; i < tc.services; i++ {
				d.Services = append(d.Services, Service{Type: service, ControlURL: tc.path, DescriptionURL: scpd})
			}
			err := c.ReconnectDHCPRole(context.Background(), d, tc.wantServer)
			if (err == nil) != tc.want || posts != tc.posts {
				t.Fatalf("role qualified=%v, POST count=%d, want %v/%d, err=%v", err == nil, posts, tc.want, tc.posts, err)
			}
		})
	}
}

func TestReconnectDHCPRoleCandidate(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*ReconnectProof, *ReconnectProof)
		want bool
	}{
		{"observed_pattern", func(_, _ *ReconnectProof) {}, true},
		{"ap_explicit_dynamic", func(_, a *ReconnectProof) { a.host["static_dhcp"] = "0" }, false},
		{"ap_null", func(_, a *ReconnectProof) { a.host["static_dhcp"] = nil }, false},
		{"master_dynamic", func(m, _ *ReconnectProof) { m.host["static_dhcp"] = "0" }, false},
		{"different_mac", func(_, a *ReconnectProof) { a.mac = "02:11:22:33:44:56" }, false},
		{"different_ip", func(_, a *ReconnectProof) { a.ip = netip.MustParseAddr("10.123.0.23") }, false},
		{"remote_ap", func(_, a *ReconnectProof) { a.remote = true }, false},
		{"local_master", func(m, _ *ReconnectProof) { m.remote = false }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &ReconnectProof{mac: "02:11:22:33:44:55", ip: netip.MustParseAddr("10.123.0.22"), remote: true, host: reconnectObject{"static_dhcp": "1"}, device: reconnectObject{"ipv4": reconnectObject{"dhcp": reconnectObject{"alwaysSameIp": "1"}}}}
			a := &ReconnectProof{mac: m.mac, ip: m.ip, host: reconnectObject{}, device: reconnectObject{"ipv4": reconnectObject{"dhcp": reconnectObject{"alwaysSameIp": "0"}}}}
			tc.edit(m, a)
			if got := m.DHCPRoleCandidate(a); got != tc.want {
				t.Fatalf("candidate=%v, want %v", got, tc.want)
			}
			if m.MatchesDHCP(a) {
				t.Fatal("candidate must not relax existing dispatch gate")
			}
		})
	}
}
