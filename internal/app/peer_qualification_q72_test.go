package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

func TestQ72ReferenceReasonsAndGroups(t *testing.T) {
	at := time.Now().UTC()
	ext := discovery.NewExtendedReport()
	p := discovery.ExtendedPeer{DeviceID: "a", PeerID: "b", LinkID: "link", Band: "5"}
	reverse := discovery.ExtendedPeer{DeviceID: "b", PeerID: "a", LinkID: "link", Band: "5"}
	ext.PeerResult(p, "verified_read", "associated_peer_not_radio", "80", at, 0)
	ext.PeerResult(reverse, "not_tested", "peer_mac_ambiguous", "", at, 0)
	down, up := q71Evidence(80), q71Evidence(80)
	down.APState, down.RepeaterState = "0", "1"
	up.APState, up.RepeaterState = "1", "0"
	r := PeerQualificationReport{AcquiredAt: at, Devices: []PeerQualificationDevice{
		{DeviceID: "a", Sides: []PeerQualificationSide{{PeerID: "b", LinkID: "link", Band: "5", Evidence: down}}},
		{DeviceID: "b", Sides: []PeerQualificationSide{{PeerID: "a", LinkID: "link", Band: "5", Evidence: up, MLDAlias: true}}},
	}}
	r.compareSources(ext)
	a, b := r.Devices[0].Sides[0].Comparison, r.Devices[1].Sides[0].Comparison
	if a.ScopeGroup != "downlink_regular" || a.ReferenceReason != "associated_peer_not_radio" || a.SameSideCompare != "match" {
		t.Fatalf("positive control: %+v", a)
	}
	if b.ScopeGroup != "uplink_mld_context" || b.ReferenceReason != "peer_mac_ambiguous" || b.Qualification != "mld_link_identity_unproven" || b.ReferenceWidthMHz != 0 || b.ReciprocalReferenceCompare != "match" {
		t.Fatalf("MLD exclusion or authority lost: %+v", b)
	}
	ext = discovery.NewExtendedReport()
	ext.PeerResult(reverse, "not_tested", discovery.CompletedServiceScanNoMatch, "", at, 0)
	r.Devices[1].Sides[0].MLDAlias = false
	r.compareSources(ext)
	b = r.Devices[1].Sides[0].Comparison
	if b.ScopeGroup != "uplink_regular" || b.ReferenceReason != discovery.CompletedServiceScanNoMatch || b.ReferenceWidthMHz != 0 || b.Qualification != "candidate_only" {
		t.Fatalf("ordinary uplink exclusion: %+v", b)
	}
	ext = discovery.NewExtendedReport()
	ext.PeerResult(reverse, "not_tested", "private-fixture-reason", "", at, 0)
	r.compareSources(ext)
	if b := r.Devices[1].Sides[0].Comparison; b.ReferenceReason != "reason_unclassified" || b.ReferenceWidthMHz != 0 {
		t.Fatalf("unsafe reason: %+v", b)
	}
	raw, err := json.Marshal(r)
	if err != nil || strings.Contains(string(raw), "private-fixture-reason") {
		t.Fatal("private reason leaked")
	}
}

func TestQ72ExactLocalServiceContext(t *testing.T) {
	a, b := &PeerQualificationServiceScope{}, &PeerQualificationServiceScope{}
	q := &qualificationReferenceAudit{byDevice: map[string][]qualificationServiceSide{
		"a": {
			{scope: discovery.PeerStationScope{Peer: discovery.ExtendedPeer{BSSID: "02:00:00:00:00:01", Channel: "36"}}, observation: a},
			{scope: discovery.PeerStationScope{Peer: discovery.ExtendedPeer{BSSID: "02:00:00:00:00:02", Channel: "1"}}, observation: b},
		},
	}}
	q.mark("a", "scan_incomplete")
	q.observe("a", "02:00:00:00:00:01", "1")
	q.observe("a", "02:00:00:00:00:01", "36")
	q.observe("a", "02:00:00:00:00:03", "1")
	q.observe("other", "02:00:00:00:00:02", "1")
	q.mark("a", "scan_complete")
	if *a != (PeerQualificationServiceScope{State: "scan_complete", InfoReads: 3, BSSIDMatches: 2, ChannelMatches: 1, ExactMatches: 1}) ||
		*b != (PeerQualificationServiceScope{State: "scan_complete", InfoReads: 3, BSSIDMatches: 0, ChannelMatches: 2, ExactMatches: 0}) {
		t.Fatalf("cross-scope service match: %+v %+v", a, b)
	}
	raw, err := json.Marshal(a)
	if err != nil || strings.Contains(string(raw), "02:00:00:") {
		t.Fatal("private BSSID leaked")
	}
}

func TestQ72ManualServiceAuditDoesNotAddReads(t *testing.T) {
	m := &q71Mock{q5CollectorMock: q5CollectorMock{collectorMock: collectorMock{telemetryMock: telemetryMock{services: 1, raw: []byte(collectorFixture)}, channel: "36", extraActions: q4ActionXML("X_AVM-DE_GetWLANDeviceListPath", "", "NewX_AVM-DE_WLANDeviceListPath")}}}
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
	cfg := telemetryConfig()
	cfg.PeerQualification = true
	r := e.Run(context.Background(), cfg, nil)
	q := r.PeerQualification
	if q == nil || r.Collector != nil || r.PeerServiceAudit != nil || m.peerCalls != 1 || m.listCalls != 0 || q.ReferenceQueries != 1 || q.ReferenceOps > collectorMaxOps {
		t.Fatalf("manual diagnostic escaped its scope: %+v", q)
	}
	if len(q.Devices) == 0 || len(q.Devices[0].Sides) != 1 || q.Devices[0].StationReadCompletedAt == nil || q.Devices[0].StationReadCompletedAt.Before(q.AcquiredAt) {
		t.Fatalf("missing acquisition evidence: %+v", q)
	}
	s := q.Devices[0].Sides[0]
	if s.ReferenceServiceScope.State != "scan_complete" || s.ReferenceServiceScope.InfoReads != 1 || s.ReferenceServiceScope.ExactMatches != 1 || s.Comparison.ReferenceReason != "associated_peer_not_radio" || s.Comparison.SameSideCompare != "match" || len(q.ReferenceServices) == 0 || q.ReferenceBudgetStop != "none" {
		t.Fatalf("missing same-run scope evidence: %+v %+v", s, q)
	}
	raw, err := json.Marshal(q)
	if err != nil || strings.Contains(string(raw), "02:00:00:") || strings.Contains(string(raw), "10.123.0.") || strings.Contains(string(raw), "private-fixture-alias") {
		t.Fatal("private identity leaked")
	}
}
