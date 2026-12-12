package app

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/probe"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/report"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

type mock struct {
	calls    []string
	fail     bool
	mismatch bool
}

func (m *mock) Address() netip.Addr {
	if m.mismatch {
		return netip.MustParseAddr("10.123.0.9")
	}
	return netip.MustParseAddr("10.123.0.1")
}
func (m *mock) Close()            {}
func (m *mock) TrustMode() string { return "https_pinned" }
func (m *mock) Describe(context.Context) (tr064.DeviceDescription, []byte, error) {
	if m.fail {
		return tr064.DeviceDescription{}, nil, tr064.ErrTransport
	}
	return tr064.DeviceDescription{Model: "FRITZ!Box 5690 Pro", UDN: "mock-private-uid", Services: []tr064.Service{{Type: "urn:dslforum-org:service:DeviceInfo:1"}, {Type: "urn:dslforum-org:service:DeviceConfig:1"}, {Type: "urn:dslforum-org:service:Hosts:1"}}}, nil, nil
}
func (m *mock) DescribeService(_ context.Context, s tr064.Service) ([]tr064.Action, []byte, error) {
	switch s.Type {
	case "urn:dslforum-org:service:DeviceInfo:1":
		return []tr064.Action{{Name: "GetInfo"}, {Name: "GetUnknownSecret"}}, nil, nil
	case "urn:dslforum-org:service:DeviceConfig:1":
		return []tr064.Action{{Name: "Reboot"}, {Name: "FactoryReset"}}, nil, nil
	case "urn:dslforum-org:service:Hosts:1":
		return []tr064.Action{{Name: "X_AVM-DE_GetMeshListPath"}}, nil, nil
	}
	return nil, nil, errors.New("unexpected")
}
func (m *mock) Read(_ context.Context, s tr064.Service, a string) (map[string]string, []byte, error) {
	m.calls = append(m.calls, a)
	return map[string]string{"NewModelName": "FRITZ!Box 5690 Pro", "NewSoftwareVersion": "8.25", "NewUpTime": "3600", "NewProvisioningCode": "secret-123"}, nil, nil
}
func (m *mock) ReadMesh(context.Context, tr064.Service) ([]byte, error) {
	m.calls = append(m.calls, "X_AVM-DE_GetMeshListPath")
	return []byte(`{"schema_version":"8.7","nodes":[{"uid":"master","device_model":"FRITZ!Box 5690 Pro","mesh_role":"master","ip_addresses":[{"value":"10.123.0.1/24"}]},{"uid":"second","device_model":"FRITZ!Repeater 6000","mesh_role":"slave","ip_addresses":[{"value":"10.123.0.2/24"}]}]}`), nil
}
func TestRunReadOnlyAndNoAutoProbe(t *testing.T) {
	m := &mock{}
	factories := 0
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	e.Factory = func(context.Context, Target) (Transport, error) { factories++; return m, nil }
	r := e.Run(context.Background(), Config{Confirmed: true, Targets: []Target{{Endpoint: "https://10.123.0.1:49443", Username: "test", Password: "secret-123"}}}, nil)
	if factories != 1 || len(r.Report.Devices) != 2 || len(r.Candidates) != 2 {
		t.Fatalf("unexpected run: %d devices=%d candidates=%d", factories, len(r.Report.Devices), len(r.Candidates))
	}
	if strings.Join(m.calls, ",") != "GetInfo,X_AVM-DE_GetMeshListPath" {
		t.Fatalf("unexpected calls %v", m.calls)
	}
	b, err := report.JSON(r.Report)
	if err != nil || strings.Contains(string(b), "secret-123") || strings.Contains(string(b), "10.123.") {
		t.Fatal("shareable report leak")
	}
}
func TestRunRequiresConfirmation(t *testing.T) {
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	e.Factory = func(context.Context, Target) (Transport, error) { t.Fatal("unconfirmed request"); return nil, nil }
	r := e.Run(context.Background(), Config{Targets: []Target{{Endpoint: "not-approved"}}}, nil)
	if r.Report.CompletionStatus != "failed" {
		t.Fatal("unconfirmed run")
	}
}

