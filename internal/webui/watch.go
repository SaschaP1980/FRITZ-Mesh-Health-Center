package webui

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

// Only explicitly selected profiles reach this protected local store. The
// discovery proof is transient and never stored with unselected devices.
type watchProfile struct {
	discovery.WatchIdentity
	TargetID     string   `json:"target_id"`
	Name         string   `json:"name"`
	Purpose      string   `json:"purpose"`
	Bands        []string `json:"bands"`
	BandPolicy   string   `json:"band_policy"`
	PreferredAP  string   `json:"preferred_ap,omitempty"`
	APPolicy     string   `json:"ap_policy"`
	RuleRevision string   `json:"rule_revision,omitempty"`
}

type watchBook struct {
	Version  int            `json:"version"`
	Revision string         `json:"revision"`
	Entries  []watchProfile `json:"entries"`
}

type watchEnrollment struct {
	SessionID  string
	Revision   string
	TargetID   string
	MasterID   string
	Names      map[string]string
	APs        map[string]bool
	AcquiredAt time.Time
}

type watchEdit struct {
	Confirmed        bool                    `json:"confirmed"`
	Revision         string                  `json:"revision"`
	ProfileRevision  string                  `json:"profile_revision"`
	Identity         discovery.WatchIdentity `json:"identity"`
	Enabled          bool                    `json:"enabled"`
	Purpose          string                  `json:"purpose"`
	Bands            []string                `json:"bands"`
	BandPolicy       string                  `json:"band_policy"`
	PreferredAP      string                  `json:"preferred_ap"`
	APPolicy         string                  `json:"ap_policy"`
	EnrollmentAt     *time.Time              `json:"enrollment_at,omitempty"`
	NetworkSessionID string                  `json:"network_session_id,omitempty"`
}

type watchView struct {
	State                string     `json:"state"`
	Revision             string     `json:"revision,omitempty"`
	Active               bool       `json:"active"`
	Rows                 []watchRow `json:"rows"`
	DurationHistoryState string     `json:"duration_history_state"`
}

type watchRow struct {
	Profile              watchProfile                `json:"profile"`
	Observation          *discovery.WatchObservation `json:"observation,omitempty"`
	AcquiredAt           *time.Time                  `json:"acquired_at,omitempty"`
	RunID                string                      `json:"run_id,omitempty"`
	BandMatch            string                      `json:"band_match"`
	APMatch              string                      `json:"ap_match"`
	Durations            map[string]watchDuration    `json:"durations,omitempty"`
	Reconnect            reconnectView               `json:"reconnect"`
	ReconnectDismissible bool                        `json:"reconnect_dismissible"`
	ReconnectDismissed   bool                        `json:"reconnect_dismissed,omitempty"`
	IPv4                 string                      `json:"ipv4,omitempty"`
}

func validWatchProfile(p watchProfile) bool {
	if !p.WatchIdentity.Valid() || !managedIDValid(p.TargetID) || !discovery.ValidAliasName(p.Name) ||
		(p.RuleRevision != "" && !managedIDValid(p.RuleRevision)) ||
		(p.Purpose != "streaming" && p.Purpose != "gaming" && p.Purpose != "custom") ||
		(p.BandPolicy != "preferred" && p.BandPolicy != "required") ||
		(p.APPolicy != "preferred" && p.APPolicy != "required") ||
		(p.PreferredAP != "" && !aliasID.MatchString(p.PreferredAP)) || len(p.Bands) > 4 {
		return false
	}
	seen := map[string]bool{}
	for _, band := range p.Bands {
		if seen[band] || (band != "2.4 GHz" && band != "5 GHz" && band != "6 GHz" && band != "LAN") {
			return false
		}
		seen[band] = true
	}
	return true
}

func validWatchBook(b watchBook) bool {
	if b.Version != 1 || !managedIDValid(b.Revision) || len(b.Entries) > discovery.MaxWatchProfiles {
		return false
	}
	seen := map[discovery.WatchIdentity]bool{}
	for _, p := range b.Entries {
		if !validWatchProfile(p) || seen[p.WatchIdentity] {
			return false
		}
		seen[p.WatchIdentity] = true
	}
	return true
}

func (s *Server) watchStore() *profileStore {
	if s.profile == nil || !s.profile.available() {
		return nil
	}
	return &profileStore{path: filepath.Join(filepath.Dir(s.profile.path), "client-watch-v1"+s.profile.protector.Info().Extension), protector: s.profile.protector}
}

