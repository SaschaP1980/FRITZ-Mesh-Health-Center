package webui

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/health"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/report"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

// One session owns the existing global run boundary, including the idle
// interval. The browser only observes it. Startup creates a fresh session.
type monitorStatus struct {
	Active               bool                    `json:"active"`
	SessionStartedAt     *time.Time              `json:"session_started_at,omitempty"`
	SessionStoppedAt     *time.Time              `json:"session_stopped_at,omitempty"`
	SessionDurationMS    *int64                  `json:"session_duration_ms,omitempty"`
	SessionID            string                  `json:"session_id,omitempty"`
	ProfileRevision      string                  `json:"profile_revision,omitempty"`
	Phase                string                  `json:"phase"`
	IntervalSeconds      int                     `json:"interval_seconds"`
	ProbeEnabled         bool                    `json:"probe_enabled"`
	PeerReadsEnabled     bool                    `json:"peer_reads_enabled"`
	PeerBlockedStage     string                  `json:"peer_blocked_stage,omitempty"`
	PeerBlockedDevice    string                  `json:"peer_blocked_device_id,omitempty"`
	PeerBlockedTarget    int                     `json:"peer_blocked_target_position,omitempty"`
	PeerBlockedRun       string                  `json:"peer_blocked_run_id,omitempty"`
	PeerTargetsEligible  int                     `json:"peer_targets_eligible"`
	PeerTargetsExcluded  int                     `json:"peer_targets_excluded"`
	PeerReadState        string                  `json:"peer_read_state,omitempty"`
	PeerQueries          int                     `json:"peer_queries"`
	PeerOperations       int                     `json:"peer_operations"`
	PeerBlockedReason    string                  `json:"peer_blocked_reason,omitempty"`
	PeerEvery            int                     `json:"peer_every"`
	ParallelLists        bool                    `json:"parallel_lists"`
	PeerWorkers          int                     `json:"peer_workers"`
	PeerBudgetSec        int                     `json:"peer_budget_seconds"`
	PeerMaxOps           int                     `json:"peer_max_ops"`
	LastPeer             *monitorPeer            `json:"last_peer,omitempty"`
	BudgetStops          int                     `json:"budget_stops"`
	LastCollectorProfile *app.CollectorProfile   `json:"last_collector_profile,omitempty"`
	CollectorPhases      map[string]phaseSummary `json:"collector_phases,omitempty"`
	RecentListCoverage   *listCycleCoverage      `json:"recent_list_coverage,omitempty"`
	SlowestRegularCycle  *monitorCycle           `json:"slowest_regular_cycle,omitempty"`
	SlowestCycle         *monitorCycle           `json:"slowest_cycle,omitempty"`
	Resources            *monitorResources       `json:"resources,omitempty"`
	ServiceCache         bool                    `json:"service_cache"`
	PeerReadsScheduled   bool                    `json:"peer_reads_scheduled"`
	PeerReadsBlocked     bool                    `json:"peer_reads_blocked"`
	Cycles               int                     `json:"cycles"`
	Available            int                     `json:"available"`
	Unavailable          int                     `json:"unavailable"`
	LastCompletedRunID   string                  `json:"last_completed_run_id,omitempty"`
	LastRunID            string                  `json:"last_run_id,omitempty"`
	LastStartedAt        *time.Time              `json:"last_started_at,omitempty"`
	LastFinishedAt       *time.Time              `json:"last_finished_at,omitempty"`
	NextAt               *time.Time              `json:"next_at,omitempty"`
	LastCollectMS        int64                   `json:"last_collect_ms"`
	LastV1WriteMS        int64                   `json:"last_v1_write_ms"`
	LastWatchWriteMS     int64                   `json:"last_watch_write_ms"`
	LastV2WriteMS        int64                   `json:"last_v2_write_ms"`
	LastHealthMS         int64                   `json:"last_health_ms"`
	HistoryWaitMS        int64                   `json:"history_wait_ms"`
	LastOtherMS          int64                   `json:"last_other_ms"`
	StartupCycle         *monitorCycle           `json:"startup_cycle,omitempty"`
	FirstHealthMS        *int64                  `json:"first_health_ms,omitempty"`
	RegularDuration      *phaseSummary           `json:"regular_duration,omitempty"`
	FailedWLANProbes     []failedWLANProbe       `json:"failed_wlan_probes,omitempty"`
	LastDurationMS       int64                   `json:"last_duration_ms"`
	CompletedDurationMS  int64                   `json:"completed_duration_ms"`
	MinDurationMS        int64                   `json:"min_duration_ms"`
	MaxDurationMS        int64                   `json:"max_duration_ms"`
	CacheHits            int                     `json:"cache_hits"`
	CacheMisses          int                     `json:"cache_misses"`
	AuditCycles          int                     `json:"audit_cycles"`
	CompletedCycles      int                     `json:"completed_cycles"`
	RecentDurationCount  int                     `json:"recent_duration_count"`
	RecentP95MS          int64                   `json:"recent_p95_ms"`
	PrimaryPeakWorkers   int                     `json:"primary_peak_workers"`
	ListPeakWorkers      int                     `json:"list_peak_workers"`
	LastBudgetStop       string                  `json:"last_budget_stop,omitempty"`
	Reason               string                  `json:"reason,omitempty"`
	LastErrorClass       string                  `json:"last_error_class,omitempty"`
	LastProbe            *monitorProbe           `json:"last_probe,omitempty"`
}

