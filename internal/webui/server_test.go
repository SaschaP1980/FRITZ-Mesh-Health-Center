package webui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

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
	if req("POST", "/api/inspect-certificate", host, origin, "", `{"data":"AAAA"}`).Code != 403 {
		t.Fatal("certificate token boundary")
	}
	if req("POST", "/api/inspect-certificate", host, "http://evil.test", s.token, `{"data":"AAAA"}`).Code != 403 {
		t.Fatal("certificate origin boundary")
	}
	if req("POST", "/api/inspect-certificate", host, origin, s.token, `{"data":"AAAA"}`).Code != 400 {
		t.Fatal("invalid certificate accepted")
	}
	body := `{"confirmed":true,"targets":[{"endpoint":"https://10.0.0.1:49443"}]}`
	if req("POST", "/api/start", host, "http://evil.test", s.token, body).Code != 403 {
		t.Fatal("origin boundary")
	}
	if req("POST", "/api/start", host, origin, s.token, `{"confirmed":false,"targets":[{"endpoint":"https://10.0.0.1:49443"}]}`).Code != 400 {
		t.Fatal("confirmation boundary")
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
