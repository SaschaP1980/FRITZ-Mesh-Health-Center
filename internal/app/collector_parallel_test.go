package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type parallelFixtureReader struct {
	entered chan struct{}
	release chan struct{}
	active  *atomic.Int32
}

func (r parallelFixtureReader) ReadWLANDeviceList(ctx context.Context, _ tr064.Service) ([]byte, int, error) {
	r.active.Add(1)
	defer r.active.Add(-1)
	r.entered <- struct{}{}
	select {
	case <-r.release:
		return nil, 2, tr064.ErrDenied
	case <-ctx.Done():
		return nil, 1, ctx.Err()
	}
}
func TestParallelListWorkersJoin(t *testing.T) {
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	var active atomic.Int32
	r := parallelFixtureReader{entered, release, &active}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	result := make(chan listReadResult, 2)
	go func() { result <- readParallelList(ctx, wlanListTarget{reader: r}, time.Second, cancel) }()
	go func() { result <- readParallelList(ctx, wlanListTarget{reader: r}, time.Second, cancel) }()
	for i := 0; i < 2; i++ {
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("no overlap")
		}
	}
	if active.Load() != 2 {
		t.Fatal("workers did not overlap")
	}
	close(release)
	<-result
	<-result
	if active.Load() != 0 {
		t.Fatal("worker leak")
	}
}
func TestServiceCacheRevisionAndFirmware(t *testing.T) {
	c := NewCollectorServiceCache()
	c.scope("a")
	k := serviceCacheKey{Master: "m", Device: "d", Firmware: "8.0", UDN: "u", Description: "/test"}
	c.put(k, []tr064.Action{{Name: "GetInfo"}})
	if _, ok := c.get(k); !ok {
		t.Fatal("cache missing")
	}
	k.Firmware = "8.1"
	if _, ok := c.get(k); ok {
		t.Fatal("cross firmware hit")
	}
	k.Firmware = "8.0"
	c.scope("b")
	if _, ok := c.get(k); ok {
		t.Fatal("cross revision hit")
	}
}

type boundedListReader struct {
	delay time.Duration
	err   error
	calls *atomic.Int32
}

