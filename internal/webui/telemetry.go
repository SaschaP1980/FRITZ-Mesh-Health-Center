package webui

import (
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/report"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

// recordTelemetry is called under the server lock. Retain only the latest
// accepted snapshot in RAM; never compare across configuration revisions or
// failed acquisitions. The normalized export is bound to the current run.
func (s *Server) recordTelemetry(revision string, r model.Report) {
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
	s.previousTelemetry = nil
	s.previousTelemetryRevision = ""
	if revision != "" && current.Status == "available" {
		s.previousTelemetry = &current
		s.previousTelemetryRevision = revision
	}
}
