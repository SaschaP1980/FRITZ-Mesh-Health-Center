package telemetry

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

func testID(c string) string { return "dev-" + strings.Repeat(c, 24) }

func fixture() model.Report {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	m, a := testID("a"), testID("b")
	mi := &model.InterfaceContext{ID: testID("c"), RadioIDs: []string{testID("e"), testID("d")}, Mode: "AP", Band: "5 GHz", ChannelContext: "valid"}
	guest := &model.InterfaceContext{ID: testID("f"), RadioIDs: []string{testID("d"), testID("e")}, Mode: "AP_GUEST", Band: "5 GHz", ChannelContext: "valid"}
	ai := &model.InterfaceContext{ID: testID("1"), RadioIDs: []string{testID("2")}, Mode: "REPEATER", Band: "5 GHz", ChannelContext: "valid"}
	other := &model.InterfaceContext{ID: testID("3"), RadioIDs: mi.RadioIDs, Mode: "AP", Band: "2.4 GHz", ChannelContext: "valid"}
	local := func(i *model.InterfaceContext, value float64) model.Capability {
		return model.Capability{Service: "MeshTopology", Action: "snapshot", Source: "manufacturer_mesh_schema", Instance: i.ID, Field: "channel_utilization", Unit: "percent", Direction: "local", Status: model.VerifiedRead, Value: &value, ObservedAt: now, Interface: i}
	}
	link := func(i *model.InterfaceContext, peer, instance, field, direction, unit string, value *float64) model.Capability {
		status := model.Unknown
		if value != nil {
			status = model.VerifiedRead
		}
		return model.Capability{Service: "MeshTopology", Action: "snapshot", Source: "manufacturer_mesh_schema", Instance: instance, Field: field, Unit: unit, Direction: direction, Status: status, Value: value, ObservedAt: now, PeerID: peer, LinkMedium: "WLAN", Interface: i, Limits: "not_goodput"}
	}
	rate, reverse, rcpi := 648500.0, 432400.0, -72.0
	x, y := testID("4"), testID("5")
	return model.Report{RunID: strings.Repeat("a", 32), SourceCommit: strings.Repeat("b", 40), RunKind: "mesh_telemetry", CompletionStatus: "complete", StartedAt: now.Add(-time.Second), EndedAt: now.Add(time.Second),
		MeshSchema: "9.5", MeshSchemaCompatibility: "observed_subset", TargetScope: model.TargetScope{MeshSnapshotAvailable: true, MeshMembers: 2, DirectlyVerifiedMeshMembers: 1},
		TargetAttempts: []model.TargetAttempt{{DeviceID: m, CandidateID: m, IdentityEvidence: "direct_model_and_address"}},
		Devices: []model.Device{
			{ID: m, Role: "master", Reachability: model.VerifiedRead, ParentEvidence: "mesh_master", Capabilities: []model.Capability{
				local(mi, 0), local(guest, 0), local(other, 7),
				link(mi, a, x, "current_link_rate_tx", "tx", "kbit/s", &rate),
				link(mi, a, x, "current_link_rate_rx", "rx", "kbit/s", &reverse),
				link(mi, a, x, "rcpi", "rx", "dBm", &rcpi),
				link(mi, a, y, "current_link_rate_tx", "tx", "kbit/s", &rate),
			}},
			{ID: a, Role: "slave", ParentID: m, Uplink: "WLAN", ParentEvidence: "inferred_unique_shortest_path", Reachability: model.Unknown, Capabilities: []model.Capability{
				local(ai, 3),
				link(ai, m, x, "current_link_rate_rx", "rx", "kbit/s", &rate),
				link(ai, m, x, "current_link_rate_tx", "tx", "kbit/s", &reverse),
				link(ai, m, x, "rcpi", "rx", "dBm", &rcpi),
				link(ai, m, x, "rsni", "rx", "dB", nil),
				link(ai, m, y, "current_link_rate_rx", "rx", "kbit/s", &rate),
			}},
		}}
}

func later(r model.Report) model.Report {
	r.RunID = strings.Repeat("c", 32)
	r.StartedAt = r.StartedAt.Add(time.Minute)
	r.EndedAt = r.EndedAt.Add(time.Minute)
	for i := range r.Devices {
		for j := range r.Devices[i].Capabilities {
			r.Devices[i].Capabilities[j].ObservedAt = r.Devices[i].Capabilities[j].ObservedAt.Add(time.Minute)
		}
	}
	return r
}

func TestNormalizeGroupsAndZero(t *testing.T) {
	s := Normalize(fixture())
	if s.Status != "available" || s.AcquiredAt == nil || s.DeviceSampleAt != nil || s.Freshness != "unknown" || len(s.Devices) != 2 || len(s.Interfaces) != 4 || len(s.Links) != 2 || len(s.Series) != 9 {
		t.Fatalf("unexpected normalized snapshot: %+v", s)
	}
	rates, rcpi, zero, unknown := 0, 0, 0, 0
	for _, g := range s.Series {
		switch g.Metric {
		case "link_rate":
			rates++
			if len(g.Observations) != 2 || g.Quality != "consistent_shared_evidence" || g.FromDeviceID == g.ToDeviceID {
				t.Fatalf("mirror evidence not grouped: %+v", g)
			}
		case "rcpi":
			rcpi++
			if len(g.Observations) != 1 {
				t.Fatal("receiver perspectives merged")
			}
		case "channel_utilization":
			if g.Value != nil && *g.Value == 0 {
				zero++
				if len(g.Observations) != 2 || g.Scope != "radio_association" {
					t.Fatal("shared radio evidence not grouped")
				}
			}
		case "rsni":
			if g.Status == model.Unknown && g.Value == nil {
				unknown++
			}
		}
	}
	if rates != 3 || rcpi != 2 || zero != 1 || unknown != 1 {
		t.Fatalf("wrong groups: %d %d %d %d", rates, rcpi, zero, unknown)
	}
}

