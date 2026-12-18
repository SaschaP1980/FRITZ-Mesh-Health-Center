package webui

import (
	"context"
	"strings"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

// Only the existing user-approved automatic policy and previously pinned
// HTTPS targets may prepare trust. The shared client plan keeps peer hooks
// inert until a fresh, unique literal AP identity has been established.
func (s *Server) attachReconnectTrust(cfg *app.Config, p managedProfile, job *reconnectJob, revision *string, beforeReservation func() bool) {
	if p.policy() != "automatic" || cfg.ClientReconnect == nil || cfg.ClientSelection == nil || job == nil || len(cfg.Targets) != 1 || len(p.Devices) == 0 {
		return
	}
	attachClientTrustHooks(cfg, p, func(d managedDevice) *app.TargetPreparation {
		if d.Fingerprint == "" || d.origin() == "pending_manual" || !strings.HasPrefix(d.Endpoint, "https://") {
			return nil
		}
		return &app.TargetPreparation{Pin: func(ctx context.Context) (string, error) {
			pin, err := s.prepareManagedPinGuarded(ctx, revision, d.ID, d.Endpoint, func() bool {
				m := s.monitor.status
				return beforeReservation() && *revision == job.Managed && s.reconnectActive == job && m.Active &&
					m.SessionID == job.Session && m.Phase == "reconnecting" && m.ProfileRevision == job.Managed &&
					m.LastRunID == job.Run && s.reconnectRunCurrentLocked(job) && s.watchBook.Revision == job.Revision &&
					!s.state.Running && !s.observing
			})
			if err != nil {
				return "", err
			}
			// Existing automatic policy may persist a new pin, but that
			// changes the confirmed scope. Never authenticate or dispatch
			// against the new pin within this already confirmed job.
			if *revision != job.Managed {
				return "", tr064.ErrPinMismatch
			}
			return pin, nil
		}}
	})
}
