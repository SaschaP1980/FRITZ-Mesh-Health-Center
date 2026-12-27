package webui

import (
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/health"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/report"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

// recordTelemetry is called under the server lock. Retain only the latest
// accepted snapshot in RAM; never compare across configuration revisions or
// failed acquisitions. The normalized export is bound to the current run.
func (s *Server) recordTelemetry(revision string, r model.Report) {
	s.recordTelemetryDeferredHealth(revision, r)
	if s.history != nil && !s.history.Unified() && revision != "" && (s.history.Status().LastWrite == "saved" || s.history.Status().LastWrite == "duplicate") {
		s.refreshHealthLocked(s.monitor.status.IntervalSeconds, s.state.normalized.Snapshot.RunID)
	}
}

// Monitor completes the V1/V2 pair before expensive history projection.
func (s *Server) recordTelemetryDeferredHealth(revision string, r model.Report) {
	current := telemetry.Normalize(report.Sanitize(r))
	prior := s.previousTelemetry
	if revision == "" || revision != s.previousTelemetryRevision {
		prior = nil
	}
	batch := telemetry.Compare(prior, current)
	if prior == nil && current.Status == "available" && s.previousTelemetry != nil {
		batch.ComparisonStatus = "configuration_changed"
	}
	s.state.normalized = &batch
	if s.history != nil && revision != "" && !s.history.Unified() {
		// Store owns the write outcome and exposes it in the local status.
		// A failed local write does not invalidate the current M02 evidence.
		if err := s.history.Append(batch); err != nil {
			s.healthReport = health.Unavailable("history_write_failed", s.monitor.status.IntervalSeconds)
			s.dashboard = dashboardUnavailable()
		}
	}
	s.previousTelemetry = nil
	s.previousTelemetryRevision = ""
	if revision != "" && current.Status == "available" {
		s.previousTelemetry = &current
		s.previousTelemetryRevision = revision
	}
}