func TestNormalizeOrderAndMetricChange(t *testing.T) {
	a := Normalize(fixture())
	r := fixture()
	slices.Reverse(r.Devices)
	for i := range r.Devices {
		slices.Reverse(r.Devices[i].Capabilities)
	}
	b := Normalize(r)
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	if string(x) != string(y) {
		t.Fatal("normalization depends on order")
	}
	r = later(fixture())
	newRate := 864700.0
	for i := range r.Devices {
		for j := range r.Devices[i].Capabilities {
			c := &r.Devices[i].Capabilities[j]
			if c.Instance == testID("4") && ((i == 0 && c.Field == "current_link_rate_tx") || (i == 1 && c.Field == "current_link_rate_rx")) {
				c.Value = &newRate
			}
		}
	}
	b = Normalize(r)
	if b.TopologyID != a.TopologyID || len(b.Series) != len(a.Series) {
		t.Fatal("metric change altered topology")
	}
	for i := range a.Series {
		if a.Series[i].ID != b.Series[i].ID {
			t.Fatal("series identity changed")
		}
	}
	if got := Compare(&a, b); got.ComparisonStatus != "compared" || len(got.Events) != 0 {
		t.Fatal("metric-only change emitted topology event")
	}
}

func TestNormalizeConflictsAndMissing(t *testing.T) {
	r := fixture()
	conflicting := 15.0
	r.Devices[0].Capabilities[1].Value = &conflicting
	r.Devices[1].Capabilities[1].Status = model.Unknown
	s := Normalize(r)
	conflict, partial := 0, 0
	for _, g := range s.Series {
		if g.Quality == "conflicting_evidence" {
			conflict++
			if g.Value != nil || g.Status != model.Unknown {
				t.Fatal("conflict promoted to group value")
			}
		}
		if g.Quality == "partial_evidence" {
			partial++
			if g.Value != nil || g.Status != model.Unknown {
				t.Fatal("partial evidence promoted")
			}
		}
	}
	if conflict != 1 || partial != 1 {
		t.Fatalf("missing conflict or partial %d %d", conflict, partial)
	}
}

func TestNormalizeRejectsBadIdentityAndTiming(t *testing.T) {
	for name, mutate := range map[string]func(*model.Report){
		"duplicate":      func(r *model.Report) { r.Devices[1].ID = r.Devices[0].ID },
		"unknown_master": func(r *model.Report) { r.TargetAttempts = nil },
		"foreign_parent": func(r *model.Report) { r.Devices[1].ParentID = testID("9") },
		"foreign_peer":   func(r *model.Report) { r.Devices[0].Capabilities[3].PeerID = testID("9") },
		"wrong_scope":    func(r *model.Report) { r.TargetScope.MeshMembers = 3 },
		"mixed_time":     func(r *model.Report) { r.Devices[0].Capabilities[0].ObservedAt = r.StartedAt },
		"partial":        func(r *model.Report) { r.CompletionStatus = "partial" },
		"cancelled":      func(r *model.Report) { r.CompletionStatus = "cancelled" },
		"schema":         func(r *model.Report) { r.MeshSchemaCompatibility = "unverified_subset" },
	} {
		t.Run(name, func(t *testing.T) {
			r := fixture()
			mutate(&r)
			s := Normalize(r)
			if s.Status != "unavailable" || s.Reason == "" || len(s.Series) != 0 || len(s.Devices) != 0 || s.AcquiredAt != nil {
				t.Fatal("invalid snapshot promoted")
			}
		})
	}
}

func TestTopologyObservationEvents(t *testing.T) {
	a := Normalize(fixture())
	r := later(fixture())
	r.Devices[1].ParentID = ""
	r.Devices[1].ParentEvidence = "ambiguous"
	r.Devices[1].Uplink = "unknown"
	b := Normalize(r)
	e := Compare(&a, b)
	if b.TopologyID == a.TopologyID || e.ComparisonStatus != "compared" || len(e.Events) != 1 || e.Events[0].Kind != "observed_change" || e.Events[0].Entity != "device" || e.Events[0].Before == nil || e.Events[0].After == nil || e.Events[0].Before.ParentID != testID("a") || e.Events[0].After.ParentEvidence != "ambiguous" {
		t.Fatalf("parent transition not observed: %+v", e)
	}
	r = later(fixture())
	r.Devices = r.Devices[:1]
	r.Devices[0].Capabilities = r.Devices[0].Capabilities[:3]
	r.TargetScope.MeshMembers = 1
	b = Normalize(r)
	e = Compare(&a, b)
	if e.ComparisonStatus != "compared" || len(e.Events) != 4 {
		t.Fatalf("missing entities not recorded: %+v", e.Events)
	}
	for _, event := range e.Events {
		if event.Kind != "missing_from_snapshot" {
			t.Fatal("absence mislabeled")
		}
	}
	for _, s := range []Snapshot{a, {Status: "unavailable"}, {Status: "available", MasterID: testID("9"), AcquiredAt: b.AcquiredAt}} {
		if got := Compare(&a, s); got.ComparisonStatus == "compared" || len(got.Events) != 0 {
			t.Fatal("invalid comparison produced events")
		}
	}
}
