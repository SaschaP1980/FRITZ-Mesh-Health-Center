package webui

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/health"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

func monitorFixture(t *testing.T, run RunFunc) (*Server, managedProfile, *history.Store) {
	t.Helper()
	h := history.Open(t.TempDir())
	t.Cleanup(h.Close)
	s, err := New("127.0.0.1:12345", run, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.profile = testProfile(t)
	s.SetHistory(h)
	p, err := adoptLegacy(legacyFixture())
	if err != nil || saveManaged(s.managedStore(), p) != nil {
		t.Fatal("profile fixture failed")
	}
	t.Cleanup(s.Stop)
	return s, p, h
}

func monitorRequestFixture(s *Server, method, path, body, token, origin, runID string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://127.0.0.1:12345"+path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:12346"
	r.Header.Set("X-FMHC-Token", token)
	r.Header.Set("Origin", origin)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-FMHC-Run-ID", runID)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func monitorPost(s *Server, path, body string) *httptest.ResponseRecorder {
	return monitorRequestFixture(s, "POST", path, body, s.token, "http://127.0.0.1:12345", "")
}

func monitorBody(p managedProfile, seconds int, probe bool) string {
	b, _ := json.Marshal(monitorStart{Confirmed: true, Revision: p.Revision, IntervalSeconds: seconds, Probe: probe})
	return string(b)
}

func monitorView(s *Server) monitorStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.monitorViewLocked()
}

