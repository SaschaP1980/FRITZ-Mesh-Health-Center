package webui

import (
	"context"
	"encoding/json"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
	"net/http"
	"net/url"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/report"
)

type diagnosticClientRow struct {
	discovery.ClientRow
	NodeUID           string                  `json:"node_uid"`
	QualifiedIPv4     string                  `json:"qualified_ipv4,omitempty"`
	ReconnectEligible bool                    `json:"reconnect_eligible"`
	QueryMAC          string                  `json:"query_mac,omitempty"`
	QueryBSSID        string                  `json:"query_bssid,omitempty"`
	QueryChannel      string                  `json:"query_channel,omitempty"`
	WatchChecks       []discovery.ClientCheck `json:"watch_checks"`
	ReconnectChecks   []discovery.ClientCheck `json:"reconnect_checks"`
}

// Only fixed, reviewed presentation/evidence types are used here. Never
// marshal Server, state, Result, raw mesh, managed profiles or HTTP requests.
func (s *Server) diagnosticSnapshotLocked(now time.Time) map[string]any {
	monitor := s.monitorViewLocked()
	network := s.networkViewLocked()
	rows := []diagnosticClientRow{}
	enrollment := map[string][]string{}
	var inventory *discovery.ClientInventoryDiagnostic
	if snap := s.networkLatest; snap != nil {
		inventory = snap.Diagnostic
		for _, row := range snap.Rows {
			v := diagnosticClientRow{ClientRow: row, NodeUID: row.DiagnosticNodeUID, ReconnectEligible: row.ReconnectEligible,
				QueryMAC: row.Query.MAC, QueryBSSID: row.Query.BSSID, QueryChannel: row.Query.Channel, WatchChecks: row.DiagnosticWatchChecks, ReconnectChecks: row.DiagnosticReconnectChecks}
			if row.DiagnosticAddress.IsValid() {
				v.QualifiedIPv4 = row.DiagnosticAddress.String()
			}
			rows = append(rows, v)
		}
		for _, d := range network.Rows {
			enrollment[d.ID] = d.EnrollmentReasons
		}
	}
	var historyV1, historyV2, historyV3 any
	if s.history != nil {
		historyV1 = s.history.Status()
		if s.history.Unified() {
			historyV3 = historyV1
		}
	}
	if s.historyExtended != nil {
		if historyV3 != nil && s.historyExtended == s.history {
			historyV2 = historyV3
		} else {
			historyV2 = s.historyExtended.Status()
		}
	}
	var collector, sanitizedReport, peerDiagnostics, peerAudit, peerQualification, extended, collectorProfile any
	r := s.state.Result
	if r == nil && monitor.Active {
		r = s.monitor.lastResult
	}
	evidenceRun := ""
	if r != nil {
		evidenceRun = r.Report.RunID
		collectorProfile = r.CollectorProfile
		collector, sanitizedReport = r.Collector, report.Sanitize(r.Report)
		peerDiagnostics, peerAudit, peerQualification, extended = r.PeerDiagnostics, r.PeerServiceAudit, r.PeerQualification, r.Extended
	}
	managed := s.state.ManagedView
	if p, err := loadManaged(s.managedStore()); managed == nil && err == nil {
		v := p.view()
		managed = &v
	}
	return map[string]any{
		"schema_version": 1, "captured_at": now.UTC(), "build_version": s.buildVersion, "source_commit": s.buildCommit,
		"run_id": s.state.RunID, "running": s.state.Running, "report_run_id": evidenceRun, "monitor": monitor, "monitor_preferences": s.monitorPreference,
		"network": network, "client_rows": rows, "inventory": inventory, "enrollment_reasons": enrollment,
		"last_observed_associations": s.lastNetworkAssociations,
		"watch":                      s.watchViewLocked(), "aliases": s.aliasViewLocked(), "manual_targets": s.manualViewLocked(),
		"watch_history": s.watchHistory, "watch_history_state": s.watchHistoryState, "watch_observations": s.watchObservations, "watch_observation_state": s.watchObservationState,
		"enrollment_context": map[string]any{"session_id": s.watchEnrollment.SessionID, "revision": s.watchEnrollment.Revision, "target_id": s.watchEnrollment.TargetID, "master_id": s.watchEnrollment.MasterID, "names": s.watchEnrollment.Names, "aps": s.watchEnrollment.APs, "acquired_at": s.watchEnrollment.AcquiredAt, "watch_state": s.watchState, "profile_count": len(s.watchBook.Entries), "profile_limit": discovery.MaxWatchProfiles, "rule_edit_boundary": s.ruleEditBoundaryLocked(), "network_target": s.networkTarget},
		"action_context":     map[string]any{"stopping": s.stopping, "observing": s.observing, "pending_reconnect": diagnosticJob(s.reconnectPending), "active_reconnect": diagnosticJob(s.reconnectActive), "cooldown_seconds": int(reconnectCooldown.Seconds()), "return_window_seconds": int(reconnectReturnWindow.Seconds())},
		"dashboard_cached":   s.dashboard, "health_cached": s.healthReport, "telemetry": s.state.normalized,
		"collector": collector, "report": sanitizedReport, "target_diagnostics": s.state.Diagnostics,
		"peer_diagnostics": peerDiagnostics, "peer_service_audit": peerAudit, "collector_profile": collectorProfile, "peer_qualification": peerQualification, "extended": extended,
		"peer_blocked_audit": s.monitor.blockedAudit, "managed": diagnosticManaged(managed), "security_events": s.security.snapshot(), "ad01": s.ad01,
		"history_v1_status": historyV1, "history_v2_status": historyV2, "history_v3_status": historyV3, "history_status_legacy_aliases": historyV3 != nil,
		"reconnect_audit": s.reconnectBook, "reconnect_audit_blocked": s.reconnectBlocked, "reconnect_audit_error": s.reconnectAuditError,
		"coverage": map[string]string{
			"inventory":    "null means no retained network acquisition; limited flag indicates bounds",
			"history":      "dashboard frames and loaded ranges; exact retained input run IDs requested separately at export, not full persistent archive",
			"cached":       "backend cached and browser rendered snapshots may differ; compare run IDs and timestamps",
			"secrets":      "no credentials, tokens, cookies, headers, raw payloads or profile files",
			"runtime_logs": "current in-process API events, status and action audit; historical OS/procd logs not retained in FMHC",
		},
	}
}

