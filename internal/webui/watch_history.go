package webui

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

const (
	watchHistoryMaxBytes  = 96 << 10
	watchHistoryMaxClosed = 128
	watchHistoryMaxAge    = 30 * 24 * time.Hour
)

type watchHistoryScope struct {
	discovery.WatchIdentity
	TargetID string `json:"target_id"`
	Revision string `json:"revision"`
}

func (v watchHistoryScope) valid() bool {
	return v.WatchIdentity.Valid() && managedIDValid(v.TargetID) && managedIDValid(v.Revision)
}

type watchPeriod struct {
	State      string    `json:"state"`
	First      time.Time `json:"first"`
	Last       time.Time `json:"last"`
	Samples    uint64    `json:"samples"`
	LowerBound bool      `json:"lower_bound"`
}

func watchStateValid(v string) bool {
	switch v {
	case "match", "not_configured", "unknown", "requirement_deviation", "preference_deviation":
		return true
	}
	return false
}

func watchDeviation(v string) bool {
	return v == "requirement_deviation" || v == "preference_deviation"
}

func watchAggregate(band, ap string) string {
	for _, state := range []string{"requirement_deviation", "preference_deviation", "unknown", "match"} {
		if band == state || ap == state {
			return state
		}
	}
	return "not_configured"
}

func (v watchPeriod) valid() bool {
	return watchStateValid(v.State) && !v.First.IsZero() && !v.Last.Before(v.First) && v.Last.Sub(v.First) <= watchHistoryMaxAge &&
		v.Samples > 0 && (v.Samples == 1) == v.First.Equal(v.Last)
}

type watchHistoryEntry struct {
	Scope   watchHistoryScope `json:"scope"`
	Session string            `json:"session"`
	RunID   string            `json:"run_id"`
	Cycle   int               `json:"cycle"`
	At      time.Time         `json:"at"`
	Periods [3]watchPeriod    `json:"periods"`
}

type watchHistoryClosed struct {
	Scope     watchHistoryScope `json:"scope"`
	Criterion int               `json:"criterion"`
	Period    watchPeriod       `json:"period"`
}

type watchHistoryBook struct {
	Version int                  `json:"version"`
	Current []watchHistoryEntry  `json:"current"`
	Closed  []watchHistoryClosed `json:"closed"`
}

func newWatchHistory() watchHistoryBook {
	return watchHistoryBook{Version: 1, Current: []watchHistoryEntry{}, Closed: []watchHistoryClosed{}}
}

func (b watchHistoryBook) valid() bool {
	if b.Version != 1 || len(b.Current) > discovery.MaxWatchProfiles || len(b.Closed) > watchHistoryMaxClosed {
		return false
	}
	seen := map[discovery.WatchIdentity]bool{}
	for _, e := range b.Current {
		if !e.Scope.valid() || seen[e.Scope.WatchIdentity] || !managedIDValid(e.Session) || !managedIDValid(e.RunID) || e.Cycle < 1 || e.At.IsZero() {
			return false
		}
		seen[e.Scope.WatchIdentity] = true
		for _, p := range e.Periods {
			if !p.valid() || !p.Last.Equal(e.At) {
				return false
			}
		}
		if e.Periods[2].State != watchAggregate(e.Periods[0].State, e.Periods[1].State) {
			return false
		}
	}
	for _, c := range b.Closed {
		if !c.Scope.valid() || c.Criterion < 0 || c.Criterion > 2 || !c.Period.valid() || !watchDeviation(c.Period.State) {
			return false
		}
	}
	return true
}

func (b *watchHistoryBook) close(scope watchHistoryScope, criterion int, p watchPeriod) {
	if watchDeviation(p.State) {
		b.Closed = append(b.Closed, watchHistoryClosed{Scope: scope, Criterion: criterion, Period: p})
		if len(b.Closed) > watchHistoryMaxClosed {
			b.Closed = b.Closed[len(b.Closed)-watchHistoryMaxClosed:]
		}
	}
}

// retain removes histories for clients that are no longer opted in. A policy
// revision change closes the old period, never transfers it to the new policy.
func (b *watchHistoryBook) retain(profiles []watchProfile, revision string, now time.Time) {
	allowed := map[discovery.WatchIdentity]watchProfile{}
	for _, p := range profiles {
		allowed[p.WatchIdentity] = p
	}
	var current []watchHistoryEntry
	for _, e := range b.Current {
		if allowed[e.Scope.WatchIdentity].TargetID != e.Scope.TargetID {
			continue
		}
		if e.Scope.Revision != watchRuleRevision(allowed[e.Scope.WatchIdentity], revision) || now.Sub(e.At) > watchHistoryMaxAge {
			for i, p := range e.Periods {
				b.close(e.Scope, i, p)
			}
		} else {
			current = append(current, e)
		}
	}
	b.Current = current
	var closed []watchHistoryClosed
	for _, e := range b.Closed {
		if allowed[e.Scope.WatchIdentity].TargetID == e.Scope.TargetID && !e.Period.Last.After(now) && now.Sub(e.Period.Last) <= watchHistoryMaxAge {
			closed = append(closed, e)
		}
	}
	b.Closed = closed
}

