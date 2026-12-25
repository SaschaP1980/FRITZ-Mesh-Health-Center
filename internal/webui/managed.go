package webui

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

// V2 is a separate, provider-protected inventory. V1 is never modified by
// adoption, so the previous executable remains a usable rollback path.
type credentialPair struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type managedDevice struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Endpoint    string              `json:"endpoint"`
	Fingerprint string              `json:"fingerprint"`
	Mode        string              `json:"mode"`
	Override    credentialPair      `json:"override"`
	Last        *managedObservation `json:"last_observation,omitempty"`
	TrustOrigin string              `json:"trust_origin,omitempty"`
	TrustAt     *time.Time          `json:"trust_at,omitempty"`
}

type managedProfile struct {
	Version     int             `json:"version"`
	Revision    string          `json:"revision"`
	Common      credentialPair  `json:"common"`
	Devices     []managedDevice `json:"devices"`
	Probe       bool            `json:"probe"`
	SourceID    string          `json:"source_id"`
	Medium      string          `json:"medium"`
	TrustPolicy string          `json:"trust_policy,omitempty"`
	TrustEvents []trustEvent    `json:"trust_events,omitempty"`
}

type managedDeviceView struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Endpoint    string              `json:"endpoint"`
	Fingerprint string              `json:"fingerprint"`
	Mode        string              `json:"mode"`
	Configured  bool                `json:"configured"`
	Last        *managedObservation `json:"last_observation,omitempty"`
	TrustOrigin string              `json:"trust_origin,omitempty"`
	TrustAt     *time.Time          `json:"trust_at,omitempty"`
}

type managedView struct {
	State            string              `json:"state"`
	Revision         string              `json:"revision,omitempty"`
	Devices          []managedDeviceView `json:"devices,omitempty"`
	CommonUsername   string              `json:"common_username,omitempty"`
	CommonConfigured bool                `json:"common_configured"`
	Probe            bool                `json:"probe"`
	SourceID         string              `json:"source_id,omitempty"`
	Medium           string              `json:"medium,omitempty"`
	LegacyCount      int                 `json:"legacy_count,omitempty"`
	TrustPolicy      string              `json:"trust_policy,omitempty"`
	TrustEvents      []trustEvent        `json:"trust_events,omitempty"`
}

func newManagedID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func managedIDValid(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == 16 && s == strings.ToLower(s)
}

func (p credentialPair) valid() bool {
	return (p.Username == "") == (p.Password == "") && len(p.Username) <= 128 && len(p.Password) <= 256 && !strings.ContainsAny(p.Username, "\r\n\x00")
}

func (p credentialPair) configured() bool { return p.Username != "" && p.Password != "" }

func (p managedProfile) credentials(d managedDevice) credentialPair {
	switch d.Mode {
	case "shared":
		return p.Common
	case "override":
		return d.Override
	default:
		return credentialPair{}
	}
}

func endpointIdentity(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Scheme + "://" + u.Host)
}

func validManaged(p managedProfile) bool {
	if !validTrust(p) || p.Version != 2 || !managedIDValid(p.Revision) || !p.Common.valid() || len(p.Devices) < 1 || len(p.Devices) > 16 {
		return false
	}
	if p.Medium != "" && p.Medium != "unknown" && p.Medium != "LAN" && p.Medium != "WLAN" {
		return false
	}
	ids, endpoints := map[string]bool{}, map[string]bool{}
	for _, d := range p.Devices {
		key := endpointIdentity(d.Endpoint)
		if !managedIDValid(d.ID) || ids[d.ID] || key == "" || endpoints[key] || len(d.Name) > 100 || strings.ContainsAny(d.Name, "\r\n\x00") || len(d.Endpoint) > 256 || len(d.Fingerprint) > 128 || !d.Override.valid() {
			return false
		}
		ids[d.ID], endpoints[key] = true, true
		switch d.Mode {
		case "shared", "none":
			if d.Override != (credentialPair{}) {
				return false
			}
		case "override":
			if !d.Override.configured() {
				return false
			}
		default:
			return false
		}
		if d.Mode != "none" && !strings.HasPrefix(d.Endpoint, "https://") {
			return false
		}
		c := p.credentials(d)
		if tr064.ValidateEndpoint(d.Endpoint, tr064.Credentials{Username: c.Username, Password: c.Password}, d.Fingerprint) != nil {
			return false
		}
	}
	for _, d := range p.Devices {
		if !validObservation(d.Last, d.ID, ids) {
			return false
		}
	}
	return p.SourceID == "" || ids[p.SourceID]
}

