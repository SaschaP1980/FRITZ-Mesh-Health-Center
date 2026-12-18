package webui

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

func TestNetworkReconnectWithoutWatchProfile(t *testing.T) {
	client := "dev-0123456789abcdef01234567"
	master := "dev-1123456789abcdef01234567"
	ap := "dev-2123456789abcdef01234567"
	identity := discovery.WatchIdentity{MasterID: master, ClientID: client}
	s, p, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result {
		t.Error("must not execute a network operation")
		return app.Result{}
	})
	s.mu.Lock()
	s.watchState = "ready"
	s.watchBook = watchBook{Version: 1, Revision: strings.Repeat("b", 32)}
	run := strings.Repeat("d", 32)
	s.monitor.status = monitorStatus{Active: true, Phase: "waiting", SessionID: strings.Repeat("c", 32), ProfileRevision: p.Revision, LastRunID: run, IntervalSeconds: 60}
	s.monitor.wake = make(chan struct{}, 1)
	s.networkRunID, s.networkTarget, s.networkRevision = run, p.Devices[0].ID, p.Revision
	s.networkMasterModel = "FRITZ!Box 5690 Pro"
	s.networkLatest = &discovery.ClientSnapshot{State: "ready", MasterID: master, AcquiredAt: time.Now().UTC(), Rows: []discovery.ClientRow{
		{ID: client, Name: "Fixture", Medium: "WLAN", Band: "5 GHz", APID: ap, APModel: "FRITZ!Repeater 6000", Readiness: "eligible_bound", State: "observed", WatchEligible: true, TestReady: true, AssociationID: "dev-3123456789abcdef01234567"},
		{ID: "dev-4123456789abcdef01234567", Medium: "LAN", State: "observed"},
	}}
	view := s.networkViewLocked()
	s.mu.Unlock()
	if len(view.Rows) != 2 || !view.Rows[0].Reconnect.Allowed || view.Rows[0].Profile != nil || view.Rows[1].Reconnect.Allowed {
		t.Fatalf("unexpected inventory: %+v", view.Rows)
	}
	q, _ := json.Marshal(map[string]any{"confirmed": true, "risk_acknowledged": true, "revision": s.watchBook.Revision, "run_id": run, "identity": identity})
	if monitorPost(s, "/api/clients/reconnect", string(q)).Code != 200 {
		t.Fatal("unwatched WLAN candidate rejected")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reconnectPending == nil || !s.reconnectPending.Inventory || len(s.watchBook.Entries) != 0 {
		t.Fatal("missing inventory reservation or unexpected watch profile")
	}
	if s.networkViewLocked().Rows[0].Reconnect.Allowed {
		t.Fatal("duplicate reconnect enabled")
	}
	if f := s.networkViewLocked().Followup; f == nil || f.State != "waiting" || f.BeforeRun != run || len(f.Before) != 1 {
		t.Fatal("missing before evidence")
	}
	s.reconnectPending = nil
	s.reconnectLast.Stage = "verified"
	next := strings.Repeat("e", 32)
	s.networkRunID = next
	s.networkLatest = &discovery.ClientSnapshot{State: "ready", MasterID: master, AcquiredAt: time.Now().UTC()}
	s.finishNetworkFollowupLocked(next)
	s.finishNetworkFollowupLocked(strings.Repeat("f", 32))
	if f := s.networkViewLocked().Followup; f == nil || f.State != "target_not_observed" || f.AfterRun != next || len(f.After) != 0 {
		t.Fatal("follow-up missing target or overwritten by a subsequent cycle")
	}
}