func (b *watchHistoryBook) observe(scope watchHistoryScope, session, run string, cycle int, at time.Time, gap time.Duration, band, ap string) error {
	if !scope.valid() || !managedIDValid(session) || !managedIDValid(run) || cycle < 1 || at.IsZero() ||
		gap <= 0 || gap > 2*time.Hour || !watchStateValid(band) || !watchStateValid(ap) {
		return errors.New("watch_history_invalid_observation")
	}
	at = at.UTC()
	e := watchHistoryEntry{Scope: scope, Session: session, RunID: run, Cycle: cycle, At: at}
	states := [3]string{band, ap, watchAggregate(band, ap)}
	index := -1
	for i, old := range b.Current {
		if old.Scope.WatchIdentity == scope.WatchIdentity {
			index = i
			break
		}
	}
	var old watchHistoryEntry
	if index >= 0 {
		old = b.Current[index]
		if !at.After(old.At) || old.RunID == run || old.Session == session && cycle <= old.Cycle {
			return errors.New("watch_history_out_of_order")
		}
	}
	contiguous := index >= 0 && old.Scope == scope && old.Session == session && old.Cycle+1 == cycle && at.Sub(old.At) <= gap
	for i, state := range states {
		p := old.Periods[i]
		if contiguous && state == p.State && state != "unknown" && at.Sub(p.First) <= watchHistoryMaxAge {
			p.Last, p.Samples = at, p.Samples+1
			e.Periods[i] = p
			continue
		}
		if index >= 0 {
			b.close(old.Scope, i, p)
		}
		e.Periods[i] = watchPeriod{State: state, First: at, Last: at, Samples: 1, LowerBound: !contiguous || p.State == "unknown" || p.State == state}
	}
	if index >= 0 {
		b.Current[index] = e
	} else if len(b.Current) < discovery.MaxWatchProfiles {
		b.Current = append(b.Current, e)
	} else {
		return errors.New("watch_history_profile_limit")
	}
	return nil
}

func (s *Server) watchHistoryStore() *profileStore {
	if s.profile == nil || !s.profile.available() {
		return nil
	}
	return &profileStore{path: filepath.Join(filepath.Dir(s.profile.path), "client-deviations-v1"+s.profile.protector.Info().Extension), protector: s.profile.protector}
}

func loadWatchHistory(store *profileStore) (watchHistoryBook, error) {
	if store == nil {
		return watchHistoryBook{}, errors.New("watch_history_unavailable")
	}
	info, err := os.Lstat(store.path)
	if os.IsNotExist(err) {
		return newWatchHistory(), nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return watchHistoryBook{}, errors.New("watch_history_invalid_file")
	}
	raw, err := store.readProtected()
	if err != nil {
		return watchHistoryBook{}, err
	}
	defer clear(raw)
	var b watchHistoryBook
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if len(raw) > watchHistoryMaxBytes || d.Decode(&b) != nil || d.Decode(new(any)) != io.EOF || !b.valid() {
		return watchHistoryBook{}, errors.New("watch_history_invalid")
	}
	return b, nil
}

func (s *Server) initWatchHistoryLocked() {
	s.initWatchObservationsLocked()
	s.watchHistoryState, s.watchHistory = "unavailable", watchHistoryBook{}
	if s.watchHistoryStore() == nil || !s.historyReadyLocked() || s.watchState != "ready" {
		return
	}
	b, err := loadWatchHistory(s.watchHistoryStore())
	if err != nil {
		s.watchHistoryState = "blocked"
		return
	}
	s.watchHistoryState, s.watchHistory = "ready", b
	if len(b.Current) > 0 || len(b.Closed) > 0 {
		s.pruneWatchHistoryLocked()
	}
}

func (s *Server) commitWatchHistoryLocked(b watchHistoryBook) {
	store := s.watchHistoryStore()
	if store == nil || !s.historyReadyLocked() || !b.valid() {
		s.watchHistoryState = "blocked"
		return
	}
	raw, err := json.Marshal(b)
	for err == nil && len(raw) > watchHistoryMaxBytes && len(b.Closed) > 0 {
		clear(raw)
		b.Closed = b.Closed[1:]
		raw, err = json.Marshal(b)
	}
	defer clear(raw)
	if err != nil || len(raw) > watchHistoryMaxBytes || store.writeProtected(raw) != nil {
		s.watchHistoryState = "blocked"
		return
	}
	readback, err := loadWatchHistory(store)
	verified, marshalErr := json.Marshal(readback)
	defer clear(verified)
	if err != nil || marshalErr != nil || !bytes.Equal(raw, verified) {
		s.watchHistoryState = "blocked"
		return
	}
	s.watchHistory = readback
}

