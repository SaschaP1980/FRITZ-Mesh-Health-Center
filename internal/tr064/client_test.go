package tr064

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"syscall"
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

func TestProductionTLSAndDigestBoundaryWithLoopbackFixture(t *testing.T) {
	const service = "urn:dslforum-org:service:DeviceInfo:1"
	var challenges, authenticated, redirects, followed atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/upnp/control/deviceinfo":
			if r.Method != "POST" || r.Header.Get("SOAPAction") != "\""+service+"#GetInfo\"" {
				t.Error("unexpected SOAP request")
			}
			auth := r.Header.Get("Authorization")
			if auth == "" {
				challenges.Add(1)
				w.Header().Set("WWW-Authenticate", `Digest realm="fixture", nonce="test-nonce", algorithm=SHA-256, qop="auth"`)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			authenticated.Add(1)
			if !strings.HasPrefix(auth, "Digest ") || !strings.Contains(auth, "qop=auth") || strings.Contains(auth, "fixture-password") {
				t.Error("unsafe or incorrect authentication header")
			}
			w.Write([]byte(`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:GetInfoResponse xmlns:u="` + service + `"><NewUpTime>123</NewUpTime></u:GetInfoResponse></s:Body></s:Envelope>`))
		case "/tr64desc.xml":
			redirects.Add(1)
			http.Redirect(w, r, "/should-not-follow", http.StatusFound)
		default:
			followed.Add(1)
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()
	sum := sha256.Sum256(srv.Certificate().Raw)
	validPin := hex.EncodeToString(sum[:])
	ctx := context.Background()
	newFixtureClient := func(pin string) *Client {
		t.Helper()
		c, err := New(ctx, "https://10.123.0.1:49443", Credentials{"fixture-user", "fixture-password"}, pin)
		if err != nil {
			t.Fatal(err)
		}
		// Only the dial target is replaced for this test. All production
		// TLS, auth, redirect and response checks remain active.
		c.http.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
		}
		t.Cleanup(c.Close)
		return c
	}
	s := Service{Type: service, ControlURL: "/upnp/control/deviceinfo", Actions: []Action{{Name: "GetInfo"}}}
	cUntrusted := newFixtureClient("")
	if _, _, err := cUntrusted.Read(ctx, s, "GetInfo"); !errors.Is(err, ErrTLSUntrusted) && !errors.Is(err, ErrTLSHostname) && !errors.Is(err, ErrTLSCertificate) {
		t.Fatalf("untrusted TLS classification: %v", err)
	}
	cMismatch := newFixtureClient(strings.Repeat("0", 64))
	if _, _, err := cMismatch.Read(ctx, s, "GetInfo"); !errors.Is(err, ErrPinMismatch) {
		t.Fatalf("pin mismatch classification: %v", err)
	}
	if challenges.Load() != 0 || authenticated.Load() != 0 {
		t.Fatal("HTTP reached untrusted peer")
	}
	c := newFixtureClient(validPin)
	m, _, err := c.Read(ctx, s, "GetInfo")
	if err != nil || m["NewUpTime"] != "123" || challenges.Load() != 1 || authenticated.Load() != 1 {
		t.Fatalf("pinned digest read failed: %v", err)
	}
	if c.TrustMode() != "https_pinned" {
		t.Fatal("wrong trust mode")
	}
	if _, err := c.request(ctx, "GET", "/tr64desc.xml", "", nil, false); !errors.Is(err, ErrRedirect) {
		t.Fatalf("redirect classification: %v", err)
	}
	if redirects.Load() != 1 || followed.Load() != 0 {
		t.Fatal("redirect destination reached")
	}
}

func TestClientRejectsUnapprovedEndpointBeforeDial(t *testing.T) {
	ctx := context.Background()
	for _, endpoint := range []string{"https://192.0.2.1:49443", "https://127.0.0.1:49443", "https://10.123.0.1:443", "https://10.123.0.1:49443/path", "https://user@10.123.0.1:49443"} {
		if c, err := New(ctx, endpoint, Credentials{}, ""); err == nil {
			c.Close()
			t.Fatalf("unapproved endpoint accepted: %s", endpoint)
		}
	}
	if c, err := New(ctx, "http://10.123.0.1:49000", Credentials{"fixture-user", "fixture-password"}, ""); !errors.Is(err, ErrAuth) {
		if c != nil {
			c.Close()
		}
		t.Fatal("credential downgrade not rejected")
	}
}

func TestHTTPFailureClassAndRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect.xml" {
			http.Redirect(w, r, "/tr64desc.xml", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	h := srv.Client()
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return ErrRedirect }
	c := &Client{base: u, http: h}
	if _, err := c.request(context.Background(), "GET", "/tr64desc.xml", "", nil, false); err == nil || err.Error() != "http_service_unavailable" {
		t.Errorf("HTTP failure classification: %v", err)
	}
	if _, err := c.request(context.Background(), "GET", "/redirect.xml", "", nil, false); !errors.Is(err, ErrRedirect) {
		t.Fatalf("redirect classification: %v", err)
	}
}

