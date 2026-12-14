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
	// Only an existing binding may supply a supplemental AP target. The
	// engine rechecks address/model/identity on the new master snapshot.
	if req.Selection != nil && req.Selection.APID != req.Selection.MasterID {
		v := s.aliasViewLocked()
		if v.MasterID == req.Selection.MasterID && v.ProfileRevision == p.Revision {
			for i, d := range p.Devices {
				if i == 0 || v.Bindings[d.ID] != req.Selection.APID || !strings.HasPrefix(d.Endpoint, "https://") ||
					d.origin() == "pending_manual" || (p.policy() == "automatic" && d.Fingerprint == "") {
					continue
				}
				c := p.credentials(d)
				if d.Mode != "none" && !c.configured() {
					continue
				}
				cfg.ClientTargets = append(cfg.ClientTargets, app.Target{Endpoint: d.Endpoint, Fingerprint: d.Fingerprint, Username: c.Username, Password: c.Password})
			}
		}
	}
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
