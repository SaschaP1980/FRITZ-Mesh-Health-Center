package webui

import (
	"net/netip"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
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
	Followup   *networkFollowup  `json:"followup,omitempty"`
}

type networkDevice struct {
	ID                string                `json:"id"`
	Name              string                `json:"name,omitempty"`
	IPv4              string                `json:"ipv4,omitempty"`
	ObservedIPv4      []string              `json:"observed_ipv4,omitempty"`
	EnrollmentReasons []string              `json:"enrollment_reasons"`
	Links             []discovery.ClientRow `json:"links"`
	Profile           *watchProfile         `json:"profile,omitempty"`
	CanEnroll         bool                  `json:"can_enroll"`
	Reconnect         reconnectView         `json:"reconnect"`
}

// Keep only the latest operation's before/first-following-cycle evidence in
// RAM, distinct from the durable action audit and without a watch profile.
type networkFollowup struct {
	Identity    discovery.WatchIdentity `json:"identity"`
	Name        string                  `json:"name"`
	OperationID string                  `json:"operation_id"`
	BeforeRun   string                  `json:"before_run_id"`
	BeforeAt    time.Time               `json:"before_at"`
	Before      []discovery.ClientRow   `json:"before"`
	AfterRun    string                  `json:"after_run_id,omitempty"`
	AfterAt     *time.Time              `json:"after_at,omitempty"`
	After       []discovery.ClientRow   `json:"after,omitempty"`
	State       string                  `json:"state"`
	Reconnect   reconnectView           `json:"reconnect"`
}

func networkLinks(snap *discovery.ClientSnapshot, id string) []discovery.ClientRow {
	var out []discovery.ClientRow
	if snap != nil {
		for _, r := range snap.Rows {
			if r.ID == id {
				r.Fields = networkFields(r.Fields)
				r.AssociationChecks = nil
				out = append(out, r)
			}
		}
	}
	return out
}

func (s *Server) beginNetworkFollowupLocked(job *reconnectJob) {
	if !job.Inventory || s.networkLatest == nil {
		return
	}
	s.networkFollowup = &networkFollowup{Identity: job.Profile.WatchIdentity, Name: job.Profile.Name, OperationID: job.ID, BeforeRun: job.Run, BeforeAt: s.networkLatest.AcquiredAt,
		Before: networkLinks(s.networkLatest, job.Profile.ClientID), State: "waiting"}
}

// Reconciliation is a read-only continuation of the last reserved action.
// A later observation cannot repair missing loss or configuration evidence.
func (s *Server) reconcileReconnectReturnLocked(run string) {
	if s.reconnectActive != nil || s.reconnectPending != nil || s.reconnectBlocked || s.networkLatest == nil || s.networkRunID != run || len(s.reconnectBook.Entries) == 0 {
		return
	}
	entries := append([]reconnectEntry{}, s.reconnectBook.Entries...)
	last := &entries[len(entries)-1]
	r := last.Result
	at := s.networkLatest.AcquiredAt
	if last.State != "uncertain" || last.Followup != nil || last.ID != s.reconnectLast.OperationID || last.CompletedAt == nil ||
		!r.Attempted || r.HTTPStatus != 200 || !r.Loss || r.Return || r.IdentityConflict ||
		!s.monitor.status.Active || last.Session != s.monitor.status.SessionID || last.Managed != s.networkRevision ||
		last.Managed != s.monitor.status.ProfileRevision || last.WatchRevision != s.watchBook.Revision || last.Target != s.networkTarget ||
		run == last.BeforeRun || !managedIDValid(run) || !at.After(*last.CompletedAt) || at.After(last.CompletedAt.Add(reconnectReturnWindow)) || at.After(time.Now().UTC()) {
		return
	}
	row, ok := app.ReconnectReturnRow(s.networkLatest, last.Identity.MasterID, last.Identity.ClientID)
	if !ok {
		return
	}
	last.Followup = &reconnectReturnEvidence{Run: run, At: at, AP: row.APID, Band: row.Band}
	projected := last.projectResult()
	if projected.AuditVerified() {
		last.State = "verified"
	}
	profile := watchProfile{}
	for _, p := range s.watchBook.Entries {
		if p.WatchIdentity == last.Identity && p.TargetID == last.Target {
			profile = p
			break
		}
	}
	last.Band, last.AP = reconnectSoll(profile, projected)
	if s.saveReconnectLocked(reconnectBook{Version: 1, Entries: entries, Diagnostics: s.reconnectBook.Diagnostics}) {
		v := &s.reconnectLast
		v.Stage, v.Result, v.Followup, v.Band, v.AP = last.State, &projected, last.Followup, last.Band, last.AP
	}
}

