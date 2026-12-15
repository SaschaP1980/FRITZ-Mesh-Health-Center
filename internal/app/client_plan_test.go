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

func TestClientAPPlanRoutesFailClosed(t *testing.T) {
	m, a, other := "dev-"+strings.Repeat("a", 24), "dev-"+strings.Repeat("b", 24), "dev-"+strings.Repeat("c", 24)
	row := discovery.ClientRow{APID: a, APModel: "FRITZ!Repeater 6000", Medium: "WLAN", QueryReady: true}
	snap := &discovery.ClientSnapshot{MasterID: m}
	mesh := discovery.Mesh{Identities: []discovery.DeviceIdentity{{ID: m}, {ID: a}, {ID: other}},
		Candidates: []discovery.Candidate{{ID: a, Model: row.APModel, Address: "10.123.0.2"}}}
	base := ClientAPTarget{Target: Target{Endpoint: "https://10.123.0.2:49443", Fingerprint: strings.Repeat("a", 64)}, Gate: "eligible"}
	for _, tc := range []struct {
		name string
		edit func(*ClientAPPlan)
		want string
	}{
		{"fresh pinned", func(*ClientAPPlan) {}, "eligible_fresh_pinned"},
		{"bound hostname", func(p *ClientAPPlan) { p.Targets[0].Endpoint = "https://fixture.local:49443"; p.Targets[0].BoundID = a }, "eligible_bound"},
		{"unbound hostname", func(p *ClientAPPlan) { p.Targets[0].Endpoint = "https://fixture.local:49443" }, "ap_binding_missing"},
		{"unbound without pin", func(p *ClientAPPlan) { p.Targets[0].Fingerprint = "" }, "ap_unbound_requires_pin"},
		{"wrong master", func(p *ClientAPPlan) { p.MasterID = other }, "ap_binding_master_mismatch"},
		{"different device binding", func(p *ClientAPPlan) { p.Targets[0].BoundID = other }, "ap_binding_conflict"},
		{"invalid identity", func(p *ClientAPPlan) { p.Conflicts[a] = true }, "ap_binding_conflict"},
		{"changed model", func(p *ClientAPPlan) { p.Models[a] = "FRITZ!Box 7590" }, "ap_binding_conflict"},
		{"changed address", func(p *ClientAPPlan) { p.Targets[0].BoundID = a; p.Targets[0].Endpoint = "https://10.123.0.9:49443" }, "ap_address_changed"},
		{"ambiguous endpoints", func(p *ClientAPPlan) {
			p.Targets = append(p.Targets, p.Targets[0])
			p.Targets[1].Endpoint = "https://10.123.0.2:443"
		}, "ap_target_ambiguous"},
		{"pending trust", func(p *ClientAPPlan) { p.Targets[0].Gate = "ap_trust_pending" }, "ap_trust_pending"},
		{"missing credentials", func(p *ClientAPPlan) { p.Targets[0].Gate = "ap_credentials_missing" }, "ap_credentials_missing"},
		{"missing automatic pin", func(p *ClientAPPlan) { p.Targets[0].Gate = "ap_pin_missing" }, "ap_pin_missing"},
		{"insecure endpoint", func(p *ClientAPPlan) { p.Targets[0].Gate = "ap_https_required" }, "ap_https_required"},
		{"blocked identity store", func(p *ClientAPPlan) { p.State = "identity_store_blocked" }, "ap_identity_store_blocked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &ClientAPPlan{State: "no_cache", Targets: []ClientAPTarget{base}, Models: map[string]string{}, Conflicts: map[string]bool{}}
			tc.edit(p)
			target, state := resolveClientAP(snap, &row, mesh, p)
			if state != tc.want || (target != nil) != clientRouteEligible(tc.want) {
				t.Fatalf("unexpected route %s", state)
			}
		})
	}
	mesh.Candidates = append(mesh.Candidates, discovery.Candidate{ID: other, Model: row.APModel, Address: "10.123.0.2"})
	if target, state := resolveClientAP(snap, &row, mesh, &ClientAPPlan{Targets: []ClientAPTarget{base}}); target != nil || state != "ap_address_unqualified" {
		t.Fatal("duplicate mesh address accepted")
	}
}

type cp51RepeaterMock struct {
	collectorMock
}

func (m *cp51RepeaterMock) Address() netip.Addr { return netip.MustParseAddr("10.123.0.2") }

func (m *cp51RepeaterMock) Describe(ctx context.Context) (tr064.DeviceDescription, []byte, error) {
	d, raw, err := m.collectorMock.Describe(ctx)
	d.Model = "FRITZ!Repeater 6000"
	return d, raw, err
}

