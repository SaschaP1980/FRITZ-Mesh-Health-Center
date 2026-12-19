package webui

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
)

func TestLANPasswordRotation(t *testing.T) {
	dir := t.TempDir()
	initial, certPath, err := InitLAN(dir)
	if err != nil {
		t.Fatal(err)
	}
	access, err := LoadLAN(dir)
	if err != nil || !access.initialPassword() {
		t.Fatal("initial password state missing", err)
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
		t.Error("unexpected mesh operation")
		return app.Result{}
	}, nil, access)
	if err != nil {
		t.Fatal(err)
	}
	defer ui.Stop()
	server := &http.Server{Handler: ui, TLSConfig: access.TLSConfig()}
	go server.ServeTLS(l, "", "")
	defer server.Close()
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
	defer client.CloseIdleConnections()
	base := fmt.Sprintf("https://127.0.0.1:%d", port)
	call := func(method, path, password, token, origin string, body any) (int, map[string]any) {
		t.Helper()
		raw, _ := json.Marshal(body)
		r, err := http.NewRequest(method, base+path, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if password != "" {
			r.SetBasicAuth("admin", password)
		}
		r.Header.Set("X-FMHC-Token", token)
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var result map[string]any
		if res.StatusCode == http.StatusOK {
			if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
				t.Fatal(err)
			}
		}
		return res.StatusCode, result
	}
	code, session := call("GET", "/api/session", initial, "", "", nil)
	if code != 200 || session["server_mode"].(map[string]any)["initial_password"] != true {
		t.Fatal("initial session flag missing")
	}
	token := session["token"].(string)
	next := "Synthetic passphrase 01"
	body := func(current, password, confirmation string) map[string]string {
		return map[string]string{"current": current, "password": password, "confirmation": confirmation}
	}
	path := "/api/admin/password"
	for _, tc := range []struct {
		password, token, origin string
		body                    any
		want                    int
	}{
		{"", token, base, body(initial, next, next), 401},
		{initial, "", base, body(initial, next, next), 403},
		{initial, token, "https://foreign.invalid", body(initial, next, next), 403},
		{initial, token, base, body("wrong", next, next), 403},
		{initial, token, base, body(initial, "short", "short"), 400},
		{initial, token, base, body(initial, next, "mismatch"), 400},
		{initial, token, base, body(initial, initial, initial), 400},
		{initial, token, base, body(initial, strings.Repeat("x", 257), strings.Repeat("x", 257)), 400},
	} {
		if code, _ := call("POST", path, tc.password, tc.token, tc.origin, tc.body); code != tc.want {
			t.Fatalf("rejected change: got %d want %d", code, tc.want)
		}
	}
	// Simulated persistence conflict: never exchange the live verifier on failure.
	statePath := filepath.Join(dir, lanDirectory, lanStateFile)
	original, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(statePath, append(append([]byte(nil), original...), ' '), 0600); err != nil {
		t.Fatal(err)
	}
	if code, _ = call("POST", path, initial, token, base, body(initial, next, next)); code != 500 {
		t.Fatal("storage conflict not rejected", code)
	}
	if code, _ = call("GET", "/api/session", initial, "", "", nil); code != 200 {
		t.Fatal("failed change invalidated old password")
	}
	if err = os.WriteFile(statePath, original, 0600); err != nil {
		t.Fatal(err)
	}
	if code, session = call("POST", path, initial, token, base, body(initial, next, next)); code != 200 || session["changed"] != true {
		t.Fatal("rotation failed", code)
	}
	if code, session = call("GET", "/api/session", next, "", "", nil); code != 200 || session["server_mode"].(map[string]any)["initial_password"] != false {
		t.Fatal("new password not immediately active")
	}
	if code, _ = call("GET", "/api/session", initial, "", "", nil); code != 401 {
		t.Fatal("old password still accepted")
	}
	if code, _ = call("GET", "/api/status", next, token, "", nil); code != 200 {
		t.Fatal("new password lost authorized API access")
	}
	reloaded, err := LoadLAN(dir)
	if err != nil || reloaded.initialPassword() {
		t.Fatal("reload of changed verifier failed", err)
	}
	req, _ := http.NewRequest("GET", base, nil)
	req.SetBasicAuth("admin", next)
	if !reloaded.authorized(req) {
		t.Fatal("new password not persistent")
	}
	req.SetBasicAuth("admin", initial)
	if reloaded.authorized(req) {
		t.Fatal("old password accepted after restart")
	}
	raw, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	var saved lanState
	if json.Unmarshal(raw, &saved) != nil || saved.Version != 2 || !validLANVerifier(saved) || bytes.Contains(raw, []byte(next)) || bytes.Contains(raw, []byte(initial)) {
		t.Fatal("invalid persisted password state")
	}
	caAfter, err := os.ReadFile(certPath)
	if err != nil || !bytes.Equal(ca, caAfter) || !bytes.Equal(reloaded.ca.Raw, access.ca.Raw) {
		t.Fatal("CA changed during password rotation")
	}
	second := "Second synthetic passphrase"
	if code, _ = call("POST", path, next, token, base, body(next, second, second)); code != 200 {
		t.Fatal("second rotation failed", code)
	}
	if code, _ = call("GET", "/api/session", next, "", "", nil); code != 401 {
		t.Fatal("previous custom password accepted")
	}
	if code, _ = call("GET", "/api/session", second, "", "", nil); code != 200 {
		t.Fatal("second password not active")
	}
}

func TestLANPasswordChangeUnavailableOnHTTP(t *testing.T) {
	ui, err := New("127.0.0.1:8080", func(context.Context, app.Config, func(app.Progress)) app.Result { return app.Result{} }, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ui.Stop()
	req := httptest.NewRequest("POST", "http://127.0.0.1:8080/api/admin/password", strings.NewReader("{}"))
	req.RemoteAddr = "127.0.0.1:20000"
	req.Header.Set("Origin", "http://127.0.0.1:8080")
	req.Header.Set("X-FMHC-Token", ui.token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	ui.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatal("administrator change exposed in HTTP mode", rec.Code)
	}
}
