package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

const collectorFixture = `{"schema_version":"8.7","nodes":[{"uid":"m","mesh_role":"master","device_model":"FRITZ!Box 5690 Pro","device_mac_address":"02:00:00:00:00:01","device_friendly_name":"private-fixture-alias","ip_addresses":[{"value":"10.123.0.1/24"}],"metrics":{"wan_counters":{"bytes":{"rx":9007199254740993,"tx":0}},"latency_measurement":{"status_code":"SUCCESS","rt_latency":1234}},"node_interfaces":[{"uid":"ap","type":"WLAN","mac_address":"02:00:00:00:01:01","current_channel":36,"current_channel_info":{"primary_freq":5180000,"channel_width":"80 MHz"},"radio_id":[1],"supported_streams_tx":[["40 MHz",0],["80 MHz",2]],"anpi":255,"node_links":[{"uid":"l","type":"WLAN","state":"CONNECTED","node_1_uid":"m","node_2_uid":"s","node_interface_1_uid":"ap","node_interface_2_uid":"sta","max_data_rate_tx":866000,"cur_data_rate_rx":1000,"rx_rcpi":255}]}]},{"uid":"s","mesh_role":"slave","device_model":"FRITZ!Repeater 6000","device_mac_address":"02:00:00:00:00:02","ip_addresses":[{"value":"10.123.0.2/24"}],"node_interfaces":[{"uid":"sta","type":"WLAN","mac_address":"02:00:00:00:01:02","current_channel":36,"current_channel_info":{"primary_freq":5180000,"channel_width":"40 MHz"}}]}]}`

type collectorMock struct {
	telemetryMock
	duplicate            bool
	channel              string
	bssid                *string
	peerErr              error
	peerCalls            int
	descriptionURL       string
	secondDescriptionURL string
	extraActions          string
}

func (m *collectorMock) Describe(ctx context.Context) (tr064.DeviceDescription, []byte, error) {
	d, raw, err := m.telemetryMock.Describe(ctx)
	d.Services = append(d.Services, tr064.Service{Type: "urn:dslforum-org:service:WLANConfiguration:1", ControlURL: "/upnp/control/wlanconfig1", DescriptionURL: m.descriptionURL})
	if m.duplicate {
		d.Services = append(d.Services, tr064.Service{Type: "urn:dslforum-org:service:WLANConfiguration:2", ControlURL: "/upnp/control/wlanconfig2", DescriptionURL: m.secondDescriptionURL})
	}
	return d, raw, err
}

func (m *collectorMock) DescribeService(ctx context.Context, s tr064.Service) ([]tr064.Action, []byte, error) {
	if strings.Contains(s.Type, ":WLANConfiguration:") {
		m.calls = append(m.calls, "wlan-description")
		a, err := tr064.ParseActions([]byte(`<scpd><actionList><action><name>GetInfo</name></action><action><name>GetSpecificAssociatedDeviceInfo</name><argumentList><argument><name>NewAssociatedDeviceMACAddress</name><direction>in</direction></argument></argumentList></action>` + m.extraActions + `</actionList></scpd>`))
		return a, nil, err
	}
	return m.telemetryMock.DescribeService(ctx, s)
}

func (m *collectorMock) Read(_ context.Context, _ tr064.Service, action string) (map[string]string, []byte, error) {
	m.calls = append(m.calls, action)
	bssid := "02:00:00:00:01:01"
	if m.bssid != nil {
		bssid = *m.bssid
	}
	return map[string]string{"NewBSSID": bssid, "NewChannel": m.channel}, nil, nil
}

func (m *collectorMock) ReadSpecificAssociated(_ context.Context, _ tr064.Service, mac string) (map[string]string, error) {
	m.peerCalls++
	if mac != "02:00:00:00:01:02" {
		return nil, tr064.ErrDenied
	}
	if m.peerErr != nil {
		return nil, m.peerErr
	}
	return map[string]string{"NewAssociatedDeviceAuthState": "1", "NewX_AVM-DE_ChannelWidth": "80", "NewX_AVM-DE_Speed": "123", "NewX_AVM-DE_SignalStrength": "255"}, nil
}

