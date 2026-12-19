package app

import (
	"context"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/probe"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/report"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

type telemetryMock struct {
	mock
	services        int
	skipAction      bool
	duplicateAction bool
	raw             []byte
	meshErr         error
	cancel          context.CancelFunc
	describeErr     error
	meshDelay       time.Duration
}

func (m *telemetryMock) Describe(ctx context.Context) (tr064.DeviceDescription, []byte, error) {
	m.calls = append(m.calls, "describe")
	if m.describeErr != nil {
		return tr064.DeviceDescription{}, nil, m.describeErr
	}
	d, raw, err := m.mock.Describe(ctx)
	d.Services = []tr064.Service{{Type: "urn:dslforum-org:service:DeviceInfo:1"}, {Type: "urn:dslforum-org:service:DeviceConfig:1"}}
	for i := 0; i < m.services; i++ {
		d.Services = append(d.Services, tr064.Service{Type: "urn:dslforum-org:service:Hosts:1"})
	}
	return d, raw, err
}

func (m *telemetryMock) DescribeService(_ context.Context, s tr064.Service) ([]tr064.Action, []byte, error) {
	m.calls = append(m.calls, "service:"+s.Type)
	if m.skipAction {
		return []tr064.Action{{Name: "SetHostName"}}, nil, nil
	}
	a := []tr064.Action{{Name: "X_AVM-DE_GetMeshListPath"}}
	if m.duplicateAction {
		a = append(a, a[0])
	}
	return a, nil, nil
}

func (m *telemetryMock) ReadMesh(ctx context.Context, s tr064.Service) ([]byte, error) {
	if m.meshDelay > 0 {
		time.Sleep(m.meshDelay)
	}
	if m.cancel != nil {
		m.cancel()
	}
	if m.raw == nil && m.meshErr == nil {
		return m.mock.ReadMesh(ctx, s)
	}
	m.calls = append(m.calls, "X_AVM-DE_GetMeshListPath")
	return m.raw, m.meshErr
}

func telemetryConfig() Config {
	return Config{Confirmed: true, MeshOnly: true, Targets: []Target{{Endpoint: "https://10.123.0.1:49443", Username: "owner", Password: "secret-123", Fingerprint: strings.Repeat("a", 64)}}}
}

func telemetryEngine(t *testing.T, m *telemetryMock) *Engine {
	t.Helper()
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	e.Factory = func(ctx context.Context, target Target) (Transport, error) {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > meshTelemetryBudget {
			t.Fatal("collector has no bounded context")
		}
		if target.Endpoint != "https://10.123.0.1:49443" {
			t.Fatal("collector resolved an unexpected target")
		}
		return m, nil
	}
	e.Echo = func(context.Context, netip.Addr) (float64, probe.Outcome) {
		t.Fatal("collector must not probe")
		return 0, probe.Unavailable
	}
	e.ThroughputSend = func(context.Context, netip.Addr) (uint64, time.Duration, error) {
		t.Fatal("collector must not send throughput payload")
		return 0, 0, nil
	}
	return e
}

func TestMeshTelemetryMasterOnlyRepeatable(t *testing.T) {
	m := &telemetryMock{services: 1}
	e := telemetryEngine(t, m)
	var priorID string
	for i := 0; i < 2; i++ {
		m.calls = nil
		r := e.Run(context.Background(), telemetryConfig(), nil)
		if strings.Join(m.calls, ",") != "describe,service:urn:dslforum-org:service:Hosts:1,X_AVM-DE_GetMeshListPath" {
			t.Fatalf("unexpected call sequence: %v", m.calls)
		}
		s := r.Report.TargetScope
		if r.Report.RunKind != "mesh_telemetry" || r.Report.CompletionStatus != "complete" || !s.MeshSnapshotAvailable || s.Attempted != 1 || s.MeshMembers != 2 || s.DirectlyVerifiedMeshMembers != 1 || len(r.Report.Devices) != 2 || len(r.Report.Measurements) != 0 || r.Report.ProbeParameters.Enabled {
			t.Fatalf("incorrect collector coverage: %+v", r.Report)
		}
		if len(r.Report.TargetAttempts) != 1 || r.Report.TargetAttempts[0].IdentityEvidence != "direct_model_and_address" {
			t.Fatal("missing master correlation")
		}
		for _, d := range r.Report.Devices {
			if d.Role == "slave" && (d.Reachability == model.VerifiedRead || d.AuthPreflight != nil) {
				t.Fatal("slave reported as directly verified")
			}
			if d.Role == "master" {
				if d.Reachability != model.VerifiedRead || (priorID != "" && d.ID != priorID) {
					t.Fatal("master identity not stable across snapshots")
				}
				priorID = d.ID
				for _, c := range d.Capabilities {
					if c.ObservedAt.IsZero() {
						t.Fatal("missing acquisition timestamp")
					}
				}
			}
		}
		b, err := report.JSON(r.Report)
		if err != nil || strings.Contains(string(b), "10.123.") || strings.Contains(string(b), "secret-123") || strings.Contains(string(b), strings.Repeat("a", 64)) || !strings.Contains(string(b), "not manufacturer measurement time") {
			t.Fatal("sanitized collector evidence leak or missing timing caveat")
		}
	}
}

func TestMeshTelemetryFailureBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name  string
		m     *telemetryMock
		code  string
		calls int
	}{
		{"missing service", &telemetryMock{}, "not_advertised", 1},
		{"duplicate service", &telemetryMock{services: 2}, "identity_conflict", 1},
		{"missing action", &telemetryMock{services: 1, skipAction: true}, "not_advertised", 2},
		{"duplicate action", &telemetryMock{services: 1, duplicateAction: true}, "identity_conflict", 2},
		{"certificate", &telemetryMock{services: 1, describeErr: tr064.ErrPinMismatch}, "tls_pin_mismatch", 1},
		{"auth denied", &telemetryMock{services: 1, meshErr: tr064.ErrAuth}, "authentication_required_or_rejected", 3},
		{"service unavailable", &telemetryMock{services: 1, meshErr: tr064.ErrHTTPUnavailable}, "http_service_unavailable", 3},
		{"invalid snapshot", &telemetryMock{services: 1, raw: []byte("not json")}, "mesh_schema_invalid", 3},
		{"wrong master address", &telemetryMock{mock: mock{mismatch: true}, services: 1}, "identity_conflict", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := telemetryEngine(t, tc.m)
			r := e.Run(context.Background(), telemetryConfig(), nil)
			if r.Report.CompletionStatus == "complete" || r.Report.TargetScope.MeshSnapshotAvailable || len(r.Candidates) != 0 || len(r.Local.Mesh) != 0 || len(r.Report.TargetAttempts) != 1 || r.Report.TargetAttempts[0].ErrorClass != tc.code || len(tc.m.calls) != tc.calls {
				t.Fatalf("failure not isolated: calls=%v report=%+v", tc.m.calls, r.Report)
			}
		})
	}
}

