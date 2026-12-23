package webui

import (
	"sort"
	"time"
)

const diagnosticAssociationLimit = 512

type diagnosticAssociation struct {
	ClientID string    `json:"client_id"`
	Name     string    `json:"name"`
	APID     string    `json:"ap_id"`
	Medium   string    `json:"medium"`
	Band     string    `json:"band"`
	RunID    string    `json:"run_id"`
	At       time.Time `json:"acquired_at"`
}

type diagnosticAssociationCache struct {
	MasterID string                           `json:"master_id"`
	TargetID string                           `json:"target_id"`
	Revision string                           `json:"profile_revision"`
	Rows     map[string]diagnosticAssociation `json:"rows"`
	Limited  bool                             `json:"limited"`
}

// Latest known observations, process-local only, never used for decisions.
// An old association is explicitly timestamped and cannot enable an action.
func (s *Server) rememberNetworkAssociationsLocked() {
	snap := s.networkLatest
	if snap == nil {
		return
	}
	c := &s.lastNetworkAssociations
	if c.Rows == nil || c.MasterID != snap.MasterID || c.TargetID != s.networkTarget || c.Revision != s.networkRevision {
		*c = diagnosticAssociationCache{MasterID: snap.MasterID, TargetID: s.networkTarget, Revision: s.networkRevision, Rows: map[string]diagnosticAssociation{}}
	}
	for _, r := range snap.Rows {
		if r.State != "observed" || r.APID == "" {
			continue
		}
		stable := false
		for _, check := range r.DiagnosticWatchChecks {
			if check.Check == "unique_node_mac" && check.State == "pass" {
				stable = true
			}
		}
		if !stable {
			continue
		}
		c.Rows[r.ID] = diagnosticAssociation{ClientID: r.ID, Name: r.Name, APID: r.APID, Medium: r.Medium, Band: r.Band, RunID: s.networkRunID, At: snap.AcquiredAt}
	}
	if len(c.Rows) <= diagnosticAssociationLimit {
		return
	}
	c.Limited = true
	ids := make([]string, 0, len(c.Rows))
	for id := range c.Rows {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := c.Rows[ids[i]], c.Rows[ids[j]]
		if a.At.Equal(b.At) {
			return ids[i] < ids[j]
		}
		return a.At.Before(b.At)
	})
	for _, id := range ids[:len(ids)-diagnosticAssociationLimit] {
		delete(c.Rows, id)
	}
}
