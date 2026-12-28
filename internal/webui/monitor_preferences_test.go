package webui

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
)

func TestMonitorPreferencePersistenceAndExclusion(t *testing.T) {
	s, p, _ := monitorFixture(t, func(_ context.Context, _ app.Config, _ func(app.Progress)) app.Result {
		return syntheticMonitorResult("complete")
	})
	initial := s.monitorPreference
	if !validMonitorPreference(initial) || initial.IntervalMinutes != 1 || initial.Probe || initial.PeerReads || initial.PeerEvery != 1 || !initial.ParallelLists || !initial.ServiceCache {
		t.Fatal("invalid default preferences")
	}
	req := monitorPreferenceEdit{Confirmed: true, Revision: initial.Revision, IntervalMinutes: 5, Probe: true, PeerReads: true, PeerEvery: 1, ParallelLists: false, ServiceCache: false}
	encode := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	path := "/api/monitor/preferences"
	if monitorPost(s, path, encode(req)).Code != 200 || monitorView(s).Active {
		t.Fatal("preference save failed or started monitor")
	}
	saved, err := loadMonitorPreference(s.monitorPreferenceStore())
	if err != nil || saved.IntervalMinutes != 5 || !saved.Probe || !saved.PeerReads || saved.ParallelLists || saved.ServiceCache || saved.PeerEvery != 1 {
		t.Fatal("protected preference readback failed")
	}
	if monitorPost(s, path, encode(req)).Code != 409 {
		t.Fatal("stale preferences revision accepted")
	}
	req.Revision = saved.Revision
	if monitorPost(s, "/api/monitor/start", monitorBody(p, 60, false)).Code != 200 {
		t.Fatal("monitor start failed")
	}
	waitMonitor(t, s, func(v monitorStatus) bool { return v.Phase == "waiting" })
	if monitorPost(s, path, encode(req)).Code != 409 {
		t.Fatal("preference edited during monitoring")
	}
}
