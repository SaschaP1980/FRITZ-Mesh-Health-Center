package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

func TestClientSnapshotDedicatedRun(t *testing.T) {
	m := &telemetryMock{services: 1, raw: []byte(`{"schema_version":"8.7","nodes":[{"uid":"master","device_model":"FRITZ!Box 5690 Pro","device_mac_address":"02:00:00:00:00:01","mesh_role":"master","ip_addresses":[{"value":"10.123.0.1/24"}]},{"uid":"second","device_model":"FRITZ!Repeater 6000","device_mac_address":"02:00:00:00:00:02","mesh_role":"slave","ip_addresses":[{"value":"10.123.0.2/24"}]}]}`)}
	e := telemetryEngine(t, m)
	cfg := telemetryConfig()
	cfg.CollectClients = true
	r := e.Run(context.Background(), cfg, nil)
	if r.Report.CompletionStatus != "complete" || r.Clients == nil || r.Collector != nil || r.Extended != nil || len(r.Report.Measurements) != 0 {
		t.Fatal("client run not isolated from normal collection")
	}
	if strings.Join(m.calls, ",") != "describe,service:urn:dslforum-org:service:Hosts:1,X_AVM-DE_GetMeshListPath" {
		t.Fatal("unexpected additional client requests")
	}
	b, err := json.Marshal(r)
	if err != nil || strings.Contains(string(b), "selected_state") {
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
