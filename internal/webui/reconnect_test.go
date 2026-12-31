package webui

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

func TestReconnectGateAndUncertainAudit(t *testing.T) {
	id := "dev-0123456789abcdef01234567"
	master := "dev-1123456789abcdef01234567"
	ap := "dev-2123456789abcdef01234567"
	now := time.Now().UTC()
	s := &Server{}
	s.monitor.status = monitorStatus{Active: true, Phase: "waiting", IntervalSeconds: 60, LastRunID: "run"}
	row := watchRow{Profile: watchProfile{WatchIdentity: discovery.WatchIdentity{MasterID: master, ClientID: id}}, RunID: "run", AcquiredAt: &now,
		Observation: &discovery.WatchObservation{ClientID: id, State: "observed", APID: ap, Medium: "WLAN", Band: "5 GHz", AssociationID: "dev-3123456789abcdef01234567"}}
	if v := s.reconnectRowLocked(row); v.Allowed || v.Reason != "audit_unavailable" {
		t.Fatalf("unavailable audit allowed: %+v", v)
	}
	s.monitor.status.Phase = "collecting"
	if v := s.reconnectRowLocked(row); v.Allowed || v.Reason != "busy" {
		t.Fatalf("parallel action allowed: %+v", v)
	}
	s.monitor.status.Phase = "waiting"
	row.RunID = "stale"
	if v := s.reconnectRowLocked(row); v.Allowed || v.Reason != "snapshot_stale" {
		t.Fatalf("stale action allowed: %+v", v)
	}
}