func waitMonitor(t *testing.T, s *Server, predicate func(monitorStatus) bool) monitorStatus {
	t.Helper()
	limit := time.Now().Add(5 * time.Second)
	for {
		v := monitorView(s)
		if predicate(v) {
			return v
		}
		if time.Now().After(limit) {
			t.Fatalf("monitor did not reach expected state: %+v", v)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func syntheticMonitorResult(status string) app.Result {
	r := normalizedFixture()
	now := time.Now().UTC()
	r.StartedAt, r.EndedAt = now.Add(-time.Millisecond), now
	r.Devices[0].Capabilities[0].ObservedAt = now
	r.SourceCommit = strings.Repeat("a", 40)
	r.CompletionStatus = status
	r.TargetScope.Confirmed, r.TargetScope.Requested = true, 1
	if status != "complete" {
		r.TargetScope.MeshSnapshotAvailable = false
	}
	return app.Result{Report: r}
}

func TestMonitorHTTPExclusiveCancellation(t *testing.T) {
	entered, cancelled, release := make(chan struct{}, 2), make(chan struct{}, 2), make(chan struct{}, 2)
	s, p, h := monitorFixture(t, func(ctx context.Context, cfg app.Config, _ func(app.Progress)) app.Result {
		if !cfg.MeshOnly || cfg.Probe || cfg.ThroughputOnly || len(cfg.Targets) != 1 {
			return syntheticMonitorResult("failed")
		}
		entered <- struct{}{}
		<-ctx.Done()
		cancelled <- struct{}{}
		<-release
		return syntheticMonitorResult("cancelled")
	})
	// Release a deliberately delayed synthetic collector even if an assertion fails.
	defer func() { release <- struct{}{} }()
	if monitorView(s).Active || h.Status().Records != 0 {
		t.Fatal("monitor auto-started")
	}
	path, body := "/api/monitor/start", monitorBody(p, 60, false)
	if monitorRequestFixture(s, "POST", path, body, "", "http://127.0.0.1:12345", "").Code != 403 ||
		monitorRequestFixture(s, "POST", path, body, s.token, "http://bad.example", "").Code != 403 {
		t.Fatal("monitor bypassed HTTP boundary")
	}
	for _, bad := range []string{monitorBody(p, 0, false), monitorBody(p, 61, false), monitorBody(p, 3660, false), strings.Replace(body, "true", "false", 1)} {
		if monitorPost(s, path, bad).Code != 400 {
			t.Fatal("invalid interval or consent accepted")
		}
	}
	stale := p
	stale.Revision = strings.Repeat("0", 32)
	if monitorPost(s, path, monitorBody(stale, 60, false)).Code != 409 {
		t.Fatal("stale config accepted")
	}
	if monitorPost(s, path, body).Code != 200 {
		t.Fatal("monitor start failed")
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first cycle was not immediate")
	}
	v := monitorView(s)
	if !v.Active || v.Phase != "collecting" || !managedIDValid(v.LastRunID) || v.SessionStartedAt == nil || v.SessionStoppedAt != nil {
		t.Fatal("missing active session")
	}
	if s.start(legacyFixture(), strings.Repeat("f", 32)) || monitorPost(s, path, body).Code != 409 ||
		monitorPost(s, "/api/managed/edit", "{}").Code != 409 ||
		monitorPost(s, "/api/profile/delete", "{}").Code != 409 ||
		monitorPost(s, "/api/observe-certificate", `{"confirmed":true,"endpoint":"https://10.123.0.1:49443"}`).Code != 409 ||
		monitorRequestFixture(s, "POST", "/api/cancel", "{}", s.token, "http://127.0.0.1:12345", v.LastRunID).Code != 409 {
		t.Fatal("exclusive monitor owner bypassed")
	}
	if monitorPost(s, "/api/monitor/stop", `{"session_id":"stale"}`).Code != 409 {
		t.Fatal("stale stop accepted")
	}
	stop := `{"session_id":"` + v.SessionID + `"}`
	if monitorPost(s, "/api/monitor/stop", stop).Code != 200 {
		t.Fatal("stop failed")
	}
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("cancellation did not reach collector")
	}
	if !monitorView(s).Active || monitorView(s).Phase != "stopping" || s.start(legacyFixture(), "new") {
		t.Fatal("run owner released before worker finished")
	}
	release <- struct{}{}
	v = waitMonitor(t, s, func(v monitorStatus) bool { return !v.Active })
	if v.Cycles != 1 || v.Unavailable != 1 || v.Phase != "stopped" || h.Status().Records != 1 || v.NextAt != nil || v.SessionStartedAt == nil || v.SessionStoppedAt == nil || v.SessionStoppedAt.Before(*v.SessionStartedAt) || v.SessionDurationMS == nil {
		t.Fatalf("cancelled gap not stored: %+v", v)
	}
	if frozen := monitorView(s); frozen.SessionDurationMS == nil || *frozen.SessionDurationMS != *v.SessionDurationMS {
		t.Fatal("stopped session duration changed")
	}
	if monitorPost(s, path, body).Code != 200 {
		t.Fatal("restart after stop failed")
	}
	second := monitorView(s)
	if second.SessionID == v.SessionID || second.SessionStartedAt == nil || !second.SessionStartedAt.After(*v.SessionStartedAt) || second.SessionStoppedAt != nil || monitorPost(s, "/api/monitor/stop", stop).Code != 409 {
		t.Fatal("session generation reused or stale stop accepted")
	}
	if monitorPost(s, "/api/monitor/stop", `{"session_id":"`+second.SessionID+`"}`).Code != 200 {
		t.Fatal("second stop failed")
	}
	// The second session may have been stopped before acquiring the first cycle.
	release <- struct{}{}
	waitMonitor(t, s, func(v monitorStatus) bool { return !v.Active })
}

func TestMonitorFixedDelayRotationAndGap(t *testing.T) {
	var mu sync.Mutex
	var starts []time.Time
	var probes []string
	var active, maxActive atomic.Int32
	s, p, h := monitorFixture(t, func(ctx context.Context, cfg app.Config, _ func(app.Progress)) app.Result {
		n := active.Add(1)
		defer active.Add(-1)
		if n > maxActive.Load() {
			maxActive.Store(n)
		}
		mu.Lock()
		defer mu.Unlock()
		if cfg.LatencyOnly {
			if len(cfg.Targets) != 1 || cfg.Targets[0].Username != "" || cfg.Targets[0].Password != "" || cfg.ThroughputOnly {
				t.Error("unsafe companion probe")
			}
			probes = append(probes, cfg.Targets[0].Endpoint)
			zero, one := 0.0, 1.0
			return app.Result{Report: model.Report{RunKind: "latency_test", CompletionStatus: "complete", Measurements: []model.Measurement{{Metric: "icmp_rtt", Unit: "ms", Status: model.VerifiedRead, Sent: 10, Received: 10, Attempted: 10, Samples: []float64{1, 1, 1, 1, 1, 1, 1, 1, 1, 1}, MeanRTT: &one, LossPercent: &zero}}}}
		}
		if !cfg.MeshOnly || cfg.Probe || cfg.ThroughputOnly || len(cfg.Targets) != 1 {
			t.Error("unexpected monitoring operation")
		}
		starts = append(starts, time.Now())
		// Nonzero work duration distinguishes fixed delay from fixed-rate scheduling.
		time.Sleep(20 * time.Millisecond)
		if len(starts) == 2 {
			return syntheticMonitorResult("partial")
		}
		return syntheticMonitorResult("complete")
	})
	s.mu.Lock()
	s.startMonitorLocked(monitorStart{Confirmed: true, Revision: p.Revision, IntervalSeconds: 60, Probe: true}, strings.Repeat("a", 32), 200*time.Millisecond)
	s.mu.Unlock()
	v := waitMonitor(t, s, func(v monitorStatus) bool { return v.Cycles >= 3 && v.Phase == "waiting" })
	if v.Available != 2 || v.Unavailable != 1 || v.LastProbe == nil || v.LastProbe.TargetPosition != 3 || v.LastProbe.Received != 10 || v.LastProbe.Status != "verified_read" || v.LastProbe.MeanRTT == nil || *v.LastProbe.MeanRTT != 1 || v.NextAt == nil || h.Status().Records != 3 {
		t.Fatalf("wrong cycle or gap accounting: %+v", v)
	}
	if monitorPost(s, "/api/managed/forget", "{}").Code != 409 || s.start(legacyFixture(), "manual") {
		t.Fatal("idle interval lost exclusive owner")
	}
	w := monitorRequestFixture(s, "GET", "/api/export/json", "", s.token, "", v.LastRunID)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "explicit_monitoring_session") {
		t.Fatal("monitor provenance missing from report")
	}
	s.Stop()
	mu.Lock()
	defer mu.Unlock()
	if len(starts) != 3 || len(probes) != 2 || probes[0] != p.Devices[1].Endpoint || probes[1] != p.Devices[2].Endpoint || maxActive.Load() != 1 {
		t.Fatalf("unexpected scheduling/rotation: %d %d", len(starts), len(probes))
	}
	for i := 1; i < len(starts); i++ {
		if starts[i].Sub(starts[i-1]) < 220*time.Millisecond {
			t.Fatal("fixed-delay interval violated")
		}
	}
	raw, err := h.ExportRecent()
	var out history.Export
	if err != nil || json.Unmarshal(raw, &out) != nil || len(out.Records) != 3 {
		t.Fatal("history export failed")
	}
	for i, want := range []string{"baseline", "snapshot_unavailable", "baseline"} {
		var record history.Record
		if json.Unmarshal(out.Records[i], &record) != nil || record.Batch.ComparisonStatus != want {
			t.Fatalf("incorrect comparison across failed snapshot: %d", i)
		}
	}
}

func TestMonitorStopsOnChangedRevision(t *testing.T) {
	var calls atomic.Int32
	s, p, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result {
		calls.Add(1)
		return syntheticMonitorResult("complete")
	})
	s.mu.Lock()
	s.startMonitorLocked(monitorStart{Confirmed: true, Revision: p.Revision, IntervalSeconds: 60}, strings.Repeat("a", 32), 250*time.Millisecond)
	s.mu.Unlock()
	waitMonitor(t, s, func(v monitorStatus) bool { return v.Phase == "waiting" })
	s.mu.Lock()
	p.Revision = strings.Repeat("b", 32)
	err := saveManaged(s.managedStore(), p)
	s.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	v := waitMonitor(t, s, func(v monitorStatus) bool { return !v.Active })
	if v.Phase != "blocked" || v.Reason != "configuration_changed" || calls.Load() != 1 {
		t.Fatalf("stale revision continued: %+v", v)
	}
}

