package app

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/probe"
)

func TestAD01MasterAdapter(t *testing.T) {
	raw := strings.Replace(collectorFixture, `"mesh_role":"slave"`, `"mesh_role":"unknown","is_meshed":false`, 1)
	raw = strings.Replace(raw, `"uid":"ap","type":"WLAN"`, `"uid":"ap","type":"WLAN","opmode":"AP"`, 1)
	raw = strings.Replace(raw, `"uid":"sta","type":"WLAN"`, `"uid":"sta","type":"WLAN","opmode":"STATION"`, 1)
	key := make([]byte, 32)
	mesh, err := discovery.ParseMesh([]byte(raw), key, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	snap, err := discovery.ParseClients([]byte(raw), key, mesh, mesh.Devices[0].ID, time.Now())
	if err != nil || len(snap.Rows) != 1 || !snap.Rows[0].TestReady {
		t.Fatal("fixture not qualified")
	}
	row := snap.Rows[0]
	q := discovery.ClientSelection{ID: row.ID, MasterID: snap.MasterID, APID: row.APID, Band: row.Band, AssociationID: row.AssociationID}
	for _, changed := range []bool{false, true} {
		m := &telemetryMock{services: 1, raw: []byte(raw)}
		e := NewEngine(key, "0.1.0", "unknown")
		e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
		e.Echo = func(context.Context, netip.Addr) (float64, probe.Outcome) {
			t.Fatal("legacy echo used")
			return 0, probe.Unavailable
		}
		echoes := 0
		e.AD01Echo = func(_ context.Context, ip netip.Addr) probe.AD01Result {
			echoes++
			if ip.String() != "10.123.0.2" {
				t.Fatal("unexpected target")
			}
			return probe.AD01Result{Outcome: probe.AD01TechnicalError}
		}
		cfg := telemetryConfig()
		cfg.CollectClients, cfg.ClientTest = true, true
		selection := q
		if changed {
			selection.AssociationID = q.MasterID
		}
		cfg.ClientSelection = &selection
		result := e.Run(context.Background(), cfg, nil)
		if result.AD01 == nil || result.Clients != nil || result.Collector != nil || result.Extended != nil || len(result.Report.Measurements) != 0 {
			t.Fatal("active diagnostics escaped isolated result")
		}
		want := 1
		if changed {
			want = 0
		}
		if echoes != want || result.AD01.EchoCalls != want || result.AD01.State == "complete" || len(m.calls) != 3+2*want {
			t.Fatalf("unexpected active requests: %v %+v", m.calls, result.AD01)
		}
		if changed && result.AD01.Reason != "client_selection_changed_or_unqualified" {
			t.Fatal("changed association reason missing")
		}
		b, err := json.Marshal(result)
		if err != nil || strings.Contains(string(b), "completed_pairs") {
			t.Fatal("AD01 leaked into ordinary report")
		}
	}
}
