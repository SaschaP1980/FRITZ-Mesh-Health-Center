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

func TestClientSnapshotDedicatedRun(t *testing.T) {
	m := &telemetryMock{services: 1, meshDelay: 3 * time.Millisecond, raw: []byte(`{"schema_version":"8.7","nodes":[{"uid":"master","device_model":"FRITZ!Box 5690 Pro","device_mac_address":"02:00:00:00:00:01","mesh_role":"master","ip_addresses":[{"value":"10.123.0.1/24"}]},{"uid":"second","device_model":"FRITZ!Repeater 6000","device_mac_address":"02:00:00:00:00:02","mesh_role":"slave","ip_addresses":[{"value":"10.123.0.2/24"}]}]}`)}
	e := telemetryEngine(t, m)
	cfg := telemetryConfig()
	cfg.CollectClients = true
	r := e.Run(context.Background(), cfg, nil)
	if r.Report.CompletionStatus != "complete" || r.Clients == nil || r.Collector != nil || r.Extended != nil || len(r.Report.Measurements) != 0 {
		t.Fatal("client run not isolated from normal collection")
	}
	assertClientTiming(t, r.Clients, false)
	if r.Clients.Timing.MasterReadDurationUS < m.meshDelay.Microseconds() {
		t.Fatal("CP6 preflight: measured read delay was lost")
	}
	if strings.Join(m.calls, ",") != "describe,service:urn:dslforum-org:service:Hosts:1,X_AVM-DE_GetMeshListPath" {
		t.Fatal("unexpected additional client requests")
	}
	b, err := json.Marshal(r)
	if err != nil || strings.Contains(string(b), "selected_state") || strings.Contains(string(b), "master_read_duration_us") {
		t.Fatal("client snapshot escaped ordinary result")
	}
	cfg.CollectClients, cfg.CollectPeers = true, true
	if ValidateConfig(cfg) == nil {
		t.Fatal("mixed collector modes accepted")
	}
	cfg.CollectPeers = false
	cfg.ClientSelection = &discovery.ClientSelection{ID: "invalid"}
	if ValidateConfig(cfg) == nil {
		t.Fatal("invalid selection accepted")
	}
	cfg.ClientSelection = nil
	cfg.CollectClients = false
	if r := e.Run(context.Background(), cfg, nil); r.Clients != nil || r.Collector == nil {
		t.Fatal("normal collection now includes clients or lost collector")
	}
}

func TestSelectedClientAssociationGate(t *testing.T) {
	raw := strings.Replace(collectorFixture, `"mesh_role":"slave"`, `"mesh_role":"unknown","is_meshed":false`, 1)
	raw = strings.Replace(raw, `"uid":"ap","type":"WLAN"`, `"uid":"ap","type":"WLAN","opmode":"AP"`, 1)
	raw = strings.Replace(raw, `"uid":"sta","type":"WLAN"`, `"uid":"sta","type":"WLAN","opmode":"STATION"`, 1)
	key := make([]byte, 32)
	mesh, err := discovery.ParseMesh([]byte(raw), key, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	snap, err := discovery.ParseClients([]byte(raw), key, mesh, mesh.Devices[0].ID, time.Now())
	if err != nil || len(snap.Rows) != 1 || !snap.Rows[0].QueryReady {
		t.Fatal("fixture not qualified")
	}
	r := snap.Rows[0]
	q := discovery.ClientSelection{ID: r.ID, MasterID: snap.MasterID, APID: r.APID, Band: r.Band, AssociationID: r.AssociationID}
	for _, tc := range []struct {
		name      string
		channel   string
		duplicate bool
		err       error
		changed   bool
		calls     int
		state     string
	}{
		{"verified", "36", false, nil, false, 1, "verified_read"},
		{"wrong channel", "40", false, nil, false, 0, "no_eligible_service"},
		{"ambiguous service", "36", true, nil, false, 0, "ambiguous_service_match"},
		{"terminal auth", "36", false, tr064.ErrAuthRejected, false, 1, "blocked"},
		{"roamed", "36", false, nil, true, 0, "selection_changed_or_unqualified"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &collectorMock{telemetryMock: telemetryMock{services: 1, raw: []byte(raw)}, duplicate: tc.duplicate, channel: tc.channel, peerErr: tc.err}
			e := NewEngine(key, "0.1.0", "unknown")
			e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
			cfg := telemetryConfig()
			cfg.CollectClients = true
			selection := q
			if tc.changed {
				selection.AssociationID = q.MasterID
			}
			cfg.ClientSelection = &selection
			result := e.Run(context.Background(), cfg, nil)
			if result.Clients == nil || result.Clients.SelectedState != tc.state || m.peerCalls != tc.calls || result.Clients.Operations > collectorMaxOps || result.Collector != nil {
				t.Fatalf("selected client scope failed: calls=%d state=%v", m.peerCalls, result.Clients)
			}
			assertClientTiming(t, result.Clients, true)
			b, err := json.Marshal(result.Clients)
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "terminal auth" && (!strings.Contains(string(b), "auth_digest_rejected") || !strings.Contains(string(b), "association_read")) {
				t.Fatal("CP5.2: terminal error loses safe stage and cause")
			}
			if tc.name == "verified" {
				verified := 0
				for _, f := range result.Clients.Rows[0].Fields {
					if f.State == "verified_read" {
						verified++
					}
				}
				if verified != 3 || result.Clients.Operations != 3 {
					t.Fatal("CP5.2: successful master read parity lost")
				}
			}
		})
	}
}