func TestMonitorStopsOnStorageFailure(t *testing.T) {
	var calls atomic.Int32
	entered, release := make(chan struct{}), make(chan struct{})
	s, p, h := monitorFixture(t, func(ctx context.Context, _ app.Config, _ func(app.Progress)) app.Result {
		calls.Add(1)
		close(entered)
		select {
		case <-release:
		case <-ctx.Done():
		}
		return syntheticMonitorResult("complete")
	})
	if monitorPost(s, "/api/monitor/start", monitorBody(p, 60, false)).Code != 200 {
		t.Fatal("start failed")
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("no collector")
	}
	h.Close()
	close(release)
	v := waitMonitor(t, s, func(v monitorStatus) bool { return !v.Active })
	if v.Phase != "blocked" || v.Reason != "history_write_failed" || calls.Load() != 1 || h.Status().Records != 0 {
		t.Fatalf("storage failure not surfaced: %+v", v)
	}
	if monitorPost(s, "/api/monitor/start", monitorBody(p, 60, false)).Code != 409 {
		t.Fatal("monitor started with closed history")
	}
}

func TestMonitorTerminalAccessFailureStopsWithoutRetry(t *testing.T) {
	for _, code := range []string{"tls_pin_mismatch", "auth_digest_rejected", "identity_conflict"} {
		t.Run(code, func(t *testing.T) {
			var calls atomic.Int32
			s, p, h := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result {
				calls.Add(1)
				r := syntheticMonitorResult("partial")
				r.Report.TargetAttempts[0].ErrorClass = code
				return r
			})
			if monitorPost(s, "/api/monitor/start", monitorBody(p, 60, true)).Code != 200 {
				t.Fatal("start failed")
			}
			v := waitMonitor(t, s, func(v monitorStatus) bool { return !v.Active })
			if v.Phase != "blocked" || v.Reason != "master_access_blocked" || v.LastErrorClass != code || v.Unavailable != 1 || calls.Load() != 1 || h.Status().Records != 1 {
				t.Fatalf("terminal access failure not blocked: %+v", v)
			}
		})
	}
}

