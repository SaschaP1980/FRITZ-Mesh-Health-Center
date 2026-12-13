package app

import (
	"context"
	"net/netip"
	"strings"
	"testing"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/probe"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/report"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

type latencyMock struct {
	mock
	described bool
}

func (m *latencyMock) Describe(ctx context.Context) (tr064.DeviceDescription, []byte, error) {
	m.described = true
	return m.mock.Describe(ctx)
}

func TestDirectLatencyDoesNotDiscoverOrAuthenticate(t *testing.T) {
	m := &latencyMock{}
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	e.Factory = func(_ context.Context, target Target) (Transport, error) {
		if target.Username != "" || target.Password != "" {
			t.Fatal("credentials provided to latency resolver")
		}
		return m, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	e.Echo = func(_ context.Context, addr netip.Addr) (float64, probe.Outcome) {
		if addr != m.Address() {
			t.Fatal("probe target changed")
		}
		calls++
		cancel()
		return 2.5, probe.Reply
	}
	cfg := Config{Confirmed: true, Probe: true, LatencyOnly: true, Targets: []Target{{Endpoint: "https://10.123.0.1:49443"}}}
	r := e.Run(ctx, cfg, nil)
	if calls != 1 || m.described || len(m.calls) != 0 || r.Report.RunKind != "latency_test" || r.Report.CompletionStatus != "cancelled" || len(r.Report.Measurements) != 1 || r.Report.Measurements[0].Received != 1 || r.Report.TargetAttempts[0].TR064Status != model.NotTested || r.Report.TargetAttempts[0].IdentityEvidence != "unverified" {
		t.Fatal("targeted latency scope or cancellation invalid")
	}
	raw, err := report.JSON(r.Report)
	if err != nil || strings.Contains(string(raw), "10.123.0.1") {
		t.Fatal("target address leaked")
	}
	cfg.Targets[0].Username, cfg.Targets[0].Password = "fixture", "fixture"
	if ValidateConfig(cfg) == nil {
		t.Fatal("latency credentials accepted")
	}
}
