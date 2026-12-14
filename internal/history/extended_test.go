package history

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

func history2Fixture(n int, value *float64, prior *telemetry.Snapshot) telemetry.Batch {
	b := fixture(n)
	g := &b.Snapshot.Series[0]
	g.Scope, g.ScopeID = "interface", "dev-"+strings.Repeat("c", 24)
	g.Value = value
	if value == nil {
		g.Status, g.Quality = model.Unknown, "unavailable"
	}
	b.Snapshot.Interfaces = []telemetry.Interface{{ID: g.ScopeID, DeviceID: b.Snapshot.MasterID, Band: "5 GHz", ChannelContext: "valid"}}
	return telemetry.Compare(prior, b.Snapshot)
}

func history2Width(b telemetry.Batch, value string) *telemetry.CollectorCycle {
	s := b.Snapshot
	r := telemetry.CollectorObservation{DeviceID: s.MasterID, Scope: "interface", ScopeID: s.Interfaces[0].ID, Band: "5 GHz",
		Metric: "radio_channel_width", Source: "mesh_json", Unit: "width_text", State: "reported", Value: value,
		Reason: "radio_not_peer_width", ObservedAt: *s.AcquiredAt}
	r.ID = hash([]byte(strings.Join([]string{"collector_p0", s.MasterID, r.DeviceID, r.PeerID, r.Scope, r.ScopeID, r.Band, r.Metric, r.Direction, r.Unit}, "\x00")))
	return &telemetry.CollectorCycle{SchemaVersion: 1, RunID: s.RunID, MasterID: s.MasterID, SourceCommit: s.SourceCommit,
		State: "available", PeerState: "disabled", AcquiredAt: s.AcquiredAt, Rows: []telemetry.CollectorObservation{r}}
}

func TestHistory2CompatibleIndependentStorage(t *testing.T) {
	root := t.TempDir()
	v1dir, v2dir := filepath.Join(root, "history-v1"), filepath.Join(root, "history-v2")
	now := testTime.Add(time.Minute)
	clock := func() time.Time { return now }
	legacy := open(v1dir, DefaultLimits(), clock)
	defer legacy.Close()
	extended := openVersion(v2dir, DefaultLimits(), clock, ExtendedSchemaVersion)
	defer extended.Close()
	zero := 0.0
	b := history2Fixture(1, &zero, nil)
	add(t, legacy, b)
	name := filepath.Join(v1dir, b.Snapshot.RunID+suffix)
	before, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	c := history2Width(b, "80 MHz")
	if !telemetry.ValidCollectorCycle(b.Snapshot, c) {
		t.Fatal("valid fixture rejected")
	}
	if err := extended.AppendExtended(b, c, nil); err != nil {
		t.Fatal(err)
	}
	if err := extended.AppendExtended(b, c, nil); err != nil || extended.Status().LastWrite != "duplicate" || extended.Status().Records != 1 {
		t.Fatal("V2 idempotency failed")
	}
	extended.Close()
	extended = openVersion(v2dir, DefaultLimits(), clock, ExtendedSchemaVersion)
	defer extended.Close()
	ready(t, extended)
	raw, err := extended.ExportRecent()
	var out Export
	var got Record
	if err != nil || json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 2 || len(out.Records) != 1 ||
		json.Unmarshal(out.Records[0], &got) != nil || got.Collector == nil || got.Collector.Rows[0].Value != "80 MHz" {
		t.Fatal("V2 restart did not preserve P0 evidence")
	}
	// A mismatched run ID or unqualified text cannot enter V2.
	b2 := history2Fixture(2, &zero, &b.Snapshot)
	wrong := history2Width(b2, "Fixture Private Alias")
	if err := extended.AppendExtended(b2, wrong, nil); err == nil || extended.Status().Records != 1 || extended.Status().State != "ready" {
		t.Fatal("invalid collector accepted or valid store blocked")
	}
	conflict := history2Width(b, "20 MHz")
	if err := extended.AppendExtended(b, conflict, nil); err == nil || extended.Status().State != "blocked" {
		t.Fatal("conflicting duplicate not blocked")
	}
	after, err := os.ReadFile(name)
	if err != nil || !bytes.Equal(before, after) || legacy.Status().State != "ready" {
		t.Fatal("V1 modified by V2")
	}
	extended.Close()
	// Old binaries must never open the new directory as V1 or delete records.
	oldReader := open(v2dir, DefaultLimits(), clock)
	defer oldReader.Close()
	if oldReader.Status().State != "blocked" || oldReader.Status().Error != "history_schema_unsupported" {
		t.Fatal("wrong schema accepted")
	}
	if _, err := os.Stat(filepath.Join(v2dir, b.Snapshot.RunID+suffix)); err != nil {
		t.Fatal("V2 record lost")
	}
}

