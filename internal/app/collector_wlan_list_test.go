package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

const q5FixtureList = `<List><TotalAssociations>1</TotalAssociations><Item><AssociatedDeviceMACAddress>02:00:00:00:01:02</AssociatedDeviceMACAddress><AssociatedDeviceChannel>36</AssociatedDeviceChannel><AssociatedDeviceAuthState>1</AssociatedDeviceAuthState><AssociatedDeviceGuest>0</AssociatedDeviceGuest><X_AVM-DE_ChannelWidth>80</X_AVM-DE_ChannelWidth><AssociatedDeviceIPAddress>PRIVATE_Q5</AssociatedDeviceIPAddress></Item></List>`

type q5CollectorMock struct {
	collectorMock
	listCalls int
	listErr   error
	listOps   int
}

func (m *q5CollectorMock) ReadWLANDeviceList(_ context.Context, s tr064.Service) ([]byte, int, error) {
	m.listCalls++
	m.calls = append(m.calls, "wlan-list")
	if !tr064.WLANDeviceListAllowed(s) {
		return nil, 0, tr064.ErrDenied
	}
	return []byte(q5FixtureList), m.listOps, m.listErr
}

func TestQ5CollectorListAfterPrimary(t *testing.T) {
	m := &q5CollectorMock{collectorMock: collectorMock{telemetryMock: telemetryMock{services: 1, raw: []byte(collectorFixture)}, channel: "36", extraActions: q4ActionXML("X_AVM-DE_GetWLANDeviceListPath", "", "NewX_AVM-DE_WLANDeviceListPath")}, listOps: 2}
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
	cfg := telemetryConfig()
	r := e.Run(context.Background(), cfg, nil)
	if m.listCalls != 0 || r.PeerServiceAudit != nil {
		t.Fatal("Q5 opt-out performed IO")
	}
	cfg.CollectPeers = true
	m.calls = nil
	r = e.Run(context.Background(), cfg, nil)
	if r.Collector == nil || r.PeerServiceAudit == nil || r.Collector.Operations != 5 || r.Collector.PeerQueries != 1 ||
		r.Collector.PeerState != "complete" || m.peerCalls != 1 || m.listCalls != 1 || len(r.PeerServiceAudit.WLANListProbes) != 1 {
		t.Fatal("Q5 affected primary read or budget")
	}
	if !strings.HasSuffix(strings.Join(m.calls, ","), "GetInfo,wlan-list") {
		t.Fatalf("wrong query ordering: %v", m.calls)
	}
	p := r.PeerServiceAudit.WLANListProbes[0]
	if p.State != "complete" || p.Operations != 2 || p.RowCount != 1 || len(p.Sides) != 1 || p.Sides[0].PrimaryCompare != "match" {
		t.Fatalf("wrong list evidence: %+v", p)
	}
	data, _ := json.Marshal(r.PeerServiceAudit)
	if strings.Contains(string(data), "PRIVATE_Q5") || strings.Contains(string(data), "02:00:00:") ||
		!telemetry.ValidCollectorCycle(telemetry.Normalize(r.Report), r.Collector) {
		t.Fatal("Q5 leaked raw list or broke history")
	}
}

func TestQ5CollectorListBudgetAndTerminalStop(t *testing.T) {
	for _, tc := range []struct {
		name, state, want string
		ops               int
		duration          time.Duration
		err               error
	}{
		{"operation_reserve", "complete", "skipped_budget", collectorMaxOps - 1, 2 * time.Second, nil},
		{"time_reserve", "complete", "skipped_budget", 0, 100 * time.Millisecond, nil},
		{"primary_failure", "partial", "skipped_primary", 0, 2 * time.Second, nil},
		{"terminal", "complete", "terminal_error", 0, 2 * time.Second, tr064.ErrDenied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tr064.Service{Type: auditWLANPrefix + "1", ControlURL: "/upnp/control/wlanconfig1", Actions: q4ParseActions(t, q4ActionXML("X_AVM-DE_GetWLANDeviceListPath", "", "NewX_AVM-DE_WLANDeviceListPath"))}
			m := &q5CollectorMock{listOps: 1, listErr: tc.err}
			id, id2 := "dev-"+strings.Repeat("a", 24), "dev-"+strings.Repeat("b", 24)
			a := &PeerReadAudit{}
			b := &collectorBudget{state: tc.state, ops: tc.ops, audit: a}
			b.lists = []wlanListTarget{{reader: m, service: s, row: a.addService(id, s), id: id}, {reader: m, service: s, row: a.addService(id2, s), id: id2}}
			ctx, cancel := context.WithTimeout(context.Background(), tc.duration)
			defer cancel()
			b.probeWLANLists(ctx, discovery.NewExtendedReport(), nil)
			if len(a.WLANListProbes) != 2 || a.WLANListProbes[0].State != tc.want {
				t.Fatalf("wrong Q5 status: %+v", a.WLANListProbes)
			}
			if tc.err != nil {
				if m.listCalls != 1 || b.ops != tc.ops+1 || b.state != "blocked" || a.WLANListProbes[1].State != "skipped_after_terminal" {
					t.Fatal("terminal error did not stop subsequent reads")
				}
			} else if m.listCalls != 0 || b.ops != tc.ops || b.state != tc.state {
				t.Fatal("skip consumed budget or changed primary state")
			}
		})
	}
}

func TestQ5ScopeReconciliation(t *testing.T) {
	a := &PeerReadAudit{WLANListProbes: []WLANListProbe{{DeviceID: "device", State: "complete", Operations: 2, RowCount: 1, Sides: []discovery.PeerWLANListSide{{PeerID: "peer", LinkID: "link", Band: "5 GHz", State: "channel_candidate", CandidateWidth: "80"}}}}}
	bindWLANListAudit(a, &telemetry.CollectorCycle{}, nil)
	if p := a.WLANListProbes[0]; p.State != "scope_unavailable" || p.RowCount != 0 || len(p.Sides) != 0 || p.Operations != 2 {
		t.Fatal("unprojectable scope survived")
	}
}