func TestMasterIdentityMismatchRemainsPartial(t *testing.T) {
	m := &mock{mismatch: true}
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
	r := e.Run(context.Background(), Config{Confirmed: true, Targets: []Target{{Endpoint: "https://10.123.0.9:49443"}}}, nil)
	if r.Report.CompletionStatus != "partial" || len(r.Report.Devices) != 3 {
		t.Fatalf("unverified merge or completion: status=%s devices=%d", r.Report.CompletionStatus, len(r.Report.Devices))
	}
}

func TestUninspectedMeshNodeRemainsPartial(t *testing.T) {
	m := &mock{}
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
	r := e.Run(context.Background(), Config{Confirmed: true, Targets: []Target{{Endpoint: "https://10.123.0.1:49443"}}}, nil)
	if r.Report.CompletionStatus != "partial" {
		t.Fatalf("uninspected mesh member reported as %s", r.Report.CompletionStatus)
	}
}

func TestFailedTargetDoesNotAbortRemainingTargets(t *testing.T) {
	m := &mock{}
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	calls := 0
	e.Factory = func(context.Context, Target) (Transport, error) {
		calls++
		if calls == 1 {
			return nil, tr064.ErrTransport
		}
		return m, nil
	}
	r := e.Run(context.Background(), Config{Confirmed: true, Targets: []Target{{Endpoint: "https://10.123.0.9:49443"}, {Endpoint: "https://10.123.0.1:49443"}}}, nil)
	if calls != 2 || r.Report.CompletionStatus != "partial" || len(r.Report.Devices) != 2 {
		t.Fatal("failure isolation lost")
	}
}

