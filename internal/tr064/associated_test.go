package tr064

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSpecificAssociatedFixedContract(t *testing.T) {
	const service = "urn:dslforum-org:service:WLANConfiguration:1"
	const action = "GetSpecificAssociatedDeviceInfo"
	a, err := ParseActions([]byte(`<scpd><actionList><action><name>GetSpecificAssociatedDeviceInfo</name><argumentList><argument><name>NewAssociatedDeviceMACAddress</name><direction>in</direction></argument><argument><name>NewAssociatedDeviceAuthState</name><direction>out</direction></argument></argumentList></action></actionList></scpd>`))
	if err != nil {
		t.Fatal(err)
	}
	s := Service{Type: service, ControlURL: "/upnp/control/wlanconfig1", Actions: a}
	if !SpecificAssociatedAllowed(s) || ReadAllowed(service, action) {
		t.Fatal("dedicated allowlist contract")
	}
	calls := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		b, _ := io.ReadAll(r.Body)
		if r.Method != "POST" || r.URL.Path != s.ControlURL || r.Header.Get("SOAPAction") != "\""+service+"#"+action+"\"" || !strings.Contains(string(b), "<NewAssociatedDeviceMACAddress>02:00:00:00:00:01</NewAssociatedDeviceMACAddress>") {
			t.Error("unexpected SOAP request")
		}
		w.Write([]byte(`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:GetSpecificAssociatedDeviceInfoResponse xmlns:u="` + service + `"><NewAssociatedDeviceAuthState>1</NewAssociatedDeviceAuthState><NewX_AVM-DE_ChannelWidth>40</NewX_AVM-DE_ChannelWidth></u:GetSpecificAssociatedDeviceInfoResponse></s:Body></s:Envelope>`))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	c := &Client{base: u, http: srv.Client(), trustMode: "https_pinned"}
	got, err := c.ReadSpecificAssociated(context.Background(), s, "02:00:00:00:00:01")
	if err != nil || got["NewX_AVM-DE_ChannelWidth"] != "40" || calls != 1 {
		t.Fatalf("read failed: %v", err)
	}
	for _, mac := range []string{"00:00:00:00:00:00", "ff:ff:ff:ff:ff:ff", "bad<xml>"} {
		if _, err := c.ReadSpecificAssociated(context.Background(), s, mac); !errors.Is(err, ErrDenied) {
			t.Fatal("invalid address accepted")
		}
	}
	bad := s
	bad.Actions = append(append([]Action{}, a...), a...)
	if SpecificAssociatedAllowed(bad) {
		t.Fatal("ambiguous action accepted")
	}
	bad = s
	bad.ControlURL = "/upnp/control/deviceconfig"
	if SpecificAssociatedAllowed(bad) {
		t.Fatal("wrong control path accepted")
	}
	c.trustMode = "http_unverified"
	if _, err := c.ReadSpecificAssociated(context.Background(), s, "02:00:00:00:00:01"); !errors.Is(err, ErrDenied) || calls != 1 {
		t.Fatal("untrusted request reached network")
	}
}
