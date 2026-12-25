package history

import (
	"context"
	"testing"
	"time"
)

func TestSamplePageContinuationAndCorruptCursor(t *testing.T) {
	now := testTime.Add(time.Hour)
	s := openVersion(t.TempDir(), DefaultLimits(), func() time.Time { return now }, ExtendedSchemaVersion)
	defer s.Close()
	var q SamplePageRequest
	for i := 1; i <= 9; i++ {
		v := float64(i)
		b := history2Fixture(i, &v, nil)
		c := history2Width(b, "80 MHz")
		if err := s.AppendExtended(b, c, nil); err != nil {
			t.Fatal(err)
		}
		q = SamplePageRequest{Kind: "collector", MasterID: b.Snapshot.MasterID, SeriesID: c.Rows[0].ID, From: testTime.Add(-time.Hour), To: now}
	}
	p, err := s.SamplePage(context.Background(), q)
	if err != nil || len(p.Rows) != 6 || p.Complete || p.Next == "" {
		t.Fatalf("first: %+v %v", p, err)
	}
	q.Before = p.Next
	p2, err := s.SamplePage(context.Background(), q)
	if err != nil || len(p2.Rows) != 3 || !p2.Complete || p2.Next != "" {
		t.Fatalf("second: %+v %v", p2, err)
	}
	seen := map[string]bool{}
	for _, x := range append(p.Rows, p2.Rows...) {
		if seen[x.RunID] || x.Point == nil || x.Point.Category != "80 MHz" {
			t.Fatalf("invalid row %+v", x)
		}
		seen[x.RunID] = true
	}
	q.Before = "00000000000000000000000000000000"
	if _, err = s.SamplePage(context.Background(), q); err == nil {
		t.Fatal("expired cursor accepted")
	}
	q.Before = ""
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p, err = s.SamplePage(ctx, q)
	if err != nil || p.Complete || p.Reason != "time_budget" || len(p.Rows) != 0 {
		t.Fatal("unmarked cancellation")
	}
}

func TestTopologyPageRetainedDevice(t *testing.T) {
	now := testTime.Add(time.Hour)
	s := openVersion(t.TempDir(), DefaultLimits(), func() time.Time { return now }, SchemaVersion)
	defer s.Close()
	one := 1.0
	b := history2Fixture(1, &one, nil)
	if err := s.Append(b); err != nil {
		t.Fatal(err)
	}
	q := SamplePageRequest{Kind: "topology", MasterID: b.Snapshot.MasterID, DeviceID: b.Snapshot.Devices[0].ID, From: testTime.Add(-time.Hour), To: now}
	page, err := s.SamplePage(context.Background(), q)
	if err != nil || len(page.Rows) != 1 || page.Rows[0].Topology == nil || page.Rows[0].Topology.Device.ID != q.DeviceID || !page.Complete {
		t.Fatalf("topology projection: %+v %v", page, err)
	}
	q.DeviceID = "dev-ffffffffffffffffffffffff"
	page, err = s.SamplePage(context.Background(), q)
	if err != nil || page.Rows[0].State != "device_not_observed" {
		t.Fatal("missing inferred as observed")
	}
}
