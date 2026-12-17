package webui

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

func TestMonitorSuspendsOnlyOptionalCollector(t *testing.T) {
	var cycles, optional atomic.Int32
	s, p, h := monitorFixture(t, func(_ context.Context, cfg app.Config, _ func(app.Progress)) app.Result {
		n := cycles.Add(1)
		r := syntheticMonitorResult("complete")
		if cfg.CollectPeers {
			optional.Add(1)
			r.Collector = &telemetry.CollectorCycle{SchemaVersion: 1, State: "available", PeerState: "blocked"}
		}
		if n > 1 && cfg.CollectPeers {
			t.Error("optional reads repeated after terminal failure")
		}
		return r
	})
	s.mu.Lock()
	s.startMonitorLocked(monitorStart{Confirmed: true, Revision: p.Revision, IntervalSeconds: 60, PeerReads: true}, strings.Repeat("a", 32), 30*time.Millisecond)
	s.mu.Unlock()
	v := waitMonitor(t, s, func(v monitorStatus) bool { return v.Cycles >= 3 && v.Phase == "waiting" })
	if !v.Active || !v.PeerReadsEnabled || !v.PeerReadsBlocked || optional.Load() != 1 || h.Status().Records < 3 {
		t.Fatalf("optional failure contaminated master monitoring: %+v", v)
	}
}

func TestCollectorExportCurrentRunBoundary(t *testing.T) {
	s, p, _ := monitorFixture(t, func(_ context.Context, _ app.Config, _ func(app.Progress)) app.Result {
		r := syntheticMonitorResult("complete")
		r.Collector = &telemetry.CollectorCycle{SchemaVersion: 1, State: "available", PeerState: "disabled"}
		return r
	})
	s.mu.Lock()
	s.startMonitorLocked(monitorStart{Confirmed: true, Revision: p.Revision, IntervalSeconds: 60}, strings.Repeat("a", 32), time.Hour)
	s.mu.Unlock()
	v := waitMonitor(t, s, func(v monitorStatus) bool { return v.Cycles == 1 && v.Phase == "waiting" })
	path, origin := "/api/export/collector", "http://127.0.0.1:12345"
	if monitorRequestFixture(s, "GET", path, "", "", origin, v.LastRunID).Code != 403 ||
		monitorRequestFixture(s, "GET", path, "", s.token, origin, "stale").Code != 409 {
		t.Fatal("collector export auth or current-run boundary bypass")
	}
	w := monitorRequestFixture(s, "GET", path, "", s.token, origin, v.LastRunID)
	if w.Code != 200 || !strings.Contains(w.Body.String(), v.LastRunID) {
		t.Fatalf("current collector export failed: %d %s", w.Code, w.Body.String())
	}
}