type monitorProbe struct {
	TargetPosition int       `json:"target_position"`
	TargetID       string    `json:"-"`
	At             time.Time `json:"at"`
	Status         string    `json:"status"`
	RunStatus      string    `json:"run_status"`
	Sent           int       `json:"sent"`
	Received       int       `json:"received"`
	Timeouts       int       `json:"timeouts"`
	Errors         int       `json:"errors"`
	MeanRTT        *float64  `json:"mean_rtt_ms,omitempty"`
	LossPercent    *float64  `json:"loss_percent,omitempty"`
}

type monitorSession struct {
	status       monitorStatus
	blockedAudit *app.PeerReadAudit
	lastResult   *app.Result
	cancel       context.CancelFunc
	done         chan struct{}
	wake         chan struct{}
}

type monitorStart struct {
	Confirmed       bool   `json:"confirmed"`
	Revision        string `json:"revision"`
	IntervalSeconds int    `json:"interval_seconds"`
	Probe           bool   `json:"probe"`
	PeerReads       bool   `json:"peer_reads"`
	PeerEvery       int    `json:"peer_every,omitempty"`
	ParallelLists   bool   `json:"parallel_lists,omitempty"`
	PeerWorkers     int    `json:"peer_workers,omitempty"`
	PeerBudgetSec   int    `json:"peer_budget_seconds,omitempty"`
	PeerMaxOps      int    `json:"peer_max_ops,omitempty"`
	ServiceCache    bool   `json:"service_cache,omitempty"`
}

func validMonitorStart(req monitorStart) bool {
	return validPeerOptions(req.PeerWorkers, req.PeerBudgetSec) && validPeerMaxOps(req.PeerMaxOps) && req.PeerEvery >= 0 && req.PeerEvery <= 60 && req.Confirmed && managedIDValid(req.Revision) && req.IntervalSeconds >= 60 && req.IntervalSeconds <= 3600 && req.IntervalSeconds%60 == 0
}

func (s *Server) monitorViewLocked() monitorStatus {
	v := s.monitor.status
	if v.SessionStartedAt != nil {
		end := time.Now().UTC()
		if v.SessionStoppedAt != nil {
			end = *v.SessionStoppedAt
		}
		if v.Active || v.SessionStoppedAt != nil {
			ms := max(int64(0), end.Sub(*v.SessionStartedAt).Milliseconds())
			v.SessionDurationMS = &ms
		}
	}
	if v.Phase == "" {
		v.Phase = "stopped"
	}
	return v
}

func (s *Server) monitorStopLocked(reason string) {
	if s.monitor.status.Active {
		s.monitor.status.Phase = "stopping"
		s.monitor.status.NextAt = nil
		s.monitor.status.Reason = reason
		if s.monitor.cancel != nil {
			s.monitor.cancel()
		}
		if s.observing && s.cancel != nil {
			s.cancel()
		}
	}
}

func (s *Server) historyReadyLocked() bool {
	if s.history == nil {
		return false
	}
	status, ok := s.history.TryUIStatus()
	return ok && status.State == "ready"
}

