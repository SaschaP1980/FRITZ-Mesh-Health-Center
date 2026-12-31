package webui

import (
	"context"
	"encoding/json"
	"path/filepath"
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
	req := monitorPreferenceEdit{Confirmed: true, Revision: initial.Revision, IntervalMinutes: 5, Probe: true, PeerReads: true, PeerEvery: 1, ParallelLists: false, ServiceCache: false, PeerWorkers: 4, PeerBudgetSec: 12, PeerMaxOps: 64}
	encode := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	path := "/api/monitor/preferences"
	if monitorPost(s, path, encode(req)).Code != 200 || monitorView(s).Active {
		t.Fatal("preference save failed or started monitor")
	}
	saved, err := loadMonitorPreference(s.monitorPreferenceStore())
	if err != nil || saved.IntervalMinutes != 5 || !saved.Probe || !saved.PeerReads || !saved.ParallelLists || saved.ServiceCache || saved.PeerEvery != 1 || saved.PeerWorkers != 4 || saved.PeerBudgetSec != 12 || saved.PeerMaxOps != 64 {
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

func TestPeerPreferenceLegacyAndLimits(t *testing.T) {
	s, _, _ := monitorFixture(t, func(_ context.Context, _ app.Config, _ func(app.Progress)) app.Result {
		return syntheticMonitorResult("complete")
	})
	store := s.monitorPreferenceStore()
	legacy := &profileStore{path: filepath.Join(filepath.Dir(store.path), "monitor-preferences-v1"+store.protector.Info().Extension), protector: store.protector}
	p := s.monitorPreference
	p.PeerWorkers, p.PeerBudgetSec, p.ParallelLists = 0, 0, false
	raw, _ := json.Marshal(p)
	if err := legacy.writeProtected(raw); err != nil {
		t.Fatal(err)
	}
	got, err := loadMonitorPreference(store)
	if err != nil || got.PeerWorkers != 1 || got.PeerBudgetSec != 8 || got.ParallelLists {
		t.Fatalf("legacy serial preference: %+v %v", got, err)
	}
	for _, values := range [][2]int{{-1, 8}, {6, 8}, {2, 7}, {2, 16}} {
		if validPeerOptions(values[0], values[1]) {
			t.Fatal("invalid options accepted", values)
		}
	}
}

func TestPeerOperationsLimit(t *testing.T) {
	for _, i := range []int{0, 32, 48, 96} {
		if !validPeerMaxOps(i) {
			t.Fatal("valid limit rejected", i)
		}
	}
	for _, i := range []int{-1, 31, 33, 97, 1000} {
		if validPeerMaxOps(i) {
			t.Fatal("invalid limit accepted", i)
		}
	}
	if normalizePeerMaxOps(0) != 48 {
		t.Fatal("legacy default changed")
	}
}