func (p managedProfile) view() managedView {
	v := managedView{State: "ready", Revision: p.Revision, CommonUsername: p.Common.Username, CommonConfigured: p.Common.configured(), Probe: p.Probe, SourceID: p.SourceID, Medium: p.Medium, TrustPolicy: p.policy(), TrustEvents: p.TrustEvents}
	for _, d := range p.Devices {
		v.Devices = append(v.Devices, managedDeviceView{ID: d.ID, Name: d.Name, Endpoint: d.Endpoint, Fingerprint: d.Fingerprint, Mode: d.Mode, Configured: p.credentials(d).configured(), Last: d.Last, TrustOrigin: d.origin(), TrustAt: d.TrustAt})
	}
	return v
}

func adoptLegacy(cfg app.Config) (managedProfile, error) {
	if err := validateProfile(cfg); err != nil {
		return managedProfile{}, err
	}
	rev, err := newManagedID()
	if err != nil {
		return managedProfile{}, err
	}
	p := managedProfile{Version: 2, Revision: rev, Probe: cfg.Probe, Medium: cfg.Vantage.Medium}
	p.Common = credentialPair{cfg.Targets[0].Username, cfg.Targets[0].Password}
	for i, t := range cfg.Targets {
		id, err := newManagedID()
		if err != nil {
			return managedProfile{}, err
		}
		d := managedDevice{ID: id, Endpoint: t.Endpoint, Fingerprint: t.Fingerprint, Mode: "none"}
		if i == 0 {
			d.Name = "Mesh Master"
		}
		c := credentialPair{t.Username, t.Password}
		if c.configured() {
			if c == p.Common {
				d.Mode = "shared"
			} else {
				d.Mode, d.Override = "override", c
			}
		}
		p.Devices = append(p.Devices, d)
		if cfg.Vantage.SourceTarget == i+1 {
			p.SourceID = id
		}
	}
	if !validManaged(p) {
		return managedProfile{}, errors.New("managed_invalid")
	}
	return p, nil
}

func (s *Server) managedStore() *profileStore {
	if s.profile == nil {
		return nil
	}
	return profileStoreAt(filepath.Dir(s.profile.path), 2, s.profile.protector)
}

func loadManaged(s *profileStore) (managedProfile, error) {
	raw, err := s.readProtected()
	if err != nil {
		return managedProfile{}, err
	}
	defer clear(raw)
	var p managedProfile
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&p) != nil || d.Decode(new(any)) != io.EOF || !validManaged(p) {
		return managedProfile{}, errors.New("managed_invalid")
	}
	return p, nil
}

func saveManaged(s *profileStore, p managedProfile) error {
	if !validManaged(p) {
		return errors.New("managed_invalid")
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	defer clear(raw)
	return s.writeProtected(raw)
}

// Full redacted inventory edits preserve overrides only for an unchanged
// device ID and exact endpoint. No secret is read back into a browser.
type managedDeviceEdit struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Endpoint    string          `json:"endpoint"`
	Fingerprint string          `json:"fingerprint"`
	Mode        string          `json:"mode"`
	Trust       bool            `json:"trust"`
	Override    *credentialPair `json:"override,omitempty"`
}

type managedEdit struct {
	Confirmed bool                `json:"confirmed"`
	Revision  string              `json:"revision"`
	Devices   []managedDeviceEdit `json:"devices"`
	Common    *credentialPair     `json:"common,omitempty"`
	Probe     bool                `json:"probe"`
	SourceID  string              `json:"source_id"`
	Medium    string              `json:"medium"`
}