func (s *Server) historyCollectLocked() bool {
	if s.history == nil {
		return false
	}
	status, ok := s.history.TryUIStatus()
	return ok && (status.State == "ready" || status.State == "validating")
}
func (s *Server) historyAppendReadyLocked() bool {
	if s.history == nil {
		return false
	}
	status, ok := s.history.TryUIStatus()
	if !ok || !status.AppendReady {
		return false
	}
	if s.historyExtended != nil && s.historyExtended != s.history {
		status, ok := s.historyExtended.TryUIStatus()
		if !ok || (status.State == "validating" && !status.AppendReady) {
			return false
		}
	}
	return true
}
func (s *Server) monitorRequest(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.URL.Path == "/api/monitor/stop" {
		var req struct {
			SessionID string `json:"session_id"`
		}
		if decode(w, r, &req) != nil || !s.monitor.status.Active || req.SessionID != s.monitor.status.SessionID {
			http.Error(w, "monitor_not_current", 409)
			return
		}
		s.monitorStopLocked("stop_requested")
		writeJSON(w, s.monitorViewLocked())
		return
	}
	req := monitorStart{PeerEvery: 1, ParallelLists: true, ServiceCache: true}
	if decode(w, r, &req) != nil || !validMonitorStart(req) {
		http.Error(w, "monitor_invalid", 400)
		return
	}
	if reason, code := s.tryStartMonitorLocked(req); reason != "" {
		http.Error(w, reason, code)
		return
	}
	writeJSON(w, s.monitorViewLocked())
}

// StartMonitoringOnStartup is called once by the process after loading local
// configuration and history. It never retries or restarts a manually stopped session.
func (s *Server) StartMonitoringOnStartup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.monitorStartupAttempted {
		return
	}
	s.monitorStartupAttempted = true
	if s.lifecycleContext().Err() != nil || s.monitor.status.Active || s.state.Running || s.stopping || s.observing {
		return
	}
	block := func(reason string) {
		s.monitor.status = monitorStatus{Phase: "blocked", Reason: reason}
	}
	if !validMonitorPreference(s.monitorPreference) {
		block("monitor_preferences_unavailable")
		return
	}
	p, err := loadManaged(s.managedStore())
	if err != nil {
		block("managed_stale")
		return
	}
	pref := s.monitorPreference
	req := monitorStart{Confirmed: true, Revision: p.Revision, IntervalSeconds: pref.IntervalMinutes * 60, Probe: pref.Probe, PeerReads: pref.PeerReads, PeerEvery: pref.PeerEvery, ParallelLists: pref.ParallelLists, ServiceCache: pref.ServiceCache, PeerWorkers: pref.PeerWorkers, PeerBudgetSec: pref.PeerBudgetSec, PeerMaxOps: pref.PeerMaxOps}
	if reason, _ := s.tryStartMonitorLocked(req); reason != "" {
		block(reason)
	}
}

// Shared start gates for authenticated manual requests and one-time startup.
func (s *Server) tryStartMonitorLocked(req monitorStart) (string, int) {
	if !validMonitorStart(req) {
		return "monitor_invalid", 400
	}
	if s.lifecycleContext().Err() != nil || s.monitor.status.Active || s.state.Running || s.stopping || s.observing {
		return "run_busy", 409
	}
	p, err := loadManaged(s.managedStore())
	if err != nil || p.Revision != req.Revision {
		return "managed_stale", 409
	}
	if _, err := managedConfig(p, managedRun{Confirmed: true, Revision: req.Revision, Kind: "telemetry"}); err != nil {
		return "monitor_master_invalid", 400
	}
	if req.Probe && len(p.Devices) < 2 {
		return "monitor_probe_no_target", 400
	}
	if !s.historyCollectLocked() {
		return "monitor_history_unavailable", 409
	}
	id, err := newManagedID()
	if err != nil {
		return "run_id_unavailable", 500
	}
	s.startMonitorLocked(req, id, time.Duration(req.IntervalSeconds)*time.Second)
	return "", 200
}

// interval is injected only by internal tests; HTTP validates the real limits.
// Call with the server lock held after all start gates have passed.
func (s *Server) startMonitorLocked(req monitorStart, id string, interval time.Duration) {
	req.PeerWorkers, req.PeerBudgetSec = normalizePeerOptions(req.PeerWorkers, req.PeerBudgetSec, req.ParallelLists)
	req.ParallelLists = req.PeerWorkers > 1
	req.PeerMaxOps = normalizePeerMaxOps(req.PeerMaxOps)
	ctx, cancel := context.WithCancel(s.lifecycleContext())
	done := make(chan struct{})
	started := time.Now().UTC()
	s.monitor = monitorSession{
		status: monitorStatus{Active: true, SessionStartedAt: &started, SessionID: id, ProfileRevision: req.Revision, Phase: "starting", IntervalSeconds: req.IntervalSeconds, ProbeEnabled: req.Probe, PeerReadsEnabled: req.PeerReads, PeerEvery: max(1, req.PeerEvery), ParallelLists: req.ParallelLists, ServiceCache: req.ServiceCache, PeerWorkers: req.PeerWorkers, PeerBudgetSec: req.PeerBudgetSec, PeerMaxOps: req.PeerMaxOps},
		cancel: cancel,
		done:   done,
		wake:   make(chan struct{}, 1),
	}
	s.watchLatest, s.watchTargetID, s.watchLatestRunID = nil, "", ""
	s.clearNetworkLocked()
	s.networkFollowup = nil
	// A newly started session does not compare across the stopped gap.
	s.previousTelemetry = nil
	s.previousTelemetryRevision = ""
	go s.monitorLoop(ctx, req, interval, done, cancel)
}

