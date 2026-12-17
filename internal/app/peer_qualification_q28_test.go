package app

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
	"testing"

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
					State                   string `json:"state"`
					StationBinding          string `json:"station_binding"`
					StationWidthMHz         int    `json:"station_width_mhz"`
					ReciprocalReferenceMHz  int    `json:"reciprocal_reference_mhz"`
					Timing                  string `json:"timing"`
					Service4                string `json:"service_4"`
					Local                   struct {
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