func (s *Server) finishNetworkFollowupLocked(run string) {
	s.reconcileReconnectReturnLocked(run)
	f := s.networkFollowup
	if f == nil || f.State != "waiting" || f.BeforeRun == run || s.reconnectLast.OperationID != f.OperationID || s.reconnectActive != nil || s.reconnectPending != nil {
		return
	}
	f.AfterRun, f.State = run, "snapshot_unavailable"
	if s.networkLatest != nil && s.networkRunID == run && s.networkLatest.MasterID == f.Identity.MasterID {
		at := s.networkLatest.AcquiredAt
		f.AfterAt, f.After = &at, networkLinks(s.networkLatest, f.Identity.ClientID)
		f.State = "target_not_observed"
		if len(f.After) == 1 && f.After[0].State == "observed" {
			f.State = "observed"
		}
	}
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
		if counts[r.ID] == 1 && r.ReconnectEligible {
			row.Observation = &discovery.WatchObservation{ClientID: r.ID, State: r.State, APID: r.APID, Band: r.Band, Medium: r.Medium, AssociationID: r.AssociationID}
		}
		row.Reconnect = s.reconnectRowLocked(row)
		if row.Reconnect.Allowed || row.Reconnect.CanDiagnose {
			switch {
			case !app.ReconnectRouteQualified(r.Readiness):
				row.Reconnect.Allowed, row.Reconnect.Reason = false, r.Readiness
				if r.Readiness == "" {
					row.Reconnect.Reason = "association_unqualified"
				}
			case s.networkRevision != s.monitor.status.ProfileRevision:
				row.Reconnect.Allowed, row.Reconnect.Reason = false, "snapshot_stale"
			case s.watchState != "ready":
				row.Reconnect.Allowed, row.Reconnect.Reason = false, "audit_unavailable"
			}
		}
		if row.Reconnect.Reason == "wlan_required" && (counts[r.ID] != 1 || r.Medium == "WLAN") {
			row.Reconnect.Reason = "association_unqualified"
		}
		row.Reconnect.CanDiagnose = row.Reconnect.Allowed || row.Reconnect.Reason == "cooldown"
		rows = append(rows, row)
	}
	return rows
}

func (s *Server) networkViewLocked() networkView {
	v := networkView{State: "unavailable", Rows: []networkDevice{}}
	if f := s.networkFollowup; f != nil && s.reconnectLast.OperationID == f.OperationID {
		copy := *f
		if copy.State == "waiting" && !s.monitor.status.Active {
			copy.State = "not_run"
		}
		copy.Reconnect = s.reconnectLast
		copy.Reconnect.Active = s.reconnectPending != nil || s.reconnectActive != nil
		v.Followup = &copy
	}
	snap := s.networkLatest
	if snap == nil {
		return v
	}
	at := snap.AcquiredAt
	v.State, v.RunID, v.Revision, v.MasterID, v.AcquiredAt, v.APs = "ready", s.networkRunID, s.networkRevision, snap.MasterID, &at, s.networkAPs
	positions := map[string]int{}
	observed := map[string][]string{}
	if snap.Diagnostic != nil {
		for _, node := range snap.Diagnostic.Nodes {
			if node.UID == "" {
				continue
			}
			seen := map[string]bool{}
			for _, a := range node.Addresses {
				ip, err := netip.ParseAddr(a.Address)
				if err != nil {
					if prefix, e := netip.ParsePrefix(a.Address); e == nil {
						ip, err = prefix.Addr(), nil
					}
				}
				if err == nil && ip.Is4() {
					value := ip.String()
					if !seen[value] {
						seen[value] = true
						observed[node.UID] = append(observed[node.UID], value)
					}
				}
			}
		}
	}
	for _, r := range snap.Rows {
		i, ok := positions[r.ID]
		if !ok {
			i = len(v.Rows)
			positions[r.ID] = i
			v.Rows = append(v.Rows, networkDevice{ID: r.ID, Name: r.Name, ObservedIPv4: observed[r.DiagnosticNodeUID]})
		}
		d := &v.Rows[i]
		// Copy the list subset; raw query/address are never serialized.
		r.Fields = networkFields(r.Fields)
		r.AssociationChecks = nil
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
		d.EnrollmentReasons = s.networkEnrollmentReasonsLocked(*d, snap, at)
		d.CanEnroll = len(d.EnrollmentReasons) == 0
	}
	return v
}

func networkFields(fields []discovery.ClientField) []discovery.ClientField {
	var out []discovery.ClientField
	for _, f := range fields {
		if f.State != "reported" || f.Source != "mesh_json" {
			continue
		}
		switch f.Field {
		case "cur_data_rate_tx", "cur_data_rate_rx", "tx_rcpi", "rx_rcpi", "channel", "radio_width", "client_interface_width":
			out = append(out, f)
		}
	}
	return out
}

// The same predicates decide presentation and diagnostic rejection reasons.
func (s *Server) networkEnrollmentReasonsLocked(d networkDevice, snap *discovery.ClientSnapshot, at time.Time) []string {
	e := s.watchEnrollment
	reasons := []string{}
	for _, check := range []struct {
		ok     bool
		reason string
	}{
		{d.Profile == nil, "already_monitored"},
		{s.watchState == "ready", "watch_store_unavailable"},
		{s.ruleEditBoundaryLocked(), "rule_edit_boundary_closed"},
		{len(s.watchBook.Entries) < discovery.MaxWatchProfiles, "watch_profile_limit"},
		{e.Revision == s.networkRevision, "profile_revision_mismatch"},
		{e.MasterID == snap.MasterID, "master_mismatch"},
		{e.TargetID == s.networkTarget, "target_mismatch"},
		{e.AcquiredAt.Equal(at), "acquisition_mismatch"},
		{e.SessionID == s.monitor.status.SessionID, "monitor_session_mismatch"},
		{e.Names[d.ID] != "", "enrollment_identity_not_qualified"},
		{recentRuleEvidence(at, 135*time.Second), "snapshot_stale"},
	} {
		if !check.ok {
			reasons = append(reasons, check.reason)
		}
	}
	return reasons
}
