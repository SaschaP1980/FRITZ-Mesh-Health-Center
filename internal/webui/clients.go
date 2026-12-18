package webui

import (
	"context"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

type clientRequest struct {
	Confirmed  bool                       `json:"confirmed"`
	Revision   string                     `json:"revision"`
	Selection  *discovery.ClientSelection `json:"selection,omitempty"`
	Enrollment bool                       `json:"enrollment,omitempty"`
}

// The ordinary run state and all persisted histories are untouched. The
// request owns the global idle boundary and its response is transient.
func (s *Server) clientRequest(w http.ResponseWriter, r *http.Request) {
	var req clientRequest
	if decode(w, r, &req) != nil || !req.Confirmed || !managedIDValid(req.Revision) ||
		(req.Selection != nil && (!req.Selection.Valid() || req.Enrollment)) {
		http.Error(w, "client_scope_invalid", 400)
		return
	}
	// Only the explicitly requested enrollment scan may share an active
	// session. Wait at most one bounded collector+probe cycle. Recheck the
	// captured session/revision under the same mutex on every wake.
	waitCtx, stopWait := context.WithTimeout(r.Context(), 80*time.Second)
	defer stopWait()
	s.mu.Lock()
	session := ""
	if s.monitor.status.Active {
		session = s.monitor.status.SessionID
	}
	for {
		m := s.monitor.status
		if waitCtx.Err() != nil || s.stopping || s.observing || s.reconnectPending != nil || s.reconnectActive != nil ||
			(session != "" && (!req.Enrollment || !m.Active || m.SessionID != session || m.ProfileRevision != req.Revision ||
				(m.Phase != "waiting" && m.Phase != "collecting" && m.Phase != "probing" && m.Phase != "starting"))) ||
			(session == "" && m.Active) {
			s.mu.Unlock()
			http.Error(w, "run_busy", 409)
			return
		}
		if s.ruleEditBoundaryLocked() {
			break
		}
		if session == "" {
			s.mu.Unlock()
			http.Error(w, "run_busy", 409)
			return
		}
		s.mu.Unlock()
		select {
		case <-waitCtx.Done():
			http.Error(w, "run_busy", 409)
			return
		case <-time.After(100 * time.Millisecond):
		}
		s.mu.Lock()
	}
	p, err := loadManaged(s.managedStore())
	if err != nil || p.Revision != req.Revision {
		s.mu.Unlock()
		http.Error(w, "managed_stale", 409)
		return
	}
	cfg, err := managedConfig(p, managedRun{Confirmed: true, Revision: req.Revision, Kind: "telemetry"})
	if err != nil || len(p.Devices) == 0 || p.Devices[0].origin() == "pending_manual" || (p.policy() == "automatic" && p.Devices[0].Fingerprint == "") {
		s.mu.Unlock()
		http.Error(w, "client_master_unavailable", 409)
		return
	}
	cfg.CollectClients, cfg.ClientSelection = true, req.Selection
	cfg.ClientPlan = s.clientPlanLocked(p)
	done := make(chan struct{})
	revision := p.Revision
	// Active monitoring remains the sole owner of automatic pin revision
	// changes. An enrollment scan uses existing pinned/PKI transport only.
	if session == "" {
		s.attachClientTrust(&cfg, p, &revision, done)
	}
	if app.ValidateConfig(cfg) != nil {
		s.mu.Unlock()
		http.Error(w, "client_scope_invalid", 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	s.watchEnrollment = watchEnrollment{}
	s.observing, s.cancel, s.done = true, cancel, done
	s.mu.Unlock()
	defer func() {
		cancel()
		s.mu.Lock()
		s.observing, s.cancel = false, nil
		close(done)
		s.mu.Unlock()
	}()
	result := s.run(ctx, cfg, func(app.Progress) {})
	if ctx.Err() != nil || result.Report.CompletionStatus != "complete" || result.Clients == nil {
		http.Error(w, "client_snapshot_unavailable", 409)
		return
	}
	s.mu.Lock()
	current, err := loadManaged(s.managedStore())
	names := s.clientDisplayNamesLocked(result.Clients, result.Identities)
	stopping := s.stopping || ctx.Err() != nil || err != nil || current.Revision != revision ||
		(session != "" && (!s.monitor.status.Active || s.monitor.status.SessionID != session ||
			s.monitor.status.ProfileRevision != revision || s.monitor.status.Phase != "waiting"))
	var watchAPs map[string]string
	if !stopping {
		watchAPs = s.observeWatchEnrollmentLocked(current, result.Clients, result.Identities)
	}
	s.mu.Unlock()
	if stopping {
		http.Error(w, "client_snapshot_unavailable", 409)
		return
	}
	writeJSON(w, struct {
		*discovery.ClientSnapshot
		APNames         map[string]string `json:"ap_names,omitempty"`
		ProfileRevision string            `json:"profile_revision"`
		WatchAPs        map[string]string `json:"watch_aps,omitempty"`
	}{result.Clients, names, revision, watchAPs})
}

// Plan from the protected inventory and identity evidence, not the dashboard
// presentation (which depends on history and may not contain bindings).
// No write, enrollment, discovery of new endpoints, or network access here.
func (s *Server) clientPlanLocked(p managedProfile) *app.ClientAPPlan {
	plan := &app.ClientAPPlan{State: "no_cache", Models: map[string]string{}, Conflicts: map[string]bool{}}
	cache := s.aliasCache
	if s.aliasState == "blocked" {
		plan.State = "identity_store_blocked"
		return plan
	}
	if s.aliasState != "ready" {
		var err error
		cache, err = loadAliasCache(s.aliasCacheStore())
		if err != nil {
			plan.State = "identity_store_blocked"
			return plan
		}
	}
	if cache.Version != 0 && !validAliasCache(cache) {
		plan.State = "identity_store_blocked"
		return plan
	}
	current := cache.Version == 1 && cache.ProfileRevision == p.Revision
	if current {
		plan.State, plan.MasterID = "current_cache", cache.MasterID
		for id, d := range cache.Devices {
			plan.Models[id], plan.Conflicts[id] = d.Model, d.Invalid
		}
	} else if cache.Version != 0 {
		plan.State = "stale_cache"
	}
	for i, d := range p.Devices {
		if i == 0 {
			continue
		}
		t := app.ClientAPTarget{Target: app.Target{Endpoint: d.Endpoint}, Gate: "eligible"}
		if current {
			t.BoundID = cache.Bindings[d.ID]
		}
		c := p.credentials(d)
		switch {
		case !strings.HasPrefix(d.Endpoint, "https://"):
			t.Gate = "ap_https_required"
		case d.origin() == "pending_manual":
			t.Gate = "ap_trust_pending"
		case p.policy() == "automatic" && d.Fingerprint == "":
			t.Gate = "ap_pin_missing"
		case d.Mode != "none" && !c.configured():
			t.Gate = "ap_credentials_missing"
		default:
			t.Username, t.Password, t.Fingerprint = c.Username, c.Password, d.Fingerprint
		}
		plan.Targets = append(plan.Targets, t)
	}
	return plan
}

// Reuse the protected automatic policy, never enable it here. The master is
// the only target of the discovery read. Supplemental hooks are inert until
// the engine re-identifies the selected AP against fresh master evidence.
func (s *Server) attachClientTrust(cfg *app.Config, p managedProfile, revision *string, done chan struct{}) {
	if p.policy() != "automatic" {
		return
	}
	hook := func(d managedDevice) *app.TargetPreparation {
		return &app.TargetPreparation{Pin: func(ctx context.Context) (string, error) {
			return s.prepareManagedPinScoped(ctx, revision, d.ID, d.Endpoint, done)
		}}
	}
	attachClientTrustHooks(cfg, p, hook)
}

// Shared hook attachment only. The caller owns its exclusive lifecycle and
// policy; actual AP preparation remains gated by fresh engine identity proof.
func attachClientTrustHooks(cfg *app.Config, p managedProfile, hook func(managedDevice) *app.TargetPreparation) {
	if len(p.Devices) > 0 && len(cfg.Targets) == 1 && p.Devices[0].Endpoint == cfg.Targets[0].Endpoint && p.Devices[0].Fingerprint != "" {
		cfg.Targets[0].Preparation = hook(p.Devices[0])
	}
	if cfg.ClientSelection == nil || cfg.ClientPlan == nil {
		return
	}
	for i := range cfg.ClientPlan.Targets {
		t := &cfg.ClientPlan.Targets[i]
		if t.Gate != "eligible" || t.Fingerprint == "" {
			continue
		}
		u, err := url.Parse(t.Endpoint)
		if err != nil {
			continue
		}
		a, err := netip.ParseAddr(u.Hostname())
		if err != nil || !a.Is4() || !a.IsPrivate() || a.IsLoopback() {
			continue
		}
		for _, d := range p.Devices[1:] {
			if d.Endpoint == t.Endpoint {
				t.Prepare = hook(d)
				break
			}
		}
	}
}

// Presentation uses the fresh authenticated master snapshot, not an earlier
// dashboard run or its trust revision. The alias book remains the sole
// source of local aliases. Cached conflicts and reserved names remain
// conservative guards even when the profile revision has changed.
func (s *Server) clientDisplayNamesLocked(snap *discovery.ClientSnapshot, ids []discovery.DeviceIdentity) map[string]string {
	if snap == nil || s.aliasState == "blocked" {
		return nil
	}
	book, cache := s.aliasBook, s.aliasCache
	if s.aliasState != "ready" {
		var err error
		book, err = loadAliases(s.aliasStore())
		if err != nil {
			return nil
		}
		cache, err = loadAliasCache(s.aliasCacheStore())
		if err != nil {
			return nil
		}
	}
	if !validAliasBook(book) || cache.Version != 0 && !validAliasCache(cache) {
		return nil
	}
	fresh := map[string]discovery.DeviceIdentity{}
	counts := map[string]int{}
	for _, id := range ids {
		counts[id.ID]++
		if aliasID.MatchString(id.ID) && id.Model != "unknown" && discovery.Product(id.Model) == id.Model {
			fresh[id.ID] = id
		}
	}
	if counts[snap.MasterID] != 1 || fresh[snap.MasterID].ID == "" {
		return nil
	}
	if cache.MasterID == snap.MasterID {
		old := cache.Devices[snap.MasterID]
		if old.Invalid || old.Model != "" && old.Model != fresh[snap.MasterID].Model {
			return nil
		}
	}
	records := map[string]aliasRecord{}
	owners := map[string]map[string]bool{}
	reserve := func(id, name string) {
		if !discovery.ValidAliasName(name) {
			return
		}
		key := aliasNameKey(name)
		if owners[key] == nil {
			owners[key] = map[string]bool{}
		}
		owners[key][id] = true
	}
	for _, e := range book.Entries {
		if e.MasterID == snap.MasterID {
			records[e.DeviceID] = e
			reserve(e.DeviceID, e.Alias)
		}
	}
	for _, id := range ids {
		reserve(id.ID, id.Name)
	}
	if cache.MasterID == snap.MasterID {
		for id, d := range cache.Devices {
			if fresh[id].Name == "" {
				reserve(id, d.Name)
			}
		}
	}
	out := map[string]string{}
	for _, r := range snap.Rows {
		id, e := fresh[r.APID], records[r.APID]
		if r.APID == "" || counts[r.APID] != 1 || id.ID == "" || id.Model != r.APModel || e.Model != "" && e.Model != id.Model {
			continue
		}
		if cache.MasterID == snap.MasterID {
			old := cache.Devices[r.APID]
			if old.Invalid || old.Model != "" && old.Model != id.Model {
				continue
			}
		}
		name := id.Name
		if e.Alias != "" {
			name = e.Alias
		}
		if discovery.ValidAliasName(name) && len(owners[aliasNameKey(name)]) == 1 && (id.Name == "" || len(owners[aliasNameKey(id.Name)]) == 1) {
			out[r.APID] = name
		}
	}
	return out
}