func applyManagedEdit(old managedProfile, req managedEdit) (managedProfile, error) {
	bad := errors.New("managed_invalid")
	if !req.Confirmed || req.Revision != old.Revision || len(req.Devices) < 1 || len(req.Devices) > 16 {
		return managedProfile{}, bad
	}
	next := old
	next.Devices = nil
	next.Probe, next.SourceID, next.Medium = req.Probe, req.SourceID, req.Medium
	if req.Common != nil {
		next.Common = *req.Common
	}
	byID := map[string]managedDevice{}
	for _, d := range old.Devices {
		byID[d.ID] = d
	}
	for i, e := range req.Devices {
		prior, exists := byID[e.ID]
		if e.ID != "" && !exists {
			return managedProfile{}, bad
		}
		// First device is the explicitly selected master; do not silently
		// promote another device on removal/reordering.
		if i == 0 && e.ID != old.Devices[0].ID {
			return managedProfile{}, bad
		}
		d := managedDevice{ID: e.ID, Name: strings.TrimSpace(e.Name), Endpoint: strings.TrimSpace(e.Endpoint), Fingerprint: strings.TrimSpace(e.Fingerprint), Mode: e.Mode}
		unchanged := exists && prior.Endpoint == d.Endpoint
		if !unchanged && exists {
			if d.Fingerprint != "" || d.Mode != "none" || e.Override != nil {
				return managedProfile{}, bad
			}
			if next.SourceID == d.ID {
				next.SourceID = ""
			}
		}
		if unchanged && prior.origin() == "pending_manual" && d.Fingerprint == "" {
			return managedProfile{}, bad
		}
		if d.Fingerprint != "" && (!unchanged || d.Fingerprint != prior.Fingerprint) && !e.Trust {
			return managedProfile{}, bad
		}
		if unchanged && d.Fingerprint == prior.Fingerprint {
			d.Last, d.TrustOrigin, d.TrustAt = prior.Last, prior.TrustOrigin, prior.TrustAt
		}
		if e.Trust && d.Fingerprint != "" && unchanged {
			now := time.Now().UTC()
			d.TrustOrigin, d.TrustAt = "manual", &now
			next.addTrustEvent(d.ID, "manual_confirmed", now)
		}
		if d.Mode == "override" {
			if e.Override != nil {
				d.Override = *e.Override
			} else if unchanged && prior.Mode == "override" {
				d.Override = prior.Override
			} else {
				return managedProfile{}, bad
			}
		} else if e.Override != nil {
			return managedProfile{}, bad
		}
		if d.ID == "" {
			var err error
			d.ID, err = newManagedID()
			if err != nil {
				return managedProfile{}, err
			}
		}
		if e.Trust && d.Fingerprint != "" && !unchanged {
			now := time.Now().UTC()
			d.TrustOrigin, d.TrustAt = "manual", &now
			next.addTrustEvent(d.ID, "manual_confirmed", now)
		}
		next.Devices = append(next.Devices, d)
	}
	found := false
	for _, d := range next.Devices {
		found = found || d.ID == next.SourceID
	}
	if !found {
		next.SourceID = ""
	}
	// Keep only historical relationships whose endpoints/trust are still unchanged.
	pruneObservations(&next)
	var err error
	next.Revision, err = newManagedID()
	if err != nil || !validManaged(next) {
		return managedProfile{}, bad
	}
	return next, nil
}

type managedRun struct {
	Confirmed           bool   `json:"confirmed"`
	Revision            string `json:"revision"`
	Kind                string `json:"kind"`
	DeviceID            string `json:"device_id,omitempty"`
	ThroughputConfirmed bool   `json:"throughput_confirmed,omitempty"`
}

func managedConfig(p managedProfile, req managedRun) (app.Config, error) {
	bad := errors.New("managed_invalid")
	cfg := app.Config{Confirmed: req.Confirmed}
	if !req.Confirmed || req.Revision != p.Revision || (req.Kind == "throughput") != req.ThroughputConfirmed {
		return cfg, bad
	}
	switch req.Kind {
	case "discovery":
		if req.DeviceID != "" {
			return cfg, bad
		}
		cfg.Probe = p.Probe
		cfg.Vantage = model.MeasurementContext{Medium: p.Medium}
	case "extended":
		if req.DeviceID != "" {
			return cfg, bad
		}
		cfg.ExtendedOnly = true
	case "telemetry":
		if req.DeviceID != "" {
			return cfg, bad
		}
		cfg.MeshOnly = true
	case "peer_qualification":
		if req.DeviceID != "" || len(p.Devices) == 0 || p.Devices[0].origin() == "pending_manual" || (p.policy() == "automatic" && p.Devices[0].Fingerprint == "") {
			return cfg, bad
		}
		cfg.MeshOnly, cfg.PeerQualification = true, true
		cfg.PeerTargets = collectorProfileTargets(p)
	case "latency":
		cfg.LatencyOnly, cfg.Probe = true, true
	case "auth":
		cfg.AuthOnly = true
	case "throughput":
		cfg.ThroughputOnly, cfg.ThroughputConfirmed = true, true
	default:
		return cfg, bad
	}
	for i, d := range p.Devices {
		if cfg.MeshOnly && i != 0 {
			continue
		}
		if !cfg.MeshOnly && req.Kind != "discovery" && req.Kind != "extended" && d.ID != req.DeviceID {
			continue
		}
		c := p.credentials(d)
		if req.Kind == "latency" {
			c = credentialPair{}
		} else if d.Mode != "none" && !c.configured() {
			return app.Config{}, errors.New("managed_credentials_missing")
		}
		cfg.Targets = append(cfg.Targets, app.Target{Endpoint: d.Endpoint, Fingerprint: d.Fingerprint, Username: c.Username, Password: c.Password})
		if req.Kind == "discovery" && d.ID == p.SourceID {
			cfg.Vantage.SourceTarget = i + 1
		}
	}
	if err := app.ValidateConfig(cfg); err != nil {
		return app.Config{}, err
	}
	return cfg, nil
}

