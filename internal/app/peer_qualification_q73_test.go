package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

func TestQ73PreparationRequiresFreshPeerScope(t *testing.T) {
	for _, tc := range []struct {
		name, address string
		wantPeer      bool
	}{
		{"qualified", "10.123.0.2", true},
		{"absent", "10.123.0.9", false},
		{"master_duplicate", "10.123.0.1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &q71Mock{q5CollectorMock: q5CollectorMock{collectorMock: collectorMock{telemetryMock: telemetryMock{services: 1, raw: []byte(collectorFixture)}, channel: "36"}}}
			e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
			pin := strings.Repeat("c", 64)
			masterPreparations, peerPreparations, peerFactories := 0, 0, 0
			cfg := telemetryConfig()
			cfg.PeerQualification = true
			cfg.Targets[0].Preparation = &TargetPreparation{Pin: func(context.Context) (string, error) {
				masterPreparations++
				return pin, nil
			}}
			peerEndpoint := "https://" + tc.address + ":49443"
			if tc.name == "master_duplicate" {
				peerEndpoint += "/"
			}
			cfg.PeerTargets = []Target{{Endpoint: peerEndpoint, Fingerprint: strings.Repeat("b", 64), Preparation: &TargetPreparation{Pin: func(ctx context.Context) (string, error) {
				peerPreparations++
				if d, ok := ctx.Deadline(); !ok || time.Until(d) > 20*time.Second {
					t.Error("peer preparation outside Q7 budget")
				}
				return pin, nil
			}}}}
			e.Factory = func(_ context.Context, target Target) (Transport, error) {
				if target.Fingerprint != pin || target.Preparation != nil {
					t.Error("transport opened before exact prepared pin")
				}
				if target.Endpoint == cfg.Targets[0].Endpoint {
					return m, nil
				}
				peerFactories++
				// Pin changed a second time: terminal, no retry.
				return nil, tr064.ErrPinMismatch
			}
			r := e.Run(context.Background(), cfg, nil)
			if r.PeerQualification == nil || masterPreparations != 1 || r.Collector != nil {
				t.Fatal("Q7 must permit the scoped master preparation without collector promotion")
			}
			if tc.wantPeer {
				if peerPreparations != 1 || peerFactories != 1 || r.PeerQualification.State != "blocked" {
					t.Fatal("qualified peer was not prepared exactly once or pin failure was not terminal")
				}
			} else if peerPreparations != 0 || peerFactories != 0 {
				t.Fatal("unqualified peer contacted before fresh identity check")
			}
		})
	}
}

func TestQ73PreparationDoesNotEnableCollectorHooks(t *testing.T) {
	cfg := telemetryConfig()
	cfg.CollectPeers = true
	cfg.PeerTargets = []Target{{Endpoint: "https://10.123.0.2:49443", Fingerprint: strings.Repeat("b", 64), Preparation: &TargetPreparation{Pin: func(context.Context) (string, error) {
		t.Fatal("validation performed IO")
		return "", nil
	}}}}
	if ValidateConfig(cfg) == nil {
		t.Fatal("monitoring collector accepted an automatic peer hook")
	}
}