// Exercise the real scheduler and HTTP admission boundary, with synthetic
// reads only. A stop must cancel the enrollment reader but not release the
// session while that reader still owns the global device-operation boundary.
func TestQ24LiveEnrollmentExclusiveReader(t *testing.T) {
	entered, cancelled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var cycles, overlap atomic.Int32
	s, p, h := monitorFixture(t, func(ctx context.Context, cfg app.Config, _ func(app.Progress)) app.Result {
		if cfg.CollectClients {
			close(entered)
			<-ctx.Done()
			close(cancelled)
			<-release
			return syntheticMonitorResult("cancelled")
		}
		cycles.Add(1)
		select {
		case <-entered:
			overlap.Add(1)
		default:
		}
		return syntheticMonitorResult("complete")
	})
	var releaseOnce sync.Once
	finishRead := func() { releaseOnce.Do(func() { close(release) }) }
	defer finishRead()
	s.mu.Lock()
	s.startMonitorLocked(monitorStart{Confirmed: true, Revision: p.Revision, IntervalSeconds: 60}, strings.Repeat("a", 32), 300*time.Millisecond)
	s.mu.Unlock()
	v := waitMonitor(t, s, func(v monitorStatus) bool { return v.Phase == "waiting" })
	raw, _ := json.Marshal(clientRequest{Confirmed: true, Revision: p.Revision, Enrollment: true})
	ordinary, _ := json.Marshal(clientRequest{Confirmed: true, Revision: p.Revision})
	if monitorPost(s, "/api/clients/snapshot", string(ordinary)).Code != 409 {
		t.Fatal("ordinary discovery bypassed active monitor")
	}
	finished := make(chan int, 1)
	go func() { finished <- monitorPost(s, "/api/clients/snapshot", string(raw)).Code }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("enrollment reader not admitted")
	}
	time.Sleep(400 * time.Millisecond)
	if cycles.Load() != 1 || overlap.Load() != 0 || h.Status().Records != 1 {
		t.Fatal("monitor cycle overlapped enrollment reader")
	}
	if monitorPost(s, "/api/clients/snapshot", string(raw)).Code != 409 {
		t.Fatal("second reader admitted")
	}
	if monitorPost(s, "/api/monitor/stop", `{"session_id":"`+v.SessionID+`"}`).Code != 200 {
		t.Fatal("stop failed")
	}
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not cancel enrollment reader")
	}
	if !monitorView(s).Active || monitorView(s).Phase != "stopping" {
		t.Fatal("session released before enrollment returned")
	}
	finishRead()
	select {
	case code := <-finished:
		if code != 409 {
			t.Fatalf("cancelled reader response: %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled reader did not finish")
	}
	end := waitMonitor(t, s, func(v monitorStatus) bool { return !v.Active })
	if end.SessionID != v.SessionID || end.Cycles != 1 || h.Status().Records != 1 {
		t.Fatal("enrollment changed monitor history or session")
	}
}

