package webui

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

func TestStartResultCorrelation(t *testing.T) {
	s, err := New("127.0.0.1:12345", func(context.Context, app.Config, func(app.Progress)) app.Result {
		return app.Result{Report: model.Report{CompletionStatus: "complete"}}
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	req := func(method, path, body, runID string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:12345"+path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:12346"
		r.Header.Set("Origin", "http://127.0.0.1:12345")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-FMHC-Token", s.token)
		r.Header.Set("X-FMHC-Run-ID", runID)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	body := `{"confirmed":true,"targets":[{"endpoint":"https://10.0.0.1:49443"}]}`
	start := req("POST", "/api/start", body, "")
	var ack struct {
		Started bool   `json:"started"`
		RunID   string `json:"run_id"`
	}
	if start.Code != 200 || json.Unmarshal(start.Body.Bytes(), &ack) != nil || !ack.Started || len(ack.RunID) != 32 {
		t.Fatal("missing correlated start acknowledgement")
	}
	s.mu.Lock()
	done := s.done
	s.mu.Unlock()
	<-done
	status := req("GET", "/api/status", "", "")
	if !strings.Contains(status.Body.String(), ack.RunID) {
		t.Fatal("status not correlated")
	}
	for _, path := range []string{"/api/export/json", "/api/export/markdown"} {
		if req("GET", path, "", "").Code != 409 || req("GET", path, "", strings.Repeat("0", 32)).Code != 409 {
			t.Fatal("uncorrelated export allowed")
		}
		if req("GET", path, "", ack.RunID).Code != 200 {
			t.Fatal("correlated export rejected")
		}
	}
	rejected := req("POST", "/api/start", `{"confirmed":true,"targets":[{"endpoint":"https://10.0.0.1:49443","password":"fixture"}]}`, "")
	if rejected.Code != 400 || !strings.Contains(rejected.Body.String(), "provide_both_username_and_password_or_neither") {
		t.Fatal("missing safe validation feedback")
	}
	if req("GET", "/api/export/json", "", ack.RunID).Code != 200 {
		t.Fatal("rejected start discarded previous result")
	}
}
