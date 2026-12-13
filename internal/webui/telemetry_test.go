package webui

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

func normalizedFixture() model.Report {
	m, i := "dev-"+strings.Repeat("a", 24), "dev-"+strings.Repeat("b", 24)
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	n := 0.0
	return model.Report{RunID: strings.Repeat("a", 32), RunKind: "mesh_telemetry", CompletionStatus: "complete", MeshSchema: "9.5",
		StartedAt: now.Add(-time.Second), EndedAt: now.Add(time.Second),
		TargetScope:    model.TargetScope{MeshSnapshotAvailable: true, MeshMembers: 1, DirectlyVerifiedMeshMembers: 1},
		TargetAttempts: []model.TargetAttempt{{Index: 1, DeviceID: m, CandidateID: m, IdentityEvidence: "direct_model_and_address"}},
		Devices: []model.Device{{ID: m, Model: "secret-192.168.1.1", Role: "master", Reachability: model.VerifiedRead, ParentEvidence: "mesh_master", Capabilities: []model.Capability{
			{Service: "MeshTopology", Action: "snapshot", Source: "manufacturer_mesh_schema", Instance: i, Field: "channel_utilization", Unit: "percent", Direction: "local", Status: model.VerifiedRead, Value: &n, ObservedAt: now,
				Interface: &model.InterfaceContext{ID: i, Mode: "AP", Band: "5 GHz", ChannelContext: "valid"}, ErrorClass: "secret-password"},
		}}},
	}
}

func TestNormalizedExportBoundaryAndReset(t *testing.T) {
	s := &Server{host: "127.0.0.1:12345", token: "test-token"}
	r := normalizedFixture()
	s.state.RunID = r.RunID
	s.recordTelemetry("rev1", r)
	req := func(id, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "http://127.0.0.1:12345/api/export/telemetry", nil)
		r.RemoteAddr = "127.0.0.1:12346"
		r.Header.Set("X-FMHC-Run-ID", id)
		r.Header.Set("X-FMHC-Token", token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if req(r.RunID, "").Code != 403 || req("stale", s.token).Code != 409 {
		t.Fatal("export boundary bypass")
	}
	w := req(r.RunID, s.token)
	var batch telemetry.Batch
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &batch) != nil || batch.Snapshot.Status != "available" || batch.ComparisonStatus != "baseline" || strings.Contains(w.Body.String(), "secret") || strings.Contains(w.Body.String(), "192.168.") {
		t.Fatalf("normalized export failed: %s", w.Body.String())
	}
	if len(batch.Snapshot.Series) != 1 || batch.Snapshot.Series[0].Value == nil || *batch.Snapshot.Series[0].Value != 0 {
		t.Fatal("valid zero lost")
	}
	r.RunID = strings.Repeat("b", 32)
	r.StartedAt = r.StartedAt.Add(time.Minute)
	r.EndedAt = r.EndedAt.Add(time.Minute)
	r.Devices[0].Capabilities[0].ObservedAt = r.Devices[0].Capabilities[0].ObservedAt.Add(time.Minute)
	s.state.RunID = r.RunID
	s.recordTelemetry("rev1", r)
	if s.state.normalized.ComparisonStatus != "compared" {
		t.Fatal("same configuration did not compare")
	}
	s.recordTelemetry("rev2", r)
	if s.state.normalized.ComparisonStatus != "configuration_changed" || len(s.state.normalized.Events) != 0 {
		t.Fatal("comparison across configuration change")
	}
	bad := r
	bad.CompletionStatus = "failed"
	s.recordTelemetry("rev2", bad)
	if s.previousTelemetry != nil || s.state.normalized.ComparisonStatus != "snapshot_unavailable" {
		t.Fatal("failed run retained baseline")
	}
	s.recordTelemetry("rev2", r)
	if s.state.normalized.ComparisonStatus != "baseline" {
		t.Fatal("failed run bridged")
	}
	s.state.Running = true
	if req(r.RunID, s.token).Code != 409 {
		t.Fatal("running export exposed")
	}
}
