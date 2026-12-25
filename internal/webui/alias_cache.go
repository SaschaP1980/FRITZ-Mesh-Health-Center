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
type cachedIdentity struct {
	discovery.DeviceIdentity
	ObservedAt time.Time  `json:"observed_at"`
	NameAt     *time.Time `json:"name_at,omitempty"`
	Invalid    bool       `json:"invalid,omitempty"`
}

type aliasCache struct {
	Version         int                       `json:"version"`
	MasterID        string                    `json:"master_id"`
	ProfileRevision string                    `json:"profile_revision"`
	RunID           string                    `json:"run_id"`
	ObservedAt      time.Time                 `json:"observed_at"`
	Devices         map[string]cachedIdentity `json:"devices"`
	Bindings        map[string]string         `json:"bindings,omitempty"`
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
			d.ObservedAt.IsZero() || (d.Name == "" && (d.NameSource != "" || d.NameAt != nil)) ||
			(d.Name != "" && (d.NameAt == nil || d.NameAt.IsZero() || !discovery.ValidAliasName(d.Name) || (d.NameSource != "device_name" && d.NameSource != "device_friendly_name"))) {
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
		Devices: map[string]cachedIdentity{}, Bindings: map[string]string{}}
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
	if !s.historyReadyLocked() || s.aliasState != "ready" || s.aliasCacheStore() == nil || at == nil {
		return
	}
	p, err := loadManaged(s.managedStore())
	if err != nil || p.Revision != o.ProfileRevision {
		return
	}
	c := s.cacheForScope(o.MasterID, o.ProfileRevision, o.RunID, *at)
	// Preserve old names only as explicitly historical conflict evidence
	// when a present identity is unverified. Never enable its edits.
	for id, old := range c.Devices {
		if _, present := models[id]; present && o.Devices[id].ID == "" {
			old.Invalid = true
			c.Devices[id] = old
		}
	}
	for id, d := range o.Devices {
		if old, ok := c.Devices[id]; ok && old.Model != d.Model {
			old.Invalid = true
			c.Devices[id] = old
			continue
		}
		e := cachedIdentity{DeviceIdentity: d, ObservedAt: *at}
		if d.Name != "" {
			e.NameAt = at
		} else if old := c.Devices[id]; old.Model == d.Model {
			e.Name, e.NameSource, e.NameAt = old.Name, old.NameSource, old.NameAt
		}
		c.Devices[id] = e
	}
	if o.Devices[o.MasterID].ID == "" {
		// Invalidate durable edit eligibility when the latest accepted
		// snapshot lacks the master's MAC evidence.
		for id, old := range c.Devices {
			old.Invalid = true
			c.Devices[id] = old
		}
	}
	for target, device := range c.Bindings {
		if d, ok := c.Devices[device]; ok && d.Invalid {
			delete(c.Bindings, target)
		}
	}
	// A master mapping is only learned from the explicitly selected,
	// directly correlated and authenticated master read.
	if len(r.Report.TargetAttempts) == 1 && len(p.Devices) > 0 && c.Devices[o.MasterID].ID != "" && !c.Devices[o.MasterID].Invalid {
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

// An edit of unrelated configuration must not erase already verified
// display bindings. A changed endpoint or certificate is never carried over.
func (s *Server) preserveAliasBindingsLocked(old, next managedProfile) {
	c := s.aliasCache
	if c.ProfileRevision != old.Revision || len(old.Devices) == 0 || len(next.Devices) == 0 || s.aliasState != "ready" {
		return
	}
	unchanged := func(a, b managedDevice) bool {
		return a.ID == b.ID && a.Endpoint == b.Endpoint && a.Fingerprint == b.Fingerprint && a.origin() == b.origin() && a.origin() != "pending_manual"
	}
	if !unchanged(old.Devices[0], next.Devices[0]) {
		return
	}
	c.ProfileRevision = next.Revision
	c.Bindings = map[string]string{}
	c.Devices = map[string]cachedIdentity{}
	for id, d := range s.aliasCache.Devices {
		c.Devices[id] = d
	}
	for _, d := range next.Devices {
		for _, prior := range old.Devices {
			if unchanged(prior, d) {
				if id := s.aliasCache.Bindings[d.ID]; id != "" {
					c.Bindings[d.ID] = id
				}
				break
			}
		}
	}
	s.saveAliasCacheLocked(c)
}
