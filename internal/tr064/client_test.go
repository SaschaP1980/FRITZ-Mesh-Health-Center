package tr064

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

func TestAllowlist(t *testing.T) {
	s := "urn:dslforum-org:service:DeviceInfo:1"
	if !ReadAllowed(s, "GetInfo") {
		t.Fatal("documented read denied")
	}
	for _, a := range []string{"Reboot", "SetConfig", "ResetStatistics", "GetUnknown", "GetInfoX", "GetInfo><bad"} {
		if ReadAllowed(s, a) {
			t.Fatalf("allowed %s", a)
		}
	}
	if ReadAllowed("urn:evil:service:DeviceInfo:1", "GetInfo") {
		t.Fatal("unknown namespace")
	}
	if ReadAllowed("urn:dslforum-org:service:DeviceConfig:1", "Reboot") {
		t.Fatal("reboot allowed")
	}
}

func TestPrivateAddresses(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "8.8.8.8", "169.254.169.254", "0.0.0.0", "224.0.0.1", "::1"} {
		if localAddress(netip.MustParseAddr(s)) {
			t.Fatal(s)
		}
	}
	if !localAddress(netip.MustParseAddr("10.0.0.1")) {
		t.Fatal("private denied")
	}
}

func TestUnknownActionNeverReachesNetwork(t *testing.T) {
	c := &Client{}
	_, _, e := c.Read(context.Background(), Service{Type: "urn:dslforum-org:service:DeviceConfig:1"}, "Reboot")
	if !errors.Is(e, ErrDenied) {
		t.Fatal(e)
	}
}

func TestOriginAndRedirect(t *testing.T) {
	base, _ := url.Parse("http://example.test:49000")
	c := &Client{base: base}
	for _, s := range []string{"http://other.test:49000/x", "//other.test/x", "https://example.test:49000/x", "http://example.test:80/x", "http://user@example.test:49000/x", "/x#fragment"} {
		if _, e := c.resolve(s); !errors.Is(e, ErrTarget) {
			t.Fatalf("%s: %v", s, e)
		}
	}
	if _, e := c.resolve("/tr64desc.xml"); e != nil {
		t.Fatal(e)
	}
}

func TestParser(t *testing.T) {
	d, e := ParseDescription([]byte(`<root><device><manufacturer>AVM</manufacturer><modelName>FRITZ!Box test</modelName><deviceList><device><serviceList><service><serviceType>urn:dslforum-org:service:Hosts:1</serviceType><controlURL>/upnp/control/hosts</controlURL><SCPDURL>/hosts.xml</SCPDURL></service></serviceList></device></deviceList></device></root>`))
	if e != nil || len(d.AllServices()) != 1 {
		t.Fatalf("%+v %v", d, e)
	}
	if _, e := ParseDescription([]byte("<root>")); e == nil {
		t.Fatal("malformed accepted")
	}
	if _, e := ParseActions([]byte(strings.Repeat("x", maxBody+1))); !errors.Is(e, ErrLimit) {
		t.Fatal(e)
	}
}

func TestDigest(t *testing.T) {
	h, e := digestHeader(`Digest realm="test", nonce="abc", qop="auth,auth-int", algorithm=SHA-256`, "POST", "/test", Credentials{"u", "secret-test"})
	if e != nil || !strings.Contains(h, "qop=auth") || strings.Contains(h, "secret-test") {
		t.Fatal("digest contract")
	}
	if _, e := digestHeader(`Basic realm="test"`, "GET", "/", Credentials{}); e == nil {
		t.Fatal("basic accepted")
	}
	if _, e := digestHeader(`Digest realm="test",nonce="abc",qop="auth-int"`, "POST", "/", Credentials{}); e == nil {
		t.Fatal("unsupported qop accepted")
	}
}

func TestReadMock(t *testing.T) {
	const service = "urn:dslforum-org:service:DeviceInfo:1"
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "POST" || r.Header.Get("SOAPAction") != "\""+service+"#GetInfo\"" {
			t.Error("wrong request")
		}
		w.Write([]byte(`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:GetInfoResponse xmlns:u="` + service + `"><NewUpTime>123</NewUpTime></u:GetInfoResponse></s:Body></s:Envelope>`))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	c := &Client{base: u, http: srv.Client()}
	s := Service{Type: service, ControlURL: "/upnp/control/deviceinfo", Actions: []Action{{Name: "GetInfo"}}}
	m, _, e := c.Read(context.Background(), s, "GetInfo")
	if e != nil || m["NewUpTime"] != "123" || calls != 1 {
		t.Fatalf("read failed %v", e)
	}
	_, _, e = c.Read(context.Background(), s, "Reboot")
	if !errors.Is(e, ErrDenied) || calls != 1 {
		t.Fatal("unexpected network request")
	}
}

func TestEncodedControlPathRejected(t *testing.T) {
	base, _ := url.Parse("https://example.test:49443")
	c := &Client{base: base}
	for _, path := range []string{"/upnp%2fcontrol/deviceinfo", "/upnp/control/%64eviceinfo", "/upnp/control/%2e%2e/deviceinfo"} {
		if _, err := c.resolve(path); !errors.Is(err, ErrTarget) {
			t.Fatalf("encoded path accepted: %s", path)
		}
	}
}

func TestResponseSizeAndCancellation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.Repeat("x", maxBody+1)))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	c := &Client{base: u, http: srv.Client()}
	if _, err := c.request(context.Background(), "GET", "/tr64desc.xml", "", nil, false); !errors.Is(err, ErrLimit) {
		t.Fatalf("oversized response: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.request(ctx, "GET", "/tr64desc.xml", "", nil, false); err == nil {
		t.Fatal("cancelled request succeeded")
	}
}

func TestLANControlPathMatchesAdvertisedEndpoint(t *testing.T) {
	const service = "urn:dslforum-org:service:LANEthernetInterfaceConfig:1"
	if !controlAllowed(service, "/upnp/control/lanethernetifcfg") {
		t.Fatal("documented LAN service endpoint rejected")
	}
	if controlAllowed(service, "/upnp/control/deviceconfig") {
		t.Fatal("unrelated control endpoint accepted")
	}
}
