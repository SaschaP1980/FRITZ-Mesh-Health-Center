package app

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/report"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

type speedMock struct {
	mock
	omit      bool
	info      map[string]string
	stats     []string
	auth      string
	readCount int
}

func (m *speedMock) Describe(ctx context.Context) (tr064.DeviceDescription, []byte, error) {
	d, b, err := m.mock.Describe(ctx)
	if !m.omit {
		d.Services = append(d.Services, tr064.Service{Type: speedService})
	}
	return d, b, err
}

func (m *speedMock) DescribeService(ctx context.Context, s tr064.Service) ([]tr064.Action, []byte, error) {
	if s.Type == speedService {
		return []tr064.Action{{Name: "GetInfo"}, {Name: "GetStatistics"}, {Name: "SetConfig"}, {Name: "ResetStatistics"}}, nil, nil
	}
	return m.mock.DescribeService(ctx, s)
}

func (m *speedMock) Read(ctx context.Context, s tr064.Service, action string) (map[string]string, []byte, error) {
	if s.Type != speedService {
		return m.mock.Read(ctx, s, action)
	}
	m.calls = append(m.calls, action)
	switch action {
	case "GetInfo":
		return m.info, nil, nil
	case "GetStatistics":
		i := m.readCount
		m.readCount++
		if i >= len(m.stats) {
			return nil, nil, tr064.ErrResponse
		}
		return map[string]string{"NewByteCount": m.stats[i]}, nil, nil
	default:
		return nil, nil, errors.New("mutating action attempted")
	}
}

func (m *speedMock) LastAuthentication() *model.AuthDiagnostic {
	return &model.AuthDiagnostic{Outcome: m.auth}
}

func validSpeedInfo() map[string]string {
	return map[string]string{"NewEnableTcp": "1", "NewPortTcp": "4711", "NewWANEnableTcp": "0", "NewWANEnableUdp": "false"}
}

func speedConfig() Config {
	return Config{Confirmed: true, ThroughputOnly: true, ThroughputConfirmed: true, Targets: []Target{{Endpoint: "https://10.123.0.1:49443", Username: "fixture", Password: "secret-123"}}}
}

func TestThroughputScope(t *testing.T) {
	for _, change := range []func(*Config){
		func(c *Config) { c.ThroughputConfirmed = false },
		func(c *Config) { c.ThroughputOnly = false },
		func(c *Config) { c.Confirmed = false },
		func(c *Config) { c.AuthOnly = true },
		func(c *Config) { c.Probe = true },
		func(c *Config) { c.Targets = append(c.Targets, c.Targets[0]) },
		func(c *Config) { c.Targets[0].Username = "" },
		func(c *Config) { c.Targets[0].Endpoint = "http://10.123.0.1:49000" },
	} {
		c := speedConfig()
		change(&c)
		if ValidateConfig(c) == nil {
			t.Fatal("unsafe throughput scope accepted")
		}
	}
	if ValidateConfig(speedConfig()) != nil {
		t.Fatal("explicit valid throughput scope rejected")
	}
}

