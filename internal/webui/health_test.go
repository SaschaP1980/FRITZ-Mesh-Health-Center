package webui

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/health"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
)

func TestHealthCacheHistoryAndStatus(t *testing.T) {
	dir := t.TempDir()
	h := history.Open(dir)
	defer h.Close()
	s := &Server{host: "127.0.0.1:12345", token: "test-token"}
	s.SetHistory(h)
	if s.healthReport.Reason != "no_history_records" {
		t.Fatal("empty history not represented")
	}
	at := time.Now().UTC().Add(-time.Second)
	r := normalizedFixture()
	r.StartedAt, r.EndedAt = at.Add(-time.Second), at
	r.Devices[0].Capabilities[0].ObservedAt = at
	s.recordTelemetry("rev1", r)
	if s.healthReport.RunID != r.RunID || s.healthReport.WindowRecords != 1 || s.healthReport.ContinuityRecords != 1 {
		t.Fatalf("durable cycle did not refresh cache: %+v", s.healthReport)
	}
	status := h.Status()
	monitor := monitorStatus{Active: true, Phase: "waiting", IntervalSeconds: 60, LastRunID: r.RunID}
	v := s.healthViewLocked(at, monitor, &status)
	if v.Mode != "active_session" || v.State == "stale" || v.Freshness != "recent_acquisition" {
		t.Fatalf("completed cycle not correlated: %+v", v)
	}
	monitor.LastRunID = "different"
	monitor.LastCompletedRunID = r.RunID
	monitor.Phase = "collecting"
	s.state.Running = true
	if v := s.healthViewLocked(at, monitor, &status); v.Mode != "active_session" {
		t.Fatal("fresh completed report lost during next collection")
	}
	if v := s.healthViewLocked(at.Add(time.Hour), monitor, &status); v.State != "stale" {
		t.Fatal("in-flight collection extended freshness")
	}
	monitor.LastCompletedRunID = ""
	monitor.Phase = "waiting"
	s.state.Running = false
	if v := s.healthViewLocked(at, monitor, &status); v.Mode != "historical" {
		t.Fatal("stale run correlated to active session")
	}
	if v := s.healthViewLocked(at.Add(time.Hour), monitor, &status); v.State != "stale" || len(v.Devices) != 0 {
		t.Fatal("old acquisition remained current")
	}
	h.Close()
	h = history.Open(dir)
	defer h.Close()
	s = &Server{host: "127.0.0.1:12345", token: "new-token"}
	s.SetHistory(h)
	req := func(token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "http://127.0.0.1:12345/api/status", nil)
		r.RemoteAddr = "127.0.0.1:12346"
		r.Header.Set("X-FMHC-Token", token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if req("test-token").Code != 403 {
		t.Fatal("old token accepted")
	}
	w := req("new-token")
	var out struct {
		Health health.Report `json:"health"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Health.Mode != "historical" || out.Health.RunID != r.RunID || strings.Contains(w.Body.String(), "secret") || strings.Contains(w.Body.String(), "192.168.") {
		t.Fatalf("restart health state invalid: %d %s", w.Code, w.Body.String())
	}
	if h.Status().Records != 1 {
		t.Fatal("read-only view changed history")
	}
	h.Close()
	r.RunID = strings.Repeat("b", 32)
	s.recordTelemetry("rev1", r)
	if s.healthReport.Reason != "history_write_failed" {
		t.Fatal("failed persistence published assessment")
	}
	w = req("new-token")
	if json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Health.State != "unknown" || len(out.Health.Links) != 0 {
		t.Fatal("unavailable history surfaced old findings")
	}
}