func TestMonitorStartupUsesPreferencesAndDoesNotRestartAfterStop(t *testing.T) {
	for _, saved := range []bool{false, true} {
		name := "defaults"
		if saved {
			name = "saved"
		}
		t.Run(name, func(t *testing.T) {
			entered := make(chan app.Config, 2)
			s, p, _ := monitorFixture(t, func(ctx context.Context, cfg app.Config, _ func(app.Progress)) app.Result {
				entered <- cfg
				<-ctx.Done()
				return syntheticMonitorResult("cancelled")
			})
			minutes, peer := 1, false
			if saved {
				minutes, peer = 3, true
				b, _ := json.Marshal(monitorPreferenceEdit{Confirmed: true, Revision: s.monitorPreference.Revision, IntervalMinutes: minutes, PeerReads: peer})
				if monitorPost(s, "/api/monitor/preferences", string(b)).Code != 200 {
					t.Fatal("preference save failed")
				}
				s.mu.Lock()
				s.initMonitorPreferenceLocked()
				s.mu.Unlock()
			}
			s.StartMonitoringOnStartup()
			select {
			case cfg := <-entered:
				if cfg.CollectPeers != peer || !cfg.MeshOnly {
					t.Fatal("startup ignored saved preferences")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("startup did not collect without browser request")
			}
			v := monitorView(s)
			if !v.Active || v.IntervalSeconds != minutes*60 || v.PeerReadsEnabled != peer || v.ProbeEnabled || v.ProfileRevision != p.Revision {
				t.Fatalf("incorrect startup session: %+v", v)
			}
			s.StartMonitoringOnStartup()
			if monitorView(s).SessionID != v.SessionID || monitorPost(s, "/api/monitor/start", monitorBody(p, 60, false)).Code != 409 {
				t.Fatal("startup lost exclusivity")
			}
			if monitorPost(s, "/api/monitor/stop", `{"session_id":"`+v.SessionID+`"}`).Code != 200 {
				t.Fatal("manual stop failed")
			}
			waitMonitor(t, s, func(v monitorStatus) bool { return !v.Active })
			s.StartMonitoringOnStartup()
			if monitorView(s).Active {
				t.Fatal("startup restarted a manually stopped session")
			}
			if monitorPost(s, "/api/monitor/start", monitorBody(p, 60, false)).Code != 200 {
				t.Fatal("manual restart failed")
			}
		})
	}
}

func TestMonitorStartupBlockedWithoutPrerequisites(t *testing.T) {
	for _, reason := range []string{"monitor_preferences_unavailable", "managed_stale", "monitor_history_unavailable"} {
		t.Run(reason, func(t *testing.T) {
			s, _, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result {
				t.Error("blocked startup invoked collector")
				return app.Result{}
			})
			switch reason {
			case "monitor_preferences_unavailable":
				s.monitorPreference.State = "blocked"
			case "managed_stale":
				s.profile = nil
			case "monitor_history_unavailable":
				s.history = nil
			}
			s.StartMonitoringOnStartup()
			v := monitorView(s)
			if v.Active || v.Phase != "blocked" || v.Reason != reason {
				t.Fatalf("incorrect startup block: %+v", v)
			}
		})
	}
}

// A process signal can arrive while a history/status operation holds the mutex.
// Cancellation must reach the collector before the shutdown code acquires it.
func TestProcessShutdownCancelsBeforeMutexAndDrains(t *testing.T) {
	entered, cancelled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	s, p, h := monitorFixture(t, func(ctx context.Context, _ app.Config, _ func(app.Progress)) app.Result {
		close(entered)
		<-ctx.Done()
		close(cancelled)
		<-release
		return syntheticMonitorResult("cancelled")
	})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	if monitorPost(s, "/api/monitor/start", monitorBody(p, 60, false)).Code != 200 {
		t.Fatal("start")
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("collector not started")
	}
	s.mu.Lock()
	drained := make(chan struct{})
	go func() { s.Stop(); close(drained) }()
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		s.mu.Unlock()
		t.Fatal("cancellation waited for state lock")
	}
	s.mu.Unlock()
	select {
	case <-drained:
		t.Fatal("shutdown returned before worker finished")
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	select {
	case <-drained:
	case <-time.After(time.Second):
		t.Fatal("worker did not drain")
	}
	if h.Status().Records != 0 {
		t.Fatal("shutdown wrote cancelled acquisition")
	}
}

