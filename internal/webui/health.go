package webui

import (
	"encoding/json"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/health"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

// Refresh only at startup and after a durable history append. ExportRecent
// revalidates the bounded history window under its own store lock. Never read
// devices or re-read history on UI polling. Caller owns the server mutex.
func (s *Server) refreshHealthLocked(pause int, expectedRun string) {
	s.healthReport = health.Unavailable("history_unavailable", pause)
	s.dashboard = dashboardUnavailable()
	if s.history == nil {
		return
	}
	if st := s.history.Status(); st.State == "validating" {
		s.healthReport = health.Unavailable("history_validating", pause)
		if expectedRun != "" && s.state.normalized != nil && s.state.normalized.Snapshot.RunID == expectedRun && (st.LastWrite == "saved" || st.LastWrite == "duplicate") {
			s.dashboard = projectDashboard([]telemetry.Batch{*s.state.normalized}, false, pause)
			s.healthReport.RunID = expectedRun
			s.healthReport.AcquiredAt = s.dashboard.AcquiredAt
		}
		return
	}
	raw, err := s.history.ExportRecentContext(s.lifecycleContext())
	if err != nil {
		return
	}
	var exported history.Export
	if json.Unmarshal(raw, &exported) != nil || exported.SchemaVersion != history.SchemaVersion || exported.Status.State != "ready" || len(exported.Records) > health.WindowLimit {
		return
	}
	batches := make([]telemetry.Batch, 0, len(exported.Records))
	for _, record := range exported.Records {
		if s.lifecycleContext().Err() != nil {
			return
		}
		var r history.Record
		if json.Unmarshal(record, &r) != nil || r.Version != history.SchemaVersion {
			return
		}
		batches = append(batches, r.Batch)
	}
	if s.lifecycleContext().Err() != nil {
		return
	}
	out := health.Evaluate(batches, exported.Truncated, pause)
	if expectedRun != "" && out.RunID != expectedRun {
		s.healthReport = health.Unavailable("history_latest_run_mismatch", pause)
		return
	}
	s.healthReport = out
	s.dashboard = projectDashboard(batches, exported.Truncated, pause)
}

// Mode is current-session only after the matching monitoring cycle has
// completed. A stopped/restarted app never presents a past report as live.
func (s *Server) healthViewLocked(now time.Time, monitor monitorStatus, status *history.Status) health.Report {
	if status != nil && status.State == "validating" {
		if s.healthReport.Reason == "history_validating" {
			r := s.healthReport
			return r.View(now.UTC(), monitor.Active && monitor.Phase == "waiting" && !s.state.Running && r.RunID == monitor.LastRunID)
		}
		return health.Unavailable("history_validating", monitor.IntervalSeconds)
	}
	if status == nil || status.State != "ready" || status.LastWrite == "not_saved" || status.LastWrite == "committed_with_error" {
		return health.Unavailable("history_unavailable", monitor.IntervalSeconds)
	}
	r := s.healthReport
	if r.SchemaVersion != health.SchemaVersion {
		return health.Unavailable("no_history_records", monitor.IntervalSeconds)
	}
	active := monitor.Active && monitor.Phase == "waiting" && !s.state.Running && r.RunID != "" && r.RunID == monitor.LastRunID
	return r.View(now.UTC(), active)
}