func loadWatch(store *profileStore) (watchBook, error) {
	if store == nil {
		return watchBook{}, errors.New("watch_store_unavailable")
	}
	raw, err := store.readProtected()
	if os.IsNotExist(err) {
		rev, err := newManagedID()
		return watchBook{Version: 1, Revision: rev, Entries: []watchProfile{}}, err
	}
	if err != nil {
		return watchBook{}, err
	}
	defer clear(raw)
	var b watchBook
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&b) != nil || d.Decode(new(any)) != io.EOF || !validWatchBook(b) {
		return watchBook{}, errors.New("watch_store_invalid")
	}
	return b, nil
}

func (s *Server) initWatchLocked() {
	s.watchState, s.watchBook = "unavailable", watchBook{}
	if s.watchStore() == nil {
		return
	}
	b, err := loadWatch(s.watchStore())
	if err != nil {
		s.watchState = "blocked"
		return
	}
	s.watchState, s.watchBook = "ready", b
}

func (s *Server) observeWatchEnrollmentLocked(p managedProfile, snap *discovery.ClientSnapshot, ids []discovery.DeviceIdentity) map[string]string {
	s.watchEnrollment = watchEnrollment{}
	if snap == nil || snap.State != "ready" || !aliasID.MatchString(snap.MasterID) || len(p.Devices) == 0 {
		return nil
	}
	e := watchEnrollment{SessionID: s.monitor.status.SessionID, Revision: p.Revision, TargetID: p.Devices[0].ID, MasterID: snap.MasterID, Names: map[string]string{}, APs: map[string]bool{}, AcquiredAt: snap.AcquiredAt}
	aps := map[string]string{}
	idCounts := map[string]int{}
	for _, id := range ids {
		idCounts[id.ID]++
	}
	for _, id := range ids {
		if idCounts[id.ID] == 1 && aliasID.MatchString(id.ID) && id.Model != "unknown" && discovery.Product(id.Model) == id.Model {
			e.APs[id.ID], aps[id.ID] = true, id.Model
		}
	}
	counts := map[string]int{}
	for _, r := range snap.Rows {
		counts[r.ID]++
	}
	for _, r := range snap.Rows {
		id := discovery.WatchIdentity{MasterID: snap.MasterID, ClientID: r.ID}
		if counts[r.ID] != 1 || !r.WatchEligible || !id.Valid() || !aliasID.MatchString(r.APID) {
			continue
		}
		name := r.Name
		if !discovery.ValidAliasName(name) {
			name = "Endgerät " + r.ID[len(r.ID)-6:]
		}
		e.Names[r.ID], e.APs[r.APID] = name, true
		if aps[r.APID] == "" {
			aps[r.APID] = "AP"
		}
	}
	s.watchEnrollment = e
	return aps
}

// Profiles are additionally bound to the local managed target. A replaced
// target or a different authenticated master never inherits prior opt-ins.
func (s *Server) watchScopeLocked(p managedProfile) []discovery.WatchIdentity {
	if s.watchState != "ready" || len(p.Devices) == 0 {
		return nil
	}
	var out []discovery.WatchIdentity
	for _, entry := range s.watchBook.Entries {
		if entry.TargetID == p.Devices[0].ID {
			out = append(out, entry.WatchIdentity)
		}
	}
	return out
}

func validWatchSnapshot(s *discovery.WatchSnapshot, scope []discovery.WatchIdentity) bool {
	if s == nil || s.AcquiredAt.IsZero() {
		return false
	}
	expected := map[string]bool{}
	for _, id := range scope {
		if id.MasterID == s.MasterID {
			expected[id.ClientID] = true
		}
	}
	if len(expected) == 0 || len(s.Rows) != len(expected) {
		return false
	}
	for _, r := range s.Rows {
		if !expected[r.ClientID] || (r.State != "observed" && r.State != "unknown") {
			return false
		}
		delete(expected, r.ClientID)
	}
	return true
}

func watchComparison(configured, known, matches bool, policy string) string {
	switch {
	case !configured:
		return "not_configured"
	case !known:
		return "unknown"
	case matches:
		return "match"
	case policy == "required":
		return "requirement_deviation"
	default:
		return "preference_deviation"
	}
}