func TestTransportClassFixedVocabulary(t *testing.T) {
	cases := []struct {
		input error
		want  error
	}{
		{x509.UnknownAuthorityError{}, ErrTLSUntrusted},
		{x509.HostnameError{}, ErrTLSHostname},
		{x509.CertificateInvalidError{}, ErrTLSCertificate},
		{context.DeadlineExceeded, ErrTimeout},
		{context.Canceled, context.Canceled},
		{&net.DNSError{Err: "secret host", Name: "secret.local"}, ErrDNS},
		{&net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}, ErrRefused},
		{&url.Error{Op: "Get", URL: "https://secret.local", Err: ErrPinMismatch}, ErrPinMismatch},
		{errors.New("secret unknown transport error"), ErrTransport},
	}
	for i, tc := range cases {
		if got := TransportClass(tc.input); got != tc.want {
			t.Fatalf("case %d: unexpected classification %v", i, got)
		}
	}
}

func TestCP14AuthFailureClasses(t *testing.T) {
	for _, tc := range []struct {
		name      string
		challenge string
		user      string
		initial   int
		final     int
		want      string
		calls     int
	}{
		{"missing credentials", "Digest realm=\"fixture\", nonce=\"test\", qop=\"auth\"", "", 401, 401, "auth_credentials_missing", 1},
		{"unsupported", "Basic realm=\"fixture\"", "fixture-user", 401, 401, "auth_challenge_unsupported", 1},
		{"malformed", "Digest realm=\"fixture\"", "fixture-user", 401, 401, "auth_challenge_invalid", 1},
		{"rejected", "Digest realm=\"fixture\", nonce=\"test\", qop=\"auth\"", "fixture-user", 401, 401, "auth_digest_rejected", 2},
		{"forbidden", "", "fixture-user", 403, 403, "http_forbidden", 1},
		{"unavailable", "", "fixture-user", 503, 503, "http_service_unavailable", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				if n == 1 {
					w.Header().Set("WWW-Authenticate", tc.challenge)
					w.WriteHeader(tc.initial)
					return
				}
				w.WriteHeader(tc.final)
			}))
			defer srv.Close()
			u, _ := url.Parse(srv.URL)
			c := &Client{base: u, http: srv.Client(), credentials: Credentials{tc.user, "fixture-secret"}}
			_, err := c.request(context.Background(), "POST", "/test", "", nil, true)
			if Code(err) != tc.want || int(calls.Load()) != tc.calls {
				t.Fatalf("want %s/%d, got %s/%d", tc.want, tc.calls, Code(err), calls.Load())
			}
		})
	}
}

func TestCP14DigestEvidenceAndRetrySuppression(t *testing.T) {
	var calls, authenticated atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "" {
			authenticated.Add(1)
		}
		w.Header().Set("WWW-Authenticate", `Digest realm="private-realm", nonce="private-nonce", algorithm=SHA-256, qop="auth"`)
		w.WriteHeader(401)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	c := &Client{base: u, http: srv.Client(), credentials: Credentials{"private-user", "private-password"}}
	_, err := c.request(context.Background(), "POST", "/test", "", nil, true)
	d := c.LastAuthentication()
	if !errors.Is(err, ErrAuthRejected) || d.Outcome != "auth_digest_rejected" || d.InitialHTTPStatus != 401 || d.FinalHTTPStatus != 401 || d.Algorithm != "SHA-256" || d.QOP != "auth" || !d.RetryAttempted {
		t.Fatalf("unexpected fixed evidence %+v", d)
	}
	_, err = c.request(context.Background(), "POST", "/test", "", nil, true)
	if !errors.Is(err, ErrAuthSuppressed) || c.LastAuthentication().RetryAttempted || calls.Load() != 3 || authenticated.Load() != 1 {
		t.Fatal("terminal failure allowed another credential retry")
	}
}

func TestCP14SOAPFaultNotHTTPUnauthorized(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.Write([]byte(`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><s:Fault><faultstring>private</faultstring><detail><UPnPError xmlns="urn:schemas-upnp-org:control-1-0"><errorCode>401</errorCode><errorDescription>private</errorDescription></UPnPError></detail></s:Fault></s:Body></s:Envelope>`))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	c := &Client{base: u, http: srv.Client()}
	_, err := c.request(context.Background(), "POST", "/test", "", nil, true)
	d := c.LastAuthentication()
	if !errors.Is(err, ErrSOAPFault) || AuthTerminal(err) || d.InitialHTTPStatus != 500 || d.FinalHTTPStatus != 500 || d.SOAPFaultCode != 401 {
		t.Fatalf("fault conflated with HTTP: %+v", d)
	}
}