func TestMonitorCollectsAndPersistsDuringHistoryValidation(t *testing.T) {
	s, _, _ := monitorFixture(t, func(ctx context.Context, cfg app.Config, progress func(app.Progress)) app.Result {
		return syntheticMonitorResult("complete")
	})
	dir := t.TempDir()
	h := history.BeginOpenContext(context.Background(), dir+"/history-v1")
	ext := history.BeginOpenExtendedContext(context.Background(), dir+"/history-v2")
	defer func() { s.Stop(); h.Close(); ext.Close() }()
	s.SetHistoryStartupPhase("history_v1_validation")
	s.SetHistory(h)
	s.SetExtendedHistory(ext)
	s.StartMonitoringOnStartup()
	v := waitMonitor(t, s, func(v monitorStatus) bool { return v.Phase == "waiting" && v.Cycles == 1 })
	if v.Available != 1 || h.Status().State != "validating" || h.Status().Records != 1 || ext.Status().Records != 1 {
		t.Fatalf("early cycle not durable: %+v %+v %+v", v, h.Status(), ext.Status())
	}
	if _, err := h.ExportRecent(); err == nil {
		t.Fatal("unvalidated history exported")
	}
	s.mu.Lock()
	report := s.healthViewLocked(time.Now(), v, &history.Status{State: "validating"})
	s.mu.Unlock()
	if report.Reason != "history_validating" || report.State != "unknown" {
		t.Fatalf("historical assessment leaked: %+v", report)
	}
	if w := monitorPost(s, "/api/monitor/stop", `{"session_id":"`+v.SessionID+`"}`); w.Code != 200 {
		t.Fatalf("stop blocked: %d %s", w.Code, w.Body.String())
	}
	waitMonitor(t, s, func(v monitorStatus) bool { return !v.Active })
	h.ValidateStartup(context.Background())
	ext.ValidateStartup(context.Background())
	s.FinishHistoryStartup()
	if h.Status().Records != 1 || ext.Status().Records != 1 || h.Status().State != "ready" || ext.Status().State != "ready" {
		t.Fatal("startup merge lost measurement")
	}
}

func TestUnifiedMonitorBuffersOneCycleUntilStartupAppendReady(t *testing.T) {
	var calls atomic.Int32
	s, _, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result {
		calls.Add(1)
		return syntheticMonitorResult("complete")
	})
	dir := t.TempDir()
	raw := filepath.Join(dir, "history-v2")
	if err := os.MkdirAll(raw, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(raw, ".pending"), []byte("interrupted write"), 0600); err != nil {
		t.Fatal(err)
	}
	h := history.BeginUnifiedContext(context.Background(), dir, false, nil, nil)
	defer func() { s.Stop(); h.Close() }()
	s.SetHistory(h)
	s.SetExtendedHistory(h)
	s.StartMonitoringOnStartup()
	waitMonitor(t, s, func(v monitorStatus) bool { return v.Reason == "history_validation_capacity" })
	if calls.Load() != 1 || h.Status().Records != 0 {
		t.Fatalf("pending run not bounded: calls=%d status=%+v", calls.Load(), h.Status())
	}
	s.mu.Lock()
	preview := s.dashboard.RunID != "" && s.healthReport.Reason == "history_validating" && s.state.Running
	s.mu.Unlock()
	if !preview {
		t.Fatal("passive preview unavailable")
	}
	h.ValidateStartup(context.Background())
	s.FinishHistoryStartup()
	v := waitMonitor(t, s, func(v monitorStatus) bool { return v.Phase == "waiting" && v.Cycles == 1 })
	if calls.Load() != 1 || h.Status().Records != 1 || v.Available != 1 {
		t.Fatalf("pending run lost or duplicated: %+v %+v", v, h.Status())
	}
}

func TestMonitorRefreshPauseAfterStaleAcquisition(t *testing.T) {
	now := time.Now().UTC()
	at := now.Add(-3 * time.Minute)
	r := health.Unavailable("fixture", 60)
	r.AcquiredAt = &at
	if pause := monitorRefreshPause(time.Minute, now, r, true, false); pause != 5*time.Second {
		t.Fatalf("expected one earlier refresh, got %v", pause)
	}
	if pause := monitorRefreshPause(time.Minute, now, r, true, true); pause != time.Minute {
		t.Fatal("repeated catch-up")
	}
	if pause := monitorRefreshPause(time.Minute, now, r, false, false); pause != time.Minute {
		t.Fatal("unavailable snapshot shortened pause")
	}
	at = now.Add(-20 * time.Second)
	if pause := monitorRefreshPause(time.Minute, now, r, true, false); pause != time.Minute {
		t.Fatal("fresh snapshot changed pause")
	}
}
