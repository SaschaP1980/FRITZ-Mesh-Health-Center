package tr064

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func q5WLANService(t *testing.T) Service {
	t.Helper()
	actions, err := ParseActions([]byte(`<scpd><actionList><action><name>X_AVM-DE_GetWLANDeviceListPath</name><argumentList><argument><name>NewX_AVM-DE_WLANDeviceListPath</name><direction>out</direction></argument></argumentList></action></actionList></scpd>`))
	if err != nil {
		t.Fatal(err)
	}
	return Service{Type: "urn:dslforum-org:service:WLANConfiguration:1", ControlURL: "/upnp/control/wlanconfig1", Actions: actions}
}

func TestQ5WLANListDedicatedContract(t *testing.T) {
	s := q5WLANService(t)
	if !WLANDeviceListAllowed(s) || ReadAllowed(s.Type, wlanListAction) {
		t.Fatal("dedicated contract missing or generic authority widened")
	}
	for _, bad := range []Service{
		{Type: "urn:dslforum-org:service:WLANConfiguration:4", ControlURL: s.ControlURL, Actions: s.Actions},
		{Type: s.Type, ControlURL: "/upnp/control/deviceconfig", Actions: s.Actions},
		{Type: s.Type, ControlURL: s.ControlURL, Actions: append(append([]Action{}, s.Actions...), s.Actions...)},
		{Type: s.Type, ControlURL: s.ControlURL, Actions: []Action{{Name: wlanListAction}}},
	} {
		if WLANDeviceListAllowed(bad) {
			t.Fatal("invalid contract accepted")
		}
	}
	c := &Client{}
	if _, ops, err := c.ReadWLANDeviceList(context.Background(), s); !errors.Is(err, ErrDenied) || ops != 0 {
		t.Fatal("untrusted request reached dispatch")
	}
}

func TestQ5WLANListOriginAndResponsePath(t *testing.T) {
	s := q5WLANService(t)
	for _, tc := range []struct {
		name, path string
		want       bool
	}{
		{"valid_sid", "/wlandevicelist.lua?sid=1234567890abcdef", true},
		{"valid_no_query", "/wlandevicelist.lua", true},
		{"external", "https://example.invalid/wlandevicelist.lua", false},
		{"network_path", "//example.invalid/wlandevicelist.lua", false},
		{"other_lua", "/meshlist.lua?sid=123", false},
		{"encoded", "/wlande%76icelist.lua", false},
		{"traversal", "/wlandevicelist.lua/../meshlist.lua", false},
		{"fragment", "/wlandevicelist.lua#fragment", false},
		{"extra_query", "/wlandevicelist.lua?sid=123&x=1", false},
		{"duplicate_sid", "/wlandevicelist.lua?sid=123&sid=456", false},
		{"encoded_sid", "/wlandevicelist.lua?sid=%31", false},
		{"oversize_sid", "/wlandevicelist.lua?sid=" + strings.Repeat("a", 129), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var posts, gets atomic.Int32
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Method == "POST" {
					posts.Add(1)
					body, _ := io.ReadAll(req.Body)
					if req.URL.Path != s.ControlURL || req.Header.Get("SOAPAction") != "\""+s.Type+"#"+wlanListAction+"\"" ||
						!strings.Contains(string(body), "<u:"+wlanListAction+" xmlns:u=\""+s.Type+"\"></u:"+wlanListAction+">") {
						t.Error("wrong fixed SOAP action")
					}
					_, _ = io.WriteString(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:`+wlanListAction+`Response xmlns:u="`+s.Type+`"><`+wlanListOutput+`>`)
					_ = xml.EscapeText(w, []byte(tc.path))
					_, _ = io.WriteString(w, "</"+wlanListOutput+"></u:"+wlanListAction+"Response></s:Body></s:Envelope>")
					return
				}
				gets.Add(1)
				if req.Method != "GET" || req.URL.RequestURI() != tc.path || req.Header.Get("Authorization") != "" {
					t.Error("unsafe follow-up request")
				}
				_, _ = io.WriteString(w, "<List><TotalAssociations>0</TotalAssociations></List>")
			}))
			defer srv.Close()
			u, _ := url.Parse(srv.URL)
			c := &Client{base: u, http: srv.Client(), trustMode: "https_pinned"}
			got, ops, err := c.ReadWLANDeviceList(context.Background(), s)
			if tc.want {
				if err != nil || ops != 2 || posts.Load() != 1 || gets.Load() != 1 || !strings.Contains(string(got), "<List>") {
					t.Fatal("approved read did not complete")
				}
			} else if !errors.Is(err, ErrTarget) || ops != 1 || posts.Load() != 1 || gets.Load() != 0 {
				t.Fatal("unapproved follow-up was not rejected")
			}
		})
	}
}

func TestQ6TimedListStages(t *testing.T) {
	s := q5WLANService(t)
	for _, tc := range []struct {
		name, delayed, stage string
		wantOps              int
	}{
		{"complete", "", "complete", 2},
		{"soap_timeout", "POST", "soap", 1},
		{"download_timeout", "GET", "download", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Method == tc.delayed {
					select {
					case <-req.Context().Done():
					case <-time.After(time.Second):
					}
					return
				}
				if req.Method == "POST" {
					_, _ = io.WriteString(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:`+wlanListAction+`Response xmlns:u="`+s.Type+`"><`+wlanListOutput+`>/wlandevicelist.lua?sid=12345678</`+wlanListOutput+`></u:`+wlanListAction+`Response></s:Body></s:Envelope>`)
					return
				}
				_, _ = io.WriteString(w, "<List><TotalAssociations>0</TotalAssociations></List>")
			}))
			defer srv.Close()
			u, _ := url.Parse(srv.URL)
			c := &Client{base: u, http: srv.Client(), trustMode: "https_pinned"}
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			var timing WLANListTiming
			raw, ops, err := c.ReadWLANDeviceListTimed(ctx, s, &timing)
			if ops != tc.wantOps || timing.Stage != tc.stage || timing.SOAPElapsedMS < 0 {
				t.Fatalf("wrong stage: %+v ops=%d err=%v", timing, ops, err)
			}
			if tc.delayed == "" {
				if err != nil || timing.DownloadMS < 0 || timing.ResponseBytes != len(raw) || len(raw) == 0 {
					t.Fatal("complete trace missing")
				}
			} else if err == nil || timing.ResponseBytes != 0 || (tc.delayed == "POST" && timing.DownloadMS != -1) || (tc.delayed == "GET" && timing.DownloadMS < 0) {
				t.Fatal("timeout trace fabricated a completed response")
			}
		})
	}
}