func (s *Server) managedRequest(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	store := s.managedStore()
	p, err := loadManaged(store)
	if r.Method == "GET" {
		if err == nil {
			writeJSON(w, s.managedViewForClient(p.view()))
		} else if errors.Is(err, os.ErrNotExist) {
			cfg, legacyErr := s.profile.load()
			if legacyErr == nil {
				writeJSON(w, managedView{State: "legacy", LegacyCount: len(cfg.Targets)})
			} else if errors.Is(legacyErr, os.ErrNotExist) {
				writeJSON(w, managedView{State: "none"})
			} else {
				writeJSON(w, managedView{State: "blocked"})
			}
		} else {
			writeJSON(w, managedView{State: "blocked"})
		}
		return
	}
	if s.state.Running || s.stopping || s.observing || s.monitor.status.Active {
		http.Error(w, "run_busy", 409)
		return
	}
	switch r.URL.Path {
	case "/api/managed/trust-policy":
		s.setTrustPolicy(w, r, p, err)
	case "/api/managed/enable":
		var req struct {
			Confirmed bool   `json:"confirmed"`
			Mode      string `json:"mode"`
			Endpoint  string `json:"endpoint"`
		}
		if decode(w, r, &req) != nil || !req.Confirmed || !errors.Is(err, os.ErrNotExist) {
			http.Error(w, "managed_enable_denied", 409)
			return
		}
		cfg, legacyErr := s.profile.load()
		switch req.Mode {
		case "legacy":
			if legacyErr != nil || req.Endpoint != "" {
				http.Error(w, "managed_invalid", 400)
				return
			}
		case "new":
			if !errors.Is(legacyErr, os.ErrNotExist) {
				http.Error(w, "managed_enable_denied", 409)
				return
			}
			cfg = app.Config{Targets: []app.Target{{Endpoint: strings.TrimSpace(req.Endpoint)}}, Probe: true}
		default:
			http.Error(w, "managed_invalid", 400)
			return
		}
		p, err = adoptLegacy(cfg)
		if err != nil || saveManaged(store, p) != nil {
			http.Error(w, "managed_save_failed", 400)
			return
		}
		writeJSON(w, s.managedViewForClient(p.view()))
	case "/api/managed/edit":
		var req managedEdit
		if err != nil || decode(w, r, &req) != nil {
			http.Error(w, "managed_invalid", 400)
			return
		}
		if p.Revision != req.Revision {
			http.Error(w, "managed_stale", 409)
			return
		}
		// Once a target has a qualified binding, naming is owned by the alias
		// registry. Preserve the old provisional label as rollback fallback.
		if s.aliasCache.ProfileRevision == p.Revision {
			for i := range req.Devices {
				e := &req.Devices[i]
				if id := s.aliasCache.Bindings[e.ID]; id != "" && s.aliasCache.Devices[id].ID == id && !s.aliasCache.Devices[id].Invalid {
					for _, d := range p.Devices {
						if d.ID == e.ID && d.Endpoint == e.Endpoint && d.Fingerprint == e.Fingerprint {
							e.Name = d.Name
						}
					}
				}
			}
		}
		next, err := applyManagedEdit(p, req)
		if err != nil || saveManaged(store, next) != nil {
			http.Error(w, "managed_save_failed", 400)
			return
		}
		s.preserveAliasBindingsLocked(p, next)
		s.state.ManagedView, s.state.InventoryUpdate = nil, ""
		s.state.Diagnostics = nil
		writeJSON(w, s.managedViewForClient(next.view()))
	case "/api/managed/forget":
		var req struct {
			Confirmed bool   `json:"confirmed"`
			Revision  string `json:"revision"`
		}
		if err != nil || decode(w, r, &req) != nil || !req.Confirmed || p.Revision != req.Revision {
			http.Error(w, "managed_stale", 409)
			return
		}
		if store.remove() != nil {
			http.Error(w, "managed_save_failed", 400)
			return
		}
		s.state.ManagedView, s.state.InventoryUpdate = nil, ""
		s.state.Diagnostics = nil
		writeJSON(w, map[string]bool{"removed": true})
	case "/api/managed/start":
		var req managedRun
		if err != nil || decode(w, r, &req) != nil {
			http.Error(w, "managed_invalid", 400)
			return
		}
		if p.Revision != req.Revision {
			http.Error(w, "managed_stale", 409)
			return
		}
		cfg, err := managedConfig(p, req)
		if err != nil {
			code := startErrorCode(err)
			if err.Error() == "managed_credentials_missing" {
				code = "managed_credentials_missing"
			}
			http.Error(w, code, 400)
			return
		}
		id, err := newManagedID()
		if err != nil {
			http.Error(w, "run_id_unavailable", 500)
			return
		}
		if !s.startManagedLocked(cfg, id, p.Revision) {
			http.Error(w, "run_busy", 409)
			return
		}
		writeJSON(w, map[string]any{"started": true, "run_id": id})
	}
}

// Managed LAN views never return the stored router login name.
func (s *Server) managedViewForClient(v managedView) managedView {
	if s.lanPort != "" {
		v.CommonUsername = ""
	}
	return v
}
