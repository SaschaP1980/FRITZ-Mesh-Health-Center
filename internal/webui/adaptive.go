package webui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/adaptive"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
)

type clientAD01View struct {
	ID        string           `json:"id"`
	State     string           `json:"state"`
	Completed int              `json:"completed"`
	Total     int              `json:"total"`
	Revision  string           `json:"profile_revision"`
	Result    *adaptive.Result `json:"result,omitempty"`
}

// One transient test, owning the same global idle boundary as client reads.
// The HTTP start returns immediately; the run has an independent deadline.
func (s *Server) startAD01(w http.ResponseWriter, r *http.Request) {
	var req clientRequest
	if decode(w, r, &req) != nil || !req.Confirmed || !managedIDValid(req.Revision) || req.Selection == nil || !req.Selection.Valid() {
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
	cfg.CollectClients, cfg.ClientSelection, cfg.ClientTest = true, req.Selection, true
	done := make(chan struct{})
	revision := p.Revision
	s.attachClientTrust(&cfg, p, &revision, done)
	if app.ValidateConfig(cfg) != nil {
		s.mu.Unlock()
		http.Error(w, "client_scope_invalid", 400)
		return
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		s.mu.Unlock()
		http.Error(w, "run_id_unavailable", 503)
		return
	}
	id := hex.EncodeToString(nonce[:])
	ctx, cancel := context.WithTimeout(context.Background(), adaptive.Budget)
	s.observing, s.cancel, s.done = true, cancel, done
	s.ad01 = clientAD01View{ID: id, State: "running", Total: adaptive.Cycles, Revision: revision}
	initial := s.ad01
	s.mu.Unlock()
	go func() {
		defer cancel()
		result := s.run(ctx, cfg, func(progress app.Progress) {
			if progress.Phase != "client_ad01" || progress.Completed < 0 || progress.Completed > adaptive.Cycles {
				return
			}
			s.mu.Lock()
			if s.ad01.ID == id && progress.Completed >= s.ad01.Completed {
				s.ad01.Completed = progress.Completed
			}
			s.mu.Unlock()
		})
		s.mu.Lock()
		defer s.mu.Unlock()
		current, err := loadManaged(s.managedStore())
		if s.ad01.ID == id {
			s.ad01.State = "failed"
			s.ad01.Revision = revision
			if !s.stopping && err == nil && current.Revision == revision && result.AD01 != nil && result.AD01.Scope == *req.Selection {
				s.ad01.State, s.ad01.Result, s.ad01.Completed = result.AD01.State, result.AD01, result.AD01.Completed
			}
		}
		s.observing, s.cancel = false, nil
		close(done)
	}()
	writeJSON(w, initial)
}

func (s *Server) ad01Request(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	id := r.Header.Get("X-FMHC-Run-ID")
	if !managedIDValid(id) || id != s.ad01.ID || s.stopping {
		s.mu.Unlock()
		http.Error(w, "run_not_current", 409)
		return
	}
	active := s.ad01.State == "running" || s.ad01.State == "cancelling"
	if r.Method == http.MethodPost {
		if !active || s.cancel == nil || !s.observing {
			s.mu.Unlock()
			http.Error(w, "run_not_current", 409)
			return
		}
		s.ad01.State = "cancelling"
		s.cancel()
	} else if !active {
		p, err := loadManaged(s.managedStore())
		if err != nil || p.Revision != s.ad01.Revision || s.monitor.status.Active {
			s.ad01 = clientAD01View{}
			s.mu.Unlock()
			http.Error(w, "managed_stale", 409)
			return
		}
	}
	v := s.ad01
	s.mu.Unlock()
	writeJSON(w, v)
}