func TestCollectorPassiveP0NoAdditionalRequests(t *testing.T) {
	m := &telemetryMock{services: 1, raw: []byte(collectorFixture)}
	r := telemetryEngine(t, m).Run(context.Background(), telemetryConfig(), nil)
	if strings.Join(m.calls, ",") != "describe,service:urn:dslforum-org:service:Hosts:1,X_AVM-DE_GetMeshListPath" {
		t.Fatalf("passive collector performed extra requests: %v", m.calls)
	}
	if r.Collector == nil || r.Collector.State != "available" || r.Collector.RunID != r.Report.RunID || r.Collector.PeerState != "disabled" || r.Collector.PeerQueries != 0 {
		t.Fatalf("collector unavailable: %+v", r.Collector)
	}
	if r.PeerServiceAudit != nil {
		t.Fatal("passive collector exposed optional audit")
	}
	if !telemetry.ValidCollectorCycle(telemetry.Normalize(r.Report), r.Collector) {
		t.Fatal("actual passive collector output cannot be persisted")
	}
	want := map[string]string{"radio_channel_width": "80 MHz", "max_data_rate_tx": "866000", "supported_streams_at_80_MHz": "2"}
	master := r.Collector.MasterID
	zeroUnknown := false
	for _, row := range r.Collector.Rows {
		if row.DeviceID == master && want[row.Metric] != "" && row.Value == want[row.Metric] {
			delete(want, row.Metric)
		}
		if row.Metric == "supported_streams_at_40_MHz" && row.State == "unknown" && row.Value == "" {
			zeroUnknown = true
		}
		if row.Metric == "peer_channel_width" && row.Value != "" {
			t.Fatal("passive peer width invented")
		}
	}
	if len(want) != 0 || !zeroUnknown {
		t.Fatalf("qualified fields missing or zero promoted: %v", want)
	}
	raw, err := json.Marshal(r.Collector)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"private-fixture-alias", "10.123.0.", "02:00:00:", "secret-123", "peer_speed_raw", "peer_signal_strength_raw", "wan_bytes"} {
		if strings.Contains(string(raw), private) {
			t.Fatal("private or unqualified field in collector")
		}
	}
}

func TestCollectorPeerScopeAndFailureIsolation(t *testing.T) {
	for _, tc := range []struct {
		name      string
		channel   string
		duplicate bool
		err       error
		calls     int
		state     string
	}{
		{"verified", "36", false, nil, 1, "complete"},
		{"wrong channel", "40", false, nil, 0, "no_eligible_read"},
		{"ambiguous service", "36", true, nil, 0, "no_eligible_read"},
		{"terminal auth", "36", false, tr064.ErrAuthRejected, 1, "blocked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &collectorMock{telemetryMock: telemetryMock{services: 1, raw: []byte(collectorFixture)}, duplicate: tc.duplicate, channel: tc.channel, peerErr: tc.err}
			e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
			e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
			cfg := telemetryConfig()
			cfg.CollectPeers = true
			r := e.Run(context.Background(), cfg, nil)
			if r.Report.CompletionStatus != "complete" || r.Collector == nil || r.Collector.PeerState != tc.state || m.peerCalls != tc.calls ||
				r.Collector.PeerQueries != tc.calls || r.Collector.Operations > collectorMaxOps {
				t.Fatalf("wrong scope or primary failure: %+v calls=%d", r.Collector, m.peerCalls)
			}
			if !telemetry.ValidCollectorCycle(telemetry.Normalize(r.Report), r.Collector) {
				t.Fatal("actual peer collector output cannot be persisted")
			}
			a := r.PeerServiceAudit
			wantServices := 1
			if tc.duplicate {
				wantServices = 2
			}
			if a == nil || a.RunID != r.Collector.RunID || a.MasterID != r.Collector.MasterID || a.BudgetStop != "none" || len(a.Services) != wantServices || r.Collector.Operations != 2*wantServices+tc.calls {
				t.Fatalf("audit scope or request-count regression: %+v", a)
			}
			for i, row := range a.Services {
				wantStage := "matched"
				if tc.name == "wrong channel" {
					wantStage = "no_candidate_match"
				}
				if row.DeviceID != a.MasterID || row.ServiceVersion != i+1 || row.ControlInstance != i+1 || row.Stage != wantStage || (wantStage == "matched") != (len(row.MatchedLinks) == 1) {
					t.Fatalf("wrong service audit: %+v", row)
				}
			}
			verified := 0
			for _, row := range r.Collector.Rows {
				if reason := r.PeerDiagnostics[row.ID]; reason != "" && (row.State != "not_tested" || row.Reason != "source_value_unavailable" || reason != "no_verified_eligible_service_match") {
					t.Fatalf("transient diagnostic is not bound to a skipped peer: %+v / %s", row, reason)
				}
				if row.Metric == "peer_channel_width" && row.State == "verified_read" {
					verified++
					if row.Value != "80" || row.Direction != "query_side" || row.DeviceID != r.Collector.MasterID {
						t.Fatal("peer width or query side incorrectly projected")
					}
				}
			}
			if tc.name == "verified" && len(r.PeerDiagnostics) != 1 {
				t.Fatalf("missing precise reason for unqueried opposite side: %v", r.PeerDiagnostics)
			}
			if (tc.name == "verified" && verified != 1) || (tc.name != "verified" && verified != 0) {
				t.Fatal("missing or invented peer width")
			}
		})
	}
}

