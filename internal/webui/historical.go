package webui

import (
	"context"
	"net/http"
	"sort"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
)

// Only one small explicit page at a time; don't start during collection or
// near its next scheduled deadline. No observing/run-owner claim or device IO.
func (s *Server) historicalPageRequest(w http.ResponseWriter, r *http.Request) {
	var q history.SamplePageRequest
	if decode(w, r, &q) != nil || !history.ValidSamplePage(q) || q.To.After(time.Now().Add(time.Minute)) {
		http.Error(w, "history_page_invalid", 400)
		return
	}
	s.mu.Lock()
	st := s.historyExtended
	if q.Kind == "legacy" || q.Kind == "topology" {
		st = s.history
	}
	m := s.monitor.status
	if st == nil || s.historyPageBusy || s.stopping || s.state.Running || s.observing ||
		(m.Active && (m.Phase != "waiting" || m.NextAt == nil || time.Until(*m.NextAt) < 7*time.Second)) {
		s.mu.Unlock()
		http.Error(w, "history_page_busy", 409)
		return
	}
	s.historyPageBusy = true
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.historyPageBusy = false; s.mu.Unlock() }()
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	stop := context.AfterFunc(s.lifecycleContext(), cancel)
	defer stop()
	page, err := st.SamplePage(ctx, q)
	if err != nil {
		http.Error(w, "history_page_unavailable", 409)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, page)
}

type historicalWatchPeriod struct {
	Revision  string      `json:"revision"`
	Criterion int         `json:"criterion"`
	Period    watchPeriod `json:"period"`
}

func (s *Server) historicalWatchRequest(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Identity discovery.WatchIdentity `json:"identity"`
		From     time.Time               `json:"from"`
		To       time.Time               `json:"to"`
	}
	if decode(w, r, &q) != nil || !q.Identity.Valid() || !q.To.After(q.From) || q.To.Sub(q.From) > watchHistoryMaxAge || q.To.After(time.Now().Add(time.Minute)) {
		http.Error(w, "watch_history_invalid", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.watchHistoryState != "ready" || s.watchState != "ready" {
		http.Error(w, "watch_history_unavailable", 409)
		return
	}
	target := ""
	for _, p := range s.watchBook.Entries {
		if p.WatchIdentity == q.Identity {
			target = p.TargetID
		}
	}
	if target == "" {
		http.Error(w, "watch_history_scope", 409)
		return
	}
	rows := []historicalWatchPeriod{}
	add := func(scope watchHistoryScope, k int, p watchPeriod) {
		if scope.WatchIdentity == q.Identity && scope.TargetID == target && !p.Last.Before(q.From) && !p.First.After(q.To) {
			rows = append(rows, historicalWatchPeriod{scope.Revision, k, p})
		}
	}
	for _, e := range s.watchHistory.Closed {
		add(e.Scope, e.Criterion, e.Period)
	}
	for _, e := range s.watchHistory.Current {
		for k, p := range e.Periods {
			add(e.Scope, k, p)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Period.First.Before(rows[j].Period.First) })
	w.Header().Set("Cache-Control", "no-store")
	// Existing store only retains closed deviations, not all past good/unknown
	// observations. Never infer absence of deviations or complete coverage.
	observations := []watchObservationPeriod{}
	if s.watchObservationState == "ready" {
		for _, p := range s.watchObservations.Rows {
			if p.Scope.WatchIdentity == q.Identity && p.Scope.TargetID == target && !p.Last.Before(q.From) && !p.First.After(q.To) {
				observations = append(observations, p)
			}
		}
	}
	sort.SliceStable(observations, func(i, j int) bool { return observations[i].First.Before(observations[j].First) })
	writeJSON(w, map[string]any{"rows": rows, "from": q.From, "to": q.To, "coverage": "retained_deviations_and_current_period_only", "limit": watchHistoryMaxClosed, "observations": observations, "observation_state": s.watchObservationState, "observation_limit": watchObservationLimit})
}

type historicalReconnectRow struct {
	ID          string    `json:"id"`
	ClientID    string    `json:"client_id"`
	At          time.Time `json:"at"`
	State       string    `json:"state"`
	ResultState string    `json:"result_state"`
	Attempted   bool      `json:"attempted"`
	Loss        bool      `json:"loss"`
	Returned    bool      `json:"returned"`
	Verified    bool      `json:"verified"`
	Band        string    `json:"band_match,omitempty"`
	AP          string    `json:"ap_match,omitempty"`
	BeforeBand  string    `json:"before_band,omitempty"`
	AfterBand   string    `json:"after_band,omitempty"`
}

func (s *Server) historicalReconnectRequest(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Identity discovery.WatchIdentity `json:"identity"`
	}
	if decode(w, r, &q) != nil || !q.Identity.Valid() {
		http.Error(w, "reconnect_history_invalid", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reconnectBlocked || s.reconnectBook.Version != 1 {
		http.Error(w, "reconnect_history_unavailable", 409)
		return
	}
	rows := []historicalReconnectRow{}
	for _, entries := range [][]reconnectEntry{s.reconnectBook.Entries, s.reconnectBook.Diagnostics} {
		for _, e := range entries {
			if e.Identity != q.Identity {
				continue
			}
			p := e.projectResult()
			rows = append(rows, historicalReconnectRow{e.ID, e.Identity.ClientID, e.At, e.State, p.State, p.Attempted, p.Loss, p.Return, p.AuditVerified(), e.Band, e.AP, e.BeforeBand, p.AfterBand})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].At.After(rows[j].At) })
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, map[string]any{"rows": rows, "attempt_limit": reconnectAuditLimit, "diagnostic_limit": 64})
}
