package webui

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

type clientRequest struct {
	Confirmed bool                       `json:"confirmed"`
	Revision  string                     `json:"revision"`
	Selection *discovery.ClientSelection `json:"selection,omitempty"`
}

// The ordinary run state and all persisted histories are untouched. The
// request owns the global idle boundary and its response is transient.
func (s *Server) clientRequest(w http.ResponseWriter, r *http.Request) {
	var req clientRequest
	if decode(w, r, &req) != nil || !req.Confirmed || !managedIDValid(req.Revision) || (req.Selection != nil && !req.Selection.Valid()) {
		http.Error(w, "client_scope_invalid", 400)
		return
	}
	s.mu.Lock()
	if s.state.Running || s.stopping || s.observing || s.monitor.status.Active {
		s.mu.Unlock()
		http.Error(w, "run_busy", 409)
		return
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
	if app.ValidateConfig(cfg) != nil {
		s.mu.Unlock()
		http.Error(w, "client_scope_invalid", 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	done := make(chan struct{})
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
	stopping := s.stopping
	s.mu.Unlock()
	if stopping {
		http.Error(w, "client_snapshot_unavailable", 409)
		return
	}
	writeJSON(w, result.Clients)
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
