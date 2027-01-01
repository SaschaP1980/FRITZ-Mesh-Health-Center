package webui

import (
	"net/http"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
)

// SetExtendedHistory installs an independent local store before serving.
// An extension failure never changes the legacy health or monitoring gate.
func (s *Server) SetExtendedHistory(store *history.Store) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.historyExtended = store
}

func (s *Server) recordExtendedLocked(revision string, result app.Result, probe *monitorProbe, session string) bool {
	if s.historyExtended == nil || s.history == nil || revision == "" || s.state.normalized == nil ||
		s.state.normalized.Snapshot.RunID != result.Report.RunID {
		return false
	}
	status := s.history.Status()
	if !s.history.Unified() && ((status.State != "ready" && status.State != "validating") || (status.LastWrite != "saved" && status.LastWrite != "duplicate")) {
		return false
	}
	var p *history.PathObservation
	if probe != nil && probe.TargetID != "" {
		candidate := history.PathObservation{TargetID: probe.TargetID, SessionID: session, At: probe.At,
			Status: probe.Status, RunStatus: probe.RunStatus, Sent: probe.Sent, Received: probe.Received, Timeouts: probe.Timeouts, Errors: probe.Errors,
			MeanRTT: probe.MeanRTT, LossPercent: probe.LossPercent}
		if history.ValidPathObservation(s.state.normalized.Snapshot, candidate) {
			p = &candidate
		}
	}
	// The separate store exposes failures in its own Status, without
	// suppressing accepted V1 evidence or requesting any additional IO.
	return s.historyExtended.AppendExtended(*s.state.normalized, result.Collector, p) == nil
}

func (s *Server) historyRangeRequest(w http.ResponseWriter, r *http.Request) {
	var req history.RangeRequest
	if decode(w, r, &req) != nil || !history.ValidRangeRequest(req) {
		http.Error(w, "history_range_invalid", 400)
		return
	}
	s.mu.Lock()
	store := s.historyExtended
	if req.Kind == "legacy" {
		store = s.history
	}
	// Large interactive scans are explicit and only while idle. They must
	// not compete with collection, mutation or another scan.
	if store == nil || s.state.Running || s.monitor.status.Active || s.stopping || s.observing {
		s.mu.Unlock()
		http.Error(w, "history_range_unavailable_or_busy", 409)
		return
	}
	s.observing = true
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.observing = false; s.mu.Unlock() }()
	result, err := store.Range(r.Context(), req)
	if err != nil {
		http.Error(w, "history_range_unavailable", 409)
		return
	}
	writeJSON(w, result)
}

func (s *Server) historyArchiveRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Confirmed bool `json:"confirmed"`
	}
	if decode(w, r, &req) != nil || !req.Confirmed {
		http.Error(w, "history_archive_confirmation_required", 400)
		return
	}
	s.mu.Lock()
	store := s.historyExtended
	if store == nil || s.state.Running || s.monitor.status.Active || s.stopping || s.observing {
		s.mu.Unlock()
		http.Error(w, "history_archive_unavailable_or_busy", 409)
		return
	}
	s.observing = true
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.observing = false; s.mu.Unlock() }()
	result, err := store.BuildArchive(r.Context())
	if err != nil {
		http.Error(w, "history_archive_unavailable", 409)
		return
	}
	writeJSON(w, result)
}

func (s *Server) historyPolicyRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Confirmed bool           `json:"confirmed"`
		Revision  string         `json:"revision"`
		Limits    history.Limits `json:"limits"`
	}
	if r.Method == "POST" && (decode(w, r, &req) != nil || !req.Confirmed || len(req.Revision) > 64) {
		http.Error(w, "history_policy_confirmation_required", 400)
		return
	}
	if r.Method == "POST" && (req.Limits.Bytes < 1<<20 || req.Limits.Bytes > 128<<20 || req.Limits.Bytes%(1<<20) != 0) {
		http.Error(w, "history_policy_storage_requires_integer_mib", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	store := s.historyExtended
	if store == nil || s.stopping || (r.Method == "POST" && (s.state.Running || s.monitor.status.Active || s.observing)) {
		http.Error(w, "history_policy_unavailable_or_busy", 409)
		return
	}
	var result history.PolicyView
	var err error
	if r.Method == "POST" {
		result, err = store.StagePolicy(req.Revision, req.Limits)
	} else {
		result, err = store.Policy()
	}
	if err != nil {
		http.Error(w, err.Error(), 409)
		return
	}
	writeJSON(w, result)
}
