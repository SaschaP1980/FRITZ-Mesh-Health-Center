package webui

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

func TestHistory2MonitoringAndRangeBoundary(t *testing.T) {
	h2 := history.OpenExtended(t.TempDir())
	defer h2.Close()
	target := "dev-" + strings.Repeat("f", 24)
	calls := 0
	s, p, h1 := monitorFixture(t, func(_ context.Context, cfg app.Config, _ func(app.Progress)) app.Result {
		calls++
		if cfg.LatencyOnly {
			zero, one := 0.0, 1.0
			return app.Result{Report: model.Report{RunKind: "latency_test", CompletionStatus: "complete",
				TargetAttempts: []model.TargetAttempt{{Index: 1, DeviceID: target, IdentityEvidence: "unverified"}},
				Measurements:   []model.Measurement{{DeviceID: target, Metric: "icmp_rtt", Unit: "ms", Status: model.VerifiedRead, Sent: 10, Received: 10, MeanRTT: &one, LossPercent: &zero}}}}
		}
		if !cfg.MeshOnly || cfg.CollectPeers {
			t.Error("unexpected request scope")
		}
		return syntheticMonitorResult("complete")
	})
	s.SetExtendedHistory(h2)
	path, body, origin := "/api/history/range", `{"kind":"path","window":"30m"}`, "http://127.0.0.1:12345"
	if monitorRequestFixture(s, "POST", path, body, "", origin, "").Code != 403 ||
		monitorRequestFixture(s, "POST", path, body, s.token, "http://bad.example", "").Code != 403 ||
		monitorRequestFixture(s, "POST", "/api/history/archive", `{"confirmed":true}`, "", origin, "").Code != 403 ||
		monitorPost(s, "/api/history/archive", `{"confirmed":false}`).Code != 400 ||
		monitorPost(s, path, `{"kind":"path","window":"unbounded"}`).Code != 400 {
		t.Fatal("range API safety boundary bypass")
	}
	s.mu.Lock()
	s.startMonitorLocked(monitorStart{Confirmed: true, Revision: p.Revision, IntervalSeconds: 60, Probe: true}, strings.Repeat("a", 32), time.Hour)
	s.mu.Unlock()
	v := waitMonitor(t, s, func(v monitorStatus) bool { return v.Cycles == 1 && v.Phase == "waiting" })
	if h1.Status().Records != 1 || h2.Status().Records != 1 || monitorPost(s, path, body).Code != 409 ||
		monitorPost(s, "/api/history/archive", `{"confirmed":true}`).Code != 409 {
		t.Fatalf("missing independent write or active query allowed: %+v %+v", h1.Status(), h2.Status())
	}
	if monitorPost(s, "/api/monitor/stop", `{"session_id":"`+v.SessionID+`"}`).Code != 200 {
		t.Fatal("stop failed")
	}
	waitMonitor(t, s, func(v monitorStatus) bool { return !v.Active })
	w := monitorPost(s, path, body)
	var got history.RangeResult
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Catalog) != 2 || calls != 2 {
		t.Fatalf("path not persisted or extra requests: %d %s", w.Code, w.Body.String())
	}
	if got.Catalog[0].ScopeID != target || got.Catalog[0].Scope != "configured_endpoint" {
		t.Fatal("probe promoted to physical AP")
	}
	w = monitorPost(s, "/api/history/archive", `{"confirmed":true}`)
	var archive history.ArchiveBuildResult
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &archive) != nil || archive.AddedRuns != 1 || h2.Status().Records != 1 {
		t.Fatalf("archive API failed: %d %s", w.Code, w.Body.String())
	}
	w = monitorPost(s, path, `{"kind":"archive_path","window":"90d"}`)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || !got.Archived || len(got.Catalog) != 2 || calls != 2 {
		t.Fatalf("archive query failed or extra device calls: %d %s", w.Code, w.Body.String())
	}
}

func TestHistory2FailureIsolatedFromV1(t *testing.T) {
	h2 := history.OpenExtended(t.TempDir())
	h2.Close()
	s, p, h1 := monitorFixture(t, func(_ context.Context, _ app.Config, _ func(app.Progress)) app.Result {
		return syntheticMonitorResult("complete")
	})
	s.SetExtendedHistory(h2)
	s.mu.Lock()
	s.startMonitorLocked(monitorStart{Confirmed: true, Revision: p.Revision, IntervalSeconds: 60}, strings.Repeat("a", 32), time.Hour)
	s.mu.Unlock()
	v := waitMonitor(t, s, func(v monitorStatus) bool { return v.Cycles == 1 && v.Phase == "waiting" })
	if !v.Active || h1.Status().LastWrite != "saved" || h2.Status().LastWrite != "not_saved" {
		t.Fatal("extension failure contaminated V1")
	}
}