func (r boundedListReader) ReadWLANDeviceList(ctx context.Context, _ tr064.Service) ([]byte, int, error) {
	r.calls.Add(1)
	select {
	case <-ctx.Done():
		return nil, 1, ctx.Err()
	case <-time.After(r.delay):
		return []byte(q5FixtureList), 2, r.err
	}
}
func runBoundedFixture(ctx context.Context, workers int, ops int, readers ...wlanListReader) (*collectorBudget, *PeerReadAudit) {
	a := &PeerReadAudit{}
	b := &collectorBudget{state: "complete", ops: ops, audit: a}
	for i, r := range readers {
		id := "dev-" + strings.Repeat(string(rune('a'+i)), 24)
		s := tr064.Service{Type: auditWLANPrefix + "1", ControlURL: "/upnp/control/wlanconfig1"}
		b.lists = append(b.lists, wlanListTarget{id: id, reader: r, service: s, row: a.addService(id, s)})
	}
	b.probeWLANListsBounded(ctx, discovery.NewExtendedReport(), nil, nil, workers)
	return b, a
}
func TestBoundedListScheduler(t *testing.T) {
	for _, workers := range []int{1, 2} {
		t.Run(fmt.Sprint(workers), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			var calls atomic.Int32
			readers := []wlanListReader{boundedListReader{30 * time.Millisecond, nil, &calls}, boundedListReader{30 * time.Millisecond, nil, &calls}, boundedListReader{30 * time.Millisecond, nil, &calls}}
			b, a := runBoundedFixture(ctx, workers, 0, readers...)
			if calls.Load() != 3 || b.ops != 6 || a.ListReservedOps != 6 || a.ListActualOps != 6 || a.ListPeakInFlight != workers || len(a.WLANListProbes) != 3 {
				t.Fatalf("bad scheduler evidence: %+v", a)
			}
			for _, p := range a.WLANListProbes {
				if p.State != "invalid_list" {
					t.Fatal(p.State)
				}
			}
		})
	}
}
func TestBoundedListTerminalCancelsAndNoFurtherDispatch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var first, second, third atomic.Int32
	b, a := runBoundedFixture(ctx, 2, 0, boundedListReader{30 * time.Millisecond, tr064.ErrAuthRejected, &first}, boundedListReader{time.Second, nil, &second}, boundedListReader{0, nil, &third})
	if b.state != "blocked" || a.BlockedStage != "wlan_list" || a.BlockedReason != tr064.Code(tr064.ErrAuthRejected) || third.Load() != 0 || a.WLANListProbes[2].State != "skipped_after_terminal" || b.ops > 4 {
		t.Fatalf("terminal fail closed: %+v", a)
	}
	if first.Load() != 1 || second.Load() != 1 || a.WLANListProbes[1].FailureClass != "batch_cancelled" {
		t.Fatalf("in-flight accounting: %+v", a)
	}
}
func TestBoundedListReservationsAndDeadline(t *testing.T) {
	var calls atomic.Int32
	r := boundedListReader{time.Millisecond, nil, &calls}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	b, a := runBoundedFixture(ctx, 2, collectorMaxOps-2, r, r)
	if b.ops != collectorMaxOps || calls.Load() != 1 || a.WLANListProbes[1].FailureClass != "operation_limit" {
		t.Fatalf("oversubscription: %+v", a)
	}
	short, stop := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer stop()
	_, a = runBoundedFixture(short, 2, 0, r, r)
	if calls.Load() != 1 || a.WLANListProbes[0].FailureClass != "remaining_time_insufficient" || a.ListReservedOps != 0 {
		t.Fatal("insufficient time dispatched")
	}
}
func TestServiceCacheAgeAndIsolation(t *testing.T) {
	c := NewCollectorServiceCache()
	c.scope("a")
	k := serviceCacheKey{Master: "m", Device: "d", Firmware: "8.0", UDN: "u", Description: "/test"}
	actions := []tr064.Action{{Name: "GetInfo"}}
	c.put(k, actions)
	actions[0].Name = "changed"
	got, ok := c.get(k)
	if !ok || got[0].Name != "GetInfo" {
		t.Fatal("source mutation changed cache")
	}
	got[0].Name = "changed"
	got, ok = c.get(k)
	if !ok || got[0].Name != "GetInfo" {
		t.Fatal("caller mutated cache")
	}
	entry := c.entries[k]
	entry.At = time.Now().Add(-11 * time.Minute)
	c.entries[k] = entry
	if _, ok = c.get(k); ok {
		t.Fatal("expired cache hit")
	}
	c.reset()
	if len(c.entries) != 0 {
		t.Fatal("terminal reset failed")
	}
}
func BenchmarkBoundedListScheduler(b *testing.B) {
	for _, workers := range []int{1, 2} {
		b.Run(fmt.Sprint(workers), func(b *testing.B) {
			var calls atomic.Int32
			r := boundedListReader{25 * time.Millisecond, nil, &calls}
			var req, wall, ops, peak int64
			for i := 0; i < b.N; i++ {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				_, a := runBoundedFixture(ctx, workers, 0, r, r, r, r)
				cancel()
				req += a.ListRequestMS
				wall += a.ListWallMS
				ops += int64(a.ListActualOps)
				peak += int64(a.ListPeakInFlight)
			}
			b.ReportMetric(float64(req)/float64(b.N), "request-ms/op")
			b.ReportMetric(float64(wall)/float64(b.N), "wall-ms/op")
			b.ReportMetric(float64(ops)/float64(b.N), "requests/op")
			b.ReportMetric(float64(peak)/float64(b.N), "peak-workers/op")
		})
	}
}

