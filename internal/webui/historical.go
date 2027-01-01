package webui

import (
	"context"
	"net/http"
	"slices"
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

// Counts are exact only for fully enclosed periods. Each distinct endpoint
// outside the requested range excludes at least one sample; endpoints inside
// the range prove at least one sample. No interpolation or RSSI attribution.
type observationWindowCoverage struct {
	ExactSamples    uint64 `json:"exact_samples"`
	MinSamples      uint64 `json:"min_samples"`
	MaxSamples      uint64 `json:"max_samples"`
	BoundaryPeriods int    `json:"boundary_periods"`
}

func summarizeObservationWindow(rows []watchObservationPeriod, from, to time.Time) observationWindowCoverage {
	var c observationWindowCoverage
	for _, p := range rows {
		if p.Last.Before(from) || p.First.After(to) {
			continue
		}
		left, right := p.First.Before(from), p.Last.After(to)
		if !left && !right {
			c.ExactSamples += p.Samples
			c.MinSamples += p.Samples
			c.MaxSamples += p.Samples
			continue
		}
		c.BoundaryPeriods++
		outside := uint64(0)
		if left {
			outside++
		}
		if right {
			outside++
		}
		if outside == 1 {
			c.MinSamples++
		}
		if p.Samples >= outside {
			c.MaxSamples += p.Samples - outside
		}
	}
	return c
}

func (s *Server) historicalWatchRequest(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Identity discovery.WatchIdentity `json:"identity"`
		From     time.Time               `json:"from"`
		To       time.Time               `json:"to"`
	}
	if decode(w, r, &q) != nil || !q.Identity.Valid() || !q.To.After(q.From) || q.To.Sub(q.From) > watchObservationMaxAge || q.To.After(time.Now().Add(time.Minute)) {
		http.Error(w, "watch_history_invalid", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.watchState != "ready" || (s.watchHistoryState != "ready" && s.watchObservationState != "ready") {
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
	if s.watchHistoryState == "ready" {
		for _, e := range s.watchHistory.Closed {
			add(e.Scope, e.Criterion, e.Period)
		}
		for _, e := range s.watchHistory.Current {
			for k, p := range e.Periods {
				add(e.Scope, k, p)
			}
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
	// Do not hold the monitor lock for the potentially longer segment scan.
	if s.historyPageBusy || s.stopping {
		http.Error(w, "watch_history_busy", 409)
		return
	}
	s.historyPageBusy = true
	revision := s.watchBook.Revision
	observationState, deviationState := s.watchObservationState, s.watchHistoryState
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	observations, segmentsComplete := s.readObservationSegments(ctx, q.Identity, target, q.From, q.To, observations)
	cancel()
	s.mu.Lock()
	s.historyPageBusy = false
	if s.watchBook.Revision != revision || s.watchState != "ready" {
		http.Error(w, "watch_history_scope_changed", 409)
		return
	}
	sort.SliceStable(observations, func(i, j int) bool { return observations[i].First.Before(observations[j].First) })
	// Separate actual evidence bounds from the requested time range. Legacy
	// periods and new observation periods overlap: do not sum them.
	var first, last *time.Time
	for _, p := range observations {
		if first == nil || p.First.Before(*first) {
			v := p.First
			first = &v
		}
		if last == nil || p.Last.After(*last) {
			v := p.Last
			last = &v
		}
	}
	writeJSON(w, map[string]any{"rows": rows, "from": q.From, "to": q.To, "complete": false,
		"coverage":                     "bounded_device_observations_and_legacy_deviation_periods",
		"raw_client_history_available": false, "deviation_state": deviationState,
		"limit": watchHistoryMaxClosed, "observations": observations, "observation_state": observationState, "segment_scan_complete": segmentsComplete,
		"observation_limit": watchObservationLimit, "observed_first": first, "observed_last": last, "window_coverage": summarizeObservationWindow(observations, q.From, q.To)})
}

type historicalReconnectRow struct {
	ID          string        `json:"id"`
	ClientID    string        `json:"client_id"`
	At          time.Time     `json:"at"`
	State       string        `json:"state"`
	ResultState string        `json:"result_state"`
	Attempted   bool          `json:"attempted"`
	Loss        bool          `json:"loss"`
	Returned    bool          `json:"returned"`
	Verified    bool          `json:"verified"`
	Band        string        `json:"band_match,omitempty"`
	AP          string        `json:"ap_match,omitempty"`
	BeforeBand  string        `json:"before_band,omitempty"`
	AfterBand   string        `json:"after_band,omitempty"`
	BeforeAP    string        `json:"before_ap,omitempty"`
	AfterAP     string        `json:"after_ap,omitempty"`
	Detail      reconnectView `json:"detail"`
	CompletedAt *time.Time    `json:"completed_at,omitempty"`
	Dismissed   bool          `json:"dismissed"`
}

func (s *Server) historicalReconnectRequest(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Identity discovery.WatchIdentity `json:"identity"`
		From     time.Time               `json:"from"`
		To       time.Time               `json:"to"`
	}
	if decode(w, r, &q) != nil || !q.Identity.Valid() || q.From.IsZero() || !q.To.After(q.From) || q.To.Sub(q.From) > reconnectRetention || q.To.After(time.Now().Add(time.Minute)) {
		http.Error(w, "reconnect_history_invalid", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reconnectBlocked || s.reconnectBook.Version != 1 {
		http.Error(w, "reconnect_history_unavailable", 409)
		return
	}
	if s.historyPageBusy || s.stopping {
		http.Error(w, "reconnect_history_busy", 409)
		return
	}
	s.historyPageBusy = true
	hot := []reconnectEntry{}
	for _, entries := range [][]reconnectEntry{s.reconnectBook.Entries, s.reconnectBook.Diagnostics} {
		for _, e := range entries {
			if e.Identity == q.Identity {
				hot = append(hot, e)
			}
		}
	}
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	entries, complete := s.readReconnectSegments(ctx, q.Identity, q.From, q.To, hot)
	cancel()
	s.mu.Lock()
	s.historyPageBusy = false
	rows := []historicalReconnectRow{}
	var first, last *time.Time
	retained := 0
	seen := map[string]bool{}
	for _, e := range entries {
		if seen[e.ID] {
			continue
		}
		seen[e.ID] = true
		retained++
		if first == nil || e.At.Before(*first) {
			v := e.At
			first = &v
		}
		if last == nil || e.At.After(*last) {
			v := e.At
			last = &v
		}
		if e.At.Before(q.From) || e.At.After(q.To) {
			continue
		}
		p := e.projectResult()
		detail := reconnectView{OperationID: e.ID, Stage: e.State, At: e.At, DiagnoseOnly: p.DiagnoseOnly,
			BeforeBand: e.BeforeBand, BeforeAP: e.BeforeAP, LastCheck: e.LastCheck, Result: &p,
			Followup: e.Followup, Band: e.Band, AP: e.AP}
		dismissed := s.reconnectDismissals.Version == 1 && slices.Contains(s.reconnectDismissals.IDs, e.ID) && reconnectDismissible(detail)
		rows = append(rows, historicalReconnectRow{
			ID: e.ID, ClientID: e.Identity.ClientID, At: e.At, State: e.State, ResultState: p.State,
			Attempted: p.Attempted, Loss: p.Loss, Returned: p.Return, Verified: p.AuditVerified(),
			Band: e.Band, AP: e.AP, BeforeBand: e.BeforeBand, AfterBand: p.AfterBand,
			BeforeAP: e.BeforeAP, AfterAP: p.AfterAP, CompletedAt: e.CompletedAt,
			Detail: detail, Dismissed: dismissed,
		})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].At.After(rows[j].At) })
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, map[string]any{"rows": rows, "from": q.From, "to": q.To, "complete": false, "coverage": "bounded_audit", "segment_scan_complete": complete, "retained_count": retained, "retained_first": first, "retained_last": last, "attempt_limit": reconnectAuditLimit, "diagnostic_limit": 64})
}