// A durable Reconnect reservation is an explicit observation boundary for
// that client, even if the operation is short enough to fit the normal
// sampling tolerance. Keep the last actually observed timestamps; never
// fabricate an observation at dispatch or infer return from a reservation.
// Call under the server lock after audit readback, before dispatch is allowed.
func (s *Server) interruptWatchHistoryLocked(identity discovery.WatchIdentity, target string) {
	s.interruptWatchObservationsLocked(identity, target)
	if s.watchHistoryState != "ready" {
		return
	}
	b := s.watchHistory
	for i, entry := range b.Current {
		if entry.Scope.WatchIdentity != identity || entry.Scope.TargetID != target {
			continue
		}
		b.Current = append([]watchHistoryEntry(nil), b.Current...)
		b.Closed = append([]watchHistoryClosed(nil), b.Closed...)
		for criterion, period := range entry.Periods {
			b.close(entry.Scope, criterion, period)
		}
		b.Current = append(b.Current[:i], b.Current[i+1:]...)
		// The existing commit marks history blocked on write/readback
		// failure. No stale duration is projected or extended thereafter.
		// History failure must not change the independent audit decision.
		s.commitWatchHistoryLocked(b)
		return
	}
}

// Persist only observations accepted in the existing monitoring transaction.
// Failed cycles create a discontinuity through the server-owned cycle number.
// No extra reads; an independent storage failure never stops infrastructure monitoring.
func (s *Server) recordWatchHistoryLocked(v monitorStatus) {
	if s.watchState != "ready" || s.watchLatest == nil || !s.historyCollectLocked() {
		return
	}
	at := s.watchLatest.AcquiredAt
	if at.IsZero() || at.After(time.Now()) {
		return
	}
	rows := s.watchViewLocked().Rows
	// Capture independent policy-bound observations even if the duration
	// engine is not ready. Caller has already verified the durable cycle.
	s.recordWatchObservationsLocked(v, at, rows)
	if s.watchHistoryState != "ready" || !s.historyReadyLocked() {
		return
	}
	b := s.watchHistory
	b.Current = append([]watchHistoryEntry(nil), b.Current...)
	b.Closed = append([]watchHistoryClosed(nil), b.Closed...)
	b.retain(s.watchBook.Entries, s.watchBook.Revision, at)
	count := 0
	for _, row := range rows {
		if row.Observation == nil || row.RunID != v.LastRunID || row.AcquiredAt == nil || !row.AcquiredAt.Equal(at) {
			continue
		}
		scope := watchHistoryScope{WatchIdentity: row.Profile.WatchIdentity, TargetID: row.Profile.TargetID, Revision: watchRuleRevision(row.Profile, s.watchBook.Revision)}
		if b.observe(scope, v.SessionID, row.RunID, v.Cycles, at, time.Duration(v.IntervalSeconds+75)*time.Second, row.BandMatch, row.APMatch) != nil {
			s.watchHistoryState = "blocked"
			return
		}
		count++
	}
	if count > 0 {
		s.commitWatchHistoryLocked(b)
	}
}

func (s *Server) pruneWatchHistoryLocked() {
	if s.watchObservationState == "ready" {
		b := s.watchObservations
		b.Rows = append([]watchObservationPeriod{}, b.Rows...)
		before := len(b.Rows)
		b.retain(s.watchBook.Entries, time.Now().UTC())
		if len(b.Rows) != before {
			s.saveWatchObservationsLocked(b)
		}
	}
	if s.watchHistoryState != "ready" {
		return
	}
	b := s.watchHistory
	b.Current = append([]watchHistoryEntry(nil), b.Current...)
	b.Closed = append([]watchHistoryClosed(nil), b.Closed...)
	b.retain(s.watchBook.Entries, s.watchBook.Revision, time.Now().UTC())
	s.commitWatchHistoryLocked(b)
}

type watchDuration struct {
	State      string    `json:"state"`
	Since      time.Time `json:"since"`
	Through    time.Time `json:"through"`
	Seconds    int64     `json:"seconds"`
	Samples    uint64    `json:"samples"`
	LowerBound bool      `json:"lower_bound"`
}

func (s *Server) watchDurationsLocked(row watchRow) map[string]watchDuration {
	if s.watchHistoryState != "ready" || !s.monitor.status.Active || row.AcquiredAt == nil || row.RunID == "" {
		return nil
	}
	scope := watchHistoryScope{WatchIdentity: row.Profile.WatchIdentity, TargetID: row.Profile.TargetID, Revision: watchRuleRevision(row.Profile, s.watchBook.Revision)}
	for _, e := range s.watchHistory.Current {
		if e.Scope != scope || e.RunID != row.RunID || !e.At.Equal(*row.AcquiredAt) || e.Session != s.monitor.status.SessionID ||
			e.Periods[0].State != row.BandMatch || e.Periods[1].State != row.APMatch {
			continue
		}
		out := map[string]watchDuration{}
		for i, key := range []string{"band_match", "ap_match", "aggregate"} {
			p := e.Periods[i]
			if watchDeviation(p.State) {
				out[key] = watchDuration{State: p.State, Since: p.First, Through: p.Last, Seconds: int64(p.Last.Sub(p.First) / time.Second), Samples: p.Samples, LowerBound: p.LowerBound}
			}
		}
		return out
	}
	return nil
}