func TestServiceCacheRunsFreshMeasurements(t *testing.T) {
	m := &collectorMock{telemetryMock: telemetryMock{services: 1, raw: []byte(strings.Replace(collectorFixture, "\"device_model\":\"FRITZ!Box 5690 Pro\"", "\"device_model\":\"FRITZ!Box 5690 Pro\",\"device_firmware_version\":\"8.51\"", 1))}, channel: "36", descriptionURL: "/wlan.xml"}
	e := NewEngine(make([]byte, 32), "0.9.0", "unknown")
	e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
	cfg := telemetryConfig()
	cfg.CollectPeers = true
	cache := NewCollectorServiceCache()
	run := func(rev string) Result {
		return e.Run(WithCollectorOptions(context.Background(), CollectorOptions{Cache: cache, Revision: rev}), cfg, nil)
	}
	first := run("a")
	second := run("a")
	if first.PeerServiceAudit == nil || second.PeerServiceAudit == nil || first.PeerServiceAudit.ServiceCacheMisses != 1 || second.PeerServiceAudit.ServiceCacheHits != 1 || second.Collector.Operations != first.Collector.Operations-1 || m.peerCalls != 2 || strings.Count(strings.Join(m.calls, ","), "GetInfo") != 2 {
		t.Fatalf("fresh acquisition/cache separation: %+v %+v", first.PeerServiceAudit, second.PeerServiceAudit)
	}
	m.peerErr = tr064.ErrAuthRejected
	third := run("a")
	if third.Collector.PeerState != "blocked" || third.PeerServiceAudit.BlockedStage != "associated_device" || len(cache.entries) != 0 {
		t.Fatal("terminal error didn't clear cached capabilities")
	}
	m.peerErr = nil
	fourth := run("b")
	if fourth.PeerServiceAudit.ServiceCacheHits != 0 || fourth.PeerServiceAudit.ServiceCacheMisses != 1 {
		t.Fatal("cross-revision reuse")
	}
}

func TestBoundedListModesSameQualifiedProjection(t *testing.T) {
	var previous []byte
	for _, parallel := range []bool{false, true} {
		m := &q5CollectorMock{collectorMock: collectorMock{telemetryMock: telemetryMock{services: 1, raw: []byte(collectorFixture)}, channel: "36", extraActions: q4ActionXML("X_AVM-DE_GetWLANDeviceListPath", "", "NewX_AVM-DE_WLANDeviceListPath")}, listOps: 2}
		e := NewEngine(make([]byte, 32), "0.9.0", "unknown")
		e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
		cfg := telemetryConfig()
		cfg.CollectPeers = true
		r := e.Run(WithCollectorOptions(context.Background(), CollectorOptions{ParallelLists: parallel}), cfg, nil)
		a := r.PeerServiceAudit
		if a == nil || len(a.WLANListProbes) != 1 || a.WLANListProbes[0].State != "complete" || m.peerCalls != 1 || m.listCalls != 1 || r.Collector.Operations != 5 || a.OperationsStarted != 5 || a.OperationsSucceeded != 5 {
			t.Fatalf("mode %v changed evidence", parallel)
		}
		raw, _ := json.Marshal(a.WLANListProbes[0].Sides)
		if previous != nil && !bytes.Equal(previous, raw) {
			t.Fatal("different qualified projections")
		}
		previous = raw
	}
}

// Both sides of the same backhaul are different network devices, never two
// concurrent requests on one transport. A terminal result cancels its sibling.
type primaryParallelMock struct {
	collectorMock
	addr     netip.Addr
	model    string
	entered  chan string
	release  chan struct{}
	terminal bool
}

