package webui

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

type monitorPreference struct {
	State           string `json:"state"`
	Revision        string `json:"revision"`
	IntervalMinutes int    `json:"interval_minutes"`
	Probe           bool   `json:"probe"`
	PeerReads       bool   `json:"peer_reads"`
	PeerEvery       int    `json:"peer_every"`
	ParallelLists   bool   `json:"parallel_lists"`
	ServiceCache    bool   `json:"service_cache"`
}

type monitorPreferenceEdit struct {
	Confirmed       bool   `json:"confirmed"`
	Revision        string `json:"revision"`
	IntervalMinutes int    `json:"interval_minutes"`
	Probe           bool   `json:"probe"`
	PeerReads       bool   `json:"peer_reads"`
	PeerEvery       int    `json:"peer_every"`
	ParallelLists   bool   `json:"parallel_lists"`
	ServiceCache    bool   `json:"service_cache"`
}

func (s *Server) monitorPreferenceStore() *profileStore {
	if s.profile == nil || !s.profile.available() {
		return nil
	}
	return &profileStore{path: filepath.Join(filepath.Dir(s.profile.path), "monitor-preferences-v1"+s.profile.protector.Info().Extension), protector: s.profile.protector}
}

func validMonitorPreference(p monitorPreference) bool {
	return p.State == "ready" && managedIDValid(p.Revision) && p.IntervalMinutes >= 1 && p.IntervalMinutes <= 60 && p.PeerEvery >= 1 && p.PeerEvery <= 60
}

func loadMonitorPreference(store *profileStore) (monitorPreference, error) {
	if store == nil {
		return monitorPreference{}, errors.New("monitor_preferences_unavailable")
	}
	raw, err := store.readProtected()
	if os.IsNotExist(err) {
		rev, err := newManagedID()
		return monitorPreference{State: "ready", Revision: rev, IntervalMinutes: 1, PeerEvery: 1, ParallelLists: true, ServiceCache: true}, err
	}
	if err != nil {
		return monitorPreference{}, err
	}
	defer clear(raw)
	p := monitorPreference{PeerEvery: 1, ParallelLists: true, ServiceCache: true}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&p) != nil || d.Decode(new(any)) != io.EOF || !validMonitorPreference(p) {
		return monitorPreference{}, errors.New("monitor_preferences_invalid")
	}
	return p, nil
}

func (s *Server) initMonitorPreferenceLocked() {
	s.monitorPreference = monitorPreference{State: "unavailable", IntervalMinutes: 1}
	store := s.monitorPreferenceStore()
	if store == nil {
		return
	}
	p, err := loadMonitorPreference(store)
	if err != nil {
		s.monitorPreference.State = "blocked"
		return
	}
	s.monitorPreference = p
}

func (s *Server) monitorPreferenceRequest(w http.ResponseWriter, r *http.Request) {
	req := monitorPreferenceEdit{PeerEvery: 1, ParallelLists: true, ServiceCache: true}
	if decode(w, r, &req) != nil || !req.Confirmed || req.IntervalMinutes < 1 || req.IntervalMinutes > 60 || req.PeerEvery < 0 || req.PeerEvery > 60 {
		http.Error(w, "monitor_preferences_invalid", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.monitorPreference.State != "ready" || s.state.Running || s.monitor.status.Active || s.observing || s.stopping || req.Revision != s.monitorPreference.Revision {
		http.Error(w, "monitor_preferences_busy_or_stale", 409)
		return
	}
	rev, err := newManagedID()
	p := monitorPreference{State: "ready", Revision: rev, IntervalMinutes: req.IntervalMinutes, Probe: req.Probe, PeerReads: req.PeerReads, PeerEvery: max(1, req.PeerEvery), ParallelLists: req.ParallelLists, ServiceCache: req.ServiceCache}
	if err != nil || !validMonitorPreference(p) {
		http.Error(w, "monitor_preferences_invalid", 500)
		return
	}
	raw, err := json.Marshal(p)
	store := s.monitorPreferenceStore()
	if err != nil || store == nil || store.writeProtected(raw) != nil {
		http.Error(w, "monitor_preferences_save_failed", 500)
		return
	}
	readback, err := loadMonitorPreference(store)
	if err != nil || readback != p {
		s.monitorPreference.State = "blocked"
		http.Error(w, "monitor_preferences_readback_failed", 500)
		return
	}
	s.monitorPreference = readback
	writeJSON(w, readback)
}
