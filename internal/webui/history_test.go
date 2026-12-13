package webui

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
)

func TestHistoryExportAfterRestartAndGap(t *testing.T) {
	dir := t.TempDir()
	h := history.Open(dir)
	defer h.Close()
	s := &Server{host: "127.0.0.1:12345", token: "test-token"}
	s.SetHistory(h)
	r := normalizedFixture()
	s.recordTelemetry("rev1", r)
	r.RunID = strings.Repeat("b", 32)
	r.CompletionStatus = "failed"
	r.StartedAt = r.StartedAt.Add(time.Minute)
	r.EndedAt = r.EndedAt.Add(time.Minute)
	s.recordTelemetry("rev1", r)
	if h.Status().Records != 2 {
		t.Fatalf("failed acquisition not recorded: %+v", h.Status())
	}
	h.Close()
	h = history.Open(dir)
	defer h.Close()
	s = &Server{host: "127.0.0.1:12345", token: "new-token"}
	s.SetHistory(h)
	req := func(path, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "http://127.0.0.1:12345"+path, nil)
		r.RemoteAddr = "127.0.0.1:12346"
		r.Header.Set("X-FMHC-Token", token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if req("/api/export/history", "test-token").Code != 403 {
		t.Fatal("old token accepted")
	}
	w := req("/api/export/history", s.token)
	var out history.Export
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Records) != 2 || strings.Contains(w.Body.String(), "secret") || strings.Contains(w.Body.String(), "192.168.") || strings.Contains(w.Body.String(), "rev1") {
		t.Fatalf("bad history export: %d %s", w.Code, w.Body.String())
	}
	var gap history.Record
	for _, raw := range out.Records {
		var rec history.Record
		if json.Unmarshal(raw, &rec) != nil {
			t.Fatal("invalid history record")
		}
		if rec.Batch.Snapshot.RunID == r.RunID {
			gap = rec
		}
	}
	if gap.Batch.Snapshot.Status != "unavailable" || gap.Batch.ComparisonStatus != "snapshot_unavailable" {
		t.Fatal("gap not represented")
	}
	var state struct {
		History history.Status `json:"history"`
	}
	w = req("/api/status", s.token)
	if json.Unmarshal(w.Body.Bytes(), &state) != nil || state.History.Records != 2 || state.History.State != "ready" {
		t.Fatal("history status not restored without active run")
	}
	r = normalizedFixture()
	r.RunID = strings.Repeat("c", 32)
	s.recordTelemetry("rev1", r)
	if s.state.normalized.ComparisonStatus != "baseline" || h.Status().Records != 3 {
		t.Fatal("restart bridged comparison or lost history")
	}
	s.state.Running = true
	if req("/api/export/history", s.token).Code != 409 {
		t.Fatal("export allowed while active")
	}
}