func TestCollectorBudgetAndInternalScope(t *testing.T) {
	b := &collectorBudget{state: "complete"}
	for i := 0; i < collectorMaxOps; i++ {
		if !b.take(context.Background()) {
			t.Fatal("premature budget exhaustion")
		}
	}
	if b.take(context.Background()) || b.state != "budget_exhausted" {
		t.Fatal("operation budget bypass")
	}
	b = &collectorBudget{state: "complete"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if b.take(ctx) {
		t.Fatal("cancelled optional operation permitted")
	}
	cfg := telemetryConfig()
	cfg.CollectPeers = true
	cfg.MeshOnly = false
	if ValidateConfig(cfg) == nil {
		t.Fatal("peer collector allowed outside mesh telemetry")
	}
	cfg = telemetryConfig()
	cfg.PeerTargets = []Target{{Endpoint: "https://10.123.0.2:49443"}}
	if ValidateConfig(cfg) == nil {
		t.Fatal("peer targets without opt-in")
	}
}

func TestCollectorProjectionCanBeArchived(t *testing.T) {
	m := &telemetryMock{services: 1, raw: []byte(collectorFixture)}
	r := telemetryEngine(t, m).Run(context.Background(), telemetryConfig(), nil)
	s := history.OpenExtended(filepath.Join(t.TempDir(), "history-v2"))
	defer s.Close()
	if err := s.AppendExtended(telemetry.Compare(nil, telemetry.Normalize(r.Report)), r.Collector, nil); err != nil {
		t.Fatal(err)
	}
	if v, err := s.BuildArchive(context.Background()); err != nil || v.AddedRuns != 1 {
		t.Fatalf("actual projection archive failed: %+v %v", v, err)
	}
	v, err := s.Range(context.Background(), history.RangeRequest{Kind: "archive_collector", Window: "90d"})
	if err != nil || len(v.Catalog) == 0 {
		t.Fatal("actual collector rows not archived")
	}
	raw, _ := json.Marshal(v)
	if strings.Contains(string(raw), "private-fixture-alias") || strings.Contains(string(raw), "10.123.0.") {
		t.Fatal("private data in archive catalog")
	}
}

// Q2 diagnoses the existing decision, never authorizes another peer read.
// Decode the wire contract independently so this test runs against Q1 too.
func TestQ2PeerCorrelation(t *testing.T) {
	const primary = "02:00:00:00:01:01"
	const spare = "02:00:00:00:01:09"
	raw := strings.Replace(collectorFixture, `"uid":"ap","type":"WLAN"`, `"uid":"ap","type":"WLAN","opmode":"AP"`, 1)
	raw = strings.Replace(raw, `"uid":"sta","type":"WLAN"`, `"uid":"sta","type":"WLAN","opmode":"REPEATER"`, 1)
	raw = strings.Replace(raw, `"node_interfaces":[{"uid":"ap"`, `"node_interfaces":[{"uid":"spare","type":"WLAN","opmode":"REPEATER","mac_address":"02:00:00:00:01:09","current_channel":36,"current_channel_info":{"primary_freq":5180000}},{"uid":"ap"`, 1)
	for _, tc := range []struct {
		name, bssid, channel, bssidState, channelState                    string
		bssidMatches, channelMatches, observedAP, observedRepeater, reads int
	}{
		{"exact", primary, "36", "valid", "valid", 1, 1, 1, 0, 1},
		{"missing_bssid", "", "36", "missing", "valid", 0, 0, 0, 0, 0},
		{"invalid_bssid", "PRIVATE_BSSID", "36", "invalid", "valid", 0, 0, 0, 0, 0},
		{"foreign_bssid", "02:00:00:00:01:08", "36", "valid", "valid", 0, 0, 0, 0, 0},
		{"nonlink_repeater_interface", spare, "36", "valid", "valid", 0, 0, 0, 1, 0},
		{"missing_channel", primary, "", "valid", "missing", 1, 0, 1, 0, 0},
		{"invalid_channel", primary, "PRIVATE_CHANNEL", "valid", "invalid", 1, 0, 1, 0, 0},
		{"noncanonical_channel", primary, "036", "valid", "invalid", 1, 0, 1, 0, 0},
		{"different_channel", primary, "40", "valid", "valid", 1, 0, 1, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &collectorMock{telemetryMock: telemetryMock{services: 1, raw: []byte(raw)}, channel: tc.channel, bssid: &tc.bssid}
			e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
			e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
			cfg := telemetryConfig()
			cfg.CollectPeers = true
			r := e.Run(context.Background(), cfg, nil)
			if r.PeerServiceAudit == nil || r.Collector == nil || m.peerCalls != tc.reads || r.Collector.Operations != 2+tc.reads || r.Collector.PeerQueries != tc.reads {
				t.Fatal("Q2 altered request count or audit availability")
			}
			data, err := json.Marshal(r.PeerServiceAudit)
			if err != nil {
				t.Fatal(err)
			}
			var wire struct {
				Services []struct {
					Correlation *struct {
						BSSIDState       string `json:"bssid_state"`
						ChannelState     string `json:"channel_state"`
						Eligible         int    `json:"eligible_candidates"`
						BSSIDMatches     int    `json:"candidate_bssid_matches"`
						ChannelMatches   int    `json:"candidate_channel_matches"`
						StableMatches    int    `json:"stable_matches"`
						ObservedAP       int    `json:"observed_ap_matches"`
						ObservedRepeater int    `json:"observed_repeater_matches"`
						Truncated        bool   `json:"truncated"`
					} `json:"correlation"`
				} `json:"services"`
				Prefilters []struct {
					DeviceID string `json:"device_id"`
					Eligible int    `json:"eligible_candidates"`
				} `json:"candidate_prefilters"`
			}
			if err := json.Unmarshal(data, &wire); err != nil {
				t.Fatal(err)
			}
			if len(wire.Services) != 1 || wire.Services[0].Correlation == nil {
				t.Fatal("Q2 correlation absent")
			}
			c := wire.Services[0].Correlation
			if c.BSSIDState != tc.bssidState || c.ChannelState != tc.channelState || c.Eligible != 1 ||
				c.BSSIDMatches != tc.bssidMatches || c.ChannelMatches != tc.channelMatches || c.StableMatches != tc.reads ||
				c.ObservedAP != tc.observedAP || c.ObservedRepeater != tc.observedRepeater || c.Truncated {
				t.Fatalf("wrong categorical evidence: %+v", c)
			}
			found := false
			for _, p := range wire.Prefilters {
				if p.DeviceID == r.Collector.MasterID && p.Eligible == 1 {
					found = true
				}
			}
			if !found {
				t.Fatal("Q2 candidate inventory absent")
			}
			for _, private := range []string{"02:00:00:", "10.123.0.", "PRIVATE_", "private-fixture-alias", "/upnp/"} {
				if strings.Contains(string(data), private) {
					t.Fatal("Q2 private input leaked")
				}
			}
		})
	}
}

