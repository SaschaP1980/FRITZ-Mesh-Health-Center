package webui

import (
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

// The monitor owns the run boundary. A synchronous local transaction under
// the same lock as collection start/completion is safe only while waiting.
// Never interrupt a session, wake its timer, or modify a reserved action.
func (s *Server) ruleEditBoundaryLocked() bool {
	return !s.state.Running && !s.stopping && !s.observing && s.reconnectPending == nil && s.reconnectActive == nil &&
		(!s.monitor.status.Active || s.monitor.status.Phase == "waiting")
}

func recentRuleEvidence(at time.Time, budget time.Duration) bool {
	age := time.Since(at)
	return !at.IsZero() && age >= 0 && age <= budget
}

// Passive enrollment is valid for the latest completed session cycle.
// Manual evidence and reconnect retain their independent strict age limits.
func (s *Server) passiveEnrollmentFreshLocked(at time.Time) bool {
	m := s.monitor.status
	if !m.Active || m.Phase != "waiting" || m.IntervalSeconds < 60 || m.IntervalSeconds > 3600 ||
		s.networkRunID != m.LastRunID || !managedIDValid(m.LastRunID) {
		return false
	}
	return recentRuleEvidence(at, time.Duration(m.IntervalSeconds+75)*time.Second)
}

func (s *Server) liveWatchScopeLocked(p managedProfile, id discovery.WatchIdentity) bool {
	m := s.monitor.status
	return len(p.Devices) > 0 && p.Revision == m.ProfileRevision && s.watchLatest != nil &&
		s.watchLatest.MasterID == id.MasterID && s.watchTargetID == p.Devices[0].ID &&
		managedIDValid(m.LastRunID) && s.watchLatestRunID == m.LastRunID && recentRuleEvidence(s.watchLatest.AcquiredAt, time.Duration(m.IntervalSeconds+75)*time.Second)
}

// Unlike alias editing, this read-only qualification does not unlock the
// alias mutation endpoint. Require the exact most recent completed cycle.
func (s *Server) liveRuleAliasesLocked(revision, master string) (aliasView, bool) {
	v := s.aliasViewLocked()
	m, d, o := s.monitor.status, s.dashboard, s.aliasObservation
	if !s.historyReadyLocked() || !m.Active || !managedIDValid(m.LastRunID) || !s.ruleEditBoundaryLocked() || revision != m.ProfileRevision || v.State != "ready" ||
		d.State != "ready" || d.MasterID != master || d.RunID != d.SnapshotRunID || d.SnapshotRunID != m.LastRunID ||
		d.AcquiredAt == nil || !recentRuleEvidence(*d.AcquiredAt, time.Duration(m.IntervalSeconds+75)*time.Second) ||
		o.MasterID != master || o.RunID != d.SnapshotRunID || o.ProfileRevision != revision || v.ProfileRevision != revision {
		return v, false
	}
	p, err := loadManaged(s.managedStore())
	if err != nil || len(p.Devices) == 0 || p.Revision != revision {
		return v, false
	}
	counts := map[string]int{}
	for _, row := range v.Rows {
		counts[row.ID]++
	}
	for i := range v.Rows {
		row := &v.Rows[i]
		row.CanEdit = counts[row.ID] == 1 && row.Qualified && row.Present && row.Evidence == "reported_mac" && o.Devices[row.ID].ID == row.ID
	}
	return v, true
}

func (s *Server) liveRuleAPLocked(revision, master, ap string) bool {
	v, ok := s.liveRuleAliasesLocked(revision, master)
	if !ok {
		return false
	}
	masterCount, apCount := 0, 0
	for _, row := range v.Rows {
		if row.CanEdit && row.ID == master {
			masterCount++
		}
		if row.CanEdit && row.ID == ap {
			apCount++
		}
	}
	return masterCount == 1 && apCount == 1
}

// Legacy files use the book revision. Preserve it for unchanged profiles
// on the next save; only changed rule semantics get a fresh revision.
func watchRuleRevision(p watchProfile, fallback string) string {
	if p.RuleRevision != "" {
		return p.RuleRevision
	}
	return fallback
}

func sameWatchBands(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for _, band := range a {
		found := false
		for _, other := range b {
			found = found || band == other
		}
		if !found {
			return false
		}
	}
	return true
}

func sameWatchRules(a, b watchProfile) bool {
	return sameWatchBands(a.Bands, b.Bands) && (len(a.Bands) == 0 || a.BandPolicy == b.BandPolicy) &&
		a.PreferredAP == b.PreferredAP && (a.PreferredAP == "" || a.APPolicy == b.APPolicy)
}

func sameWatchProfile(a, b watchProfile) bool {
	return sameWatchRules(a, b) && a.Purpose == b.Purpose && a.BandPolicy == b.BandPolicy && a.APPolicy == b.APPolicy
}