func TestHistoryPolicyAPIStagedAndProtected(t *testing.T) {
	h2 := history.OpenExtended(filepath.Join(t.TempDir(), "history-v2"))
	defer h2.Close()
	s, p, _ := monitorFixture(t, func(_ context.Context, _ app.Config, _ func(app.Progress)) app.Result {
		return syntheticMonitorResult("complete")
	})
	s.SetExtendedHistory(h2)
	path, origin := "/api/history/policy", "http://127.0.0.1:12345"
	body := `{"confirmed":true,"revision":"default","limits":{"days":7,"records":10,"bytes":8388608}}`
	if monitorRequestFixture(s, "GET", path, "", "", origin, "").Code != 403 ||
		monitorRequestFixture(s, "POST", path, body, s.token, "http://bad.example", "").Code != 403 ||
		monitorPost(s, path, `{"confirmed":false}`).Code != 400 {
		t.Fatal("policy authorization boundary bypass")
	}
	w := monitorRequestFixture(s, "GET", path, "", s.token, origin, "")
	var view history.PolicyView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.Revision != "default" {
		t.Fatal("policy read failed")
	}
	s.mu.Lock()
	s.startMonitorLocked(monitorStart{Confirmed: true, Revision: p.Revision, IntervalSeconds: 60}, strings.Repeat("a", 32), time.Hour)
	s.mu.Unlock()
	v := waitMonitor(t, s, func(v monitorStatus) bool { return v.Cycles == 1 && v.Phase == "waiting" })
	if monitorPost(s, path, body).Code != 409 || monitorRequestFixture(s, "GET", path, "", s.token, origin, "").Code != 409 {
		t.Fatal("active monitoring allowed policy change")
	}
	if monitorPost(s, "/api/monitor/stop", `{"session_id":"`+v.SessionID+`"}`).Code != 200 {
		t.Fatal("stop failed")
	}
	waitMonitor(t, s, func(v monitorStatus) bool { return !v.Active })
	for _, bytes := range []int{262144, 1048577, 134217729} {
		invalid := fmt.Sprintf(`{"confirmed":true,"revision":"default","limits":{"days":7,"records":10,"bytes":%d}}`, bytes)
		if got := monitorPost(s, path, invalid).Code; got != 400 {
			t.Fatalf("invalid MiB storage value %d accepted: %d", bytes, got)
		}
	}
	w = monitorPost(s, path, body)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || !view.RestartRequired || view.Next.Records != 10 ||
		h2.Status().Limits != history.DefaultLimits() || monitorPost(s, path, body).Code != 409 {
		t.Fatalf("policy stage failed: %d %s", w.Code, w.Body.String())
	}
}

func TestUnifiedMonitorSingleRecordWithProbe(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	h := history.BeginUnifiedContext(ctx, root, false, nil, nil)
	h.ValidateStartup(ctx)
	defer h.Close()
	target := "dev-" + strings.Repeat("f", 24)
	calls := 0
	s, p, old := monitorFixture(t, func(_ context.Context, cfg app.Config, _ func(app.Progress)) app.Result {
		calls++
		if cfg.LatencyOnly {
			zero, one := 0.0, 1.0
			return app.Result{Report: model.Report{RunKind: "latency_test", CompletionStatus: "complete",
				TargetAttempts: []model.TargetAttempt{{Index: 1, DeviceID: target, IdentityEvidence: "unverified"}},
				Measurements:   []model.Measurement{{DeviceID: target, Metric: "icmp_rtt", Unit: "ms", Status: model.VerifiedRead, Sent: 10, Received: 10, MeanRTT: &one, LossPercent: &zero}}}}
		}
		return syntheticMonitorResult("complete")
	})
	s.SetHistory(h)
	s.SetExtendedHistory(h)
	s.mu.Lock()
	s.startMonitorLocked(monitorStart{Confirmed: true, Revision: p.Revision, IntervalSeconds: 60, Probe: true}, strings.Repeat("a", 32), time.Hour)
	s.mu.Unlock()
	v := waitMonitor(t, s, func(v monitorStatus) bool { return v.Cycles == 1 && v.Phase == "waiting" })
	if h.Status().Records != 1 || old.Status().Records != 0 || calls != 2 {
		t.Fatal("not a single canonical write")
	}
	if monitorPost(s, "/api/monitor/stop", `{"session_id":"`+v.SessionID+`"}`).Code != 200 {
		t.Fatal("stop")
	}
	waitMonitor(t, s, func(v monitorStatus) bool { return !v.Active })
	raw, err := h.ExportRecent()
	if err != nil {
		t.Fatal(err)
	}
	var out history.Export
	if err = json.Unmarshal(raw, &out); err != nil || len(out.Records) != 1 {
		t.Fatal(err)
	}
	var r history.Record
	if err = json.Unmarshal(out.Records[0], &r); err != nil || r.Path == nil || r.Path.TargetID != target {
		t.Fatal("probe lost", err)
	}
}
