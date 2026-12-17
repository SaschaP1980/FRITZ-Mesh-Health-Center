package app

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

type q28Mock struct {
	q71Mock
	peer  bool
	width int
}

func (m *q28Mock) Address() netip.Addr {
	if m.peer {
		return netip.MustParseAddr("10.123.0.2")
	}
	return m.q71Mock.Address()
}

func (m *q28Mock) Describe(ctx context.Context) (tr064.DeviceDescription, []byte, error) {
	d, raw, err := m.q71Mock.Describe(ctx)
	if m.peer {
		d.Model = "FRITZ!Repeater 6000"
		d.Services = append(d.Services, tr064.Service{Type: "urn:dslforum-org:service:WLANConfiguration:4", ControlURL: "/upnp/control/wlanconfig4"})
	}
	return d, raw, err
}

func (m *q28Mock) ReadPeerStationEvidence(_ context.Context, targets []tr064.PeerStationTarget) ([]tr064.PeerStationEvidence, error) {
	m.calls = append(m.calls, "station")
	out := make([]tr064.PeerStationEvidence, len(targets))
	for i := range out {
		out[i] = q71Evidence(m.width)
		out[i].APState, out[i].RepeaterState, out[i].BSSIDState = "0", "1", "missing"
		if m.peer {
			out[i].APState, out[i].RepeaterState = "1", "0"
		}
	}
	return out, nil
}

func TestQ28RegularUplinkResearchExport(t *testing.T) {
	for _, width := range []int{80, 40} {
		raw := strings.Replace(collectorFixture, `"uid":"ap","type":"WLAN"`, `"uid":"ap","type":"WLAN","opmode":"AP","is_upstream":false`, 1)
		raw = strings.Replace(raw, `"uid":"sta","type":"WLAN"`, `"uid":"sta","type":"WLAN","opmode":"REPEATER","is_upstream":true`, 1)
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
			master.peerCalls != 1 || peer.peerCalls != 0 || master.listCalls != 0 || peer.listCalls != 0 || q.ReferenceOps != 5 || q.ReferenceQueries != 1 {
			t.Fatalf("Q28 must not change Q7 IO or authority: %+v", q)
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
				SourceAuthority       string `json:"source_authority"`
				ManufacturerFreshness string `json:"manufacturer_freshness"`
				Sides                 []struct {
					State                  string `json:"state"`
					StationBinding         string `json:"station_binding"`
					StationWidthMHz        int    `json:"station_width_mhz"`
					ReciprocalReferenceMHz int    `json:"reciprocal_reference_mhz"`
					Timing                 string `json:"timing"`
					Service4               string `json:"service_4"`
					Local                  struct {
						InterfaceID string `json:"interface_id"`
						Mode        string `json:"mode"`
						Upstream    string `json:"upstream"`
						RadioWidth  string `json:"radio_width"`
					} `json:"local"`
				} `json:"sides"`
			} `json:"regular_uplink_research"`
		}
		if err := json.Unmarshal(b, &exported); err != nil {
			t.Fatal(err)
		}
		x := exported.Research
		if x == nil || x.SourceAuthority != "not_qualified" || x.ManufacturerFreshness != "unknown" || len(x.Sides) != 1 {
			t.Fatal("missing independent regular-uplink research projection")
		}
		s := x.Sides[0]
		want := "corroborated_candidate"
		if width != 80 {
			want = "conflicting_candidate"
		}
		if s.State != want || s.StationBinding != "snapshot_only" || s.StationWidthMHz != width || s.ReciprocalReferenceMHz != 80 ||
			s.Timing != "ordered_local_acquisition" || s.Service4 != "advertised_not_tested" || s.Local.Mode != "REPEATER" ||
			s.Local.Upstream != "reported_true" || s.Local.RadioWidth != "40 MHz" || !strings.HasPrefix(s.Local.InterfaceID, "dev-") {
			t.Fatalf("scope, timing, role, candidate/reference or radio context not separated: %+v", s)
		}
	}
}

func TestQ28ResearchFailureBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, want string
	}{
		{"control", "corroborated_candidate"},
		{"missing_station", "station_unavailable"},
		{"conflicting_widths", "conflicting_candidate"},
		{"role_conflict", "role_conflict"},
		{"upstream_conflict", "role_conflict"},
		{"missing_mode", "role_unproven"},
		{"missing_reference", "reference_unavailable"},
		{"stale_reference", "reference_unavailable"},
		{"out_of_order", "timing_unproven"},
		{"missing_reverse", "scope_unproven"},
		{"duplicate_reverse", "scope_unproven"},
		{"partial", "partial_run"},
		{"mld", "excluded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := strings.Replace(collectorFixture, `"uid":"ap","type":"WLAN"`, `"uid":"ap","type":"WLAN","opmode":"AP","is_upstream":false`, 1)
			raw = strings.Replace(raw, `"uid":"sta","type":"WLAN"`, `"uid":"sta","type":"WLAN","opmode":"REPEATER","is_upstream":true`, 1)
			if tc.name == "upstream_conflict" {
				raw = strings.Replace(raw, `"is_upstream":true`, `"is_upstream":false`, 1)
			}
			if tc.name == "missing_mode" {
				raw = strings.Replace(raw, `"opmode":"REPEATER",`, "", 1)
			}
			at := time.Now().UTC()
			key := make([]byte, 32)
			mesh, err := discovery.ParseMesh([]byte(raw), key, at)
			if err != nil {
				t.Fatal(err)
			}
			ext := discovery.NewExtendedReport()
			ext.EnablePeerAudit()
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
			case "missing_station":
				local.Evidence = tr064.PeerStationEvidence{State: "not_tested"}
				r.Devices[peer].StationReadCompletedAt = nil
			case "conflicting_widths":
				local.Evidence.WidthFields = append(local.Evidence.WidthFields, tr064.PeerStationWidthShape{Field: "bandwidth", State: "candidate_only", Value: 40})
			case "role_conflict":
				local.Evidence.APState, local.Evidence.RepeaterState = "0", "1"
			case "missing_reverse":
				r.Devices[master].Sides = nil
			case "duplicate_reverse":
				r.Devices[master].Sides = append(r.Devices[master].Sides, r.Devices[master].Sides[0])
			case "partial":
				r.ReferenceState = "partial"
			case "mld":
				local.MLDAlias = true
			}
			r.compareSources(ext)
			got := r.regularUplinkResearch(ext, mesh, stable, at.Add(4*time.Second))
			if got.SourceAuthority != "not_qualified" || got.ManufacturerFreshness != "unknown" {
				t.Fatal("research promoted a measurement source")
			}
			if tc.want == "excluded" {
				if len(got.Sides) != 0 || got.ExcludedMLD != 1 {
					t.Fatalf("MLD escaped separate scope: %+v", got)
				}
				return
			}
			if len(got.Sides) != 1 || got.Sides[0].State != tc.want {
				t.Fatalf("want %s, got %+v", tc.want, got)
			}
			s := got.Sides[0]
			if s.LocalReferenceMHz != 0 || (tc.name == "missing_reference" || tc.name == "stale_reference") && s.ReciprocalReferenceMHz != 0 {
				t.Fatal("missing or stale reference was copied into a measurement")
			}
			if tc.name == "out_of_order" && (s.Timing != "invalid_order" || s.StationToReferenceMS != nil) {
				t.Fatal("invalid timestamps accepted")
			}
		})
	}
}
