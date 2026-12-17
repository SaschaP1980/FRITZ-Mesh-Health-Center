package webui

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

const maxTrustEvents = 64

type trustEvent struct {
	DeviceID string    `json:"device_id,omitempty"`
	Action   string    `json:"action"`
	At       time.Time `json:"at"`
}

func (p managedProfile) policy() string {
	if p.TrustPolicy == "automatic" {
		return "automatic"
	}
	return "manual"
}

func (d managedDevice) origin() string {
	if d.TrustOrigin != "" {
		return d.TrustOrigin
	}
	if d.Fingerprint != "" {
		return "legacy_manual"
	}
	return "none"
}

func validTrust(p managedProfile) bool {
	if p.TrustPolicy != "" && p.TrustPolicy != "manual" && p.TrustPolicy != "automatic" || len(p.TrustEvents) > maxTrustEvents {
		return false
	}
	for _, d := range p.Devices {
		switch d.TrustOrigin {
		case "":
			if d.TrustAt != nil {
				return false
			}
		case "manual", "automatic", "pending_manual":
			if d.Fingerprint == "" || d.TrustAt == nil || d.TrustAt.IsZero() {
				return false
			}
		default:
			return false
		}
		if p.policy() == "manual" && d.TrustOrigin == "automatic" {
			return false
		}
	}
	for _, e := range p.TrustEvents {
		if e.At.IsZero() {
			return false
		}
		switch e.Action {
		case "manual_confirmed", "automatic_accepted", "automatic_changed", "manual_required":
			if !managedIDValid(e.DeviceID) {
				return false
			}
		case "policy_automatic", "policy_manual":
			if e.DeviceID != "" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (p *managedProfile) addTrustEvent(id, action string, now time.Time) {
	p.TrustEvents = append(p.TrustEvents, trustEvent{DeviceID: id, Action: action, At: now})
	if len(p.TrustEvents) > maxTrustEvents {
		p.TrustEvents = append([]trustEvent(nil), p.TrustEvents[len(p.TrustEvents)-maxTrustEvents:]...)
	}
}

func (s *Server) setTrustPolicy(w http.ResponseWriter, r *http.Request, p managedProfile, loadErr error) {
	var req struct {
		Confirmed bool   `json:"confirmed"`
		Revision  string `json:"revision"`
		Policy    string `json:"policy"`
		Risk      bool   `json:"risk_acknowledged"`
	}
	if loadErr != nil || decode(w, r, &req) != nil || !req.Confirmed || p.Revision != req.Revision {
		http.Error(w, "managed_stale", 409)
		return
	}
	if req.Policy != "manual" && req.Policy != "automatic" || req.Policy == "automatic" && !req.Risk {
		http.Error(w, "trust_policy_confirmation_required", 400)
		return
	}
	if req.Policy == p.policy() {
		writeJSON(w, p.view())
		return
	}
	now := time.Now().UTC()
	p.TrustPolicy = req.Policy
	p.addTrustEvent("", "policy_"+req.Policy, now)
	if req.Policy == "manual" {
		for i := range p.Devices {
			if p.Devices[i].TrustOrigin == "automatic" {
				p.Devices[i].TrustOrigin = "pending_manual"
				p.addTrustEvent(p.Devices[i].ID, "manual_required", now)
			}
		}
	}
	rev, err := newManagedID()
	p.Revision = rev
	if err != nil || saveManaged(s.managedStore(), p) != nil {
		http.Error(w, "managed_save_failed", 400)
		return
	}
	s.state.ManagedView, s.state.InventoryUpdate = nil, ""
	s.state.Diagnostics = nil
	writeJSON(w, p.view())
}

type certificateObserver func(context.Context, string) (tr064.CertificateObservation, error)

// Attach only server-owned target hooks, not JSON-configurable behavior.
// A manual/legacy pin is left untouched unless the selected policy permits
// automatic replacement. Revision is owned by this single sequential run.
func (s *Server) attachManagedTrust(cfg *app.Config, p managedProfile, revision *string) {
	if cfg.LatencyOnly {
		return
	}
	for i := range cfg.Targets {
		for _, d := range p.Devices {
			if d.Endpoint != cfg.Targets[i].Endpoint || !strings.HasPrefix(d.Endpoint, "https://") {
				continue
			}
			if p.policy() == "manual" && d.origin() != "pending_manual" {
				break
			}
			id, endpoint := d.ID, d.Endpoint
			cfg.Targets[i].Preparation = &app.TargetPreparation{Pin: func(ctx context.Context) (string, error) {
				return s.prepareManagedPin(ctx, revision, id, endpoint)
			}}
			break
		}
	}
}

func canonicalPin(pin string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(pin), ":", ""))
}

// Network observation has no credentials, then persistence is guarded by
// the current protected profile, target and explicit policy. No retry.
func (s *Server) prepareManagedPin(ctx context.Context, revision *string, id, endpoint string) (string, error) {
	return s.prepareManagedPinScoped(ctx, revision, id, endpoint, nil)
}

// The client snapshot owns a distinct idle-boundary session, identified by
// its exact completion channel. Other observing requests cannot use it.
func (s *Server) trustRunActive(clientDone chan struct{}) bool {
	if clientDone == nil {
		return s.state.Running
	}
	return s.observing && s.done == clientDone && !s.state.Running && !s.monitor.status.Active
}

func (s *Server) prepareManagedPinScoped(ctx context.Context, revision *string, id, endpoint string, clientDone chan struct{}) (string, error) {
	return s.prepareManagedPinGuarded(ctx, revision, id, endpoint, func() bool {
		return s.trustRunActive(clientDone)
	})
}

// active is a server-owned lifecycle predicate evaluated only under s.mu,
// both before the credential-free observation and before committing a pin.
func (s *Server) prepareManagedPinGuarded(ctx context.Context, revision *string, id, endpoint string, active func() bool) (string, error) {
	s.mu.Lock()
	p, err := loadManaged(s.managedStore())
	selected := false
	for _, d := range p.Devices {
		selected = selected || d.ID == id && d.Endpoint == endpoint
	}
	allowed := err == nil && selected && strings.HasPrefix(endpoint, "https://") && p.Revision == *revision && p.policy() == "automatic" && !s.stopping && active()
	observer := s.observeCertificate
	if observer == nil {
		observer = tr064.ObserveCertificate
	}
	s.mu.Unlock()
	if !allowed {
		return "", tr064.ErrPinMismatch
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	info, err := observer(ctx, endpoint)
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	if info.Trust != "unverified" || info.Fingerprint == "" || !info.NotBefore.Before(info.NotAfter) || now.Before(info.NotBefore) || now.After(info.NotAfter) || tr064.ValidateEndpoint(endpoint, tr064.Credentials{}, info.Fingerprint) != nil {
		return "", tr064.ErrTLSCertificate
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	p, err = loadManaged(s.managedStore())
	if err != nil || p.Revision != *revision || p.policy() != "automatic" || s.stopping || !active() {
		return "", tr064.ErrPinMismatch
	}
	for i := range p.Devices {
		d := &p.Devices[i]
		if d.ID != id || d.Endpoint != endpoint {
			continue
		}
		pin := canonicalPin(info.Fingerprint)
		if canonicalPin(d.Fingerprint) == pin && d.origin() != "pending_manual" {
			return pin, nil
		}
		action := "automatic_accepted"
		if d.Fingerprint != "" && canonicalPin(d.Fingerprint) != pin {
			action = "automatic_changed"
		}
		d.Fingerprint, d.TrustOrigin, d.TrustAt = pin, "automatic", &now
		d.Last = nil
		pruneObservations(&p)
		p.addTrustEvent(id, action, now)
		rev, err := newManagedID()
		p.Revision = rev
		if err != nil || saveManaged(s.managedStore(), p) != nil {
			return "", tr064.ErrTrustStore
		}
		*revision = rev
		return pin, nil
	}
	return "", tr064.ErrTarget
}

// Called under lock after the worker returns; local-only redacted view.
func (s *Server) publishTrustView(before, after string) {
	if before == after {
		return
	}
	p, err := loadManaged(s.managedStore())
	if err == nil && p.Revision == after {
		v := p.view()
		s.state.ManagedView, s.state.InventoryUpdate = &v, "trust_saved"
	}
}