func TestMeshTelemetryCancellationAndInvalidConfig(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := &telemetryMock{services: 1, cancel: cancel}
	e := telemetryEngine(t, m)
	r := e.Run(ctx, telemetryConfig(), nil)
	if r.Report.CompletionStatus != "cancelled" || r.Report.TargetScope.MeshSnapshotAvailable || len(r.Candidates) != 0 || len(r.Local.Mesh) != 0 {
		t.Fatal("cancelled snapshot was published")
	}
	e.Factory = func(context.Context, Target) (Transport, error) {
		t.Fatal("invalid configuration reached transport")
		return nil, nil
	}
	for _, mutate := range []func(*Config){
		func(c *Config) { c.Confirmed = false },
		func(c *Config) { c.Probe = true },
		func(c *Config) { c.AuthOnly = true },
		func(c *Config) { c.LatencyOnly = true },
		func(c *Config) { c.ThroughputOnly = true },
		func(c *Config) { c.Targets = append(c.Targets, c.Targets[0]) },
		func(c *Config) { c.Targets[0].Endpoint = "http://10.123.0.1:49000" },
	} {
		cfg := telemetryConfig()
		mutate(&cfg)
		if r := e.Run(context.Background(), cfg, nil); r.Report.CompletionStatus != "failed" {
			t.Fatal("invalid telemetry configuration accepted")
		}
	}
}

func TestMeshTelemetryProvisionalSchema96(t *testing.T) {
	raw := `{"schema_version":"8.7","nodes":[{"uid":"master","device_model":"FRITZ!Box 5690 Pro","mesh_role":"master","ip_addresses":[{"value":"10.123.0.1/24"}],"node_interfaces":[{"uid":"ap","type":"WLAN","opmode":"AP","current_channel":36,"channel_utilization":10,"current_channel_info":{"primary_freq":5180000,"channel_width":"80 MHz"}}]},{"uid":"second","device_model":"FRITZ!Repeater 6000","mesh_role":"slave","ip_addresses":[{"value":"10.123.0.2/24"}]}]}`
	for _, tc := range []struct {
		version, coverage, completion, status string
	}{
		{"8.7", "documented_subset", "complete", "available"},
		{"9.5", "observed_subset", "complete", "available"},
		{"9.6", "observed_subset", "complete", "available"},
		{"9.7", "unverified_subset", "partial", "unavailable"},
	} {
		t.Run(tc.version, func(t *testing.T) {
			m := &telemetryMock{services: 1, raw: []byte(strings.Replace(raw, `"schema_version":"8.7"`, `"schema_version":"`+tc.version+`"`, 1))}
			r := telemetryEngine(t, m).Run(context.Background(), telemetryConfig(), nil)
			if r.Report.MeshSchema != tc.version || r.Report.MeshSchemaCompatibility != tc.coverage || r.Report.CompletionStatus != tc.completion {
				t.Fatalf("unexpected report: schema=%q coverage=%q completion=%q", r.Report.MeshSchema, r.Report.MeshSchemaCompatibility, r.Report.CompletionStatus)
			}
			if s := telemetry.Normalize(r.Report); s.Status != tc.status {
				t.Fatalf("snapshot status = %q (reason %q), want %q", s.Status, s.Reason, tc.status)
			}
		})
	}
}