func TestReportScopeAndEvidence(t *testing.T) {
	m := &mock{}
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
	r := e.Run(context.Background(), Config{Confirmed: true, Targets: []Target{{Endpoint: "https://10.123.0.1:49443"}}}, nil)
	s := r.Report.TargetScope
	if !s.Confirmed || s.Requested != 1 || s.Attempted != 1 || !s.MeshSnapshotAvailable || s.MeshMembers != 2 || s.DirectlyVerifiedMeshMembers != 1 {
		t.Fatalf("incorrect target scope: %+v", s)
	}
	p := r.Report.ProbeParameters
	if p.Enabled || p.Count != 10 || p.IntervalMS != 1000 || p.TimeoutMS != 2000 || p.PayloadBytes != 16 {
		t.Fatalf("incorrect probe configuration: %+v", p)
	}
	refs := map[string]bool{}
	for _, inv := range r.Local.Inventory {
		for _, svc := range inv.Services {
			refs[svc.Instance] = true
		}
	}
	found := false
	for _, d := range r.Report.Devices {
		for _, c := range d.Capabilities {
			if c.Field == "uptime" && c.Status == "verified_read" && refs[c.EvidenceRef] {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("missing local evidence reference")
	}
	if !strings.Contains(string(report.Markdown(r.Report)), "directly verified members=1/2") {
		t.Fatal("coverage missing from Markdown")
	}
}

func TestWLANPacketCountersFirmwareBoundary(t *testing.T) {
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	for _, tc := range []struct {
		firmware string
		status   model.Status
	}{
		{"8.09", model.VerifiedRead},
		{"8.10", model.Unsupported},
		{"8.25", model.Unsupported},
		{"9.00", model.Unsupported},
		{"154.08.09-57341", model.VerifiedRead},
		{"154.08.10-57341", model.Unsupported},
		{"154.08.25", model.Unsupported},
		{"8.10.1", model.Unknown},
		{"unknown", model.Unknown},
	} {
		d := model.Device{Firmware: tc.firmware}
		e.extract(&d, "WLANConfiguration", "GetStatistics", "", map[string]string{"NewTotalPacketsSent": "0", "NewTotalPacketsReceived": "0"})
		clean := report.Sanitize(model.Report{Devices: []model.Device{d}}).Devices[0]
		found := 0
		for _, c := range clean.Capabilities {
			if c.Field != "total_packets_sent" && c.Field != "total_packets_received" {
				continue
			}
			found++
			if c.Status != tc.status || (c.Value != nil) != (tc.status == model.VerifiedRead) {
				t.Errorf("firmware %s: %s has status %s, expected %s", tc.firmware, c.Field, c.Status, tc.status)
			}
		}
		if found != 2 {
			t.Fatal("packet counter fields missing")
		}
	}
}

func TestSpeedtestWANFlagsReadOnlyEvidence(t *testing.T) {
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	d := model.Device{}
	e.extract(&d, "X_AVM-DE_Speedtest", "GetInfo", "", map[string]string{"NewWANEnableTcp": "1", "NewWANEnableUdp": "0"})
	clean := report.Sanitize(model.Report{Devices: []model.Device{d}}).Devices[0]
	seen := map[string]string{}
	for _, c := range clean.Capabilities {
		if c.Status == model.VerifiedRead && c.Text != nil {
			seen[c.Field] = *c.Text
		}
	}
	if seen["wan_enabled_tcp"] != "enabled" || seen["wan_enabled_udp"] != "disabled" {
		t.Fatal("documented WAN speedtest flags missing")
	}
}

func TestLANStatisticsDocumentedArgumentNames(t *testing.T) {
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	d := model.Device{Firmware: "8.25"}
	e.extract(&d, "LANEthernetInterfaceConfig", "GetStatistics", "", map[string]string{
		"NewBytesSent": "1000", "NewBytesReceived": "2000", "NewPacketsSent": "3", "NewPacketsReceived": "4",
	})
	clean := report.Sanitize(model.Report{Devices: []model.Device{d}}).Devices[0]
	want := map[string]float64{"total_bytes_sent": 1000, "total_bytes_received": 2000, "total_packets_sent": 3, "total_packets_received": 4}
	for _, c := range clean.Capabilities {
		if v, ok := want[c.Field]; ok && c.Status == model.VerifiedRead && c.Value != nil && *c.Value == v {
			delete(want, c.Field)
		}
	}
	if len(want) != 0 {
		t.Fatalf("documented LAN fields not extracted: %v", want)
	}
}

func TestTypedTransportEvidenceSurvivesSanitization(t *testing.T) {
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	e.Factory = func(context.Context, Target) (Transport, error) { return nil, tr064.ErrPinMismatch }
	cfg := Config{Confirmed: true, Targets: []Target{{Endpoint: "https://10.123.0.1:49443", Fingerprint: strings.Repeat("a", 64)}}}
	r := e.Run(context.Background(), cfg, nil)
	if len(r.Report.Devices) != 1 || r.Report.Devices[0].Reachability != model.Inaccessible || r.Report.Devices[0].Capabilities[0].ErrorClass != "tls_pin_mismatch" {
		t.Fatal("typed transport failure lost")
	}
	e.Factory = func(context.Context, Target) (Transport, error) { return &mock{}, nil }
	cfg.Targets[0].Fingerprint = strings.Repeat("a", 64)
	r = e.Run(context.Background(), cfg, nil)
	found := false
	for _, d := range r.Report.Devices {
		for _, c := range d.Capabilities {
			if c.Field == "auth_transport" && c.Status == model.VerifiedRead && c.Text != nil && *c.Text == "https_pinned" {
				found = true
			}
		}
	}
	b, err := report.JSON(r.Report)
	if !found || err != nil || strings.Contains(string(b), strings.Repeat("a", 64)) {
		t.Fatal("trust-mode evidence lost or pin leaked")
	}
}

type pinFailure struct{ mock }

func (m *pinFailure) Describe(context.Context) (tr064.DeviceDescription, []byte, error) {
	return tr064.DeviceDescription{}, nil, tr064.ErrPinMismatch
}

func (m *pinFailure) Address() netip.Addr { return netip.MustParseAddr("10.123.0.2") }

func TestCP13ICMPAfterPinMismatch(t *testing.T) {
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	e.Factory = func(context.Context, Target) (Transport, error) { return &pinFailure{}, nil }
	calls := 0
	e.Echo = func(_ context.Context, ip netip.Addr) (float64, probe.Outcome) {
		calls++
		if ip.String() != "10.123.0.2" {
			t.Fatal("wrong probe address")
		}
		return 0, probe.Unavailable
	}
	r := e.Run(context.Background(), Config{Confirmed: true, Probe: true, Targets: []Target{{Endpoint: "https://10.123.0.2:49443"}}}, nil)
	if calls != 1 || len(r.Report.Measurements) != 1 {
		t.Fatal("ICMP not attempted independently of TLS")
	}
	if r.Report.Devices[0].Reachability != model.Inaccessible {
		t.Fatal("TLS failure became verified device identity")
	}
}

func TestCP13FailedTargetCorrelation(t *testing.T) {
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	e.Factory = func(_ context.Context, t Target) (Transport, error) {
		if strings.Contains(t.Endpoint, ".2:") {
			return &pinFailure{}, nil
		}
		return &mock{}, nil
	}
	r := e.Run(context.Background(), Config{Confirmed: true, Targets: []Target{{Endpoint: "https://10.123.0.1:49443"}, {Endpoint: "https://10.123.0.2:49443"}}}, nil)
	b, err := report.JSON(r.Report)
	if err != nil || !strings.Contains(string(b), `"target_attempts"`) || !strings.Contains(string(b), `"candidate_id"`) {
		t.Fatal("missing separate target attempt correlation")
	}
	if len(r.Report.TargetAttempts) != 2 || r.Report.TargetAttempts[1].IdentityEvidence != "snapshot_address_only" || r.Report.TargetAttempts[1].CandidateID == r.Report.TargetAttempts[1].DeviceID || r.Report.TargetAttempts[1].TR064Status != model.Inaccessible {
		t.Fatal("attempt identity and candidate identity not separated")
	}
	if r.Report.TargetScope.DirectlyVerifiedMeshMembers != 1 || strings.Contains(string(b), "10.123.") {
		t.Fatal("failed attempt misrepresented or leaked address")
	}
}

func TestCP13MeasurementContextSanitized(t *testing.T) {
	r := report.Sanitize(model.Report{TargetScope: model.TargetScope{Requested: 2}, MeasurementContext: model.MeasurementContext{SourceTarget: 2, Medium: "LAN", Provenance: "private-name"}})
	if r.MeasurementContext.Provenance != "owner_declared" || r.MeasurementContext.SourceTarget != 2 || r.MeasurementContext.Medium != "LAN" {
		t.Fatal("owner-declared vantage lost")
	}
	r = report.Sanitize(model.Report{TargetScope: model.TargetScope{Requested: 2}, MeasurementContext: model.MeasurementContext{SourceTarget: 3, Medium: "private-name"}})
	if r.MeasurementContext.SourceTarget != 0 || r.MeasurementContext.Medium != "unknown" {
		t.Fatal("invalid vantage retained")
	}
}

type rejectedAuth struct{ mock }

func (m *rejectedAuth) DescribeService(ctx context.Context, s tr064.Service) ([]tr064.Action, []byte, error) {
	if strings.Contains(s.Type, ":DeviceInfo:") {
		return []tr064.Action{{Name: "GetInfo"}, {Name: "GetDeviceLog"}, {Name: "GetSecurityPort"}}, nil, nil
	}
	if strings.Contains(s.Type, ":Hosts:") {
		return []tr064.Action{{Name: "GetHostNumberOfEntries"}, {Name: "X_AVM-DE_GetMeshListPath"}}, nil, nil
	}
	return m.mock.DescribeService(ctx, s)
}

func (m *rejectedAuth) Read(_ context.Context, s tr064.Service, action string) (map[string]string, []byte, error) {
	m.calls = append(m.calls, action)
	switch action {
	case "GetSecurityPort":
		return map[string]string{"NewSecurityPort": "49443"}, nil, nil
	case "GetHostNumberOfEntries":
		return map[string]string{"NewHostNumberOfEntries": "2"}, nil, nil
	}
	return nil, nil, tr064.ErrAuth
}

func TestCP14TerminalAuthStopsProtectedReads(t *testing.T) {
	m := &rejectedAuth{}
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
	r := e.Run(context.Background(), Config{Confirmed: true, Targets: []Target{{Endpoint: "https://10.123.0.1:49443"}}}, nil)
	if strings.Join(m.calls, ",") != "GetInfo,GetSecurityPort,GetHostNumberOfEntries" {
		t.Fatalf("protected read not suppressed or public read lost: %v", m.calls)
	}
	if r.Report.CompletionStatus != "partial" {
		t.Fatal("terminal auth failure reported complete")
	}
}

func TestCP14SingleTargetAuthOnly(t *testing.T) {
	m := &mock{}
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
	e.Echo = func(context.Context, netip.Addr) (float64, probe.Outcome) {
		t.Fatal("auth-only mode performed ICMP")
		return 0, probe.Unavailable
	}
	r := e.Run(context.Background(), Config{Confirmed: true, AuthOnly: true, Targets: []Target{{Endpoint: "https://10.123.0.1:49443"}}}, nil)
	if r.Report.RunKind != "authentication_test" || r.Report.CompletionStatus != "complete" || len(r.Report.Devices) != 1 || len(r.Report.Measurements) != 0 || strings.Join(m.calls, ",") != "GetInfo" || r.Report.TargetScope.MeshSnapshotAvailable {
		t.Fatalf("wrong auth-only scope: %v", m.calls)
	}
	if r.Report.Devices[0].AuthPreflight == nil || r.Report.Devices[0].AuthPreflight.Outcome != "read_authentication_unknown" {
		t.Fatal("successful read falsely asserted authentication")
	}
}

func TestCP14AuthOnlyValidation(t *testing.T) {
	target := Target{Endpoint: "https://10.123.0.1:49443"}
	for _, cfg := range []Config{
		{AuthOnly: true, Confirmed: true, Targets: []Target{target, target}},
		{AuthOnly: true, Confirmed: true, Probe: true, Targets: []Target{target}},
		{AuthOnly: true, Confirmed: true, Targets: []Target{{Endpoint: "http://10.123.0.1:49000"}}},
		{AuthOnly: true, Targets: []Target{target}},
	} {
		if ValidateConfig(cfg) == nil {
			t.Fatal("invalid auth-only scope accepted")
		}
	}
}

func TestCP14AuthEvidenceSanitization(t *testing.T) {
	d := &model.AuthDiagnostic{Outcome: "private-user", Scheme: "private-realm", Algorithm: "private-nonce", QOP: "private-password", InitialHTTPStatus: 123456, FinalHTTPStatus: 401, SOAPFaultCode: 123456}
	r := model.Report{Devices: []model.Device{{AuthPreflight: d, Capabilities: []model.Capability{{Authentication: d}}}}}
	b, err := report.JSON(r)
	if err != nil || strings.Contains(string(b), "private-") || strings.Contains(string(b), "123456") {
		t.Fatal("raw authentication data leaked")
	}
	v := report.Sanitize(r).Devices[0].AuthPreflight
	if v.FinalHTTPStatus != 401 || v.Outcome != "unknown" {
		t.Fatal("fixed authentication evidence lost")
	}
}