func (s *Server) watchViewLocked() watchView {
	state := s.watchState
	if state == "" {
		state = "unavailable"
	}
	v := watchView{State: state, Revision: s.watchBook.Revision, Active: s.monitor.status.Active, Rows: []watchRow{}, DurationHistoryState: s.watchHistoryState}
	if state != "ready" {
		return v
	}
	networkRows := s.networkReconnectRowsLocked()
	for _, p := range s.watchBook.Entries {
		row := watchRow{Profile: p}
		if s.watchLatest != nil && s.watchLatest.MasterID == p.MasterID && s.watchTargetID == p.TargetID {
			for i := range s.watchLatest.Rows {
				if s.watchLatest.Rows[i].ClientID == p.ClientID {
					row.Observation = &s.watchLatest.Rows[i]
					row.IPv4 = row.Observation.IPv4
					at := s.watchLatest.AcquiredAt
					row.AcquiredAt = &at
					row.RunID = s.watchLatestRunID
				}
			}
		}
		known, band, ap := false, "", ""
		if row.Observation != nil && row.Observation.State == "observed" {
			known, band, ap = true, row.Observation.Band, row.Observation.APID
			if row.Observation.Medium == "LAN" {
				band = "LAN"
			}
		}
		match := false
		for _, b := range p.Bands {
			match = match || b == band
		}
		row.BandMatch = watchComparison(len(p.Bands) > 0, known && band != "" && band != "unknown", match, p.BandPolicy)
		row.APMatch = watchComparison(p.PreferredAP != "", known && ap != "", p.PreferredAP == ap, p.APPolicy)
		row.Durations = s.watchDurationsLocked(row)
		row.Reconnect = s.reconnectRowLocked(row)
		if s.networkRunID == row.RunID && s.networkLatest != nil {
			for _, candidate := range networkRows {
				if candidate.Profile.WatchIdentity == p.WatchIdentity && candidate.Profile.TargetID == p.TargetID {
					row.Reconnect = candidate.Reconnect
					break
				}
			}
		}
		row.ReconnectDismissible = s.reconnectDismissibleLocked(row.Reconnect)
		row.ReconnectDismissed = s.reconnectDismissedLocked(row.Reconnect)
		v.Rows = append(v.Rows, row)
	}
	return v
}

