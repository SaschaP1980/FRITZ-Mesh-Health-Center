package webui

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

// New is only available to isolated handler tests; no production caller can
// construct a web server without the configured administrator access.
func New(host string, run RunFunc, exit func()) (*Server, error) {
	return newServer(host, run, exit)
}

func TestHTTPBoundary(t *testing.T) {
	calls := make(chan bool, 1)
	s, e := New("127.0.0.1:12345", func(context.Context, app.Config, func(app.Progress)) app.Result {
		calls <- true
		return app.Result{Report: model.Report{CompletionStatus: "complete"}}
	}, nil)
	if e != nil {
		t.Fatal(e)
	}
	req := func(method, path, host, origin, token, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:12345"+path, strings.NewReader(body))
		r.Host = host
		r.RemoteAddr = "127.0.0.1:12346"
		r.Header.Set("Origin", origin)
		r.Header.Set("X-FMHC-Token", token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	host := "127.0.0.1:12345"
	origin := "http://" + host
	if req("GET", "/api/session", "evil.test", "", "", "").Code != 403 {
		t.Fatal("host boundary")
	}
	if req("GET", "/api/status", host, "", "", "").Code != 403 {
		t.Fatal("token boundary")
	}
	for _, path := range []string{"/api/observe-certificate", "/api/profile/save", "/api/profile/load", "/api/profile/delete"} {
		if req("POST", path, host, origin, "", `{"confirmed":true}`).Code != 403 || req("POST", path, host, "http://evil.test", s.token, `{"confirmed":true}`).Code != 403 {
			t.Fatal("onboarding token/origin boundary")
		}
		if req("POST", path, host, origin, s.token, `{"confirmed":false}`).Code != 400 {
			t.Fatal("onboarding explicit confirmation boundary")
		}
	}
	observed := req("POST", "/api/observe-certificate", host, origin, s.token, `{"confirmed":true,"endpoint":"https://127.0.0.1:49443"}`)
	if observed.Code != 200 || !strings.Contains(observed.Body.String(), "target_not_approved") {
		t.Fatal("observation local private target boundary")
	}
	if req("POST", "/api/inspect-certificate", host, origin, "", `{"data":"AAAA"}`).Code != 403 {
		t.Fatal("certificate token boundary")
	}
	if req("POST", "/api/inspect-certificate", host, "http://evil.test", s.token, `{"data":"AAAA"}`).Code != 403 {
		t.Fatal("certificate origin boundary")
	}
	if req("POST", "/api/inspect-certificate", host, origin, s.token, `{"data":"AAAA"}`).Code != 400 {
		t.Fatal("invalid certificate accepted")
	}
	fixture := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer fixture.Close()
	der := fixture.Certificate().Raw
	hash := sha256.Sum256(der)
	imported := req("POST", "/api/inspect-certificate", host, origin, s.token, `{"data":"`+base64.StdEncoding.EncodeToString(der)+`"}`)
	if imported.Code != 200 || !strings.Contains(imported.Body.String(), hex.EncodeToString(hash[:])) {
		t.Fatal("certificate import route failed")
	}
	body := `{"confirmed":true,"targets":[{"endpoint":"https://10.0.0.1:49443"}]}`
	if req("POST", "/api/start", host, "http://evil.test", s.token, body).Code != 403 {
		t.Fatal("origin boundary")
	}
	if req("POST", "/api/start", host, origin, s.token, `{"confirmed":false,"targets":[{"endpoint":"https://10.0.0.1:49443"}]}`).Code != 400 {
		t.Fatal("confirmation boundary")
	}
	if req("POST", "/api/start", host, origin, s.token, `{"confirmed":true,"auth_only":true,"probe":true,"targets":[{"endpoint":"https://10.0.0.1:49443"}]}`).Code != 400 {
		t.Fatal("auth-only scope boundary")
	}
	if req("POST", "/api/start", host, origin, s.token, body).Code != 200 {
		t.Fatal("valid request failed")
	}
	select {
	case <-calls:
	case <-time.After(time.Second):
		t.Fatal("run not invoked")
	}
	s.Stop()
	if req(http.MethodGet, "/api/status", host, "", s.token, "").Code != 200 {
		t.Fatal("status unavailable")
	}
	if req("POST", "/api/export/local", host, origin, s.token, `{"confirmed":false}`).Code != 400 {
		t.Fatal("raw export without confirmation")
	}
}

func TestHistoryStartupExposesReadinessWithoutMutations(t *testing.T) {
	s, err := New("127.0.0.1:12345", func(context.Context, app.Config, func(app.Progress)) app.Result {
		t.Error("startup gate invoked collection")
		return app.Result{}
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	s.SetHistoryStartupPhase("history_v1_validation")
	request := func(method, path, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:12345"+path, strings.NewReader("{}"))
		r.RemoteAddr = "127.0.0.1:12346"
		r.Header.Set("Origin", "http://127.0.0.1:12345")
		r.Header.Set("X-FMHC-Token", token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if w := request("GET", "/api/status", s.token); w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"validating"`) {
		t.Fatalf("startup status: %d %s", w.Code, w.Body.String())
	}
	if w := request("GET", "/api/status", "invalid"); w.Code != 403 {
		t.Fatal("CSRF gate bypassed")
	}
	for _, path := range []string{"/api/monitor/start", "/api/clients/reconnect", "/api/history/policy"} {
		if w := request("POST", path, s.token); w.Code != 409 || !strings.Contains(w.Body.String(), "history_startup_validating") {
			t.Fatalf("startup mutation not blocked: %s %d", path, w.Code)
		}
	}
	s.SetHistoryStartupPhase("")
	if w := request("POST", "/api/monitor/start", s.token); w.Code != 400 {
		t.Fatal("startup gate did not clear")
	}
}
