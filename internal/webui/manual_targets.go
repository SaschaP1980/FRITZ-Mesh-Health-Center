package webui

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const maxManualTargets = 256

type manualTarget struct {
	MasterID       string     `json:"master_id"`
	LinkID         string     `json:"link_id"`
	Band           string     `json:"band"`
	Peers          [2]string  `json:"peers"`
	MinRate        *float64   `json:"min_rate_mbps,omitempty"`
	Width          *int       `json:"peer_width_mhz,omitempty"`
	EffectiveAfter *time.Time `json:"effective_after,omitempty"`
}

type manualBook struct {
	Version  int            `json:"version"`
	Revision string         `json:"revision"`
	Entries  []manualTarget `json:"entries"`
}

type manualView struct {
	State    string         `json:"state"`
	Revision string         `json:"revision,omitempty"`
	Entries  []manualTarget `json:"entries"`
	CanEdit  bool           `json:"can_edit"`
}

type manualEdit struct {
	Confirmed     bool         `json:"confirmed"`
	Revision      string       `json:"revision"`
	SnapshotRunID string       `json:"snapshot_run_id"`
	Target        manualTarget `json:"target"`
}

func validManualTarget(t manualTarget) bool {
	if t.EffectiveAfter != nil && t.EffectiveAfter.IsZero() {
		return false
	}
	if !aliasID.MatchString(t.MasterID) || !aliasID.MatchString(t.LinkID) ||
		(t.Band != "2.4 GHz" && t.Band != "5 GHz" && t.Band != "6 GHz") ||
		!aliasID.MatchString(t.Peers[0]) || !aliasID.MatchString(t.Peers[1]) || t.Peers[0] >= t.Peers[1] {
		return false
	}
	if t.MinRate != nil && (math.IsNaN(*t.MinRate) || math.IsInf(*t.MinRate, 0) || *t.MinRate <= 0 || *t.MinRate > 1000000) {
		return false
	}
	if t.Width != nil {
		switch *t.Width {
		case 20, 40:
		case 80, 160:
			if t.Band == "2.4 GHz" {
				return false
			}
		case 320:
			if t.Band != "6 GHz" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func manualKey(t manualTarget) [5]string {
	return [5]string{t.MasterID, t.LinkID, t.Band, t.Peers[0], t.Peers[1]}
}

func validManualBook(b manualBook) bool {
	if b.Version != 1 || !managedIDValid(b.Revision) || len(b.Entries) > maxManualTargets {
		return false
	}
	seen := map[[5]string]bool{}
	for _, t := range b.Entries {
		key := manualKey(t)
		if !validManualTarget(t) || (t.MinRate == nil && t.Width == nil) || seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}

func (s *Server) manualStore() *profileStore {
	if s.profile == nil || !s.profile.available() {
		return nil
	}
	return &profileStore{path: filepath.Join(filepath.Dir(s.profile.path), "manual-link-targets-v1"+s.profile.protector.Info().Extension), protector: s.profile.protector}
}

func loadManual(store *profileStore) (manualBook, error) {
	if store == nil {
		return manualBook{}, errors.New("manual_store_unavailable")
	}
	raw, err := store.readProtected()
	if os.IsNotExist(err) {
		rev, err := newManagedID()
		return manualBook{Version: 1, Revision: rev, Entries: []manualTarget{}}, err
	}
	if err != nil {
		return manualBook{}, err
	}
	defer clear(raw)
	var b manualBook
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&b) != nil || d.Decode(new(any)) != io.EOF || !validManualBook(b) {
		return manualBook{}, errors.New("manual_store_invalid")
	}
	return b, nil
}

func (s *Server) initManualLocked() {
	s.manualState = "unavailable"
	s.manualBook = manualBook{}
	if s.manualStore() == nil {
		return
	}
	b, err := loadManual(s.manualStore())
	if err != nil {
		s.manualState = "blocked"
		return
	}
	s.manualState, s.manualBook = "ready", b
}

func (s *Server) manualViewLocked() manualView {
	state := s.manualState
	if state == "" {
		state = "unavailable"
	}
	v := manualView{State: state, Revision: s.manualBook.Revision, Entries: []manualTarget{}}
	if state == "ready" && s.ruleEditBoundaryLocked() {
		if s.monitor.status.Active {
			_, v.CanEdit = s.liveRuleAliasesLocked(s.monitor.status.ProfileRevision, s.dashboard.MasterID)
		} else {
			v.CanEdit = true
		}
	}
	if state == "ready" {
		for _, t := range s.manualBook.Entries {
			if t.MasterID == s.dashboard.MasterID {
				v.Entries = append(v.Entries, t)
			}
		}
	}
	return v
}

// Only the exact qualified endpoints, observed link and consistent band match.
func manualMatches(p dashboardView, aliases aliasView, t manualTarget) bool {
	if !validManualTarget(t) || p.State != "ready" || p.MasterID != t.MasterID ||
		aliases.MasterID != p.MasterID || aliases.SnapshotRunID != p.SnapshotRunID {
		return false
	}
	qualified := map[string]int{}
	seen := map[string]int{}
	for _, r := range aliases.Rows {
		seen[r.ID]++
		if r.Qualified && r.Present && r.CanEdit {
			qualified[r.ID]++
		}
	}
	if seen[t.MasterID] != 1 || seen[t.Peers[0]] != 1 || seen[t.Peers[1]] != 1 ||
		qualified[t.MasterID] != 1 || qualified[t.Peers[0]] != 1 || qualified[t.Peers[1]] != 1 {
		return false
	}
	count := 0
	for _, l := range p.Links {
		if l.ID == t.LinkID {
			count++
		}
	}
	if count != 1 {
		return false
	}
	for _, l := range p.Links {
		if l.ID != t.LinkID || l.Medium != "WLAN" {
			continue
		}
		peers := []string{l.Endpoints[0].DeviceID, l.Endpoints[1].DeviceID}
		sort.Strings(peers)
		if peers[0] != t.Peers[0] || peers[1] != t.Peers[1] {
			return false
		}
		for _, e := range l.Endpoints {
			n := 0
			for _, i := range p.Interfaces {
				if i.ID == e.InterfaceID && i.DeviceID == e.DeviceID && i.ChannelContext == "valid" && i.Band == t.Band {
					n++
				}
			}
			if n != 1 {
				return false
			}
		}
		return true
	}
	return false
}

func nextManual(b manualBook, t manualTarget) (manualBook, error) {
	next := manualBook{Version: 1, Entries: []manualTarget{}}
	for _, old := range b.Entries {
		if manualKey(old) != manualKey(t) {
			next.Entries = append(next.Entries, old)
		}
	}
	if t.MinRate != nil || t.Width != nil {
		next.Entries = append(next.Entries, t)
	}
	var err error
	next.Revision, err = newManagedID()
	if err != nil || !validManualBook(next) {
		return manualBook{}, errors.New("manual_invalid")
	}
	return next, nil
}

// The single-target wire contract remains valid for the central editor.
// A pair modal may submit several exact link instances in one transaction.
type manualTransaction struct {
	Confirmed     bool           `json:"confirmed"`
	Revision      string         `json:"revision"`
	SnapshotRunID string         `json:"snapshot_run_id"`
	Target        *manualTarget  `json:"target,omitempty"`
	Targets       []manualTarget `json:"targets,omitempty"`
}

func (s *Server) manualRequest(w http.ResponseWriter, r *http.Request) {
	var req manualTransaction
	if decode(w, r, &req) != nil || !req.Confirmed || (req.Target != nil && req.Targets != nil) {
		http.Error(w, "manual_invalid", 400)
		return
	}
	targets := req.Targets
	if req.Target != nil {
		targets = []manualTarget{*req.Target}
	}
	if len(targets) == 0 || len(targets) > maxManualTargets {
		http.Error(w, "manual_invalid", 400)
		return
	}
	seen := map[[5]string]bool{}
	first := targets[0]
	for _, t := range targets {
		key := manualKey(t)
		if t.EffectiveAfter != nil || !validManualTarget(t) || seen[key] || t.MasterID != first.MasterID || t.Peers != first.Peers {
			http.Error(w, "manual_invalid", 400)
			return
		}
		seen[key] = true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	aliases := s.aliasViewLocked()
	qualified := true
	if s.monitor.status.Active {
		aliases, qualified = s.liveRuleAliasesLocked(s.monitor.status.ProfileRevision, first.MasterID)
	}
	if s.manualState != "ready" || !s.ruleEditBoundaryLocked() || !qualified ||
		req.Revision != s.manualBook.Revision || req.SnapshotRunID != s.dashboard.SnapshotRunID ||
		s.dashboard.RunID != s.dashboard.SnapshotRunID {
		http.Error(w, "manual_scope_or_revision_changed", 409)
		return
	}
	for _, t := range targets {
		if !manualMatches(s.dashboard, aliases, t) {
			http.Error(w, "manual_scope_or_revision_changed", 409)
			return
		}
	}
	// Plan every change against a private copy before one protected commit.
	next := s.manualBook
	next.Entries = append([]manualTarget{}, next.Entries...)
	at := time.Now().UTC()
	changed := false
	for _, t := range targets {
		index := -1
		for i, old := range next.Entries {
			if manualKey(old) == manualKey(t) {
				index = i
				break
			}
		}
		if index >= 0 && equalManualValue(next.Entries[index].MinRate, t.MinRate) && equalManualValue(next.Entries[index].Width, t.Width) ||
			index < 0 && t.MinRate == nil && t.Width == nil {
			continue
		}
		changed = true
		if index >= 0 {
			next.Entries = append(next.Entries[:index], next.Entries[index+1:]...)
		}
		if t.MinRate != nil || t.Width != nil {
			t.EffectiveAfter = &at
			next.Entries = append(next.Entries, t)
		}
	}
	if !changed {
		writeJSON(w, s.manualViewLocked())
		return
	}
	var err error
	next.Revision, err = newManagedID()
	if err != nil || !validManualBook(next) {
		http.Error(w, "manual_invalid", 400)
		return
	}
	raw, err := json.Marshal(next)
	store := s.manualStore()
	if err != nil || store == nil || store.writeProtected(raw) != nil {
		http.Error(w, "manual_save_failed", 500)
		return
	}
	readback, err := loadManual(store)
	verified, verifyErr := json.Marshal(readback)
	if err != nil || verifyErr != nil || !bytes.Equal(raw, verified) {
		s.manualState = "blocked"
		http.Error(w, "manual_readback_failed", 500)
		return
	}
	s.manualBook = readback
	writeJSON(w, s.manualViewLocked())
}

func equalManualValue[T comparable](a, b *T) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}