func (s *Server) watchRequest(w http.ResponseWriter, r *http.Request) {
	var req watchEdit
	if decode(w, r, &req) != nil || !req.Confirmed || !req.Identity.Valid() {
		http.Error(w, "watch_invalid", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.watchState == "" {
		s.initWatchLocked()
	}
	if s.watchState != "ready" || !s.ruleEditBoundaryLocked() || req.Revision != s.watchBook.Revision {
		http.Error(w, "watch_scope_or_revision_changed", 409)
		return
	}
	next := watchBook{Version: 1, Entries: []watchProfile{}}
	found := false
	var previous watchProfile
	for _, p := range s.watchBook.Entries {
		if p.WatchIdentity != req.Identity {
			p.RuleRevision = watchRuleRevision(p, s.watchBook.Revision)
			next.Entries = append(next.Entries, p)
		} else {
			found = true
			previous = p
		}
	}
	p, err := loadManaged(s.managedStore())
	if err != nil || len(p.Devices) == 0 || p.Revision != req.ProfileRevision ||
		(s.monitor.status.Active && p.Revision != s.monitor.status.ProfileRevision) ||
		(found && previous.TargetID != p.Devices[0].ID) {
		http.Error(w, "watch_identity_unqualified", 409)
		return
	}
	e := s.watchEnrollment
	fresh := recentRuleEvidence(e.AcquiredAt, 135*time.Second)
	if req.NetworkSessionID != "" {
		fresh = s.passiveEnrollmentFreshLocked(e.AcquiredAt)
	}
	enrollmentScope := e.Revision == p.Revision && e.TargetID == p.Devices[0].ID && e.MasterID == req.Identity.MasterID &&
		fresh &&
		(!s.monitor.status.Active || e.SessionID == s.monitor.status.SessionID)
	enrolled := enrollmentScope && e.Names[req.Identity.ClientID] != "" &&
		(req.EnrollmentAt == nil || e.AcquiredAt.Equal(*req.EnrollmentAt))
	// Only the network-list enrollment flow may span completed cycles. Revalidate
	// the selected stable identity against the latest completed inventory, not
	// the timestamp of the dialog. Manual enrollment retains exact proof.
	if req.NetworkSessionID != "" {
		m := s.monitor.status
		n := s.networkLatest
		if found || !req.Enabled || req.EnrollmentAt == nil || !m.Active || req.NetworkSessionID != m.SessionID ||
			!enrollmentScope || n == nil || n.State != "ready" || s.networkRunID != m.LastRunID ||
			s.networkTarget != p.Devices[0].ID || s.networkRevision != p.Revision ||
			n.MasterID != req.Identity.MasterID || !n.AcquiredAt.Equal(e.AcquiredAt) || req.EnrollmentAt.After(e.AcquiredAt) {
			http.Error(w, "watch_identity_unqualified", 409)
			return
		}
		count := 0
		for _, row := range n.Rows {
			if row.ID == req.Identity.ClientID {
				count++
				if !row.WatchEligible {
					count += 2
				}
			}
		}
		enrolled = count == 1 && e.Names[req.Identity.ClientID] != ""
	}
	existing := found
	if s.monitor.status.Active {
		if (!existing && (!req.Enabled || !enrolled || req.EnrollmentAt == nil)) ||
			(existing && !s.liveWatchScopeLocked(p, req.Identity) && !enrollmentScope) {
			http.Error(w, "watch_identity_unqualified", 409)
			return
		}
	}
	ruleChanged := true
	if req.Enabled {
		apQualified := enrolled && e.APs[req.PreferredAP]
		if s.monitor.status.Active && existing {
			apQualified = s.liveRuleAPLocked(p.Revision, req.Identity.MasterID, req.PreferredAP) || (enrollmentScope && e.APs[req.PreferredAP])
		}
		// Editing local preferences of an existing opt-in never enrolls a new identity
		// or retargets its authenticated master. A different AP requires fresh proof.
		if !existing && !enrolled ||
			req.PreferredAP != "" && !(existing && previous.PreferredAP == req.PreferredAP) && !apQualified {
			http.Error(w, "watch_identity_unqualified", 409)
			return
		}
		name := e.Names[req.Identity.ClientID]
		if found && previous.TargetID == p.Devices[0].ID {
			name = previous.Name
		}
		entry := watchProfile{WatchIdentity: req.Identity, TargetID: p.Devices[0].ID, Name: name, Purpose: req.Purpose,
			Bands: append([]string{}, req.Bands...), BandPolicy: req.BandPolicy, PreferredAP: req.PreferredAP, APPolicy: req.APPolicy}
		if !validWatchProfile(entry) {
			http.Error(w, "watch_invalid", 400)
			return
		}
		if existing {
			if sameWatchProfile(previous, entry) {
				writeJSON(w, s.watchViewLocked())
				return
			}
			ruleChanged = !sameWatchRules(previous, entry)
			if !ruleChanged {
				entry.RuleRevision = watchRuleRevision(previous, s.watchBook.Revision)
			}
		}
		next.Entries = append(next.Entries, entry)
	} else if !found {
		http.Error(w, "watch_not_selected", 409)
		return
	}
	next.Revision, err = newManagedID()
	if req.Enabled && ruleChanged {
		next.Entries[len(next.Entries)-1].RuleRevision = next.Revision
	}
	if err != nil || !validWatchBook(next) {
		http.Error(w, "watch_invalid", 400)
		return
	}
	raw, err := json.Marshal(next)
	store := s.watchStore()
	if err != nil || store == nil || store.writeProtected(raw) != nil {
		http.Error(w, "watch_save_failed", 500)
		return
	}
	readback, err := loadWatch(store)
	verified, verifyErr := json.Marshal(readback)
	if err != nil || verifyErr != nil || !bytes.Equal(raw, verified) {
		s.watchState, s.watchLatest, s.watchLatestRunID = "blocked", nil, ""
		http.Error(w, "watch_readback_failed", 500)
		return
	}
	s.watchBook = readback
	// Only reproject a completed, current inventory. Never persist a synthetic cycle.
	m, n := s.monitor.status, s.networkLatest
	if req.Enabled && m.Active && enrollmentScope && n != nil && n.MasterID == req.Identity.MasterID && n.AcquiredAt.Equal(e.AcquiredAt) && managedIDValid(m.LastRunID) && s.networkRunID == m.LastRunID && s.networkTarget == p.Devices[0].ID && s.networkRevision == p.Revision && m.ProfileRevision == p.Revision {
		scope := s.watchScopeLocked(p)
		if snapshot, err := discovery.WatchFromClients(n, scope); err == nil && snapshot != nil && validWatchSnapshot(snapshot, scope) {
			s.watchLatest, s.watchTargetID, s.watchLatestRunID = snapshot, s.networkTarget, s.networkRunID
		}
	}
	if ruleChanged && !(req.Enabled && m.Active && s.liveWatchScopeLocked(p, req.Identity)) && s.watchLatest != nil && s.watchLatest.MasterID == req.Identity.MasterID {
		snapshot := *s.watchLatest
		snapshot.Rows = []discovery.WatchObservation{}
		for _, row := range s.watchLatest.Rows {
			if row.ClientID != req.Identity.ClientID {
				snapshot.Rows = append(snapshot.Rows, row)
			}
		}
		s.watchLatest = &snapshot
	}
	s.pruneWatchHistoryLocked()
	writeJSON(w, s.watchViewLocked())
}