func (m *primaryParallelMock) Address() netip.Addr { return m.addr }
func (m *primaryParallelMock) Describe(ctx context.Context) (tr064.DeviceDescription, []byte, error) {
	d, raw, err := m.collectorMock.Describe(ctx)
	d.Model = m.model
	return d, raw, err
}
func (m *primaryParallelMock) DescribeService(ctx context.Context, s tr064.Service) ([]tr064.Action, []byte, error) {
	if strings.Contains(s.Type, ":WLANConfiguration:") {
		m.entered <- m.model
		select {
		case <-m.release:
			if m.terminal {
				return nil, nil, tr064.ErrAuthRejected
			}
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
	return m.collectorMock.DescribeService(ctx, s)
}
func TestPrimaryCollectorTwoDistinctDevices(t *testing.T) {
	for _, terminal := range []bool{false, true} {
		key := make([]byte, 32)
		raw := []byte(collectorFixture)
		at := time.Now().UTC()
		mesh, err := discovery.ParseMesh(raw, key, at)
		if err != nil {
			t.Fatal(err)
		}
		ext := discovery.NewExtendedReport()
		ext.EnablePeerAudit()
		ext.CaptureMesh(raw, mesh, key, "10.123.0.1", "FRITZ!Box 5690 Pro", at, 0)
		masterID := ""
		for _, c := range mesh.Candidates {
			if c.Address == "10.123.0.1" {
				masterID = c.ID
			}
		}
		entered := make(chan string, 2)
		release := make(chan struct{})
		master := &primaryParallelMock{collectorMock: collectorMock{channel: "36"}, addr: netip.MustParseAddr("10.123.0.1"), model: "FRITZ!Box 5690 Pro", entered: entered, release: release, terminal: terminal}
		bssid := "02:00:00:01:02"
		peer := &primaryParallelMock{collectorMock: collectorMock{channel: "36", bssid: &bssid}, addr: netip.MustParseAddr("10.123.0.2"), model: "FRITZ!Repeater 6000", entered: entered, release: release}
		desc, _, _ := master.Describe(context.Background())
		eng := NewEngine(key, "0.9.1", "unknown")
		eng.Factory = func(context.Context, Target) (Transport, error) { return peer, nil }
		type outcome struct {
			state string
			ops   int
			audit *PeerReadAudit
		}
		done := make(chan outcome, 1)
		ctx, cancel := context.WithTimeout(WithCollectorOptions(context.Background(), CollectorOptions{ParallelLists: true}), time.Second*3)
		go func() {
			s, o, a := eng.collectPeerWidths(ctx, ext, mesh, master, desc, masterID, []Target{{Endpoint: "https://10.123.0.2:49443"}})
			done <- outcome{s, o, a}
		}()
		var seen []string
		for i := 0; i < 2; i++ {
			select {
			case v := <-entered:
				seen = append(seen, v)
			case <-time.After(time.Second):
				close(release)
				cancel()
				<-done
				t.Fatalf("primary overlap missing: %v", seen)
			}
		}
		close(release)
		r := <-done
		cancel()
		if seen[0] == seen[1] || r.audit == nil || r.audit.PrimaryPeakInFlight != 2 || r.ops > collectorMaxOps {
			t.Fatalf("worker gate: %+v", r)
		}
		if terminal && (r.state != "blocked" || r.audit.BlockedReason == "" || r.audit.BlockedStage != "service_description") {
			t.Fatalf("terminal gate: %+v", r)
		}
	}
}

func TestConfiguredCollectorLimits(t *testing.T) {
	for _, tc := range []struct {
		options CollectorOptions
		workers int
		seconds int
	}{
		{CollectorOptions{}, 1, 8},
		{CollectorOptions{ParallelLists: true}, 2, 8},
		{CollectorOptions{PeerWorkers: 5, PeerBudgetSec: 15}, 5, 15},
		{CollectorOptions{PeerWorkers: 1, PeerBudgetSec: 12, ParallelLists: true}, 1, 12},
		{CollectorOptions{PeerWorkers: 6, PeerBudgetSec: 16}, 1, 8},
	} {
		if tc.options.workers() != tc.workers || tc.options.budget() != time.Duration(tc.seconds)*time.Second {
			t.Fatal(tc)
		}
	}
}

func TestContinuousListScheduling(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var slow, fast, next atomic.Int32
	got := make(chan *PeerReadAudit, 1)
	go func() {
		_, a := runBoundedFixture(ctx, 2, 0,
			boundedListReader{450 * time.Millisecond, nil, &slow},
			boundedListReader{20 * time.Millisecond, nil, &fast},
			boundedListReader{20 * time.Millisecond, nil, &next})
		got <- a
	}()
	select {
	case a := <-got:
		t.Fatal("scheduler finished early", a)
	case <-time.After(220 * time.Millisecond):
		if next.Load() != 1 {
			t.Fatal("third job waited for unrelated slow worker")
		}
	}
	a := <-got
	if a.ListActualOps != 6 || a.ListPeakInFlight != 2 {
		t.Fatal("operation or worker accounting changed", a)
	}
}

func TestCollectorOperationsLimit(t *testing.T) {
	for _, ops := range []int{32, 48, 96} {
		b := collectorBudget{state: "complete", maxOps: ops, audit: &PeerReadAudit{}}
		for i := 0; i < ops; i++ {
			if !b.take(context.Background()) {
				t.Fatal("premature exhaustion", i)
			}
		}
		if b.take(context.Background()) {
			t.Fatal("operation limit exceeded", ops)
		}
	}
}
