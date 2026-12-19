package webui

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
)

func TestLANHTTPSBoundary(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadLAN(dir); err == nil {
		t.Fatal("uninitialized LAN accepted")
	}
	password, certPath, err := InitLAN(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(password) != 48 {
		t.Fatal("unexpected generated password length")
	}
	if _, _, err := InitLAN(dir); err == nil {
		t.Fatal("LAN credentials overwritten")
	}
	access, err := LoadLAN(dir)
	if err != nil {
		t.Fatal(err)
	}
	ca, err := os.ReadFile(certPath)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		t.Fatal("invalid CA")
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	ui, err := NewLAN(port, func(context.Context, app.Config, func(app.Progress)) app.Result {
		t.Error("unexpected device operation")
		return app.Result{}
	}, nil, access)
	if err != nil {
		t.Fatal(err)
	}
	defer ui.Stop()
	server := &http.Server{Handler: ui, TLSConfig: access.TLSConfig(), ReadHeaderTimeout: time.Second}
	go server.ServeTLS(l, "", "")
	defer server.Close()
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}
	defer client.CloseIdleConnections()
	base := fmt.Sprintf("https://127.0.0.1:%d", port)
	request := func(method, path, host, origin, pw, token string) (int, map[string]any) {
		t.Helper()
		r, err := http.NewRequest(method, base+path, strings.NewReader(`{"confirmed":false}`))
		if err != nil {
			t.Fatal(err)
		}
		if host != "" {
			r.Host = host
		}
		if pw != "" {
			r.SetBasicAuth("admin", pw)
		}
		r.Header.Set("Origin", origin)
		r.Header.Set("X-FMHC-Token", token)
		r.Header.Set("Content-Type", "application/json")
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var body map[string]any
		if path == "/api/session" && res.StatusCode == 200 {
			if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
		}
		return res.StatusCode, body
	}
	for _, path := range []string{"/", "/app.js", "/api/session", "/api/status", "/api/export/history"} {
		if code, _ := request("GET", path, "", "", "", ""); code != 401 {
			t.Fatalf("anonymous %s: %d", path, code)
		}
	}
	if code, _ := request("GET", "/api/session", "", "", "wrong", ""); code != 401 {
		t.Fatal("wrong password accepted")
	}
	if code, _ := request("GET", "/api/session", "rebinding.invalid", "", password, ""); code != 403 {
		t.Fatal("foreign host accepted")
	}
	code, body := request("GET", "/api/session", "", "", password, "")
	token, ok := body["token"].(string)
	if code != 200 || !ok || len(token) != 64 {
		t.Fatal("authenticated session failed")
	}
	tests := []struct {
		method, path, origin, password, token string
		want                                  int
	}{
		{"GET", "/api/status", "", password, token, 200},
		{"GET", "/api/status", "", password, "", 403},
		{"GET", "/api/status", "", "", token, 401},
		{"GET", "/api/session?x=y", "", password, "", 403},
		{"GET", "/api/session", "https://evil.invalid", password, "", 403},
		{"POST", "/api/shutdown", "", password, token, 403},
		{"POST", "/api/shutdown", "https://evil.invalid", password, token, 403},
		{"POST", "/api/shutdown", base, password, "", 403},
		{"POST", "/api/profile/load", base, password, token, 403},
		{"POST", "/api/inspect-certificate", base, password, token, 400},
	}
	for _, tc := range tests {
		if code, _ := request(tc.method, tc.path, "", tc.origin, tc.password, tc.token); code != tc.want {
			t.Errorf("%s %s: got %d want %d", tc.method, tc.path, code, tc.want)
		}
	}
	// An unrelated trust store must not authenticate this server.
	untrusted := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: x509.NewCertPool(), MinVersion: tls.VersionTLS12}}}
	defer untrusted.CloseIdleConnections()
	if res, err := untrusted.Get(base + "/"); err == nil {
		res.Body.Close()
		t.Fatal("untrusted CA accepted")
	}
}

func TestLANRequestHostRejectsNonTLS(t *testing.T) {
	r, err := http.NewRequest("GET", "http://127.0.0.1:8080/", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.RemoteAddr = "127.0.0.1:12345"
	r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080}))
	if lanRequestHost(r, "8080") {
		t.Fatal("plaintext accepted")
	}
	r.TLS = &tls.ConnectionState{}
	if !lanRequestHost(r, "8080") {
		t.Fatal("valid loopback TLS rejected")
	}
	r.RemoteAddr = "203.0.113.1:12345"
	if lanRequestHost(r, "8080") {
		t.Fatal("non-local source accepted")
	}
}

func TestLANWildcardPrivateIPv4(t *testing.T) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	var ip net.IP
	for _, addr := range addrs {
		if n, ok := addr.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			ip = n.IP
			break
		}
	}
	if ip == nil {
		t.Skip("no private IPv4 interface on this runner")
	}
	dir := t.TempDir()
	password, certPath, err := InitLAN(dir)
	if err != nil {
		t.Fatal(err)
	}
	access, err := LoadLAN(dir)
	if err != nil {
		t.Fatal(err)
	}
	ca, err := os.ReadFile(certPath)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		t.Fatal("invalid CA")
	}
	l, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	ui, err := NewLAN(port, func(context.Context, app.Config, func(app.Progress)) app.Result {
		t.Error("unexpected device operation")
		return app.Result{}
	}, nil, access)
	if err != nil {
		t.Fatal(err)
	}
	defer ui.Stop()
	server := &http.Server{Handler: ui, TLSConfig: access.TLSConfig(), ReadHeaderTimeout: time.Second}
	go server.ServeTLS(l, "", "")
	defer server.Close()
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}
	defer client.CloseIdleConnections()
	base := fmt.Sprintf("https://%s:%d", ip.String(), port)
	r, err := http.NewRequest("GET", base+"/api/session", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.SetBasicAuth("admin", password)
	res, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("private IPv4 wildcard request: %d", res.StatusCode)
	}
	var session struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&session); err != nil || len(session.Token) != 64 {
		t.Fatal("authenticated LAN session missing")
	}
}
