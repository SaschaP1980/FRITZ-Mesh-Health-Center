package webui

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
)

func TestThroughputHTTPBoundary(t *testing.T) {
	calls := make(chan app.Config, 1)
	s, err := New("127.0.0.1:12345", func(_ context.Context, c app.Config, _ func(app.Progress)) app.Result {
		calls <- c
		return app.Result{}
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	req := func(path, token, origin, body string) int {
		r := httptest.NewRequest("POST", "http://127.0.0.1:12345"+path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:12346"
		r.Header.Set("Origin", origin)
		r.Header.Set("X-FMHC-Token", token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Code
	}
	const origin = "http://127.0.0.1:12345"
	body := `{"confirmed":true,"throughput_only":true,"throughput_confirmed":true,"targets":[{"endpoint":"https://10.0.0.1:49443","username":"fixture","password":"fixture"}]}`
	if req("/api/start", s.token, origin, body) != 400 ||
		req("/api/throughput", "", origin, body) != 403 ||
		req("/api/throughput", s.token, "http://other.test", body) != 403 ||
		req("/api/throughput", s.token, origin, strings.Replace(body, "\"throughput_confirmed\":true", "\"throughput_confirmed\":false", 1)) != 400 {
		t.Fatal("throughput consent or HTTP scope boundary")
	}
	select {
	case <-calls:
		t.Fatal("invalid request triggered run")
	default:
	}
	if req("/api/throughput", s.token, origin, body) != 200 {
		t.Fatal("valid explicit throughput request rejected")
	}
	select {
	case c := <-calls:
		if !c.ThroughputOnly || !c.ThroughputConfirmed {
			t.Fatal("missing consent")
		}
	case <-time.After(time.Second):
		t.Fatal("no run")
	}
}
