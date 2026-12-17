package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestQ29MLDResearchExport(t *testing.T) {
	raw := strings.Replace(collectorFixture, `"node_interfaces":[{"uid":"ap"`, `"node_interfaces":[{"uid":"aggregate","type":"WLAN","mac_address":"02:00:00:00:01:01","opmode":"AP_MLD"},{"uid":"ap"`, 1)
	raw = strings.Replace(raw, `"uid":"ap","type":"WLAN"`, `"uid":"ap","type":"WLAN","opmode":"AP","mld_mac_address":"02:00:00:00:01:01","link_id":3`, 1)
	raw = strings.Replace(raw, `"uid":"sta","type":"WLAN"`, `"uid":"sta","type":"WLAN","opmode":"REPEATER","is_upstream":true`, 1)
	for _, width := range []int{80, 40} {
		master := &q28Mock{q71Mock: q71Mock{q5CollectorMock: q5CollectorMock{collectorMock: collectorMock{telemetryMock: telemetryMock{services: 1, raw: []byte(raw)}, channel: "36"}}}, width: 80}
		otherBSSID := "02:00:00:00:02:ff"
		peer := &q28Mock{q71Mock: q71Mock{q5CollectorMock: q5CollectorMock{collectorMock: collectorMock{telemetryMock: telemetryMock{services: 1}, channel: "36", bssid: &otherBSSID}}}, peer: true, width: width}
		e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
		cfg := telemetryConfig()
		cfg.PeerQualification = true
		cfg.PeerTargets = []Target{{Endpoint: "https://10.123.0.2:49443", Fingerprint: strings.Repeat("b", 64)}}
		e.Factory = func(_ context.Context, target Target) (Transport, error) {
			if target.Endpoint == cfg.Targets[0].Endpoint {
				return master, nil
			}
			if target.Endpoint != cfg.PeerTargets[0].Endpoint {
				t.Fatal("unexpected target")
			}
			return peer, nil
		}
		r := e.Run(context.Background(), cfg, nil)
		q := r.PeerQualification
		if q == nil || q.ReferenceState != "complete" || r.Collector != nil || r.PeerServiceAudit != nil ||
			master.peerCalls != 1 || peer.peerCalls != 0 || master.listCalls != 0 || peer.listCalls != 0 || q.ReferenceQueries != 1 {
			t.Fatalf("Q29 changed IO or authority: %+v", q)
		}
		b, err := json.Marshal(q)
		if err != nil {
			t.Fatal(err)
		}
		for _, private := range []string{"02:00:00:", "10.123.0.", "private-fixture-alias", "mock-private-uid", "secret-123"} {
			if strings.Contains(string(b), private) {
				t.Fatal("private evidence leaked")
			}
		}
		var exported struct {
			Research *struct {
				SourceAuthority string `json:"source_authority"`
				SharedWidth     string `json:"shared_width_semantics"`
				Sides           []struct {
					State                  string `json:"state"`
					StationWidthMHz        int    `json:"station_width_mhz"`
					LocalReferenceMHz      int    `json:"local_reference_mhz"`
					ReciprocalReferenceMHz int    `json:"reciprocal_reference_mhz"`
					Topology               struct {
						State string `json:"state"`
						Peer  struct {
							MACOccurrences  int    `json:"mac_occurrences"`
							AggregateCount  int    `json:"aggregate_count"`
							Affiliation     string `json:"affiliation"`
							LinkIDState     string `json:"link_id_state"`
							LinkOccurrences int    `json:"link_id_occurrences"`
						} `json:"peer"`
					} `json:"topology"`
				} `json:"sides"`
			} `json:"mld_uplink_research"`
		}
		if err := json.Unmarshal(b, &exported); err != nil {
			t.Fatal(err)
		}
		x := exported.Research
		if x == nil || x.SourceAuthority != "not_qualified" || x.SharedWidth != "unproven" || len(x.Sides) != 1 {
			t.Fatal("missing bounded MLD research projection")
		}
		s := x.Sides[0]
		want := "corroborated_identity_unproven"
		if width != 80 {
			want = "width_conflict"
		}
		p := s.Topology.Peer
		if s.State != want || s.StationWidthMHz != width || s.LocalReferenceMHz != 0 || s.ReciprocalReferenceMHz != 80 ||
			s.Topology.State != "snapshot_only" || p.MACOccurrences != 2 || p.AggregateCount != 1 || p.Affiliation != "match" || p.LinkIDState != "reported" || p.LinkOccurrences != 1 {
			t.Fatalf("MLD scope or separate width evidence lost: %+v", s)
		}
	}
}
