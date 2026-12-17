package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

func q71Evidence(width int) tr064.PeerStationEvidence {
	return tr064.PeerStationEvidence{State: "candidate_only", MACMatches: 1, Matching: 1, Active: 1, FrequencyState: "match", RemoteState: "0", WidthFields: []tr064.PeerStationWidthShape{{Field: "bw", State: "candidate_only", Value: width}}}
}

func TestQ71SourceComparisons(t *testing.T) {
	at := time.Now().UTC()
	ext := discovery.NewExtendedReport()
	p := discovery.ExtendedPeer{DeviceID: "a", PeerID: "b", LinkID: "link", Band: "5"}
	ext.PeerResult(p, "verified_read", "associated_peer_not_radio", "80", at, 0)
	r := PeerQualificationReport{AcquiredAt: at, Devices: []PeerQualificationDevice{
		{DeviceID: "a", Sides: []PeerQualificationSide{{PeerID: "b", LinkID: "link", Band: "5", Evidence: q71Evidence(80)}}},
		{DeviceID: "b", Sides: []PeerQualificationSide{{PeerID: "a", LinkID: "link", Band: "5", MLDAlias: true, Evidence: q71Evidence(40)}, {PeerID: "a", LinkID: "link", Band: "2.4", Evidence: q71Evidence(20)}}},
	}}
	r.compareSources(ext)
	a, b := r.Devices[0].Sides[0].Comparison, r.Devices[1].Sides[0].Comparison
	if a.SameSideCompare != "match" || a.ReciprocalCandidateCompare != "different" || a.Qualification != "candidate_conflict" || b.ReferenceWidthMHz != 0 || b.ReciprocalReferenceCompare != "different" || b.Qualification != "candidate_conflict" {
		t.Fatalf("wrong comparison or invented reverse reference: %+v %+v", a, b)
	}
	if x := r.Devices[1].Sides[1].Comparison; x.ReciprocalReferenceCompare != "not_available" || x.ReferenceWidthMHz != 0 {
		t.Fatalf("cross-band reference: %+v", x)
	}
	r.Devices[1].Sides[0].Evidence = q71Evidence(80)
	r.compareSources(ext)
	if x := r.Devices[1].Sides[0].Comparison; x.Qualification != "mld_link_identity_unproven" || x.ReferenceWidthMHz != 0 || x.ReciprocalReferenceCompare != "match" {
		t.Fatalf("MLD candidate promoted: %+v", x)
	}
	r.AcquiredAt = at.Add(time.Second)
	r.compareSources(ext)
	if x := r.Devices[0].Sides[0].Comparison; x.ReferenceState != "invalid_reference" || x.ReferenceWidthMHz != 0 {
		t.Fatalf("stale reference accepted: %+v", x)
	}
}

func TestQ71CandidateWidthConflicts(t *testing.T) {
	e := q71Evidence(80)
	e.WidthFields = append(e.WidthFields, tr064.PeerStationWidthShape{Field: "bandwidth", State: "candidate_only", Value: 40})
	if _, state, width := stationCandidate(e); state != "width_conflict" || width != 0 {
		t.Fatal("conflicting station widths accepted")
	}
	e = q71Evidence(80)
	e.Matching = 2
	if kind, state, width := stationCandidate(e); kind != "ambiguous" || state != "not_qualified" || width != 0 {
		t.Fatal("ambiguous MAC accepted")
	}
	e = q71Evidence(80)
	e.FrequencyState = "mismatch"
	if _, _, width := stationCandidate(e); width != 0 {
		t.Fatal("frequency mismatch accepted")
	}
}

type q71Mock struct {
	q5CollectorMock
}

func (m *q71Mock) ReadPeerStationEvidence(_ context.Context, targets []tr064.PeerStationTarget) ([]tr064.PeerStationEvidence, error) {
	m.calls = append(m.calls, "station")
	out := make([]tr064.PeerStationEvidence, len(targets))
	for i := range out {
		out[i] = q71Evidence(80)
	}
	return out, nil
}

func TestQ71ManualReferenceIsolation(t *testing.T) {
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
	calls := strings.Join(m.calls, ",")
	if !strings.Contains(calls, "station,wlan-description") {
		t.Fatalf("wrong diagnostic ordering: %s", calls)
	}
	if len(q.Devices) < 1 || len(q.Devices[0].Sides) != 1 || q.Devices[0].Sides[0].Comparison.SameSideCompare != "match" {
		t.Fatalf("missing same-run reference: %+v", q)
	}
	raw, err := json.Marshal(q)
	if err != nil || strings.Contains(string(raw), "02:00:00:") || strings.Contains(string(raw), "10.123.0.") || strings.Contains(string(raw), "private-fixture-alias") {
		t.Fatal("private identity leaked")
	}
}