func TestThroughputEndpointAndEvidence(t *testing.T) {
	cases := []struct {
		name, outcome, evidence string
		mutate                  func(*speedMock)
		send                    bool
	}{
		{"enabled", "complete", "aggregate_counter_increased", func(*speedMock) {}, true},
		{"disabled", "endpoint_disabled", "not_tested", func(m *speedMock) { m.info["NewEnableTcp"] = "0" }, false},
		{"WAN", "endpoint_unsafe", "not_tested", func(m *speedMock) { m.info["NewWANEnableTcp"] = "1" }, false},
		{"WAN_unknown", "endpoint_unsafe", "not_tested", func(m *speedMock) { delete(m.info, "NewWANEnableUdp") }, false},
		{"wrong_port", "endpoint_unsafe", "not_tested", func(m *speedMock) { m.info["NewPortTcp"] = "80" }, false},
		{"absent", "endpoint_not_advertised", "not_tested", func(m *speedMock) { m.omit = true }, false},
		{"public_read", "authentication_unverified", "not_tested", func(m *speedMock) { m.auth = "read_without_challenge" }, false},
		{"missing_counter", "counter_unavailable", "not_tested", func(m *speedMock) { m.stats = []string{""} }, false},
		{"counter_reset", "complete", "counter_unchanged_or_reset", func(m *speedMock) { m.stats = []string{"100", "50"} }, true},
		{"counter_unchanged", "complete", "counter_unchanged_or_reset", func(m *speedMock) { m.stats = []string{"100", "100"} }, true},
		{"post_read_failure", "complete", "counter_unavailable", func(m *speedMock) { m.stats = []string{"100"} }, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := &speedMock{info: validSpeedInfo(), stats: []string{"100", "16777316"}, auth: "digest_read_verified"}
			tc.mutate(m)
			e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
			e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
			calls := 0
			e.ThroughputSend = func(_ context.Context, ip netip.Addr) (uint64, time.Duration, error) {
				calls++
				if ip != m.Address() {
					t.Fatal("destination changed")
				}
				// The synthetic sender still needs a nonzero monotonic counter window on Windows.
				time.Sleep(20 * time.Millisecond)
				return speedMaxBytes, time.Second, nil
			}
			e.Echo = nil
			r := e.Run(context.Background(), speedConfig(), nil)
			x := r.Report.Throughput
			if x == nil || x.Outcome != tc.outcome || x.ReceiverEvidence != tc.evidence || (calls == 1) != tc.send || calls > 1 {
				t.Fatalf("unexpected result %+v calls=%d", x, calls)
			}
			if !tc.send && (x.BytesWritten != 0 || x.SenderKbitS != nil || x.ReceiverAggregateKbitS != nil) {
				t.Fatal("unmeasured rate exposed")
			}
			if tc.evidence == "aggregate_counter_increased" {
				if r.Report.CompletionStatus != "complete" || x.SenderKbitS == nil || x.ReceiverAggregateKbitS == nil || x.ReceiverDeltaBytes == nil || *x.ReceiverDeltaBytes != 16777216 {
					t.Fatal("missing bounded aggregate evidence")
				}
			} else if r.Report.CompletionStatus == "complete" || x.ReceiverAggregateKbitS != nil {
				t.Fatal("unverified receiver reported complete")
			}
			for _, a := range m.calls {
				if a != "GetInfo" && a != "GetStatistics" {
					t.Fatal("unexpected action", a)
				}
			}
			j, err := report.JSON(r.Report)
			if err != nil || strings.Contains(string(j), "secret-123") || strings.Contains(string(j), "10.123.") || !strings.Contains(string(j), "throughput_test") {
				t.Fatal("report provenance or sanitization failure")
			}
		})
	}
}

func TestThroughputTimeLimit(t *testing.T) {
	m := &speedMock{info: validSpeedInfo(), stats: []string{"100", "1000100"}, auth: "digest_read_verified"}
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
	e.ThroughputSend = func(context.Context, netip.Addr) (uint64, time.Duration, error) {
		time.Sleep(20 * time.Millisecond)
		return 1000000, 5 * time.Second, errSpeedTimeLimit
	}
	r := e.Run(context.Background(), speedConfig(), nil)
	if r.Report.Throughput == nil || r.Report.Throughput.Outcome != "time_limited" || r.Report.Throughput.SenderKbitS == nil || *r.Report.Throughput.SenderKbitS != 1600 {
		t.Fatal("slow-path time limit loses observed rate")
	}
}

func TestBoundedLegacyStream(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	const budget = 65539
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	received := make(chan []byte, 1)
	go func() { b, _ := io.ReadAll(io.LimitReader(server, budget)); received <- b }()
	n, _, err := writeBoundedTCP(ctx, client, budget)
	if err != nil || n != budget {
		t.Fatal("bounded write failed", n, err)
	}
	b := <-received
	if len(b) != budget || binary.BigEndian.Uint32(b[0:4]) != 0 || binary.BigEndian.Uint32(b[4:8]) != 1 || binary.BigEndian.Uint32(b[8:12]) != 4711 || binary.BigEndian.Uint32(b[20:24]) != budget {
		t.Fatal("legacy stream header or size invalid")
	}
}

func TestBoundedStreamCancellation(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, _, err := writeBoundedTCP(ctx, client, 65536); done <- err }()
	if err := server.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	var header [24]byte
	if _, err := io.ReadFull(server, header[:]); err != nil {
		t.Fatal("writer did not start", err)
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancelled stream succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled write hung")
	}
	for _, address := range []string{"127.0.0.1", "8.8.8.8", "::1", "fc00::1"} {
		if _, _, err := sendBoundedTCP(context.Background(), netip.MustParseAddr(address)); !errors.Is(err, tr064.ErrTarget) {
			t.Fatal("non-private-IPv4 target accepted")
		}
	}
}

func TestBoundedRealLoopbackStream(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	const budget = 1 << 20
	received := make(chan int64, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			received <- -1
			return
		}
		defer conn.Close()
		if conn.SetReadDeadline(time.Now().Add(3*time.Second)) != nil {
			received <- -1
			return
		}
		n, err := io.Copy(io.Discard, io.LimitReader(conn, budget+1))
		if err != nil {
			received <- -1
			return
		}
		received <- n
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	n, _, err := writeBoundedTCP(ctx, conn, budget)
	conn.Close()
	if err != nil || n != budget {
		t.Fatal("loopback write failed", n, err)
	}
	select {
	case n := <-received:
		if n != budget {
			t.Fatal("loopback receiver byte count mismatch", n)
		}
	case <-ctx.Done():
		t.Fatal("loopback receiver timed out")
	}
}