func (s *Server) monitorLoop(ctx context.Context, req monitorStart, interval time.Duration, done chan struct{}, cancel context.CancelFunc) {
	defer cancel()
	defer func() {
		s.mu.Lock()
		// Stop/shutdown must not release the session owner before the
		// enrollment reader has actually returned.
		if s.observing {
			done := s.done
			s.mu.Unlock()
			<-done
			s.mu.Lock()
		}
		defer s.mu.Unlock()
		v := &s.monitor.status
		v.Active, v.NextAt = false, nil
		stopped := time.Now().UTC()
		v.SessionStoppedAt = &stopped
		if v.Phase != "blocked" {
			v.Phase = "stopped"
		}
		if s.reconnectPending != nil {
			s.reconnectLast.Stage = "cancelled"
			s.reconnectPending = nil
		}
		s.monitor.cancel = nil
		// No observation is inferred across stopped or blocked sessions.
		s.previousTelemetry = nil
		s.previousTelemetryRevision = ""
		close(done)
	}()
	rotation := 0
	shortenedPreviousPause := false
	var durationSamples [128]int64
	var regularSamples [128]int64
	var regularOffset, regularCount int
	var profiles [128]*app.CollectorProfile
	var listSamples [128]*listCycleCoverage
	durationCount, durationOffset := 0, 0
	listSchedule := app.NewWLANListSchedule()
	var serviceCache *app.CollectorServiceCache
	if req.ServiceCache {
		serviceCache = app.NewCollectorServiceCache()
	}
	for {
		s.mu.Lock()
		v := &s.monitor.status
		if ctx.Err() != nil || s.stopping {
			s.mu.Unlock()
			return
		}
		if s.observing {
			reader := s.done
			s.mu.Unlock()
			select {
			case <-reader:
			case <-ctx.Done():
				return
			}
			continue
		}
		block := func(reason string) {
			v.Phase, v.Reason, v.NextAt = "blocked", reason, nil
		}
		if s.history == nil {
			block("history_unavailable")
			s.mu.Unlock()
			return
		}
		startupStatus, ok := s.history.TryUIStatus()
		if !ok {
			s.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(100 * time.Millisecond):
			}
			continue
		}
		if startupStatus.State != "ready" && startupStatus.State != "validating" {
			block("history_unavailable")
			s.mu.Unlock()
			return
		}
		if !s.historyAppendReadyLocked() && !s.history.Unified() {
			v.Phase, v.Reason, v.NextAt = "starting", "history_validation_capacity", nil
			s.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			continue
		}
		if v.Reason == "history_validation_capacity" {
			v.Reason = ""
		}
		// Reload rather than retaining decrypted credentials between cycles.
		p, err := loadManaged(s.managedStore())
		if err != nil || p.Revision != req.Revision {
			block("configuration_changed")
			s.mu.Unlock()
			return
		}
		if job := s.reconnectPending; job != nil {
			s.reconnectPending, s.reconnectActive = nil, job
			v.Phase, v.NextAt = "reconnecting", nil
			select {
			case <-s.monitor.wake:
			default:
			}
			s.mu.Unlock()
			if revision := s.runReconnect(ctx, job); revision != "" {
				// Adopt only the revision persisted by this exact guarded
				// reconnect preflight. Immediately collect a new snapshot.
				req.Revision = revision
			}
			continue
		}
		cfg, err := managedConfig(p, managedRun{Confirmed: true, Revision: req.Revision, Kind: "telemetry"})
		if err != nil {
			block("master_invalid")
			s.mu.Unlock()
			return
		}
		id, err := newManagedID()
		if err != nil {
			block("run_id_unavailable")
			s.mu.Unlock()
			return
		}
		start := time.Now()
		at := start.UTC()
		v.Phase, v.Reason, v.NextAt = "collecting", "", nil
		v.LastErrorClass = ""
		v.LastRunID, v.LastStartedAt = id, &at
		cfg.ClientWatch = s.watchScopeLocked(p)
		cfg.NetworkClients = true
		cfg.NetworkClientPlan = s.clientPlanLocked(p)
		cfg.CollectPeers = req.PeerReads && !v.PeerReadsBlocked && v.Cycles%max(1, req.PeerEvery) == 0
		v.PeerReadsScheduled = cfg.CollectPeers
		if cfg.CollectPeers {
			cfg.PeerTargets = collectorProfileTargets(p)
			v.PeerTargetsEligible = len(cfg.PeerTargets)
			v.PeerTargetsExcluded = max(0, len(p.Devices)-1-len(cfg.PeerTargets))
		}
		before := req.Revision
		s.attachManagedTrust(&cfg, p, &req.Revision)
		s.attachMonitorPeerTrust(&cfg, p, &req.Revision, id, done)
		s.state = state{RunID: id, Running: true, Progress: app.Progress{Total: 1, Phase: "mesh_telemetry"}}
		s.mu.Unlock()

		// Reuse exactly the M01 collector and M02/M03 write path.
		runCtx, runCancel := context.WithTimeout(ctx, 35*time.Second)
		result := s.run(app.WithCollectorOptions(app.WithWLANListSchedule(runCtx, listSchedule), app.CollectorOptions{ParallelLists: req.ParallelLists, PeerWorkers: req.PeerWorkers, PeerBudgetSec: req.PeerBudgetSec, PeerMaxOps: req.PeerMaxOps, Cache: serviceCache, Revision: before}), cfg, func(progress app.Progress) {
			s.mu.Lock()
			s.state.Progress = progress
			s.mu.Unlock()
		})
		runCancel()
		collectMS := time.Since(start).Milliseconds()
		result.Report.RunID = id
		if result.Collector != nil {
			result.Collector.RunID = id
		}
		if result.PeerServiceAudit != nil {
			result.PeerServiceAudit.RunID = id
		}
		result.Report.TargetScope.Authorization = "explicit_monitoring_session"
		result.Report = report.Sanitize(result.Report)
		s.mu.Lock()
		if s.lifecycleContext().Err() != nil {
			s.state.Running = false
			s.mu.Unlock()
			return
		}
		// When startup retention has no append capacity, publish one passive
		// live topology and retain exactly this run in RAM until it can be
		// durably committed. No next collection, probe, rule/action or
		// persistence is allowed to bypass the existing write gate.
		preview := false
		var historyWaitMS int64
		if s.history.Unified() && !s.historyAppendReadyLocked() {
			current := telemetry.Normalize(result.Report)
			if current.Status == "available" {
				s.dashboard = projectDashboard([]telemetry.Batch{telemetry.Compare(nil, current)}, false, v.IntervalSeconds)
				s.healthReport = health.Unavailable("history_validating", v.IntervalSeconds)
				s.healthReport.RunID, s.healthReport.AcquiredAt = id, s.dashboard.AcquiredAt
				preview = true
			}
			waitStart := time.Now()
			v.Phase, v.Reason = "starting", "history_validation_capacity"
			for {
				status, ok := s.history.TryUIStatus()
				if ctx.Err() != nil || s.stopping || (ok && status.State == "blocked") {
					if preview {
						s.dashboard = dashboardUnavailable()
						s.healthReport = health.Unavailable("history_unavailable", v.IntervalSeconds)
					}
					s.state.Running = false
					if ctx.Err() == nil && !s.stopping {
						block("history_unavailable")
					}
					s.mu.Unlock()
					return
				}
				if ok && status.AppendReady {
					break
				}
				s.mu.Unlock()
				select {
				case <-ctx.Done():
				case <-time.After(250 * time.Millisecond):
				}
				s.mu.Lock()
			}
			historyWaitMS = time.Since(waitStart).Milliseconds()
			v.Phase, v.Reason = "collecting", ""
		}
		v.LastCollectMS = collectMS
		v.LastWatchWriteMS, v.LastHealthMS = 0, 0
		v.PeerQueries, v.PeerOperations = 0, 0
		v.PeerReadState = "not_observed"
		if !cfg.CollectPeers {
			v.PeerReadState = "cadence_skip"
			if !req.PeerReads {
				v.PeerReadState = "disabled"
			}
			if v.PeerReadsBlocked {
				v.PeerReadState = "blocked"
			}
		} else if result.Collector != nil {
			v.PeerReadState = result.Collector.PeerState
			v.PeerQueries, v.PeerOperations = result.Collector.PeerQueries, result.Collector.Operations
		}
		if cfg.CollectPeers && !v.PeerReadsBlocked && result.Collector != nil && result.Collector.PeerState == "blocked" {
			v.PeerReadsBlocked = true
			v.PeerBlockedReason = "terminal_peer_failure"
			v.PeerBlockedRun = id
			if result.PeerServiceAudit != nil && result.PeerServiceAudit.BlockedReason != "" {
				s.monitor.blockedAudit = result.PeerServiceAudit
				v.PeerBlockedReason = result.PeerServiceAudit.BlockedReason
				v.PeerBlockedStage = result.PeerServiceAudit.BlockedStage
				v.PeerBlockedDevice = result.PeerServiceAudit.BlockedDevice
				v.PeerBlockedTarget = result.PeerServiceAudit.BlockedTarget
			}
		}
		writeStart := time.Now()
		s.recordTelemetryDeferredHealth(req.Revision, result.Report)
		v.LastV1WriteMS = time.Since(writeStart).Milliseconds()
		v.ProfileRevision = req.Revision
		if s.lifecycleContext().Err() == nil {
			s.observeAliasesLocked(req.Revision, result)
			s.publishTrustView(before, req.Revision)
			s.publishDiagnostics(req.Revision, cfg, result.Report)
		}
		available := s.state.normalized != nil && s.state.normalized.Snapshot.Status == "available"
		s.watchLatest, s.watchTargetID, s.watchLatestRunID = nil, "", ""
		if available && ctx.Err() == nil && result.Report.CompletionStatus == "complete" && validWatchSnapshot(result.WatchedClients, cfg.ClientWatch) {
			s.watchLatest, s.watchTargetID, s.watchLatestRunID = result.WatchedClients, p.Devices[0].ID, id
		}
		result.WatchedClients = nil

		for _, attempt := range result.Report.TargetAttempts {
			if attempt.ErrorClass != "" {
				v.LastErrorClass = attempt.ErrorClass
				break
			}
		}
		v.Cycles++
		if available {
			v.Available++
		} else {
			v.Unavailable++
			if v.Phase != "stopping" {
				v.Reason = "snapshot_unavailable"
			}
		}
		status := s.history.Status()
		stored := (status.State == "ready" || status.State == "validating") && (status.LastWrite == "saved" || status.LastWrite == "duplicate")
		if stored && !s.history.Unified() && s.watchLatest != nil && s.lifecycleContext().Err() == nil {
			watchStart := time.Now()
			s.recordWatchHistoryLocked(*v)
			v.LastWatchWriteMS = time.Since(watchStart).Milliseconds()
		}
		// A probe is ancillary evidence, never part of the mesh snapshot.
		doProbe := (stored || (s.history.Unified() && status.AppendReady)) && available && req.Probe && len(p.Devices) > 1 && ctx.Err() == nil && !s.stopping
		if doProbe {
			v.Phase = "probing"
		}
		s.mu.Unlock()
		var probe *monitorProbe
		if doProbe {
			pos := 1 + rotation%(len(p.Devices)-1)
			rotation++
			probe = s.monitorICMP(ctx, p, pos)
		}

		s.mu.Lock()
		if s.history.Unified() {
			writeStart := time.Now()
			stored = s.recordExtendedLocked(req.Revision, result, probe, v.SessionID)
			v.LastV1WriteMS, v.LastV2WriteMS = time.Since(writeStart).Milliseconds(), 0
			status = s.history.Status()
			stored = stored && (status.State == "ready" || status.State == "validating")
			if stored && s.watchLatest != nil && s.lifecycleContext().Err() == nil {
				watchStart := time.Now()
				s.recordWatchHistoryLocked(*v)
				v.LastWatchWriteMS = time.Since(watchStart).Milliseconds()
			}
		}
		s.clearNetworkLocked()
		if available && ctx.Err() == nil && result.Report.CompletionStatus == "complete" && stored && result.NetworkClients != nil && result.NetworkClients.State == "ready" {
			p.Revision = req.Revision
			s.networkLatest, s.networkRunID, s.networkTarget, s.networkRevision = result.NetworkClients, id, p.Devices[0].ID, req.Revision
			s.networkAPs = s.observeWatchEnrollmentLocked(p, result.NetworkClients, result.Identities)
			s.rememberNetworkAssociationsLocked()
		}
		s.finishNetworkFollowupLocked(id)
		result.NetworkClients = nil
		// Do not retain a decrypted profile across the idle interval.
		p, cfg = managedProfile{}, app.Config{}
		s.state.Running = false
		s.state.Result = &result
		s.monitor.lastResult = &result
		if probe != nil {
			v.LastProbe = probe
		}
		v2Start := time.Now()
		if !s.history.Unified() {
			s.recordExtendedLocked(req.Revision, result, probe, v.SessionID)
			v.LastV2WriteMS = time.Since(v2Start).Milliseconds()
		}
		if stored && s.lifecycleContext().Err() == nil {
			healthStart := time.Now()
			s.refreshHealthLocked(v.IntervalSeconds, id)
			if available && s.state.normalized != nil && result.Report.CompletionStatus == "complete" {
				s.rememberTopologyPreviewLocked(req.Revision, s.state.normalized.Snapshot)
			}
			v.LastHealthMS = time.Since(healthStart).Milliseconds()
			if v.FirstHealthMS == nil {
				first := v.LastHealthMS
				v.FirstHealthMS = &first
			}
		}
		v.Resources = resourceInterval(v.Resources, sampleMonitorResources())
		end := time.Now()
		endedAt := end.UTC()
		v.LastFinishedAt, v.LastDurationMS = &endedAt, end.Sub(start).Milliseconds()
		v.CompletedDurationMS += v.LastDurationMS
		v.CompletedCycles++
		v.LastCompletedRunID = ""
		if stored && available && result.Report.CompletionStatus == "complete" && s.healthReport.RunID == id {
			v.LastCompletedRunID = id
		}
		durationSamples[durationOffset] = v.LastDurationMS
		profiles[durationOffset] = result.CollectorProfile
		listSamples[durationOffset] = nil
		if a := peerCycleStats(result.PeerServiceAudit); a != nil {
			listSamples[durationOffset] = a.Lists
		}
		durationOffset = (durationOffset + 1) % len(durationSamples)
		durationCount = min(durationCount+1, len(durationSamples))
		v.RecentDurationCount = durationCount
		orderedProfiles := append(append([]*app.CollectorProfile{}, profiles[durationOffset:]...), profiles[:durationOffset]...)
		v.CollectorPhases = collectorPhaseSummary(orderedProfiles)
		v.RecentListCoverage = listCoverageSummary(listSamples[:])
		ordered := append([]int64(nil), durationSamples[:durationCount]...)
		sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
		v.RecentP95MS = ordered[(95*durationCount+99)/100-1]
		if v.CompletedCycles == 1 || v.LastDurationMS < v.MinDurationMS {
			v.MinDurationMS = v.LastDurationMS
		}
		v.MaxDurationMS = max(v.MaxDurationMS, v.LastDurationMS)
		v.LastCollectorProfile = result.CollectorProfile
		v.LastPeer = &monitorPeer{RunID: id, State: v.PeerReadState, Audit: peerCycleStats(result.PeerServiceAudit)}
		v.HistoryWaitMS = historyWaitMS
		v.LastOtherMS = max(0, v.LastDurationMS-v.LastCollectMS-v.LastV1WriteMS-v.LastV2WriteMS-v.LastWatchWriteMS-v.LastHealthMS-historyWaitMS)
		sample := &monitorCycle{CollectorProfile: result.CollectorProfile, RunID: id, StartedAt: at, DurationMS: v.LastDurationMS, CollectMS: v.LastCollectMS, HistoryMS: v.LastV1WriteMS + v.LastV2WriteMS, WatchMS: v.LastWatchWriteMS, HealthMS: v.LastHealthMS, HistoryWaitMS: historyWaitMS, OtherMS: v.LastOtherMS, Status: v.Reason, ErrorClass: v.LastErrorClass, PeerState: v.PeerReadState}
		if v.CompletedCycles == 1 {
			v.StartupCycle = sample
		} else {
			regularSamples[regularOffset] = v.LastDurationMS
			regularOffset = (regularOffset + 1) % len(regularSamples)
			regularCount = min(regularCount+1, len(regularSamples))
			v.RegularDuration = durationSummary(regularSamples[:regularCount], v.LastDurationMS)
			if v.SlowestRegularCycle == nil || sample.DurationMS > v.SlowestRegularCycle.DurationMS {
				v.SlowestRegularCycle = sample
			}
		}
		if v.SlowestCycle == nil || v.LastDurationMS > v.SlowestCycle.DurationMS {
			v.SlowestCycle = sample
		}
		v.FailedWLANProbes = appendFailedWLANProbes(v.FailedWLANProbes, id, at, result.PeerServiceAudit)

		if audit := result.PeerServiceAudit; audit != nil {
			v.AuditCycles++
			v.CacheHits += audit.ServiceCacheHits
			v.CacheMisses += audit.ServiceCacheMisses
			v.PrimaryPeakWorkers = max(v.PrimaryPeakWorkers, audit.PrimaryPeakInFlight)
			v.ListPeakWorkers = max(v.ListPeakWorkers, audit.ListPeakInFlight)
			v.LastBudgetStop = audit.BudgetStop
			if audit.BudgetStop != "none" {
				v.BudgetStops++
			}
		}
		if !stored {
			block("history_write_failed")
			s.mu.Unlock()
			return
		}
		if ctx.Err() != nil || s.stopping {
			s.mu.Unlock()
			return
		}
		if !available && terminalMonitorError(v.LastErrorClass) {
			block("master_access_blocked")
			s.mu.Unlock()
			return
		}
		// Keep the normal pause; after a successful but already stale
		// acquisition allow one earlier refresh, never a catch-up queue.
		pause := monitorRefreshPause(interval, end, s.healthReport, available, shortenedPreviousPause)
		shortenedPreviousPause = pause < interval
		next := end.Add(pause).UTC()
		v.Phase, v.NextAt = "waiting", &next
		s.mu.Unlock()
		timer := time.NewTimer(pause)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-s.monitor.wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func monitorRefreshPause(interval time.Duration, now time.Time, r health.Report, available, previousShortened bool) time.Duration {
	if available && !previousShortened && r.AcquiredAt != nil && r.View(now.UTC(), true).Freshness == "stale" {
		return min(interval, 5*time.Second)
	}
	return interval
}

// Terminal trust/authentication failures require a new explicit operator start.
// A transient transport outage instead records a gap and waits the full interval.
func terminalMonitorError(code string) bool {
	switch code {
	case "tls_untrusted_root", "tls_hostname_mismatch", "tls_certificate_invalid", "tls_pin_invalid", "tls_pin_mismatch", "trust_store_failed",
		"authentication_required_or_rejected", "http_unauthorized", "auth_credentials_missing", "auth_challenge_unsupported",
		"auth_challenge_invalid", "auth_digest_rejected", "auth_retry_suppressed", "http_forbidden", "soap_not_authorized",
		"target_not_approved", "identity_conflict", "action_not_allowlisted", "http_redirect_denied":
		return true
	default:
		return false
	}
}

func (s *Server) monitorICMP(ctx context.Context, p managedProfile, pos int) *monitorProbe {
	out := &monitorProbe{TargetPosition: pos + 1, At: time.Now().UTC(), Status: "unavailable", RunStatus: "not_tested"}
	cfg, err := managedConfig(p, managedRun{Confirmed: true, Revision: p.Revision, Kind: "latency", DeviceID: p.Devices[pos].ID})
	if err != nil || ctx.Err() != nil {
		return out
	}
	probeCtx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	r := report.Sanitize(s.run(probeCtx, cfg, func(app.Progress) {}).Report)
	out.At = time.Now().UTC()
	out.RunStatus = r.CompletionStatus
	if len(r.TargetAttempts) == 1 {
		out.TargetID = r.TargetAttempts[0].DeviceID
	}
	if len(r.Measurements) == 1 && r.Measurements[0].Metric == "icmp_rtt" {
		m := r.Measurements[0]
		out.Status = string(m.Status)
		out.Sent, out.Received, out.Timeouts, out.Errors = m.Sent, m.Received, m.Timeouts, m.Errors
		out.MeanRTT, out.LossPercent = m.MeanRTT, m.LossPercent
	}
	return out
}

// Supplemental targets are existing stored HTTPS targets only. Do not enroll
// a new certificate or override a pending manual trust decision during this
// optional collector. The transport still enforces the stored pin or PKI.
func collectorProfileTargets(p managedProfile) []app.Target {
	var out []app.Target
	for i, d := range p.Devices {
		if i == 0 || !strings.HasPrefix(d.Endpoint, "https://") || d.origin() == "pending_manual" ||
			(p.policy() == "automatic" && d.Fingerprint == "") {
			continue
		}
		c := p.credentials(d)
		if d.Mode != "none" && !c.configured() {
			continue
		}
		out = append(out, app.Target{Endpoint: d.Endpoint, Fingerprint: d.Fingerprint, Username: c.Username, Password: c.Password})
	}
	return out
}
