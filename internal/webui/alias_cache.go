package webui

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

// Separate from v1 aliases and managed profile for rollback compatibility.
// Only local, previously accepted identity metadata; never exported.
type aliasCache struct {
	Version         int                                 `json:"version"`
	MasterID        string                              `json:"master_id"`
	ProfileRevision string                              `json:"profile_revision"`
	RunID           string                              `json:"run_id"`
	ObservedAt      time.Time                           `json:"observed_at"`
	Devices         map[string]discovery.DeviceIdentity `json:"devices"`
	Bindings        map[string]string                   `json:"bindings,omitempty"`
}

func (s *Server) aliasCacheStore() *profileStore {
	if s.profile == nil || !s.profile.available() {
		return nil
	}
	return &profileStore{path: filepath.Join(filepath.Dir(s.profile.path), "device-identity-evidence-v1"+s.profile.protector.Info().Extension), protector: s.profile.protector}
}

func validAliasCache(c aliasCache) bool {
	if c.Version != 1 || !aliasID.MatchString(c.MasterID) || !managedIDValid(c.ProfileRevision) ||
		!managedIDValid(c.RunID) || c.ObservedAt.IsZero() || len(c.Devices) > maxAliases || len(c.Bindings) > 16 {
		return false
	}
	for id, d := range c.Devices {
		if id != d.ID || !aliasID.MatchString(id) || d.Model == "unknown" || discovery.Product(d.Model) != d.Model ||
			(d.Name == "" && d.NameSource != "") ||
			(d.Name != "" && (!discovery.ValidAliasName(d.Name) || (d.NameSource != "device_name" && d.NameSource != "device_friendly_name"))) {
			return false
		}
	}
	seen := map[string]bool{}
	for id, device := range c.Bindings {
		if !managedIDValid(id) || !aliasID.MatchString(device) || seen[device] {
			return false
		}
		seen[device] = true
	}
	return true
}

func loadAliasCache(store *profileStore) (aliasCache, error) {
	raw, err := store.readProtected()
	if os.IsNotExist(err) {
		return aliasCache{}, nil
	}
	if err != nil {
		return aliasCache{}, err
	}
	defer clear(raw)
	var c aliasCache
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF || !validAliasCache(c) {
		return aliasCache{}, errors.New("identity_evidence_invalid")
	}
	return c, nil
}

func (s *Server) saveAliasCacheLocked(c aliasCache) {
	if s.aliasState != "ready" || s.aliasCacheStore() == nil {
		return
	}
	if !validAliasCache(c) {
		s.aliasState = "blocked"
		return
	}
	raw, err := json.Marshal(c)
	defer clear(raw)
	if err != nil || s.aliasCacheStore().writeProtected(raw) != nil {
		s.aliasState = "blocked"
		return
	}
	s.aliasCache = c
}

func (s *Server) cacheForScope(master, revision, run string, at time.Time) aliasCache {
	c := aliasCache{Version: 1, MasterID: master, ProfileRevision: revision, RunID: run, ObservedAt: at,
		Devices: map[string]discovery.DeviceIdentity{}, Bindings: map[string]string{}}
	if s.aliasCache.MasterID == master && s.aliasCache.ProfileRevision == revision {
		for id, d := range s.aliasCache.Devices {
			c.Devices[id] = d
		}
		for id, device := range s.aliasCache.Bindings {
			c.Bindings[id] = device
		}
	}
	return c
}

func (s *Server) cacheAliasObservationLocked(o aliasObservation, at *time.Time, models map[string]string, r app.Result) {
	if s.aliasState != "ready" || s.aliasCacheStore() == nil || at == nil || o.Devices[o.MasterID].ID == "" {
		return
	}
	p, err := loadManaged(s.managedStore())
	if err != nil || p.Revision != o.ProfileRevision {
		return
	}
	c := s.cacheForScope(o.MasterID, o.ProfileRevision, o.RunID, *at)
	// A present but ambiguous/conflicting identity must not survive restart
	// as editable historical evidence. Absent IDs retain qualified metadata.
	for id := range models {
		if o.Devices[id].ID == "" {
			delete(c.Devices, id)
			for target, device := range c.Bindings {
				if device == id {
					delete(c.Bindings, target)
				}
			}
		}
	}
	for id, d := range o.Devices {
		if old, ok := c.Devices[id]; ok && old.Model != d.Model {
			delete(c.Devices, id)
			for target, device := range c.Bindings {
				if device == id {
					delete(c.Bindings, target)
				}
			}
			continue
		}
		if old := c.Devices[id]; d.Name == "" && old.Model == d.Model {
			d.Name, d.NameSource = old.Name, old.NameSource
		}
		c.Devices[id] = d
	}
	// A master mapping is only learned from the explicitly selected,
	// directly correlated and authenticated master read.
	if len(r.Report.TargetAttempts) == 1 && len(p.Devices) > 0 {
		a := r.Report.TargetAttempts[0]
		for _, d := range r.Report.Devices {
			if a.Index == 1 && a.DeviceID == o.MasterID && a.CandidateID == o.MasterID && a.IdentityEvidence == "direct_model_and_address" &&
				a.TR064Status == model.VerifiedRead && d.ID == o.MasterID && d.AuthPreflight != nil && d.AuthPreflight.Outcome == "digest_read_verified" {
				c.Bindings[p.Devices[0].ID] = o.MasterID
			}
		}
	}
	s.saveAliasCacheLocked(c)
}

// Called only after observeManaged has verified and saved the full direct
// discovery correlation. Names, IP alone and model alone are never bindings.
func (s *Server) cacheInventoryBindingsLocked(revision string, p managedProfile, r model.Report) {
	if s.aliasState != "ready" || s.aliasCacheStore() == nil || p.Revision != revision {
		return
	}
	master := ""
	for _, a := range r.TargetAttempts {
		if a.Index == 1 {
			master = a.DeviceID
		}
	}
	if !aliasID.MatchString(master) {
		return
	}
	c := s.cacheForScope(master, revision, r.RunID, r.EndedAt)
	c.Bindings = map[string]string{}
	for _, a := range r.TargetAttempts {
		if a.Index < 1 || a.Index > len(p.Devices) || !aliasID.MatchString(a.DeviceID) {
			return
		}
		c.Bindings[p.Devices[a.Index-1].ID] = a.DeviceID
	}
	s.saveAliasCacheLocked(c)
}