func TestClientRepeaterReadWithoutDashboardBinding(t *testing.T) {
	raw := strings.Replace(collectorFixture, `"mesh_role":"slave"`, `"mesh_role":"unknown","is_meshed":false`, 1)
	raw = strings.Replace(raw, `"uid":"m","mesh_role":"master","device_model":"FRITZ!Box 5690 Pro"`, `"uid":"m","mesh_role":"slave","device_model":"FRITZ!Repeater 6000"`, 1)
	raw = strings.Replace(raw, "10.123.0.2/24", "10.123.0.3/24", 1)
	raw = strings.Replace(raw, "10.123.0.1/24", "10.123.0.2/24", 1)
	raw = strings.Replace(raw, `"nodes":[`, `"nodes":[{"uid":"master","mesh_role":"master","device_model":"FRITZ!Box 5690 Pro","device_mac_address":"02:00:00:00:00:03","ip_addresses":[{"value":"10.123.0.1/24"}]},`, 1)
	raw = strings.Replace(raw, `"uid":"ap","type":"WLAN"`, `"uid":"ap","type":"WLAN","opmode":"AP"`, 1)
	raw = strings.Replace(raw, `"uid":"sta","type":"WLAN"`, `"uid":"sta","type":"WLAN","opmode":"STATION"`, 1)
	raw = strings.Replace(raw, `"cur_data_rate_rx":1000`, `"cur_data_rate_rx":0`, 1)
	key := make([]byte, 32)
	mesh, err := discovery.ParseMesh([]byte(raw), key, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	masterID := discovery.Pseudonym(key, "mac", "02:00:00:00:00:03")
	snap, err := discovery.ParseClients([]byte(raw), key, mesh, masterID, time.Now())
	if err != nil || len(snap.Rows) != 1 || !snap.Rows[0].QueryReady {
		t.Fatal("repeater fixture not qualified")
	}
	row := snap.Rows[0]
	zeroUnqualified := false
	for _, f := range row.Fields {
		if f.Field == "cur_data_rate_rx" && f.Direction == "client_to_ap" && f.Value == "0" && f.State == "reported_unqualified" && f.Limit == "repeater_uplink_zero_semantics_unqualified" {
			zeroUnqualified = true
		}
	}
	if !zeroUnqualified {
		t.Fatal("CP5.2: unqualified repeater zero not distinguished from capacity")
	}
	q := discovery.ClientSelection{ID: row.ID, MasterID: snap.MasterID, APID: row.APID, Band: row.Band, AssociationID: row.AssociationID}
	for _, tc := range []struct {
		name        string
		selection   bool
		gate        string
		want        string
		connects    int
		peers       int
		describeErr error
	}{
		{"list only", false, "eligible", "not_requested", 1, 0, nil},
		{"selected repeater", true, "eligible", "verified_read", 2, 1, nil},
		{"blocked trust", true, "ap_trust_pending", "ap_trust_pending", 1, 0, nil},
		{"description pin mismatch", true, "eligible", "blocked", 2, 0, tr064.ErrPinMismatch},
		{"description forbidden", true, "eligible", "blocked", 2, 0, tr064.ErrHTTPForbidden},
		{"description timeout", true, "eligible", "ap_read_failed", 2, 0, tr064.ErrTimeout},
	} {
		t.Run(tc.name, func(t *testing.T) {
			master := &telemetryMock{services: 1, raw: []byte(raw)}
			ap := &cp51RepeaterMock{collectorMock: collectorMock{telemetryMock: telemetryMock{describeErr: tc.describeErr}, channel: "36"}}
			e := NewEngine(key, "0.1.0", "unknown")
			var endpoints []string
			e.Factory = func(_ context.Context, target Target) (Transport, error) {
				endpoints = append(endpoints, target.Endpoint)
				switch target.Endpoint {
				case "https://10.123.0.1:49443":
					return master, nil
				case "https://10.123.0.2:49443":
					return ap, nil
				default:
					t.Fatal("unexpected supplemental target")
					return nil, nil
				}
			}
			cfg := telemetryConfig()
			cfg.CollectClients = true
			tgt := ClientAPTarget{Target: Target{Endpoint: "https://10.123.0.2:49443"}, Gate: tc.gate}
			if tc.gate == "eligible" {
				tgt.Fingerprint = strings.Repeat("b", 64)
			}
			cfg.ClientPlan = &ClientAPPlan{State: "no_cache", Targets: []ClientAPTarget{tgt, {Target: Target{Endpoint: "https://10.123.0.99:49443", Fingerprint: strings.Repeat("c", 64)}, Gate: "eligible"}}}
			if tc.selection {
				cfg.ClientSelection = &q
			}
			r := e.Run(context.Background(), cfg, nil)
			if r.Clients == nil || r.Clients.SelectedState != tc.want || len(endpoints) != tc.connects || ap.peerCalls != tc.peers || r.Collector != nil {
				t.Fatalf("client read scope not respected: state=%v connections=%d peer=%d", r.Clients, len(endpoints), ap.peerCalls)
			}
			if tc.describeErr != nil {
				steps := r.Clients.ReadSteps
				if r.Clients.Operations != 2 || len(steps) == 0 || steps[len(steps)-1].Stage != "ap_describe" || steps[len(steps)-1].Code != tr064.Code(tc.describeErr) {
					t.Fatal("CP5.2: repeater failure stage/cause not preserved")
				}
			}
			if !tc.selection && len(r.Clients.ReadSteps) != 0 {
				t.Fatal("CP5.2: passive preview fabricated read steps")
			}
			if tc.selection && (r.Clients.SelectedScope == nil || *r.Clients.SelectedScope != q) {
				t.Fatal("requested selection missing")
			}
			if !tc.selection && (r.Clients.SelectedScope != nil || r.Clients.Rows[0].Readiness != "eligible_fresh_pinned" || r.Clients.Operations != 0) {
				t.Fatal("preview not passive or incorrect readiness")
			}
			b, err := json.Marshal(r.Clients)
			if err != nil || strings.Contains(string(b), "10.123.") || strings.Contains(string(b), "02:00:") || strings.Contains(string(b), strings.Repeat("b", 64)) {
				t.Fatal("private route leaked")
			}
		})
	}
}
