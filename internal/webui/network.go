package webui

import (
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

// Local-only snapshot projection. Never part of report or history.
type networkView struct {
	State      string            `json:"state"`
	RunID      string            `json:"run_id,omitempty"`
	Revision   string            `json:"profile_revision,omitempty"`
	MasterID   string            `json:"master_id,omitempty"`
	AcquiredAt *time.Time        `json:"acquired_at,omitempty"`
	APs        map[string]string `json:"watch_aps,omitempty"`
	Rows       []networkDevice   `json:"rows"`
}

type networkDevice struct {
	ID        string                `json:"id"`
	Name      string                `json:"name,omitempty"`
	IPv4      string                `json:"ipv4,omitempty"`
	Links     []discovery.ClientRow `json:"links"`
	Profile   *watchProfile         `json:"profile,omitempty"`
	CanEnroll bool                  `json:"can_enroll"`
	Reconnect reconnectView         `json:"reconnect"`
}

func (s *Server) clearNetworkLocked() {
	s.networkLatest, s.networkRunID, s.networkTarget, s.networkRevision, s.networkAPs = nil, "", "", "", nil
}

func (s *Server) reconnectRunCurrentLocked(job *reconnectJob) bool {
	if job.Inventory {
		return s.networkLatest != nil && s.networkRunID == job.Run && s.networkTarget == job.Profile.TargetID && s.networkRevision == job.Managed
	}
	return s.watchLatestRunID == job.Run
}

// Use the same gate and audit result as the watched-client presentation.
// A transient identity is not a stored watch profile and never creates one.
func (s *Server) networkReconnectRowsLocked() []watchRow {
	if s.networkLatest == nil {
		return nil
	}
	snap := s.networkLatest
	counts := map[string]int{}
	for _, r := range snap.Rows {
		counts[r.ID]++
	}
	var rows []watchRow
	seen := map[string]bool{}
	for _, r := range snap.Rows {
		if seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		p := watchProfile{WatchIdentity: discovery.WatchIdentity{MasterID: snap.MasterID, ClientID: r.ID}, TargetID: s.networkTarget, Name: r.Name}
		for _, saved := range s.watchBook.Entries {
			if saved.WatchIdentity == p.WatchIdentity && saved.TargetID == p.TargetID {
				p = saved
				break
			}
		}
		at := snap.AcquiredAt
		row := watchRow{Profile: p, AcquiredAt: &at, RunID: s.networkRunID}
		if counts[r.ID] == 1 && r.WatchEligible {
			row.Observation = &discovery.WatchObservation{ClientID: r.ID, State: r.State, APID: r.APID, Band: r.Band, Medium: r.Medium, AssociationID: r.AssociationID}
		}
		row.Reconnect = s.reconnectRowLocked(row)
		if row.Reconnect.Allowed {
			switch {
			case !r.TestReady:
				row.Reconnect.Allowed, row.Reconnect.Reason = false, "client_address_unqualified"
			case s.networkRevision != s.monitor.status.ProfileRevision:
				row.Reconnect.Allowed, row.Reconnect.Reason = false, "snapshot_stale"
			case s.watchState != "ready":
				row.Reconnect.Allowed, row.Reconnect.Reason = false, "audit_unavailable"
			}
		}
		if row.Reconnect.Reason == "wlan_required" && (counts[r.ID] != 1 || r.Medium == "WLAN") {
			row.Reconnect.Reason = "association_unqualified"
		}
		rows = append(rows, row)
	}
	return rows
}

func (s *Server) networkViewLocked() networkView {
	v := networkView{State: "unavailable", Rows: []networkDevice{}}
	snap := s.networkLatest
	if snap == nil {
		return v
	}
	at := snap.AcquiredAt
	v.State, v.RunID, v.Revision, v.MasterID, v.AcquiredAt, v.APs = "ready", s.networkRunID, s.networkRevision, snap.MasterID, &at, s.networkAPs
	positions := map[string]int{}
	for _, r := range snap.Rows {
		i, ok := positions[r.ID]
		if !ok {
			i = len(v.Rows)
			positions[r.ID] = i
			v.Rows = append(v.Rows, networkDevice{ID: r.ID, Name: r.Name})
		}
		d := &v.Rows[i]
		d.Links = append(d.Links, r)
		if r.DiagnosticAddress.Is4() {
			d.IPv4 = r.DiagnosticAddress.String()
		}
	}
	for _, row := range s.networkReconnectRowsLocked() {
		d := &v.Rows[positions[row.Profile.ClientID]]
		d.Reconnect = row.Reconnect
		for _, p := range s.watchBook.Entries {
			if p.WatchIdentity == row.Profile.WatchIdentity && p.TargetID == s.networkTarget {
				profile := p
				d.Profile = &profile
				break
			}
		}
		e := s.watchEnrollment
		d.CanEnroll = d.Profile == nil && s.watchState == "ready" && s.ruleEditBoundaryLocked() &&
			len(s.watchBook.Entries) < discovery.MaxWatchProfiles && e.Revision == s.networkRevision && e.MasterID == snap.MasterID &&
			e.TargetID == s.networkTarget && e.AcquiredAt.Equal(at) && e.SessionID == s.monitor.status.SessionID &&
			e.Names[d.ID] != "" && recentRuleEvidence(at, 135*time.Second)
	}
	return v
}