func TestQ2PrefilterWithoutEligibleService(t *testing.T) {
	raw := strings.Replace(collectorFixture, `"mac_address":"02:00:00:00:01:02"`, `"mac_address":"02:00:00:00:01:01"`, 1)
	m := &collectorMock{telemetryMock: telemetryMock{services: 1, raw: []byte(raw)}, channel: "36"}
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
	cfg := telemetryConfig()
	cfg.CollectPeers = true
	r := e.Run(context.Background(), cfg, nil)
	a := r.PeerServiceAudit
	if a == nil || r.Collector == nil || r.Collector.Operations != 0 || m.peerCalls != 0 || len(a.Services) != 0 || len(a.CandidatePrefilters) != 2 {
		t.Fatal("prefilter audit missing or extra service IO")
	}
	for _, row := range a.CandidatePrefilters {
		if row.IdentityRejected != 1 || row.EligibleCandidates != 0 || row.MLDAliasCandidates != 0 {
			t.Fatal("wrong endpoint rejection counts")
		}
	}
}

func TestQ3SharedSCPDWithinDeviceScan(t *testing.T) {
	for _, tc := range []struct {
		name, first, second string
		descriptions        int
	}{
		{"same", "/wlan.xml", "/wlan.xml", 1},
		{"different", "/wlan1.xml", "/wlan2.xml", 2},
		{"missing", "", "", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &collectorMock{telemetryMock: telemetryMock{services: 1, raw: []byte(collectorFixture)}, duplicate: true, channel: "36", descriptionURL: tc.first, secondDescriptionURL: tc.second}
			e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
			e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
			cfg := telemetryConfig()
			cfg.CollectPeers = true
			for i := 0; i < 2; i++ {
				m.calls = nil
				r := e.Run(context.Background(), cfg, nil)
				if r.Collector == nil || r.PeerServiceAudit == nil || r.Collector.PeerState != "no_eligible_read" ||
					r.Collector.Operations != tc.descriptions+2 || r.Collector.PeerQueries != 0 || m.peerCalls != 0 ||
					strings.Count(strings.Join(m.calls, ","), "wlan-description") != tc.descriptions ||
					strings.Count(strings.Join(m.calls, ","), "GetInfo") != 2 || len(r.PeerServiceAudit.Services) != 2 {
					t.Fatalf("wrong per-scan SCPD reuse or fresh GetInfo coverage: %v", m.calls)
				}
				for _, row := range r.PeerServiceAudit.Services {
					if row.Stage != "matched" {
						t.Fatal("duplicate service correlation must remain visible")
					}
				}
				if !telemetry.ValidCollectorCycle(telemetry.Normalize(r.Report), r.Collector) {
					t.Fatal("history contract changed")
				}
			}
		})
	}
}