func assertClientTiming(t *testing.T, snap *discovery.ClientSnapshot, selected bool) {
	t.Helper()
	v := snap.Timing
	if v == nil || v.EngineStartedAt.IsZero() || v.MasterReadStartedAt.IsZero() ||
		v.MasterReadDurationUS < 0 || v.MasterAcquiredElapsedUS < v.MasterReadDurationUS ||
		v.ProjectionReadyElapsedUS < v.MasterAcquiredElapsedUS || v.EngineElapsedUS < v.ProjectionReadyElapsedUS {
		t.Fatalf("CP6 preflight: missing or inconsistent acquisition timing: %+v", v)
	}
	if !selected {
		if v.SelectedReadDurationUS != nil || len(snap.ReadSteps) != 0 {
			t.Fatal("CP6 preflight: invented selected read for discovery-only request")
		}
		return
	}
	if v.SelectedReadDurationUS == nil || *v.SelectedReadDurationUS < 0 ||
		*v.SelectedReadDurationUS > v.EngineElapsedUS-v.ProjectionReadyElapsedUS+1 || len(snap.ReadSteps) == 0 {
		t.Fatalf("CP6 preflight: selected timing missing or inconsistent: %+v", v)
	}
	var previous int64
	for _, step := range snap.ReadSteps {
		if step.ElapsedUS < previous || step.ElapsedUS > *v.SelectedReadDurationUS {
			t.Fatalf("CP6 preflight: nonmonotone stage timing: %+v", step)
		}
		previous = step.ElapsedUS
	}
}

func TestCP6TimingCancelledSnapshotNotExposed(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := &telemetryMock{services: 1, cancel: cancel}
	cfg := telemetryConfig()
	cfg.CollectClients = true
	r := telemetryEngine(t, m).Run(ctx, cfg, nil)
	if r.Report.CompletionStatus != "cancelled" || r.Clients != nil {
		t.Fatal("CP6 preflight: cancelled client acquisition exposed timing or snapshot")
	}
}

func TestCP7PassiveScopeNoAdditionalIO(t *testing.T) {
	raw := strings.Replace(collectorFixture, `"mesh_role":"slave"`, `"mesh_role":"unknown","is_meshed":false`, 1)
	raw = strings.Replace(raw, `"uid":"ap","type":"WLAN"`, `"uid":"ap","type":"WLAN","opmode":"AP"`, 1)
	raw = strings.Replace(raw, `"uid":"sta","type":"WLAN"`, `"uid":"sta","type":"WLAN","opmode":"STATION"`, 1)
	key := make([]byte, 32)
	mesh, err := discovery.ParseMesh([]byte(raw), key, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	snap, err := discovery.ParseClients([]byte(raw), key, mesh, mesh.Devices[0].ID, time.Now())
	if err != nil || len(snap.Rows) != 1 || !snap.Rows[0].WatchEligible {
		t.Fatal("fixture not qualified")
	}
	id := discovery.WatchIdentity{MasterID: snap.MasterID, ClientID: snap.Rows[0].ID}
	m := &telemetryMock{services: 1, raw: []byte(raw)}
	cfg := telemetryConfig()
	cfg.ClientWatch = []discovery.WatchIdentity{id}
	r := telemetryEngine(t, m).Run(context.Background(), cfg, nil)
	if r.Report.CompletionStatus != "complete" || r.Collector == nil || r.Clients != nil || r.WatchedClients == nil || len(r.WatchedClients.Rows) != 1 || r.WatchedClients.Rows[0].ClientID != id.ClientID || r.WatchedClients.Rows[0].State != "observed" {
		t.Fatal("passive projection or infrastructure collection failed")
	}
	if strings.Join(m.calls, ",") != "describe,service:urn:dslforum-org:service:Hosts:1,X_AVM-DE_GetMeshListPath" {
		t.Fatalf("CP7 added device requests: %v", m.calls)
	}
	b, err := json.Marshal(r)
	if err != nil || strings.Contains(string(b), id.ClientID) || strings.Contains(string(b), "client_id") {
		t.Fatal("client evidence escaped regular result")
	}
	cfg.CollectClients = true
	if ValidateConfig(cfg) == nil {
		t.Fatal("manual and passive client scopes mixed")
	}
}
