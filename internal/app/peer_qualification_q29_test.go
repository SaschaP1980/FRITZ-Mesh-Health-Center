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

func TestQ29ResearchBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, want string
	}{
		{"control", "corroborated_identity_unproven"},
		{"multiple_aggregates", "topology_multiplicity_unproven"},
		{"duplicate_link_id", "topology_multiplicity_unproven"},
		{"missing_affiliation", "topology_multiplicity_unproven"},
		{"role_conflict", "role_or_binding_conflict"},
		{"wrong_aggregate_role", "role_or_binding_conflict"},
		{"remote_station", "station_unavailable"},
		{"binding_conflict", "role_or_binding_conflict"},
		{"reverse_binding_conflict", "role_or_binding_conflict"},
		{"missing_station", "station_unavailable"},
		{"missing_reverse", "scope_unproven"},
		{"duplicate_reverse", "scope_unproven"},
		{"wrong_band", "scope_unproven"},
		{"missing_reference", "reference_unavailable"},
		{"stale_reference", "reference_unavailable"},
		{"out_of_order", "timing_unproven"},
		{"link_id_difference", "link_id_value_unproven"},
		{"partial", "partial_run"},
		{"ordinary", "excluded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			aggregate := `{"uid":"aggregate","type":"WLAN","mac_address":"02:00:00:00:01:01","opmode":"AP_MLD"},`
			if tc.name == "multiple_aggregates" {
				aggregate += strings.Replace(aggregate, `"aggregate"`, `"aggregate2"`, 1)
			}
			if tc.name == "wrong_aggregate_role" {
				aggregate = strings.Replace(aggregate, "AP_MLD", "REPEATER_MLD", 1)
			}
			if tc.name == "duplicate_link_id" {
				aggregate += `{"uid":"other","type":"WLAN","mac_address":"02:00:00:00:01:99","mld_mac_address":"02:00:00:00:01:01","link_id":3,"opmode":"AP"},`
			}
			if tc.name == "ordinary" {
				aggregate = ""
			}
			raw := strings.Replace(collectorFixture, `"node_interfaces":[{"uid":"ap"`, `"node_interfaces":[`+aggregate+`{"uid":"ap"`, 1)
			properties := `,"mld_mac_address":"02:00:00:00:01:01","link_id":3`
			if tc.name == "missing_affiliation" {
				properties = `,"link_id":3`
			}
			raw = strings.Replace(raw, `"uid":"ap","type":"WLAN"`, `"uid":"ap","type":"WLAN","opmode":"AP"`+properties, 1)
			raw = strings.Replace(raw, `"uid":"sta","type":"WLAN"`, `"uid":"sta","type":"WLAN","opmode":"REPEATER","is_upstream":true`, 1)
			at := time.Now().UTC()
			key := make([]byte, 32)
			mesh, err := discovery.ParseMesh([]byte(raw), key, at)
			if err != nil {
				t.Fatal(err)
			}
			ext := discovery.NewExtendedReport()
			ext.EnablePeerAudit()
			ext.EnableMLDResearch()
			ext.CaptureMesh([]byte(raw), mesh, key, "10.123.0.1", "FRITZ!Box 5690 Pro", at, 0)
			stable := map[string]bool{}
			for _, i := range mesh.Identities {
				stable[i.ID] = true
			}
			r := PeerQualificationReport{AcquiredAt: at, State: "diagnostic_only", ReferenceState: "complete", ReferenceBudgetStop: "none"}
			var master, peer int
			for _, d := range mesh.Devices {
				scopes := ext.PeerStationScopes(d.ID, stable)
				if len(scopes) != 1 {
					t.Fatalf("fixture must have one side: %+v", scopes)
				}
				s := stationQualificationSides(scopes)
				s[0].Evidence = q71Evidence(80)
				s[0].Evidence.BSSIDState = "missing"
				completed := at.Add(time.Second)
				if d.Role == "master" {
					master = len(r.Devices)
					s[0].Evidence.APState, s[0].Evidence.RepeaterState = "0", "1"
					s[0].ReferenceServiceScope = PeerQualificationServiceScope{State: "scan_complete", ExactMatches: 1}
					stamp := at.Add(3 * time.Second)
					if tc.name == "stale_reference" {
						stamp = at.Add(-time.Second)
					}
					if tc.name == "out_of_order" {
						stamp = at
					}
					if tc.name != "missing_reference" {
						ext.PeerResult(scopes[0].Peer, "verified_read", "associated_peer_not_radio", "80", stamp, 0)
					}
				} else {
					peer = len(r.Devices)
					completed = at.Add(2 * time.Second)
					s[0].Evidence.APState, s[0].Evidence.RepeaterState = "1", "0"
				}
				r.Devices = append(r.Devices, PeerQualificationDevice{DeviceID: d.ID, State: "diagnostic_only", Sides: s, StationReadCompletedAt: &completed})
			}
			local := &r.Devices[peer].Sides[0]
			switch tc.name {
			case "role_conflict":
				local.Evidence.APState = "0"
			case "remote_station":
				local.Evidence.RemoteState = "1"
			case "binding_conflict":
				local.Evidence.BSSIDState = "mismatch"
			case "reverse_binding_conflict":
				r.Devices[master].Sides[0].Evidence.BSSIDState = "mismatch"
			case "missing_station":
				local.Evidence = tr064.PeerStationEvidence{State: "not_tested"}
				r.Devices[peer].StationReadCompletedAt = nil
			case "missing_reverse":
				r.Devices[master].Sides = nil
			case "duplicate_reverse":
				r.Devices[master].Sides = append(r.Devices[master].Sides, r.Devices[master].Sides[0])
			case "wrong_band":
				r.Devices[master].Sides[0].Band = "2.4"
			case "link_id_difference":
				local.Evidence.MLDLinkComparison = "different"
			case "partial":
				r.ReferenceState = "partial"
			}
			r.compareSources(ext)
			got := r.mldUplinkResearch(ext, mesh, stable, at.Add(4*time.Second))
			if got.SourceAuthority != "not_qualified" || got.SharedWidthSemantics != "unproven" || got.ManufacturerFreshness != "unknown" {
				t.Fatal("MLD research promoted a source or shared width")
			}
			if tc.want == "excluded" {
				if len(got.Sides) != 0 {
					t.Fatalf("ordinary side in MLD research: %+v", got)
				}
				return
			}
			if len(got.Sides) != 1 || got.Sides[0].State != tc.want {
				t.Fatalf("want %s, got %+v", tc.want, got)
			}
			s := got.Sides[0]
			if s.LocalReferenceMHz != 0 {
				t.Fatal("reverse reference was copied into local measurement")
			}
			if (tc.name == "missing_reverse" || tc.name == "duplicate_reverse" || tc.name == "wrong_band" ||
				tc.name == "missing_reference" || tc.name == "stale_reference") && s.ReciprocalReferenceMHz != 0 {
				t.Fatal("ambiguous, wrong or stale reference was retained")
			}
			if tc.name == "out_of_order" && (s.Timing != "invalid_order" || s.StationToReferenceMS != nil) {
				t.Fatal("invalid timestamps accepted")
			}
		})
	}
}
