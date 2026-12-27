package webui

import (
	"context"
	"net/netip"
	"net/url"
	"strings"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
)

// Q7 is an explicit, exclusive managed run. Reuse the protected automatic
// policy only for previously pinned saved targets. Supplemental hooks remain
// inert until the engine qualifies the literal address in the fresh snapshot.
// Hostname peers retain their existing pin/PKI path; never enroll a new target.
func (s *Server) attachPeerQualificationTrust(cfg *app.Config, p managedProfile, revision *string, runID string, done chan struct{}) {
	if !cfg.PeerQualification || p.policy() != "automatic" || runID == "" || done == nil || len(cfg.Targets) != 1 || len(p.Devices) == 0 {
		return
	}
	attach := func(t *app.Target, d managedDevice) {
		if d.Endpoint != t.Endpoint || d.Fingerprint == "" || d.Fingerprint != t.Fingerprint ||
			d.origin() == "pending_manual" || !strings.HasPrefix(d.Endpoint, "https://") {
			return
		}
		t.Preparation = &app.TargetPreparation{Pin: func(ctx context.Context) (string, error) {
			return s.prepareManagedPinGuarded(ctx, revision, d.ID, d.Endpoint, func() bool {
				return s.state.Running && s.state.RunID == runID && s.done == done && !s.observing && !s.monitor.status.Active
			})
		}}
	}
	attach(&cfg.Targets[0], p.Devices[0])
	for i := range cfg.PeerTargets {
		t := &cfg.PeerTargets[i]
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
				attach(t, d)
				break
			}
		}
	}
}

// Regular monitoring may reuse only the previously pinned, explicitly automatic
// trust policy. The collector qualifies the fresh literal peer binding before
// invoking this hook, and serializes preparation with its shared deadline.
func (s *Server) attachMonitorPeerTrust(cfg *app.Config, p managedProfile, revision *string, runID string, done chan struct{}) {
	if !cfg.CollectPeers || p.policy() != "automatic" || runID == "" || done == nil {
		return
	}
	for i := range cfg.PeerTargets {
		t := &cfg.PeerTargets[i]
		u, err := url.Parse(t.Endpoint)
		if err != nil {
			continue
		}
		a, err := netip.ParseAddr(u.Hostname())
		if err != nil || !a.Is4() || !a.IsPrivate() || a.IsLoopback() {
			continue
		}
		for _, d := range p.Devices[1:] {
			if d.Endpoint != t.Endpoint || d.Fingerprint == "" || d.Fingerprint != t.Fingerprint || d.origin() == "pending_manual" {
				continue
			}
			t.Preparation = &app.TargetPreparation{Pin: func(ctx context.Context) (string, error) {
				return s.prepareManagedPinGuarded(ctx, revision, d.ID, d.Endpoint, func() bool {
					return s.state.Running && s.state.RunID == runID && s.monitor.status.Active && s.monitor.done == done && s.monitor.status.Phase == "collecting" && !s.observing
				})
			}}
			cfg.MonitorPeerTrust = true
			break
		}
	}
}
