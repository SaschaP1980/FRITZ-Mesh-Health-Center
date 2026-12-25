package webui

import (
	"context"
	"encoding/json"
	"reflect"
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
	s.networkLatest = &discovery.ClientSnapshot{State: "ready", MasterID: master, AcquiredAt: time.Now().UTC(), Rows: []discovery.ClientRow{
		{ID: client, Name: "Fixture", Medium: "WLAN", Band: "5 GHz", APID: ap, APModel: "FRITZ!Repeater 6000", Readiness: "eligible_bound", State: "observed", ReconnectEligible: true, AssociationID: "dev-3123456789abcdef01234567"},
		{ID: "dev-4123456789abcdef01234567", Medium: "LAN", State: "observed"},
	}}
	view := s.networkViewLocked()
	for _, model := range []string{"FRITZ!Repeater 1200 AX", "FRITZ!Box 7590", "FRITZ!Repeater 9999"} {
		s.networkLatest.Rows[0].APModel = model
		if got := s.networkViewLocked().Rows[0].Reconnect; !got.Allowed {
			t.Errorf("eligible WLAN target blocked solely by AP model %q: %s", model, got.Reason)
		}
	}
	s.networkLatest.Rows[0].APModel = "FRITZ!Repeater 6000"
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

func TestNetworkWatchEnrollmentAcrossCompletedCycles(t *testing.T) {
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	master, client, ap := id("a"), id("b"), id("c")
	s, p, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result {
		t.Error("must not execute a network operation")
		return app.Result{}
	})
	s.mu.Lock()
	initial := s.watchViewLocked()
	session := strings.Repeat("d", 32)
	s.monitor.status = monitorStatus{Active: true, Phase: "waiting", SessionID: session, ProfileRevision: p.Revision, IntervalSeconds: 300}
	at := time.Now().UTC().Add(-310 * time.Second)
	row := discovery.ClientRow{ID: client, Name: "Fixture", APID: ap, Medium: "WLAN", Band: "5 GHz", WatchEligible: true}
	publish := func(run string, acquired time.Time, rows []discovery.ClientRow) {
		s.monitor.status.LastRunID = run
		s.networkRunID, s.networkTarget, s.networkRevision = run, p.Devices[0].ID, p.Revision
		s.networkLatest = &discovery.ClientSnapshot{State: "ready", MasterID: master, AcquiredAt: acquired, Rows: rows}
		s.networkAPs = s.observeWatchEnrollmentLocked(p, s.networkLatest, nil)
	}
	publish(strings.Repeat("e", 32), time.Now().UTC().Add(-time.Minute), []discovery.ClientRow{row})
	publish(strings.Repeat("f", 32), time.Now().UTC(), []discovery.ClientRow{row})
	s.mu.Unlock()
	req := watchEdit{Confirmed: true, Revision: initial.Revision, ProfileRevision: p.Revision,
		Identity: discovery.WatchIdentity{MasterID: master, ClientID: client}, Enabled: true, Purpose: "gaming",
		Bands: []string{"5 GHz"}, BandPolicy: "required", PreferredAP: ap, APPolicy: "preferred", EnrollmentAt: &at, NetworkSessionID: session}
	post := func(q watchEdit) int {
		raw, _ := json.Marshal(q)
		return monitorPost(s, "/api/clients/watch", string(raw)).Code
	}
	bad := req
	bad.NetworkSessionID = ""
	if post(bad) != 409 {
		t.Fatal("manual stale timestamp accepted")
	}
	bad = req
	bad.NetworkSessionID = strings.Repeat("a", 32)
	if post(bad) != 409 {
		t.Fatal("different session accepted")
	}
	bad = req
	bad.PreferredAP = id("e")
	if post(bad) != 409 {
		t.Fatal("unqualified AP accepted")
	}
	s.mu.Lock()
	s.monitor.status.Phase = "collecting"
	s.mu.Unlock()
	if post(req) != 409 {
		t.Fatal("unsafe cycle boundary accepted")
	}
	s.mu.Lock()
	s.monitor.status.Phase = "waiting"
	publish(strings.Repeat("1", 32), time.Now().UTC(), []discovery.ClientRow{row, row})
	s.mu.Unlock()
	if post(req) != 409 {
		t.Fatal("ambiguous identity accepted")
	}
	s.mu.Lock()
	publish(strings.Repeat("2", 32), time.Now().UTC(), nil)
	s.mu.Unlock()
	if post(req) != 409 {
		t.Fatal("missing identity accepted")
	}
	s.mu.Lock()
	publish(strings.Repeat("3", 32), time.Now().UTC().Add(-400*time.Second), []discovery.ClientRow{row})
	s.mu.Unlock()
	if post(req) != 409 {
		t.Fatal("expired completed cycle accepted")
	}
	s.mu.Lock()
	publish(strings.Repeat("4", 32), time.Now().UTC().Add(-299*time.Second), []discovery.ClientRow{row})
	s.mu.Unlock()
	if post(req) != 200 {
		t.Fatal("same-session enrollment across completed cycles rejected")
	}
	if post(req) != 409 {
		t.Fatal("duplicate submission accepted")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if view := s.watchViewLocked(); len(view.Rows) != 1 || view.Rows[0].BandMatch != "match" || view.Rows[0].APMatch != "match" || view.Rows[0].RunID != s.monitor.status.LastRunID || len(view.Rows[0].Durations) != 0 {
		t.Fatal("missing immediate evaluation or synthetic history")
	}
	if len(s.watchBook.Entries) != 1 || s.watchBook.Entries[0].Purpose != req.Purpose ||
		s.watchBook.Entries[0].PreferredAP != ap || !sameWatchBands(s.watchBook.Entries[0].Bands, req.Bands) ||
		s.monitor.status.SessionID != session || !s.monitor.status.Active {
		t.Fatal("draft not preserved or monitor session changed")
	}
}

func TestReconnectLaterMonitoringReturn(t *testing.T) {
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	s, p, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result {
		t.Fatal("monitor reconciliation must not dispatch")
		return app.Result{}
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	completed := now.Add(-time.Minute)
	operation, session, revision, before, run := strings.Repeat("a", 32), strings.Repeat("b", 32), strings.Repeat("c", 32), strings.Repeat("d", 32), strings.Repeat("e", 32)
	identity := discovery.WatchIdentity{MasterID: id("a"), ClientID: id("b")}
	entry := reconnectEntry{ID: operation, Identity: identity, Target: p.Devices[0].ID, At: completed.Add(-time.Minute), CompletedAt: &completed, State: "uncertain", BeforeRun: before, Session: session, Managed: p.Revision, WatchRevision: revision, Result: app.ReconnectResult{Attempted: true, HTTPStatus: 200, Loss: true, SettingsState: "unverified"}}
	s.monitor.status = monitorStatus{Active: true, SessionID: session, ProfileRevision: p.Revision}
	s.watchBook.Revision = revision
	s.reconnectLast = reconnectView{OperationID: operation, Identity: identity, Target: entry.Target, Stage: "uncertain"}
	if !s.saveReconnectLocked(reconnectBook{Version: 1, Entries: []reconnectEntry{entry}}) {
		t.Fatal("fixture ledger save failed")
	}
	s.networkRunID, s.networkTarget, s.networkRevision = run, entry.Target, p.Revision
	s.networkLatest = &discovery.ClientSnapshot{State: "ready", MasterID: identity.MasterID, AcquiredAt: completed, Rows: []discovery.ClientRow{
		{ID: identity.ClientID, State: "observed", Medium: "WLAN", APID: id("c"), Band: "2.4 GHz", ReconnectEligible: true},
	}}
	s.reconcileReconnectReturnLocked(run)
	if s.reconnectBook.Entries[0].Followup != nil {
		t.Fatal("stale snapshot promoted")
	}
	s.networkLatest.AcquiredAt = now
	s.networkLatest.Rows = append(s.networkLatest.Rows, s.networkLatest.Rows[0])
	s.reconcileReconnectReturnLocked(run)
	if s.reconnectBook.Entries[0].Followup != nil {
		t.Fatal("ambiguous identity promoted")
	}
	s.networkLatest.Rows = s.networkLatest.Rows[:1]
	s.reconcileReconnectReturnLocked(run)
	got := s.reconnectBook.Entries[0]
	if got.Followup == nil || got.Result.Return || got.State != "uncertain" || !got.projectResult().ActionVerified() || got.projectResult().SettingsUnchanged || s.reconnectLast.Result == nil || !s.reconnectLast.Result.ActionVerified() {
		t.Fatalf("incorrect delayed return or security audit: %+v", got)
	}
}

func TestReconnectHistoricalOutcomesDoNotBlockMesh(t *testing.T) {
	id := func(c string) string { return "dev-" + strings.Repeat(c, 24) }
	token := func(c string) string { return strings.Repeat(c, 32) }
	master, ap := id("a"), id("b")
	s, p, _ := monitorFixture(t, func(_ context.Context, cfg app.Config, _ func(app.Progress)) app.Result {
		if cfg.ClientReconnect == nil || !cfg.ClientReconnect.DiagnoseOnly || cfg.ClientReconnect.Reserve() {
			t.Fatal("diagnosis attempted a reservation")
		}
		return app.Result{Reconnect: &app.ReconnectResult{State: "reconnect_diagnostic_ready", DiagnoseOnly: true}}
	})
	s.mu.Lock()
	s.watchState = "ready"
	s.watchBook = watchBook{Version: 1, Revision: token("a")}
	run := token("b")
	s.monitor.status = monitorStatus{Active: true, Phase: "waiting", SessionID: token("c"), ProfileRevision: p.Revision, LastRunID: run, IntervalSeconds: 60}
	s.monitor.wake = make(chan struct{}, 1)
	s.networkRunID, s.networkTarget, s.networkRevision = run, p.Devices[0].ID, p.Revision
	now := time.Now().UTC()
	s.networkLatest = &discovery.ClientSnapshot{State: "ready", MasterID: master, AcquiredAt: now, Rows: []discovery.ClientRow{
		{ID: id("c"), Medium: "WLAN", Band: "5 GHz", APID: ap, Readiness: "eligible_bound", State: "observed", ReconnectEligible: true, AssociationID: id("e")},
		{ID: id("d"), Medium: "WLAN", Band: "2.4 GHz", APID: ap, Readiness: "eligible_bound", State: "observed", ReconnectEligible: true, AssociationID: id("f")},
	}}
	identity := discovery.WatchIdentity{MasterID: master, ClientID: id("c")}
	// Legacy entries lack CP4 session/completion fields. Keep their exact
	// evidence, including an abandoned durable reservation after a crash.
	old := []reconnectEntry{
		{ID: token("d"), Identity: identity, Target: p.Devices[0].ID, At: now.Add(-time.Hour), State: "uncertain", Result: app.ReconnectResult{Attempted: true, HTTPStatus: 200, Loss: true, Incomplete: true}},
		{ID: token("e"), Identity: identity, Target: p.Devices[0].ID, At: now.Add(-30 * time.Minute), State: "reserved"},
		{ID: token("f"), Identity: identity, Target: p.Devices[0].ID, At: now.Add(-10 * time.Minute), State: "verified"},
	}
	if !s.saveReconnectLocked(reconnectBook{Version: 1, Entries: old}) {
		t.Fatal("legacy audit fixture not persisted")
	}
	s.initReconnectLocked()
	for _, row := range s.networkReconnectRowsLocked() {
		if !row.Reconnect.Allowed {
			t.Fatalf("historical result blocked %s: %s", row.Profile.ClientID, row.Reconnect.Reason)
		}
	}
	// A new uncertain result imposes cooldown on its own identity; read-only
	// diagnostics are allowed without the ability to dispatch or reserve.
	recent := old[0]
	recent.ID, recent.At = token("1"), now.Add(-10*time.Second)
	entries := append(append([]reconnectEntry{}, old...), recent)
	if !s.saveReconnectLocked(reconnectBook{Version: 1, Entries: entries}) {
		t.Fatal("recent audit fixture not persisted")
	}
	s.initReconnectLocked()
	for _, row := range s.networkReconnectRowsLocked() {
		if row.Profile.WatchIdentity == identity {
			if row.Reconnect.Allowed || row.Reconnect.Reason != "cooldown" || !row.Reconnect.CanDiagnose {
				t.Fatalf("incorrect same-client cooldown: %+v", row.Reconnect)
			}
		} else if !row.Reconnect.Allowed || !row.Reconnect.CanDiagnose {
			t.Fatalf("other client blocked: %+v", row.Reconnect)
		}
	}
	s.networkLatest.Rows[1].Readiness = "ap_binding_conflict"
	if row := s.networkReconnectRowsLocked()[1]; row.Reconnect.CanDiagnose || row.Reconnect.Allowed {
		t.Fatal("cooldown masked route conflict")
	}
	s.networkLatest.Rows[1].Readiness = "eligible_bound"
	s.mu.Unlock()
	post := func(client string, diagnose bool) int {
		q, _ := json.Marshal(map[string]any{"confirmed": true, "risk_acknowledged": !diagnose, "diagnose_only": diagnose, "revision": token("a"), "run_id": run, "identity": discovery.WatchIdentity{MasterID: master, ClientID: client}})
		return monitorPost(s, "/api/clients/reconnect", string(q)).Code
	}
	if post(id("c"), false) != 409 || post(id("d"), false) != 200 || post(id("c"), true) != 409 {
		t.Fatal("per-client mutation cooldown or exclusive queue failed")
	}
	// Cancel the synthetic queued mutation before executing a read-only diagnosis.
	s.mu.Lock()
	s.reconnectPending = nil
	s.monitor.status.Phase = "waiting"
	s.mu.Unlock()
	if post(id("c"), true) != 200 || post(id("d"), true) != 409 {
		t.Fatal("mutation cooldown, read-only admission or exclusivity failed")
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
	if len(s.reconnectBook.Entries) != len(entries) || len(s.reconnectBook.Diagnostics) != 1 || s.reconnectBook.Diagnostics[0].State != "diagnostic_ready" {
		t.Fatal("diagnosis changed reservations or was not saved")
	}
	for i, entry := range entries {
		if !reflect.DeepEqual(s.reconnectBook.Entries[i], entry) {
			t.Fatal("historical evidence rewritten")
		}
	}
	if got := s.reconnectAuditReasonLocked(recent.At.Add(reconnectCooldown), identity); got != "" {
		t.Fatalf("cooldown did not expire: %s", got)
	}
	s.reconnectBlocked = true
	if got := s.reconnectAuditReasonLocked(now.Add(time.Hour), identity); got != "audit_unavailable" {
		t.Fatalf("audit integrity failure ignored: %s", got)
	}
}