func TestQ3BudgetScopedUnmatched(t *testing.T) {
	for _, tc := range []struct {
		name, bssid string
		ops         int
		complete    bool
	}{
		{"completed_no_match", "02:00:00:00:01:09", collectorMaxOps - 2, true},
		{"incomplete", "02:00:00:00:01:09", collectorMaxOps - 1, false},
		{"matched_but_not_queried", "02:00:00:00:01:01", collectorMaxOps - 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := make([]byte, 32)
			m := &collectorMock{telemetryMock: telemetryMock{services: 1, raw: []byte(collectorFixture)}, channel: "36", bssid: &tc.bssid}
			e := NewEngine(key, "0.1.0", "unknown")
			e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
			r := e.Run(context.Background(), telemetryConfig(), nil)
			s := telemetry.Normalize(r.Report)
			if s.AcquiredAt == nil {
				t.Fatal("missing fixture acquisition")
			}
			mesh, err := discovery.ParseMesh([]byte(collectorFixture), key, *s.AcquiredAt)
			if err != nil {
				t.Fatal(err)
			}
			ext := discovery.NewExtendedReport()
			ext.EnablePeerAudit()
			ext.CaptureMesh([]byte(collectorFixture), mesh, key, "10.123.0.1", "FRITZ!Box 5690 Pro", *s.AcquiredAt, 0)
			stable := map[string]bool{}
			for _, id := range mesh.Identities {
				stable[id.ID] = true
			}
			ctx := context.Background()
			desc, _, err := m.Describe(ctx)
			if err != nil {
				t.Fatal(err)
			}
			b := &collectorBudget{state: "complete", ops: tc.ops, audit: &PeerReadAudit{BudgetStop: "none"}}
			collectDeviceWidths(ctx, ext, m, desc, s.MasterID, stable, b)
			if b.take(ctx) || b.state != "budget_exhausted" || m.peerCalls != 0 {
				t.Fatal("test did not reach budget without peer read")
			}
			ext.Finalize()
			c := telemetry.ProjectCollector(s, ext, mesh.Identities, b.state, b.ops)
			diagnostics := telemetry.PeerDiagnostics(c, ext)
			if !telemetry.ValidCollectorCycle(s, c) {
				t.Fatal("history contract changed")
			}
			n := 0
			for _, row := range c.Rows {
				if row.Metric != "peer_channel_width" {
					continue
				}
				n++
				want, diagnostic := "peer_query_budget_exhausted", ""
				if tc.complete && row.DeviceID == s.MasterID {
					want, diagnostic = "source_value_unavailable", "no_verified_eligible_service_match"
				}
				if row.State != "not_tested" || row.Value != "" || row.Reason != want || diagnostics[row.ID] != diagnostic {
					t.Fatalf("incorrect budget scope: %+v / %s", row, diagnostics[row.ID])
				}
			}
			if n != 2 {
				t.Fatalf("expected two scoped rows, got %d", n)
			}
		})
	}
}