func TestHistory2RangePreservesExtremaAndMissing(t *testing.T) {
	now := testTime.Add(50 * time.Second)
	s := open(t.TempDir(), DefaultLimits(), func() time.Time { return now })
	defer s.Close()
	var previous *telemetry.Snapshot
	values := []float64{0, 100, 5}
	for i, value := range values {
		b := history2Fixture(i+1, &value, previous)
		add(t, s, b)
		previous = &b.Snapshot
	}
	b := history2Fixture(4, nil, previous)
	add(t, s, b)
	other := history2Fixture(5, &values[2], &b.Snapshot)
	other.Snapshot.Devices[0].Firmware = "different"
	add(t, s, other)
	q := RangeRequest{Kind: "legacy", Window: "30m"}
	catalog, err := s.Range(context.Background(), q)
	if err != nil || len(catalog.Catalog) != 1 || catalog.Scanned != 5 || catalog.Truncated {
		t.Fatalf("catalog: %+v %v", catalog, err)
	}
	q.MasterID, q.SeriesID = catalog.Catalog[0].MasterID, catalog.Catalog[0].ID
	out, err := s.Range(context.Background(), q)
	if err != nil || len(out.Buckets) != 3 || len(out.Points) != 5 || out.Selected == nil {
		t.Fatalf("range: %+v %v", out, err)
	}
	first := out.Buckets[0]
	if first.Valid != 3 || first.Min == nil || *first.Min != 0 || *first.Max != 100 || *first.Median != 5 ||
		out.Buckets[1].Missing != 1 || out.Buckets[1].Median != nil || out.Buckets[2].Valid != 1 {
		t.Fatalf("bad aggregate: %+v", out.Buckets)
	}
	if out.Points[0].Value == nil || *out.Points[0].Value != 0 || out.Points[3].Value != nil ||
		!out.Points[0].At.Before(out.Points[4].At) {
		t.Fatal("zero, time order or missing semantics lost")
	}
	q.MasterID = "dev-" + strings.Repeat("f", 24)
	out, err = s.Range(context.Background(), q)
	if err != nil || out.Selected != nil || len(out.Points) != 0 {
		t.Fatal("cross-master result")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	q = RangeRequest{Kind: "legacy", Window: "30m"}
	out, err = s.Range(ctx, q)
	if err != nil || !out.Truncated || out.Scanned != 0 {
		t.Fatal("query cancellation ignored")
	}
}

func TestHistory2DiscreteWidthsAndSeparatePath(t *testing.T) {
	now := testTime.Add(50 * time.Second)
	s := openVersion(t.TempDir(), DefaultLimits(), func() time.Time { return now }, ExtendedSchemaVersion)
	defer s.Close()
	v := 0.0
	var previous *telemetry.Snapshot
	for i, width := range []string{"80 MHz", "20 MHz", "80 MHz"} {
		b := history2Fixture(i+1, &v, previous)
		p := &PathObservation{TargetID: "dev-" + strings.Repeat("f", 24), SessionID: strings.Repeat("d", 32),
			At: b.Snapshot.EndedAt.Add(time.Millisecond), Status: "verified_read", RunStatus: "complete", Sent: 10, Received: 10, MeanRTT: &v, LossPercent: &v}
		if err := s.AppendExtended(b, history2Width(b, width), p); err != nil {
			t.Fatal(err)
		}
		previous = &b.Snapshot
	}
	catalog, err := s.Range(context.Background(), RangeRequest{Kind: "collector", Window: "30m"})
	if err != nil || len(catalog.Catalog) != 1 {
		t.Fatal("collector catalog missing")
	}
	m := catalog.Catalog[0]
	out, err := s.Range(context.Background(), RangeRequest{Kind: "collector", Window: "30m", MasterID: m.MasterID, SeriesID: m.ID})
	if err != nil || len(out.Buckets) != 1 || out.Buckets[0].Categories["80 MHz"] != 2 || out.Buckets[0].Categories["20 MHz"] != 1 || out.Buckets[0].Median != nil {
		t.Fatal("channel widths averaged or lost")
	}
	paths, err := s.Range(context.Background(), RangeRequest{Kind: "path", Window: "30m"})
	if err != nil || len(paths.Catalog) != 2 || paths.Catalog[0].Scope != "configured_endpoint" || paths.Catalog[0].Source != "central_host_icmp" {
		t.Fatal("path context not separated")
	}
	m = paths.Catalog[0]
	out, err = s.Range(context.Background(), RangeRequest{Kind: "path", Window: "30m", MasterID: m.MasterID, SeriesID: m.ID})
	if err != nil || len(out.Points) != 3 || out.Points[0].Value == nil || *out.Points[0].Value != 0 {
		t.Fatal("path evidence not preserved")
	}
	raw, _ := json.Marshal(out)
	if bytes.Contains(raw, []byte("Fixture Private Alias")) {
		t.Fatal("private name leaked")
	}
	// A changed on-disk record cannot be silently returned or deleted.
	if err := os.WriteFile(filepath.Join(s.dir, s.entries[0].id+suffix), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Range(context.Background(), RangeRequest{Kind: "path", Window: "30m"}); err == nil || s.Status().State != "blocked" {
		t.Fatal("corrupt evidence returned")
	}
	if _, err := os.Stat(filepath.Join(s.dir, s.entries[0].id+suffix)); err != nil {
		t.Fatal("corrupt record deleted")
	}
}

func TestHistory2QueryOutputBounds(t *testing.T) {
	now := testTime.Add(20 * time.Minute)
	s := open(t.TempDir(), DefaultLimits(), func() time.Time { return now })
	defer s.Close()
	one := 1.0
	for i := 1; i <= 205; i++ {
		b := history2Fixture(i, &one, nil)
		add(t, s, b)
	}
	out, err := s.Range(context.Background(), RangeRequest{Kind: "legacy", Window: "30m", MasterID: history2Fixture(1, &one, nil).Snapshot.MasterID, SeriesID: strings.Repeat("d", 64)})
	if err != nil || out.Scanned != 205 || !out.PointsTruncated || len(out.Points) != rangePointLimit || len(out.Buckets) != 205 {
		t.Fatalf("range limits not enforced: scanned=%d points=%d buckets=%d err=%v", out.Scanned, len(out.Points), len(out.Buckets), err)
	}
}
