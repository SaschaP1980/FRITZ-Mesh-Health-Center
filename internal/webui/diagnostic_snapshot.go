package webui

import (
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/report"
)

type diagnosticClientRow struct {
	discovery.ClientRow
	NodeUID           string `json:"node_uid"`
	QualifiedIPv4     string `json:"qualified_ipv4,omitempty"`
	ReconnectEligible bool   `json:"reconnect_eligible"`
	QueryMAC          string `json:"query_mac,omitempty"`
	QueryBSSID        string `json:"query_bssid,omitempty"`
	QueryChannel      string `json:"query_channel,omitempty"`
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
				QueryMAC: row.Query.MAC, QueryBSSID: row.Query.BSSID, QueryChannel: row.Query.Channel}
			if row.DiagnosticAddress.IsValid() {
				v.QualifiedIPv4 = row.DiagnosticAddress.String()
			}
			rows = append(rows, v)
		}
		for _, d := range network.Rows {
			enrollment[d.ID] = s.networkEnrollmentReasonsLocked(d, snap, snap.AcquiredAt)
		}
	}
	var historyV1, historyV2 any
	if s.history != nil {
		historyV1 = s.history.Status()
	}
	if s.historyExtended != nil {
		historyV2 = s.historyExtended.Status()
	}
	var collector, sanitizedReport, peerDiagnostics, peerAudit, peerQualification, extended any
	if r := s.state.Result; r != nil {
		collector, sanitizedReport = r.Collector, report.Sanitize(r.Report)
		peerDiagnostics, peerAudit, peerQualification, extended = r.PeerDiagnostics, r.PeerServiceAudit, r.PeerQualification, r.Extended
	}
	return map[string]any{
		"schema_version": 1, "captured_at": now.UTC(), "build_version": s.buildVersion, "source_commit": s.buildCommit,
		"run_id": s.state.RunID, "running": s.state.Running, "monitor": monitor, "monitor_preferences": s.monitorPreference,
		"network": network, "client_rows": rows, "inventory": inventory, "enrollment_reasons": enrollment,
		"watch": s.watchViewLocked(), "aliases": s.aliasViewLocked(), "manual_targets": s.manualViewLocked(),
		"dashboard_cached": s.dashboard, "health_cached": s.healthReport, "telemetry": s.state.normalized,
		"collector": collector, "report": sanitizedReport, "target_diagnostics": s.state.Diagnostics,
		"peer_diagnostics": peerDiagnostics, "peer_service_audit": peerAudit, "peer_qualification": peerQualification, "extended": extended,
		"managed": diagnosticManaged(s.state.ManagedView), "security_events": s.security.snapshot(),
		"history_v1_status": historyV1, "history_v2_status": historyV2,
		"reconnect_audit": s.reconnectBook, "reconnect_audit_blocked": s.reconnectBlocked,
		"coverage": map[string]string{
			"inventory": "null means no retained network acquisition; limited flag indicates bounds",
			"history":   "cached dashboard frames and loaded browser ranges only; not full persistent archive",
			"cached":    "backend cached and browser rendered snapshots may differ; compare run IDs and timestamps",
			"secrets":   "no credentials, tokens, cookies, headers, raw payloads or profile files",
		},
	}
}

func (s *Server) diagnosticSnapshotRequest(w http.ResponseWriter) {
	// Marshal while holding the existing read boundary: no mixed cycles or
	// concurrent mutation of maps/slices. No disk reads beyond status metadata.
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