func (s *Server) diagnosticSnapshotRequest(w http.ResponseWriter) {
	// Marshal while holding the existing read boundary: no mixed cycles or
	// concurrent mutation of maps/slices. No new device requests.
	s.mu.Lock()
	b, err := json.Marshal(s.diagnosticSnapshotLocked(time.Now()))
	s.mu.Unlock()
	if err != nil {
		http.Error(w, "Diagnose nicht verfügbar", http.StatusInternalServerError)
		return
	}
	if len(b) > 16*1024*1024 {
		http.Error(w, "Diagnose überschreitet 16 MiB", http.StatusRequestEntityTooLarge)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	download(w, "fmhc-diagnostic-snapshot.json", "application/json", b)
}

func diagnosticManaged(v *managedView) any {
	if v == nil {
		return nil
	}
	devices := []map[string]any{}
	for _, d := range v.Devices {
		var endpoint string
		if u, err := url.Parse(d.Endpoint); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil && u.Host != "" {
			endpoint = u.Scheme + "://" + u.Host
		}
		devices = append(devices, map[string]any{"id": d.ID, "name": d.Name, "endpoint": endpoint, "mode": d.Mode, "configured": d.Configured,
			"pin_present": d.Fingerprint != "", "last_observation": d.Last, "trust_origin": d.TrustOrigin, "trust_at": d.TrustAt})
	}
	return map[string]any{"state": v.State, "revision": v.Revision, "devices": devices, "common_configured": v.CommonConfigured,
		"probe": v.Probe, "source_id": v.SourceID, "medium": v.Medium, "trust_policy": v.TrustPolicy, "trust_events": v.TrustEvents}
}

func diagnosticJob(j *reconnectJob) any {
	if j == nil {
		return nil
	}
	return map[string]any{"operation_id": j.ID, "session_id": j.Session, "revision": j.Revision, "run_id": j.Run, "identity": j.Profile.WatchIdentity, "selection": j.Selection, "managed_revision": j.Managed, "diagnose_only": j.DiagnoseOnly, "inventory": j.Inventory}
}

func (s *Server) diagnosticHistoryRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RunIDs []string `json:"run_ids"`
	}
	if decode(w, r, &req) != nil {
		http.Error(w, "diagnostic_window_invalid", 400)
		return
	}
	s.mu.Lock()
	store := s.history
	s.mu.Unlock()
	if store == nil {
		http.Error(w, "history_unavailable", 409)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 9*time.Second)
	defer cancel()
	// Also stop when the application lifecycle ends.
	ctx, abort := context.WithCancelCause(ctx)
	defer abort(nil)
	stop := context.AfterFunc(s.lifecycleContext(), func() { abort(history.ErrDiagnosticShutdown) })
	defer stop()
	out, err := store.DiagnosticWindow(ctx, req.RunIDs)
	if err != nil {
		http.Error(w, "diagnostic_window_invalid", 400)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, out)
}
