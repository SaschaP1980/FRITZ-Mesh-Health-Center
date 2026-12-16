package webui

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

// Use the actual reservation callback and ordinary history projection, but
// never invoke any device transport. All subsequent observations are synthetic.
func TestReconnectWatchHistoryBoundary(t *testing.T) {
	for _, tc := range []struct {
		name      string
		diagnose  bool
		reserve   bool
		verified  bool
		failStore bool
		failAudit bool
	}{
		{name: "verified_still_deviating", reserve: true, verified: true},
		{name: "uncertain", reserve: true},
		{name: "diagnosis", diagnose: true},
		{name: "preflight_blocked"},
		{name: "history_write_failed", reserve: true, failStore: true},
		{name: "reservation_write_failed", reserve: true, failAudit: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token := func(c string) string { return strings.Repeat(c, 32) }
			id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
			identity := discovery.WatchIdentity{MasterID: id("a"), ClientID: id("b")}
			other := discovery.WatchIdentity{MasterID: id("a"), ClientID: id("c")}
			at := time.Now().UTC().Add(-75 * time.Second)
			last := at.Add(60 * time.Second)
			var s *Server
			var scope, otherScope watchHistoryScope
			var old watchHistoryBook
			var job *reconnectJob
			runner := func(_ context.Context, cfg app.Config, _ func(app.Progress)) app.Result {
				if cfg.ClientReconnect == nil || cfg.ClientReconnect.DiagnoseOnly != tc.diagnose {
					t.Fatal("wrong plan")
				}
				if !tc.reserve {
					if tc.diagnose && cfg.ClientReconnect.Reserve() {
						t.Fatal("diagnosis reserved")
					}
					if tc.diagnose {
						return app.Result{Reconnect: &app.ReconnectResult{State: "reconnect_diagnostic_ready", DiagnoseOnly: true}}
					}
					return app.Result{Reconnect: &app.ReconnectResult{State: "reconnect_station_unqualified"}}
				}
				allowed := cfg.ClientReconnect.Reserve()
				if allowed == tc.failAudit {
					t.Fatal("reservation semantics changed")
				}
				if tc.failAudit {
					return app.Result{Reconnect: &app.ReconnectResult{State: "reconnect_audit_blocked"}}
				}
				if cfg.ClientReconnect.Reserve() {
					t.Fatal("second reservation allowed")
				}
				s.mu.Lock()
				defer s.mu.Unlock()
				audit, err := loadReconnect(s.reconnectStore())
				if err != nil || len(audit.Entries) != 1 || audit.Entries[0].State != "reserved" {
					t.Fatal("reservation not durable")
				}
				row := watchRow{Profile: job.Profile, RunID: token("4"), AcquiredAt: &last, BandMatch: "requirement_deviation", APMatch: "preference_deviation"}
				if s.watchDurationsLocked(row) != nil {
					t.Error("CP12 stale pre-action duration visible before dispatch")
				}
				if tc.failStore {
					if s.watchHistoryState != "blocked" {
						t.Error("history failure did not suppress duration")
					}
				} else {
					b, err := loadWatchHistory(s.watchHistoryStore())
					if err != nil || len(b.Current) != 1 || !reflect.DeepEqual(b.Current[0], old.Current[1]) || len(b.Closed) != 3 {
						t.Error("CP12 selected period not durably closed or other client changed")
					} else {
						for i, closed := range b.Closed {
							if closed.Scope != scope || closed.Criterion != i || closed.Period != old.Current[0].Periods[i] {
								t.Error("old evidence changed at reservation")
							}
						}
					}
				}
				if tc.verified {
					return app.Result{Reconnect: &app.ReconnectResult{State: "reconnect_loss_return_observed", Attempted: true, HTTPStatus: 200, Loss: true, Return: true, SettingsUnchanged: true, AfterAP: id("d"), AfterBand: "2.4 GHz"}}
				}
				return app.Result{Reconnect: &app.ReconnectResult{State: "reconnect_unverified", Attempted: true}}
			}
			server, p, _ := monitorFixture(t, runner)
			s = server
			scope = watchHistoryScope{WatchIdentity: identity, TargetID: p.Devices[0].ID, Revision: token("a")}
			otherScope = watchHistoryScope{WatchIdentity: other, TargetID: p.Devices[0].ID, Revision: token("a")}
			profile := watchProfile{WatchIdentity: identity, TargetID: scope.TargetID, Name: "Fixture", Purpose: "custom", Bands: []string{"5 GHz"}, BandPolicy: "required", PreferredAP: id("e"), APPolicy: "preference"}
			otherProfile := profile
			otherProfile.WatchIdentity = other
			otherProfile.Name = "Other fixture"
			s.watchState = "ready"
			s.watchBook = watchBook{Version: 1, Revision: scope.Revision, Entries: []watchProfile{profile, otherProfile}}
			s.monitor.status = monitorStatus{Active: true, Phase: "reconnecting", SessionID: token("b"), ProfileRevision: p.Revision, LastRunID: token("4"), IntervalSeconds: 60, Cycles: 2}
			defer func() { s.monitor.status.Active = false }()
			s.watchLatestRunID = token("4")
			old = newWatchHistory()
			for _, sc := range []watchHistoryScope{scope, otherScope} {
				if err := old.observe(sc, token("b"), token("3"), 1, at, 135*time.Second, "requirement_deviation", "preference_deviation"); err != nil {
					t.Fatal(err)
				}
				if err := old.observe(sc, token("b"), token("4"), 2, last, 135*time.Second, "requirement_deviation", "preference_deviation"); err != nil {
					t.Fatal(err)
				}
			}
			s.watchHistoryState = "ready"
			s.commitWatchHistoryLocked(old)
			if s.watchHistoryState != "ready" {
				t.Fatal("history fixture failed")
			}
			old = s.watchHistory
			// A directory at the destination forces atomic file replacement to fail.
			if tc.failStore {
				if err := os.Remove(s.watchHistoryStore().path); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(s.watchHistoryStore().path, 0700); err != nil {
					t.Fatal(err)
				}
			}
			if tc.failAudit {
				if err := os.Mkdir(s.reconnectStore().path, 0700); err != nil {
					t.Fatal(err)
				}
			}
			job = &reconnectJob{ID: token("f"), Session: token("b"), Revision: scope.Revision, Run: token("4"), Profile: profile,
				Selection: discovery.ClientSelection{ID: identity.ClientID, MasterID: identity.MasterID, APID: id("d"), Band: "2.4 GHz", AssociationID: id("f")}, Managed: p.Revision, DiagnoseOnly: tc.diagnose}
			s.reconnectActive = job
			s.reconnectLast = reconnectView{Identity: identity, Target: scope.TargetID, OperationID: job.ID, At: time.Now().UTC()}
			s.runReconnect(context.Background(), job)
			if !tc.reserve || tc.failAudit {
				if !reflect.DeepEqual(s.watchHistory, old) || s.watchHistoryState != "ready" {
					t.Fatal("non-dispatched operation reset history")
				}
				return
			}
			if tc.failStore {
				if s.watchHistoryState != "blocked" || s.reconnectBlocked || len(s.reconnectBook.Entries) != 1 {
					t.Fatal("history failure changed audit or remained displayable")
				}
				return
			}
			// A new monitoring sample in the SAME session, next cycle and
			// within the permitted time gap must not bridge the action.
			next := last.Add(75 * time.Second)
			b, err := loadWatchHistory(s.watchHistoryStore())
			if err != nil {
				t.Fatal(err)
			}
			for _, sc := range []watchHistoryScope{scope, otherScope} {
				if err := b.observe(sc, token("b"), token("5"), 3, next, 135*time.Second, "requirement_deviation", "preference_deviation"); err != nil {
					t.Fatal(err)
				}
			}
			s.commitWatchHistoryLocked(b)
			if s.watchHistoryState != "ready" {
				t.Fatal("new observation could not persist")
			}
			row := watchRow{Profile: profile, RunID: token("5"), AcquiredAt: &next, BandMatch: "requirement_deviation", APMatch: "preference_deviation"}
			d := s.watchDurationsLocked(row)
			for _, key := range []string{"band_match", "ap_match", "aggregate"} {
				if d[key].Samples != 1 || d[key].Seconds != 0 || !d[key].LowerBound || !d[key].Since.Equal(next) {
					t.Error("CP12 old period incorrectly extended", key)
				}
			}
			row.Profile = otherProfile
			if d := s.watchDurationsLocked(row); d["aggregate"].Samples != 3 || d["aggregate"].Seconds != 135 {
				t.Error("other client's continuity changed")
			}
			// Reload protected history; no cross-session continuation.
			s.initWatchHistoryLocked()
			if s.watchHistoryState != "ready" || len(s.watchHistory.Closed) != 3 {
				t.Fatal("closed evidence missing after reload")
			}
			s.monitor.status.SessionID = token("c")
			if s.watchDurationsLocked(row) != nil {
				t.Fatal("old session duration visible")
			}
		})
	}
}
