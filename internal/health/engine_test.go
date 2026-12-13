package health

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

var anchor = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func number(v float64) *float64 { return &v }
func fixture(i int, rate, signal float64) telemetry.Batch {
	at := anchor.Add(time.Duration(i) * time.Minute)
	s := telemetry.Snapshot{SchemaVersion: telemetry.SchemaVersion, RunID: fmt.Sprintf("%032x", i+1), StartedAt: at.Add(-time.Second), EndedAt: at.Add(time.Second), AcquiredAt: &at, Status: "available", RunStatus: "complete", Source: "manufacturer_mesh_schema", MeshSchema: "9.5", SchemaCoverage: "observed_subset", MasterID: "master", TopologyID: "topology", Devices: []telemetry.Device{{ID: "master", Model: "Master", Firmware: "8.51", Role: "master"}, {ID: "relay", Model: "Relay", Firmware: "8.51", ParentID: "master", Role: "slave"}, {ID: "leaf", Model: "Leaf", Firmware: "8.25", ParentID: "relay", Role: "slave"}}, Links: []telemetry.Link{{ID: "uplink", Medium: "WLAN", Endpoints: [2]telemetry.Endpoint{{DeviceID: "master"}, {DeviceID: "relay"}}}, {ID: "downlink", Medium: "WLAN", Endpoints: [2]telemetry.Endpoint{{DeviceID: "relay"}, {DeviceID: "leaf"}}}}}
	add := func(id, scope, metric, unit, from, to string, v float64) {
		s.Series = append(s.Series, telemetry.Series{ID: id, Scope: "directed_link", ScopeID: scope, Metric: metric, Unit: unit, FromDeviceID: from, ToDeviceID: to, Status: model.VerifiedRead, Quality: "reported", Value: number(v)})
	}
	for _, l := range s.Links {
		a, b := l.Endpoints[0].DeviceID, l.Endpoints[1].DeviceID
		r, q := rate, signal
		if l.ID == "downlink" {
			r, q = 100+float64(i%3), -50+float64(i%3)
		}
		add(l.ID+"-rate-forward", l.ID, "link_rate", "kbit/s", a, b, r)
		add(l.ID+"-signal-forward", l.ID, "rcpi", "dBm", a, b, q)
		add(l.ID+"-rate-reverse", l.ID, "link_rate", "kbit/s", b, a, 100+float64(i%3))
		add(l.ID+"-signal-reverse", l.ID, "rcpi", "dBm", b, a, -50+float64(i%3))
	}
	s.Series = append(s.Series, telemetry.Series{ID: "channel", Scope: "interface", ScopeID: "radio", Metric: "current_channel", Unit: "channel", Status: model.VerifiedRead, Quality: "reported", Value: number(36)}, telemetry.Series{ID: "utilization", Scope: "interface", ScopeID: "radio", Metric: "channel_utilization", Unit: "percent", Status: model.VerifiedRead, Quality: "reported", Value: number(35), Observations: []telemetry.Observation{{DeviceID: "relay"}}})
	b := telemetry.Batch{Snapshot: s, ComparisonStatus: "baseline"}
	if i > 0 {
		b.ComparisonStatus = "compared"
		b.PreviousRunID = fmt.Sprintf("%032x", i)
	}
	return b
}
func historyWith(rate, signal []float64) []telemetry.Batch {
	out := make([]telemetry.Batch, 0, len(rate))
	for i, v := range rate {
		out = append(out, fixture(i, v, signal[i]))
	}
	return out
}
func historyFixture() []telemetry.Batch {
	return historyWith([]float64{98, 99, 100, 101, 102, 70, 65, 60}, []float64{-52, -51, -50, -49, -48, -65, -68, -70})
}
func linkByID(r Report, id string) Link {
	for _, l := range r.Links {
		if l.ID == id {
			return l
		}
	}
	return Link{}
}
func metricByID(l Link, id string) Metric {
	for _, m := range l.Metrics {
		if m.SeriesID == id {
			return m
		}
	}
	return Metric{}
}
func deviceByID(r Report, id string) Device {
	for _, d := range r.Devices {
		if d.ID == id {
			return d
		}
	}
	return Device{}
}
func TestHealthLearningAndSteady(t *testing.T) {
	b := historyFixture()
	r := Evaluate(b[:7], false, 60)
	if r.State != "learning" || r.ContinuityRecords != 7 {
		t.Fatalf("premature evaluation: %+v", r)
	}
	stable := historyWith([]float64{98, 99, 100, 101, 102, 99, 100, 101}, []float64{-52, -51, -50, -49, -48, -51, -50, -49})
	r = Evaluate(stable, false, 60)
	if r.State != "observed" || linkByID(r, "uplink").Coverage != "rate_and_signal_both_directions" || r.DeviceSampleTimeKnown {
		t.Fatalf("unexpected result: %+v", r)
	}
}
func TestHealthPersistentCorrelationAndParent(t *testing.T) {
	r := Evaluate(historyFixture(), false, 60)
	l := linkByID(r, "uplink")
	m := metricByID(l, "uplink-rate-forward")
	if r.State != "correlated_deviation" || l.State != "correlated_deviation" || m.State != "persistent" || m.BaselineSamples != 5 || *m.Median != 100 || *m.MAD != 1 || *m.LowerBound != 97 || m.Trend != "decreasing" {
		t.Fatalf("incorrect correlation/baseline: %+v %+v", l, m)
	}
	leaf := deviceByID(r, "leaf")
	if leaf.DirectState != "observed" || leaf.PathState != "upstream_observation" || len(leaf.UpstreamHints) != 1 || leaf.UpstreamHints[0] != "uplink" || len(r.Utilization) != 1 || r.Utilization[0].Percent != 35 {
		t.Fatalf("parent or context wrong: %+v", leaf)
	}
}
func TestHealthIsolatedUnscaledAndTrend(t *testing.T) {
	tests := []struct {
		name         string
		rate, signal []float64
		want         string
	}{
		{"rate_only", []float64{98, 99, 100, 101, 102, 70, 65, 60}, []float64{-52, -51, -50, -49, -48, -51, -50, -49}, "persistent"},
		{"zero_mad", []float64{100, 100, 100, 100, 100, 80, 70, 60}, []float64{-50, -50, -50, -50, -50, -60, -65, -70}, "unscaled"},
		{"trend", []float64{98, 99, 100, 101, 102, 101, 99, 98}, []float64{-52, -51, -50, -49, -48, -51, -50, -49}, "trend"},
		{"single", []float64{98, 99, 100, 101, 102, 100, 101, 60}, []float64{-52, -51, -50, -49, -48, -51, -50, -49}, "single_deviation"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := Evaluate(historyWith(tc.rate, tc.signal), false, 60)
			l := linkByID(r, "uplink")
			if l.State != "watch" || metricByID(l, "uplink-rate-forward").State != tc.want {
				t.Fatalf("unsafe or wrong result: %+v", l)
			}
		})
	}
}
func TestHealthDirectionAndMissingEvidence(t *testing.T) {
	b := historyFixture()
	for i := range b {
		a := b[i].Snapshot.Series
		a[1].FromDeviceID, a[1].ToDeviceID = "relay", "master"
		a[3].FromDeviceID, a[3].ToDeviceID = "master", "relay"
	}
	if l := linkByID(Evaluate(b, false, 60), "uplink"); l.State != "watch" {
		t.Fatal("opposite direction correlated", l)
	}
	b = historyFixture()
	b[7].Snapshot.Series[1].Value = nil
	b[7].Snapshot.Series[1].Quality = "conflicting_evidence"
	l := linkByID(Evaluate(b, false, 60), "uplink")
	if l.State != "watch" || metricByID(l, "uplink-signal-forward").State != "unknown" || l.Coverage != "partial" {
		t.Fatal("missing signal fabricated", l)
	}
	b = historyFixture()
	b[6].Snapshot.Series[0].Value = nil
	l = linkByID(Evaluate(b, false, 60), "uplink")
	if l.State == "correlated_deviation" || metricByID(l, "uplink-rate-forward").BaselineSamples != 0 {
		t.Fatal("metric gap bridged", l)
	}
	b = historyFixture()
	b[7].Snapshot.Series = append(b[7].Snapshot.Series, b[7].Snapshot.Series[0])
	l = linkByID(Evaluate(b, false, 60), "uplink")
	if l.State == "correlated_deviation" || metricByID(l, "uplink-rate-forward").State != "unknown" {
		t.Fatal("duplicate evidence counted", l)
	}
}
func TestHealthBoundaries(t *testing.T) {
	tests := []struct {
		name, why string
		change    func([]telemetry.Batch)
	}{
		{"revision", "comparison_boundary", func(b []telemetry.Batch) { b[7].ComparisonStatus = "configuration_changed" }},
		{"restart", "comparison_boundary", func(b []telemetry.Batch) { b[7].ComparisonStatus = "baseline" }},
		{"wrong_predecessor", "comparison_boundary", func(b []telemetry.Batch) { b[7].PreviousRunID = "other" }},
		{"topology", "topology_or_source_changed", func(b []telemetry.Batch) { b[7].Snapshot.TopologyID = "changed" }},
		{"firmware", "firmware_or_channel_changed", func(b []telemetry.Batch) { b[7].Snapshot.Devices[1].Firmware = "new" }},
		{"channel", "firmware_or_channel_changed", func(b []telemetry.Batch) { b[7].Snapshot.Series[8].Value = number(40) }},
		{"gap", "snapshot_gap", func(b []telemetry.Batch) { b[6].Snapshot.Status = "unavailable" }},
		{"time_gap", "acquisition_gap", func(b []telemetry.Batch) {
			s := &b[7].Snapshot
			at := s.AcquiredAt.Add(10 * time.Minute)
			s.AcquiredAt = &at
			s.StartedAt = at.Add(-time.Second)
			s.EndedAt = at.Add(time.Second)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := historyFixture()
			tc.change(b)
			r := Evaluate(b, false, 60)
			if r.Boundary != tc.why || r.ContinuityRecords != 1 || r.State != "learning" {
				t.Fatalf("boundary ignored: %+v", r)
			}
		})
	}
}
func TestHealthFreshnessAndInvalid(t *testing.T) {
	b := historyFixture()
	r := Evaluate(b, false, 60)
	at := *r.AcquiredAt
	if v := r.View(at.Add(time.Minute), true); v.Mode != "active_session" || v.Freshness != "recent_acquisition" || v.State != "correlated_deviation" {
		t.Fatal(v)
	}
	if v := r.View(at.Add(136*time.Second), false); v.State != "stale" || len(v.Links) != 0 || v.Mode != "historical" {
		t.Fatal(v)
	}
	if v := r.View(at.Add(-time.Nanosecond), true); v.State != "unknown" || len(v.Links) != 0 {
		t.Fatal(v)
	}
	if r.State != "correlated_deviation" {
		t.Fatal("cached report mutated")
	}
	b[7].Snapshot.Status = "unavailable"
	if v := Evaluate(b, false, 60); v.State != "unknown" || len(v.Links) != 0 || v.AcquiredAt != nil {
		t.Fatal(v)
	}
	b = historyFixture()
	b[7].Snapshot.Series[0].Value = number(math.NaN())
	if v := Evaluate(b, false, 60); linkByID(v, "uplink").State == "correlated_deviation" {
		t.Fatal("NaN assessed")
	}
	if _, err := json.Marshal(Evaluate(b, false, 60)); err != nil {
		t.Fatal(err)
	}
	if v := Evaluate(nil, false, 0); v.State != "unknown" || v.PauseSeconds != 300 {
		t.Fatal(v)
	}
}
func TestHealthBoundedAndDeterministic(t *testing.T) {
	b := make([]telemetry.Batch, 25)
	for i := range b {
		b[i] = fixture(i, 100+float64(i%3), -50+float64(i%3))
	}
	r := Evaluate(b, false, 60)
	if r.WindowRecords != 20 || !r.HistoryTruncated || r.ContinuityRecords != 20 || metricByID(linkByID(r, "uplink"), "uplink-rate-forward").BaselineSamples != 17 {
		t.Fatal(r)
	}
	a, _ := json.Marshal(r)
	v, _ := json.Marshal(Evaluate(b, false, 60))
	if string(a) != string(v) {
		t.Fatal("non-deterministic report")
	}
}
