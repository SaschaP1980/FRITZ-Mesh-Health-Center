package webui

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

func TestDashboardProjectionAndBoundary(t *testing.T) {
	makeBatch := func(i int, prior *telemetry.Snapshot) telemetry.Batch {
		r := normalizedFixture()
		r.RunID = strings.Repeat(string(rune('a'+i)), 32)
		d := time.Duration(i) * time.Minute
		r.StartedAt, r.EndedAt = r.StartedAt.Add(d), r.EndedAt.Add(d)
		r.Devices[0].Capabilities[0].ObservedAt = r.Devices[0].Capabilities[0].ObservedAt.Add(d)
		s := telemetry.Normalize(r)
		return telemetry.Compare(prior, s)
	}
	// Use the normalized fixture through the real sanitization path below for
	// API integration; this pure projection fixture explicitly sets schema.
	first := makeBatch(0, nil)
	if first.Snapshot.Status != "available" {
		r := normalizedFixture()
		r.MeshSchemaCompatibility = "observed_subset"
		first = telemetry.Compare(nil, telemetry.Normalize(r))
	}
	if first.Snapshot.Status != "available" {
		t.Fatal("invalid fixture", first.Snapshot.Reason)
	}
	second := first
	second.Snapshot.RunID = strings.Repeat("b", 32)
	at := first.Snapshot.AcquiredAt.Add(time.Minute)
	second.Snapshot.AcquiredAt = &at
	second.Snapshot.StartedAt, second.Snapshot.EndedAt = at.Add(-time.Second), at.Add(time.Second)
	second = telemetry.Compare(&first.Snapshot, second.Snapshot)
	gap := second
	gap.Snapshot.RunID = strings.Repeat("c", 32)
	gap.Snapshot.Status = "unavailable"
	gap.Snapshot.AcquiredAt = nil
	gap.Snapshot.Series = nil
	gap = telemetry.Compare(&second.Snapshot, gap.Snapshot)
	out := projectDashboard([]telemetry.Batch{first, second, gap}, true, 60)
	if out.State != "ready" || !out.Truncated || out.RunID != gap.Snapshot.RunID || out.SnapshotRunID != second.Snapshot.RunID ||
		len(out.Frames) != 3 || len(out.Series) != 1 || out.Frames[1].Boundary != "" || out.Frames[2].Boundary != "snapshot_gap" || out.Frames[2].Available {
		t.Fatalf("unexpected projection: %+v", out)
	}
	id := out.Series[0].ID
	if v, ok := out.Frames[1].Values[id]; !ok || v != 0 {
		t.Fatal("verified zero lost")
	}
	if _, ok := out.Frames[2].Values[id]; ok {
		t.Fatal("gap became a value")
	}
	conflict := second
	conflict.Snapshot.Series = append([]telemetry.Series(nil), second.Snapshot.Series...)
	conflict.Snapshot.Series[0].Quality = "conflicting_evidence"
	if v := projectDashboard([]telemetry.Batch{first, conflict}, false, 60); len(v.Frames[1].Values) != 0 {
		t.Fatal("conflicting value plotted")
	}
	dup := second
	dup.Snapshot.Series = append(append([]telemetry.Series(nil), second.Snapshot.Series...), second.Snapshot.Series[0])
	if v := projectDashboard([]telemetry.Batch{first, dup}, false, 60); len(v.Frames[1].Values) != 0 {
		t.Fatal("duplicate value plotted")
	}
	broken := second
	broken.ComparisonStatus = "configuration_changed"
	if v := projectDashboard([]telemetry.Batch{first, broken}, false, 60); v.Frames[1].Boundary != "comparison_boundary" {
		t.Fatal("comparison boundary lost")
	}
	unverified := second
	unverified.Snapshot.Series = append([]telemetry.Series(nil), second.Snapshot.Series...)
	unverified.Snapshot.Series[0].Status = model.Unknown
	if v := projectDashboard([]telemetry.Batch{first, unverified}, false, 60); len(v.Frames[1].Values) != 0 {
		t.Fatal("unverified value plotted")
	}
}

func TestDashboardHistoryAPI(t *testing.T) {
	dir := t.TempDir()
	h := history.Open(dir)
	defer h.Close()
	s := &Server{host: "127.0.0.1:12345", token: "test-token"}
	s.SetHistory(h)
	req := func(token, method string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:12345/api/dashboard", nil)
		r.RemoteAddr = "127.0.0.1:12346"
		r.Header.Set("X-FMHC-Token", token)
		r.Header.Set("Origin", "http://127.0.0.1:12345")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if req("", "GET").Code != 403 {
		t.Fatal("token boundary bypass")
	}
	r := normalizedFixture()
	s.recordTelemetry("rev1", r)
	w := req("test-token", "GET")
	var out dashboardView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.State != "ready" || out.RunID != r.RunID ||
		len(out.Frames) != 1 || strings.Contains(w.Body.String(), "secret") || strings.Contains(w.Body.String(), "192.168.") {
		t.Fatalf("dashboard response invalid: %d %s", w.Code, w.Body.String())
	}
	if h.Status().Records != 1 {
		t.Fatal("read changed history")
	}
	if req("test-token", "POST").Code == 200 {
		t.Fatal("dashboard write route")
	}
	h.Close()
	r.RunID = strings.Repeat("d", 32)
	s.recordTelemetry("rev1", r)
	w = req("test-token", "GET")
	out = dashboardView{}
	if json.Unmarshal(w.Body.Bytes(), &out) != nil || out.State != "unavailable" || len(out.Frames) != 0 {
		t.Fatal("failed storage returned cached data")
	}
}

func TestDashboardProjectionCaps(t *testing.T) {
	r := normalizedFixture()
	r.MeshSchemaCompatibility = "observed_subset"
	s := telemetry.Normalize(r)
	if s.Status != "available" {
		t.Fatal("invalid fixture", s.Reason)
	}
	template := s.Series[0]
	batches := make([]telemetry.Batch, 22)
	for i := range batches {
		s.RunID = fmt.Sprintf("%032x", i+1)
		at := r.StartedAt.Add(time.Duration(i+1) * time.Minute)
		s.StartedAt, s.EndedAt, s.AcquiredAt = at.Add(-time.Second), at.Add(time.Second), &at
		s.Series = make([]telemetry.Series, 60)
		for j := range s.Series {
			g := template
			g.ID, g.ScopeID = fmt.Sprintf("series-%d-%d", i, j), fmt.Sprintf("scope-%d-%d", i, j)
			s.Series[j] = g
		}
		batches[i] = telemetry.Compare(nil, s)
		batches[i].Events = make([]telemetry.Event, 30)
		for j := range batches[i].Events {
			batches[i].Events[j] = telemetry.Event{Kind: "observed_change", Entity: "link", ID: fmt.Sprintf("event-%d-%d", i, j), ObservedAt: at}
		}
	}
	out := projectDashboard(batches, false, 60)
	events := 0
	for _, f := range out.Frames {
		events += len(f.Events)
	}
	if len(out.Frames) != 20 || !out.Truncated || len(out.Series) != dashboardSeriesLimit || !out.SeriesLimited || events != dashboardEventLimit || !out.EventsLimited {
		t.Fatalf("caps not enforced: frames=%d series=%d events=%d", len(out.Frames), len(out.Series), events)
	}
	if out.Frames[0].RunID != batches[2].Snapshot.RunID || out.SnapshotRunID != batches[21].Snapshot.RunID || len(out.Frames[19].Values) != 60 {
		t.Fatal("latest evidence not prioritized")
	}
}