func TestReconnectHTTPReservationAndRestart(t *testing.T) {
	id := "dev-0123456789abcdef01234567"
	master := "dev-1123456789abcdef01234567"
	ap := "dev-2123456789abcdef01234567"
	identity := discovery.WatchIdentity{MasterID: master, ClientID: id}
	entered, release := make(chan bool, 1), make(chan struct{}, 1)
	s, p, _ := monitorFixture(t, func(ctx context.Context, cfg app.Config, _ func(app.Progress)) app.Result {
		if cfg.ClientReconnect != nil {
			if cfg.ClientSelection == nil || cfg.ClientSelection.ID != id || cfg.ClientSelection.APID != ap || cfg.ClientSelection.MasterID != master {
				t.Error("unbound selection")
			}
			ok := cfg.ClientReconnect.Reserve()
			if cfg.ClientReconnect.Reserve() {
				t.Error("duplicate reservation")
			}
			entered <- ok
			select {
			case <-release:
			case <-ctx.Done():
			}
			return app.Result{Reconnect: &app.ReconnectResult{State: "reconnect_unverified", Attempted: true}}
		}
		r := syntheticMonitorResult("complete")
		r.WatchedClients = &discovery.WatchSnapshot{MasterID: master, AcquiredAt: time.Now().UTC(), Rows: []discovery.WatchObservation{{ClientID: id, State: "observed", APID: ap, Medium: "WLAN", Band: "5 GHz", AssociationID: "dev-3123456789abcdef01234567"}}}
		return r
	})
	defer close(release)
	s.mu.Lock()
	s.watchState = "ready"
	s.watchBook = watchBook{Version: 1, Revision: strings.Repeat("b", 32), Entries: []watchProfile{{WatchIdentity: identity, TargetID: p.Devices[0].ID, Name: "Fixture", Purpose: "custom", BandPolicy: "required", APPolicy: "required"}}}
	// The fixture only exercises the server contract; no physical target.
	s.monitor.status = monitorStatus{Active: true, Phase: "waiting", SessionID: strings.Repeat("c", 32), ProfileRevision: p.Revision, LastRunID: strings.Repeat("d", 32), IntervalSeconds: 60}
	s.monitor.wake = make(chan struct{}, 1)
	s.watchLatest = &discovery.WatchSnapshot{MasterID: master, AcquiredAt: time.Now().UTC(), Rows: []discovery.WatchObservation{{ClientID: id, State: "observed", APID: ap, Medium: "WLAN", Band: "5 GHz", AssociationID: "dev-3123456789abcdef01234567"}}}
	s.watchTargetID, s.watchLatestRunID = p.Devices[0].ID, s.monitor.status.LastRunID
	legacy := reconnectEntry{ID: strings.Repeat("a", 32), Identity: identity, Target: p.Devices[0].ID, At: time.Now().UTC().Add(-time.Hour), State: "uncertain", Result: app.ReconnectResult{Attempted: true, Incomplete: true}}
	if !s.saveReconnectLocked(reconnectBook{Version: 1, Entries: []reconnectEntry{legacy}}) {
		t.Fatal("legacy audit fixture not persisted")
	}
	s.initReconnectLocked()
	s.mu.Unlock()
	q := map[string]any{"confirmed": true, "risk_acknowledged": true, "revision": strings.Repeat("b", 32), "run_id": strings.Repeat("d", 32), "identity": identity}
	body := func() string { b, _ := json.Marshal(q); return string(b) }
	path := "/api/clients/reconnect"
	q["risk_acknowledged"] = false
	if monitorPost(s, path, body()).Code != 400 {
		t.Fatal("risk gate bypass")
	}
	q["risk_acknowledged"] = true
	if monitorPost(s, path, body()).Code != 200 || monitorPost(s, path, body()).Code != 409 {
		t.Fatal("queue or exclusivity failed")
	}
	s.mu.Lock()
	job := s.reconnectPending
	s.reconnectActive, s.reconnectPending = job, nil
	s.monitor.status.Phase = "reconnecting"
	s.mu.Unlock()
	// Execute only the fake runner to prove durable-before-dispatch.
	go s.runReconnect(context.Background(), job)
	select {
	case ok := <-entered:
		if !ok {
			t.Fatal("reservation failed")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("runner did not reach reservation")
	}
	s.mu.Lock()
	b, err := loadReconnect(s.reconnectStore())
	s.mu.Unlock()
	if err != nil || len(b.Entries) != 2 || b.Entries[1].State != "reserved" {
		t.Fatal("reservation not durable")
	}
	// Release the fake runner and await the terminal state.
	release <- struct{}{}
	deadline := time.Now().Add(5 * time.Second)
	for {
		s.mu.Lock()
		active := s.reconnectActive != nil
		if !active {
			s.initReconnectLocked()
			reason := s.reconnectAuditReasonLocked(time.Now().UTC(), job.Profile.WatchIdentity)
			entries := s.reconnectBook.Entries
			if len(entries) != 2 || entries[0].ID != legacy.ID || entries[0].State != "uncertain" || entries[1].State != "uncertain" || !entries[1].Result.Attempted {
				s.mu.Unlock()
				t.Fatal("uncertain evidence did not survive reload")
			}
			expired := s.reconnectAuditReasonLocked(entries[1].At.Add(reconnectCooldown), identity)
			s.monitor.status.Active = false
			s.mu.Unlock()
			if reason != "cooldown" || expired != "" {
				t.Fatalf("uncertain outcome imposed wrong cooldown: %q / %q", reason, expired)
			}
			break
		}
		s.mu.Unlock()
		if time.Now().After(deadline) {
			t.Fatal("runner did not finish")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestReconnectPreflightDiagnosticDoesNotReserve(t *testing.T) {
	s, p, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result { return app.Result{} })
	id := "dev-0123456789abcdef01234567"
	master := "dev-1123456789abcdef01234567"
	job := &reconnectJob{ID: strings.Repeat("a", 32), Profile: watchProfile{WatchIdentity: discovery.WatchIdentity{MasterID: master, ClientID: id}, TargetID: p.Devices[0].ID}}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reconnectLast = reconnectView{Identity: job.Profile.WatchIdentity, Target: job.Profile.TargetID, OperationID: job.ID, At: time.Now().UTC(), Stage: "preflight_blocked", Result: &app.ReconnectResult{State: "reconnect_station_unqualified"}}
	s.saveReconnectPreflightLocked(job)
	s.initReconnectLocked()
	if s.reconnectBlocked || len(s.reconnectBook.Diagnostics) != 1 || len(s.reconnectBook.Entries) != 0 || s.reconnectAuditReasonLocked(time.Now().UTC(), job.Profile.WatchIdentity) != "" {
		t.Fatal("preflight diagnostic treated as dispatch")
	}
	s.reconnectLast = reconnectView{}
	v := s.reconnectRowLocked(watchRow{Profile: job.Profile})
	if v.OperationID != job.ID || v.Stage != "preflight_blocked" || v.Result == nil || v.Result.Attempted {
		t.Fatal("preflight diagnostic lost on reload")
	}
}

func TestReconnectReadOnlyNeverReserves(t *testing.T) {
	id := "dev-0123456789abcdef01234567"
	master := "dev-1123456789abcdef01234567"
	ap := "dev-2123456789abcdef01234567"
	identity := discovery.WatchIdentity{MasterID: master, ClientID: id}
	s, p, _ := monitorFixture(t, func(_ context.Context, cfg app.Config, _ func(app.Progress)) app.Result {
		if cfg.ClientReconnect == nil || !cfg.ClientReconnect.DiagnoseOnly || cfg.ClientReconnect.Reserve() {
			t.Error("diagnostic plan authorized reservation")
		}
		return app.Result{Reconnect: &app.ReconnectResult{State: "reconnect_diagnostic_ready", DiagnoseOnly: true}}
	})
	s.mu.Lock()
	s.watchState = "ready"
	s.watchBook = watchBook{Version: 1, Revision: strings.Repeat("b", 32), Entries: []watchProfile{{WatchIdentity: identity, TargetID: p.Devices[0].ID, Name: "Fixture", Purpose: "custom", BandPolicy: "required", APPolicy: "required"}}}
	s.monitor.status = monitorStatus{Active: true, Phase: "waiting", SessionID: strings.Repeat("c", 32), ProfileRevision: p.Revision, LastRunID: strings.Repeat("d", 32), IntervalSeconds: 60}
	s.monitor.wake = make(chan struct{}, 1)
	s.watchLatest = &discovery.WatchSnapshot{MasterID: master, AcquiredAt: time.Now().UTC(), Rows: []discovery.WatchObservation{{ClientID: id, State: "observed", APID: ap, Medium: "WLAN", Band: "5 GHz", AssociationID: "dev-3123456789abcdef01234567"}}}
	s.watchTargetID, s.watchLatestRunID = p.Devices[0].ID, s.monitor.status.LastRunID
	s.mu.Unlock()
	q := map[string]any{"confirmed": true, "risk_acknowledged": false, "diagnose_only": true, "revision": strings.Repeat("b", 32), "run_id": strings.Repeat("d", 32), "identity": identity}
	raw, _ := json.Marshal(q)
	if monitorPost(s, "/api/clients/reconnect", string(raw)).Code != 200 {
		t.Fatal("read-only request not queued")
	}
	s.mu.Lock()
	job := s.reconnectPending
	s.reconnectActive, s.reconnectPending = job, nil
	s.monitor.status.Phase = "reconnecting"
	s.mu.Unlock()
	s.runReconnect(context.Background(), job)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.monitor.status.Active = false
	s.initReconnectLocked()
	if len(s.reconnectBook.Entries) != 0 || len(s.reconnectBook.Diagnostics) != 1 || s.reconnectBook.Diagnostics[0].State != "diagnostic_ready" || s.reconnectAuditReasonLocked(time.Now().UTC(), job.Profile.WatchIdentity) != "" {
		t.Fatal("diagnosis changed dispatch audit or was not persisted")
	}
}

func TestReconnectAuditTraceRoundTrip(t *testing.T) {
	s, p, _ := monitorFixture(t, func(_ context.Context, _ app.Config, _ func(app.Progress)) app.Result {
		return syntheticMonitorResult("complete")
	})
	trace := &tr064.ReconnectTrace{Steps: []tr064.ReconnectTraceStep{}}
	ctx := tr064.WithReconnectTrace(context.Background(), trace, "master")
	tr064.TraceReconnectCheck(ctx, "selection", true)
	entry := reconnectEntry{ID: strings.Repeat("a", 32), Target: p.Devices[0].ID, At: time.Now().UTC(), State: "diagnostic_ready",
		Identity: discovery.WatchIdentity{MasterID: "dev-1123456789abcdef01234567", ClientID: "dev-0123456789abcdef01234567"},
		Result:   app.ReconnectResult{State: "reconnect_diagnostic_ready", DiagnoseOnly: true, Trace: trace}}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.saveReconnectLocked(reconnectBook{Version: 1, Entries: []reconnectEntry{}, Diagnostics: []reconnectEntry{entry}}) {
		t.Fatalf("trace persistence failed: %s", s.reconnectAuditError)
	}
	s.initReconnectLocked()
	if s.reconnectBlocked || len(s.reconnectBook.Diagnostics) != 1 || s.reconnectBook.Diagnostics[0].Result.Trace == nil {
		t.Fatal("restart lost audit trace")
	}
}
