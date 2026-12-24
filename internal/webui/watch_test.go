package webui

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

func TestWatchOptInLifecycleAndIsolation(t *testing.T) {
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	master, selected, unselected, ap := id("a"), id("b"), id("c"), id("d")
	identity := discovery.WatchIdentity{MasterID: master, ClientID: selected}
	scopes := make(chan []discovery.WatchIdentity, 4)
	s, p, h := monitorFixture(t, func(_ context.Context, cfg app.Config, _ func(app.Progress)) app.Result {
		if !cfg.MeshOnly || cfg.Probe || cfg.CollectPeers || cfg.ClientTest || cfg.ClientSelection != nil {
			t.Error("CP7 enabled extra device operations")
		}
		r := syntheticMonitorResult("complete")
		if cfg.CollectClients {
			r.Identities = []discovery.DeviceIdentity{{ID: master, Model: "FRITZ!Box 5690 Pro"}, {ID: id("f"), Model: "FRITZ!Repeater 6000"}}
			r.Clients = &discovery.ClientSnapshot{SchemaVersion: 1, State: "ready", MasterID: master, AcquiredAt: time.Now().UTC(),
				Rows: []discovery.ClientRow{{ID: selected, Name: "Fixture TV", APID: ap, WatchEligible: true}, {ID: unselected, Name: "Fixture IoT", APID: ap}}}
			return r
		}
		scopes <- cfg.ClientWatch
		if len(cfg.ClientWatch) == 1 {
			r.WatchedClients = &discovery.WatchSnapshot{MasterID: master, AcquiredAt: time.Now().UTC(),
				Rows: []discovery.WatchObservation{{ClientID: selected, State: "observed", APID: ap, Medium: "WLAN", Band: "2.4 GHz"}}}
		}
		return r
	})
	encode := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	view := func() watchView {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.watchViewLocked()
	}
	initial := view()
	if initial.State != "ready" || len(initial.Rows) != 0 {
		t.Fatal("default OFF violated")
	}
	req := watchEdit{Confirmed: true, Revision: initial.Revision, ProfileRevision: p.Revision, Identity: identity, Enabled: true,
		Purpose: "streaming", Bands: []string{"5 GHz"}, BandPolicy: "required", PreferredAP: ap, APPolicy: "preferred"}
	path := "/api/clients/watch"
	if monitorPost(s, path, encode(req)).Code != 409 {
		t.Fatal("enrollment without qualified snapshot accepted")
	}
	if monitorPost(s, "/api/clients/snapshot", encode(clientRequest{Confirmed: true, Revision: p.Revision})).Code != 200 {
		t.Fatal("manual snapshot failed")
	}
	if _, err := os.Stat(s.watchStore().path); !os.IsNotExist(err) || len(view().Rows) != 0 {
		t.Fatal("manual discovery persisted a profile")
	}
	bad := req
	bad.Identity.ClientID = unselected
	if monitorPost(s, path, encode(bad)).Code != 409 {
		t.Fatal("unqualified identity opted in")
	}
	bad = req
	bad.PreferredAP = id("e")
	if monitorPost(s, path, encode(bad)).Code != 409 {
		t.Fatal("unknown AP accepted")
	}
	bad = req
	bad.Confirmed = false
	if monitorPost(s, path, encode(bad)).Code != 400 ||
		monitorRequestFixture(s, "POST", path, encode(req), "", "http://127.0.0.1:12345", "").Code != 403 {
		t.Fatal("consent or token bypassed")
	}
	if !s.watchEnrollment.APs[id("f")] {
		t.Fatal("qualified AP without client excluded from preference choices")
	}
	if monitorPost(s, path, encode(req)).Code != 200 {
		t.Fatal("valid explicit opt-in rejected")
	}
	if monitorPost(s, path, encode(req)).Code != 409 {
		t.Fatal("stale revision accepted")
	}
	saved, err := loadWatch(s.watchStore())
	if err != nil || len(saved.Entries) != 1 || saved.Entries[0].WatchIdentity != identity {
		t.Fatal("protected profile reload failed")
	}
	raw, _ := json.Marshal(saved)
	if strings.Contains(string(raw), "Fixture IoT") || strings.Contains(string(raw), unselected) {
		t.Fatal("unselected profile persisted")
	}
	// Existing profile preferences can be edited without re-enrollment. No new AP or identity allowed.
	s.watchEnrollment = watchEnrollment{}
	req.Revision = saved.Revision
	bad = req
	bad.PreferredAP = id("e")
	if monitorPost(s, path, encode(bad)).Code != 409 {
		t.Fatal("unqualified AP changed without enrollment")
	}
	if monitorPost(s, path, encode(req)).Code != 200 {
		t.Fatal("saved profile edit required new discovery")
	}
	req.Revision = view().Revision
	if monitorPost(s, "/api/monitor/start", monitorBody(p, 300, false)).Code != 200 {
		t.Fatal("monitor start failed")
	}
	v := waitMonitor(t, s, func(v monitorStatus) bool { return v.Phase == "waiting" })
	scope := <-scopes
	if len(scope) != 1 || scope[0] != identity || h.Status().Records != 1 {
		t.Fatal("monitor scope or infrastructure history changed")
	}
	got := view()
	if len(got.Rows) != 1 || got.Rows[0].BandMatch != "requirement_deviation" || got.Rows[0].APMatch != "match" || got.Rows[0].Observation == nil || got.Rows[0].RunID != v.LastRunID {
		t.Fatal("passive comparison failed")
	}
	if got.DurationHistoryState != "ready" || got.Rows[0].Durations["band_match"].State != "requirement_deviation" || !got.Rows[0].Durations["aggregate"].LowerBound {
		t.Fatal("completed monitoring cycle did not persist deviation history")
	}
	// FMHC-24: no-op and changed rules may be saved at the waiting
	// boundary without stopping or extending old deviation evidence.
	if monitorPost(s, path, encode(req)).Code != 200 || view().Revision != req.Revision {
		t.Fatal("Q24 active unchanged rule must be accepted without revision churn")
	}
	req.Bands = []string{"2.4 GHz"}
	if monitorPost(s, path, encode(req)).Code != 200 {
		t.Fatal("Q24 existing rule edit rejected during waiting cycle")
	}
	edited := view()
	if edited.Revision == req.Revision || edited.Rows[0].Observation == nil || edited.Rows[0].RunID != v.LastRunID || len(edited.Rows[0].Durations) != 0 ||
		edited.Rows[0].BandMatch != "match" || monitorView(s).SessionID != v.SessionID || !monitorView(s).Active ||
		h.Status().Records != 1 {
		t.Fatal("Q24 rule change lost current evidence or interrupted the session")
	}
	if monitorPost(s, path, encode(req)).Code != 409 {
		t.Fatal("Q24 stale edit accepted")
	}
	req.Revision = edited.Revision
	req.Enabled = false
	if monitorPost(s, path, encode(req)).Code != 200 || len(view().Rows) != 0 || !monitorView(s).Active {
		t.Fatal("Q24 live removal rejected or interrupted monitor")
	}
	req.Enabled = true
	req.Revision = view().Revision
	if monitorPost(s, path, encode(req)).Code != 409 {
		t.Fatal("Q24 live enrollment without current proof accepted")
	}
	if monitorPost(s, "/api/clients/snapshot", encode(map[string]any{"confirmed": true, "revision": p.Revision, "enrollment": true})).Code != 200 {
		t.Fatal("Q24 explicit live candidate discovery rejected")
	}
	payload := map[string]any{}
	if err := json.Unmarshal([]byte(encode(req)), &payload); err != nil {
		t.Fatal(err)
	}
	payload["enrollment_at"] = s.watchEnrollment.AcquiredAt.Add(-time.Second)
	if monitorPost(s, path, encode(payload)).Code != 409 {
		t.Fatal("Q24 stale candidate timestamp accepted")
	}
	payload["enrollment_at"] = s.watchEnrollment.AcquiredAt
	if monitorPost(s, path, encode(payload)).Code != 200 || len(view().Rows) != 1 || view().Rows[0].Observation != nil {
		t.Fatal("Q24 live enrollment failed or inherited stale observation")
	}
	req.Revision = view().Revision
	req.Enabled = false
	if monitorPost(s, path, encode(req)).Code != 200 || len(view().Rows) != 0 || monitorView(s).SessionID != v.SessionID ||
		h.Status().Records != 1 {
		t.Fatal("Q24 live changes interrupted session or infrastructure history")
	}
	if monitorPost(s, "/api/monitor/stop", encode(map[string]string{"session_id": v.SessionID})).Code != 200 {
		t.Fatal("stop failed")
	}
	waitMonitor(t, s, func(v monitorStatus) bool { return !v.Active })
	if view().Active || len(view().Rows) != 0 {
		t.Fatal("deactivation failed")
	}
	if monitorPost(s, "/api/monitor/start", monitorBody(p, 300, false)).Code != 200 {
		t.Fatal("second start failed")
	}
	waitMonitor(t, s, func(v monitorStatus) bool { return v.Phase == "waiting" })
	if scope := <-scopes; len(scope) != 0 || h.Status().Records != 2 {
		t.Fatal("deactivated client still collected or infrastructure history lost")
	}
}
