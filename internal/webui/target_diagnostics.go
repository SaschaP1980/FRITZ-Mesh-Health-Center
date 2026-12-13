package webui

import (
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/report"
)

// Scope is the locally configured endpoint, not proof of physical identity.
// Values derive only from sanitized target-correlated evidence.
type targetDiagnostic struct {
	DeviceID    string    `json:"device_id"`
	RunID       string    `json:"run_id"`
	At          time.Time `json:"at"`
	Transport   string    `json:"transport"`
	ErrorClass  string    `json:"error_class,omitempty"`
	AuthOutcome string    `json:"auth_outcome,omitempty"`
}

func targetDiagnostics(p managedProfile, cfg app.Config, r model.Report) []targetDiagnostic {
	if cfg.LatencyOnly {
		return nil
	}
	r = report.Sanitize(r)
	var out []targetDiagnostic
	for _, a := range r.TargetAttempts {
		if a.Index < 1 || a.Index > len(cfg.Targets) {
			continue
		}
		for _, d := range p.Devices {
			if d.Endpoint != cfg.Targets[a.Index-1].Endpoint {
				continue
			}
			x := targetDiagnostic{DeviceID: d.ID, RunID: r.RunID, At: r.EndedAt, Transport: string(a.TR064Status), ErrorClass: a.ErrorClass}
			for _, rd := range r.Devices {
				if rd.ID != a.DeviceID {
					continue
				}
				if rd.AuthPreflight != nil {
					x.AuthOutcome = rd.AuthPreflight.Outcome
				}
				if x.ErrorClass == "" {
					for _, c := range rd.Capabilities {
						if c.ErrorClass != "" {
							x.ErrorClass = c.ErrorClass
							break
						}
					}
				}
				break
			}
			out = append(out, x)
			break
		}
	}
	return out
}

func (s *Server) publishDiagnostics(revision string, cfg app.Config, r model.Report) {
	if revision == "" || cfg.LatencyOnly {
		return
	}
	p, err := loadManaged(s.managedStore())
	if err == nil && p.Revision == revision {
		s.state.Diagnostics = targetDiagnostics(p, cfg, r)
	}
}