func TestQ4AlternativeInventoryDoesNotRead(t *testing.T) {
	extra := q4ActionXML("GetTotalAssociations", "", "NewTotalAssociations") +
		q4ActionXML("GetGenericAssociatedDeviceInfo", "NewAssociatedDeviceIndex", "NewAssociatedDeviceMACAddress", "NewAssociatedDeviceIPAddress", "NewAssociatedDeviceAuthState", "NewX_AVM-DE_ChannelWidth") +
		q4ActionXML("X_AVM-DE_GetSpecificAssociatedDeviceInfoByIp", "NewAssociatedDeviceIPAddress", "NewAssociatedDeviceMACAddress", "NewAssociatedDeviceAuthState", "NewX_AVM-DE_ChannelWidth") +
		q4ActionXML("X_AVM-DE_GetWLANDeviceListPath", "", "NewX_AVM-DE_WLANDeviceListPath")
	m := &collectorMock{telemetryMock: telemetryMock{services: 1, raw: []byte(collectorFixture)}, channel: "36", extraActions: extra}
	e := NewEngine(make([]byte, 32), "0.1.0", "unknown")
	e.Factory = func(context.Context, Target) (Transport, error) { return m, nil }
	cfg := telemetryConfig()
	cfg.CollectPeers = true
	r := e.Run(context.Background(), cfg, nil)
	if r.Collector == nil || r.PeerServiceAudit == nil || r.Collector.PeerState != "complete" || r.Collector.PeerQueries != 1 ||
		r.Collector.Operations != 3 || m.peerCalls != 1 || len(r.PeerServiceAudit.Services) != 1 {
		t.Fatal("Q4 altered existing qualified reads or operation budget")
	}
	if got := strings.Join(m.calls, ","); got != "describe,service:urn:dslforum-org:service:Hosts:1,X_AVM-DE_GetMeshListPath,wlan-description,GetInfo" {
		t.Fatalf("unexpected IO: %s", got)
	}
	a := r.PeerServiceAudit.Services[0].AlternativeActions
	if a == nil || a.AssociationCount != "contract_candidate" || a.ByIndex != "contract_candidate" || a.ByIP != "contract_candidate" ||
		a.DeviceListPath != "contract_candidate" || a.CallerConnection != "not_advertised" || a.CallerMLOList != "not_advertised" {
		t.Fatalf("wrong alternative inventory: %+v", a)
	}
	n := 0
	for _, row := range r.Collector.Rows {
		if row.Metric == "peer_channel_width" && row.State == "verified_read" && row.Value == "80" {
			n++
		}
	}
	if n != 1 || !telemetry.ValidCollectorCycle(telemetry.Normalize(r.Report), r.Collector) {
		t.Fatal("Q4 changed verified metrics or history contract")
	}
}
