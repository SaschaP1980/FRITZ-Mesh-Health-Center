package webui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

func TestQ73ManagedTrustRunScope(t *testing.T) {
	for _, policy := range []string{"manual", "automatic"} {
		t.Run(policy, func(t *testing.T) {
			pin := strings.Repeat("c", 64)
			var oldHook *app.TargetPreparation
			var endpoints []string
			s, p, h := monitorFixture(t, func(ctx context.Context, cfg app.Config, _ func(app.Progress)) app.Result {
				if !cfg.PeerQualification || cfg.CollectPeers || cfg.CollectClients {
					t.Error("Q7 escaped its diagnostic scope")
					return app.Result{}
				}
				if policy == "manual" {
					for _, target := range append(cfg.Targets, cfg.PeerTargets...) {
						if target.Preparation != nil {
							t.Error("manual Q7 must not observe or replace pins")
						}
					}
					return app.Result{}
				}
				if len(cfg.Targets) != 1 || len(cfg.PeerTargets) != 1 || cfg.Targets[0].Preparation == nil || cfg.PeerTargets[0].Preparation == nil {
					t.Error("automatic Q7 must attach exactly the eligible saved pinned targets")
					return app.Result{}
				}
				oldHook = cfg.PeerTargets[0].Preparation
				for _, target := range append(cfg.Targets, cfg.PeerTargets...) {
					got, err := target.Preparation.Pin(ctx)
					if err != nil || got != pin {
						t.Errorf("Q7 preparation failed: %v", err)
					}
				}
				return app.Result{}
			})
			p.TrustPolicy = policy
			if err := saveManaged(s.managedStore(), p); err != nil {
				t.Fatal(err)
			}
			s.observeCertificate = func(_ context.Context, endpoint string) (tr064.CertificateObservation, error) {
				endpoints = append(endpoints, endpoint)
				return testTrustObservation(pin), nil
			}
			cfg, err := managedConfig(p, managedRun{Confirmed: true, Revision: p.Revision, Kind: "peer_qualification"})
			if err != nil {
				t.Fatal(err)
			}
			s.mu.Lock()
			started := s.startManagedLocked(cfg, strings.Repeat("a", 32), p.Revision)
			done := s.done
			s.mu.Unlock()
			if !started {
				t.Fatal("Q7 start rejected")
			}
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("Q7 did not complete")
			}
			saved, err := loadManaged(s.managedStore())
			if err != nil || h.Status().Records != 0 {
				t.Fatal("Q7 modified history or profile unavailable")
			}
			if policy == "manual" {
				if len(endpoints) != 0 || saved.Revision != p.Revision {
					t.Fatal("manual Q7 changed trust")
				}
				return
			}
			if len(endpoints) != 2 || endpoints[0] != p.Devices[0].Endpoint || endpoints[1] != p.Devices[1].Endpoint ||
				saved.Devices[0].Fingerprint != pin || saved.Devices[1].Fingerprint != pin || saved.Devices[2].Fingerprint != "" ||
				saved.Revision == p.Revision || len(saved.TrustEvents) != 2 || saved.TrustEvents[0].Action != "automatic_changed" ||
				saved.TrustEvents[1].Action != "automatic_changed" || s.state.ManagedView == nil || s.state.ManagedView.Revision != saved.Revision {
				t.Fatal("Q7 rotation not persisted and published for exactly the selected targets")
			}
			// A leaked old hook must not attach to a later run even if the
			// profile still has the last revision owned by the earlier run.
			s.mu.Lock()
			s.state.Running, s.state.RunID = true, strings.Repeat("b", 32)
			s.mu.Unlock()
			got, err := oldHook.Pin(context.Background())
			s.mu.Lock()
			s.state.Running = false
			s.mu.Unlock()
			if got != "" || !errors.Is(err, tr064.ErrPinMismatch) || len(endpoints) != 2 {
				t.Fatal("old Q7 hook contacted a target in a different run")
			}
		})
	}
}

func TestQ73PreparationFailClosed(t *testing.T) {
	for _, mode := range []string{"stale_before", "stale_during", "target_changed", "cancel_before", "cancel_during", "observer_error", "unchanged"} {
		t.Run(mode, func(t *testing.T) {
			s, p, _ := monitorFixture(t, func(context.Context, app.Config, func(app.Progress)) app.Result {
				t.Error("scope test must not start a device run")
				return app.Result{}
			})
			p.TrustPolicy = "automatic"
			if err := saveManaged(s.managedStore(), p); err != nil {
				t.Fatal(err)
			}
			rev := p.Revision
			cfg, err := managedConfig(p, managedRun{Confirmed: true, Revision: rev, Kind: "peer_qualification"})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			runID, done := strings.Repeat("a", 32), make(chan struct{})
			s.mu.Lock()
			s.state.Running, s.state.RunID, s.done = true, runID, done
			s.attachPeerQualificationTrust(&cfg, p, &rev, runID, done)
			s.mu.Unlock()
			defer func() {
				s.mu.Lock()
				s.state.Running = false
				close(done)
				s.mu.Unlock()
			}()
			hook := cfg.PeerTargets[0].Preparation
			if hook == nil {
				t.Fatal("Q7 peer preparation missing")
			}
			change := func(target bool) {
				next := p
				next.Devices = append([]managedDevice(nil), p.Devices...)
				next.Revision = strings.Repeat("d", 32)
				if target {
					next.Devices[1].Endpoint = "https://10.123.0.8:49443"
				}
				if err := saveManaged(s.managedStore(), next); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "stale_before" {
				change(false)
			}
			if mode == "cancel_before" {
				cancel()
			}
			calls := 0
			s.observeCertificate = func(context.Context, string) (tr064.CertificateObservation, error) {
				calls++
				switch mode {
				case "stale_during":
					change(false)
				case "target_changed":
					change(true)
				case "cancel_during":
					cancel()
				case "observer_error":
					return tr064.CertificateObservation{}, tr064.ErrTLSCertificate
				case "unchanged":
					return testTrustObservation(p.Devices[1].Fingerprint), nil
				}
				return testTrustObservation(strings.Repeat("c", 64)), nil
			}
			got, err := hook.Pin(ctx)
			saved, loadErr := loadManaged(s.managedStore())
			if loadErr != nil || saved.Devices[1].Fingerprint != p.Devices[1].Fingerprint || len(saved.TrustEvents) != 0 || rev != p.Revision {
				t.Fatal("failed or unchanged Q7 preparation mutated protected trust")
			}
			if mode == "unchanged" {
				if err != nil || got != p.Devices[1].Fingerprint || calls != 1 || saved.Revision != p.Revision {
					t.Fatal("unchanged pin was not reused without revision churn")
				}
				return
			}
			if got != "" || err == nil {
				t.Fatal("Q7 preparation failed open")
			}
			if (mode == "stale_before" || mode == "cancel_before") && calls != 0 {
				t.Fatal("stale or cancelled Q7 contacted a peer")
			}
		})
	}
}
