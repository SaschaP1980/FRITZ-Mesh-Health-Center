package history

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

func archivedRange(t *testing.T, s *Store, kind, window string) RangeResult {
	t.Helper()
	q := RangeRequest{Kind: kind, Window: window}
	c, err := s.Range(context.Background(), q)
	if err != nil || len(c.Catalog) != 1 || !c.Archived {
		t.Fatalf("archive catalog: %+v %v", c, err)
	}
	q.MasterID, q.SeriesID = c.Catalog[0].MasterID, c.Catalog[0].ID
	out, err := s.Range(context.Background(), q)
	if err != nil || out.Selected == nil || !out.Archived || len(out.Points) != 0 {
		t.Fatalf("archive query: %+v %v", out, err)
	}
	return out
}

func TestRollupPruneAfterDurableArchiveAndRestart(t *testing.T) {
	root := t.TempDir()
	raw, archive := filepath.Join(root, "history-v2"), filepath.Join(root, "history-rollup-v1")
	now := testTime.Add(10 * time.Second)
	clock := func() time.Time { return now }
	limits := Limits{Days: 30, Records: 2, Bytes: 8 << 20}
	s := openWithArchive(raw, limits, clock, ExtendedSchemaVersion, archive)
	defer s.Close()
	var previous *telemetry.Snapshot
	var first telemetry.Batch
	for i, value := range []float64{0, 100, 5} {
		b := history2Fixture(i+1, &value, previous)
		if i == 0 {
			first = b
		}
		c := history2Width(b, []string{"80 MHz", "20 MHz", "80 MHz"}[i])
		if err := s.AppendExtended(b, c, nil); err != nil {
			t.Fatal(err)
		}
		previous = &b.Snapshot
		now = now.Add(time.Second)
	}
	if v := s.Status(); v.Records != 2 || v.Pruned != 1 || v.Archive.Runs != 3 || v.Archive.Files != 1 {
		t.Fatalf("retention failed: %+v %+v", v, v.Archive)
	}
	if _, err := os.Stat(filepath.Join(raw, first.Snapshot.RunID+suffix)); !os.IsNotExist(err) {
		t.Fatal("expected raw record retained after qualified archive")
	}
	if _, err := os.Stat(filepath.Join(archive, first.Snapshot.RunID+archiveSuffix)); err != nil {
		t.Fatal("durable archive missing")
	}
	out := archivedRange(t, s, "archive_legacy", "90d")
	if len(out.Buckets) != 1 || out.Buckets[0].Valid != 3 || *out.Buckets[0].Min != 0 || *out.Buckets[0].Max != 100 ||
		out.Buckets[0].Median != nil || out.Buckets[0].Context == "" || out.Buckets[0].SourceCommit == "" {
		t.Fatalf("numeric rollup: %+v", out.Buckets)
	}
	widths := archivedRange(t, s, "archive_collector", "90d")
	if len(widths.Buckets) != 1 || widths.Buckets[0].Categories["80 MHz"] != 2 || widths.Buckets[0].Categories["20 MHz"] != 1 ||
		widths.Buckets[0].Min != nil || widths.Buckets[0].Median != nil {
		t.Fatalf("discrete rollup: %+v", widths.Buckets)
	}
	s.Close()
	s = openWithArchive(raw, limits, clock, ExtendedSchemaVersion, archive)
	defer s.Close()
	ready(t, s)
	if err := s.AppendExtended(first, history2Width(first, "80 MHz"), nil); err != nil ||
		s.Status().LastWrite != "duplicate" || s.Status().Records != 2 || s.Status().Archive.Runs != 3 {
		t.Fatal("replayed pruned run counted twice")
	}
	if err := s.AppendExtended(first, history2Width(first, "20 MHz"), nil); err == nil || s.Status().State != "blocked" {
		t.Fatal("conflicting archived run accepted")
	}
}

func TestRollupCorruptionPreservesRaw(t *testing.T) {
	root := t.TempDir()
	raw, archive := filepath.Join(root, "history-v2"), filepath.Join(root, "history-rollup-v1")
	now := testTime.Add(time.Minute)
	limits := Limits{Days: 30, Records: 2, Bytes: 8 << 20}
	s := openWithArchive(raw, limits, func() time.Time { return now }, ExtendedSchemaVersion, archive)
	defer s.Close()
	for i := 1; i <= 2; i++ {
		b := fixture(i)
		if err := s.AppendExtended(b, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	out, err := s.BuildArchive(context.Background())
	if err != nil || out.AddedRuns != 2 || s.Status().Records != 2 || s.Status().Pruned != 0 {
		t.Fatal("manual archive did not preserve raw")
	}
	path := filepath.Join(archive, fixture(1).Snapshot.RunID+archiveSuffix)
	if err := os.WriteFile(path, []byte("damaged archive"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendExtended(fixture(3), nil, nil); err == nil || s.Status().Records != 3 || s.Status().Pruned != 0 {
		t.Fatal("corrupt archive permitted raw deletion")
	}
	s.Close()
	s = openWithArchive(raw, limits, func() time.Time { return now }, ExtendedSchemaVersion, archive)
	defer s.Close()
	if s.Status().State != "blocked" {
		t.Fatal("corrupt archive startup accepted destructive retention")
	}
	for i := 1; i <= 3; i++ {
		if _, err := os.Stat(filepath.Join(raw, fixture(i).Snapshot.RunID+suffix)); err != nil {
			t.Fatal("raw record lost")
		}
	}
}

func TestRollupSeparatesContextAndUnknown(t *testing.T) {
	now := testTime.Add(time.Minute)
	root := t.TempDir()
	s := openWithArchive(filepath.Join(root, "raw"), DefaultLimits(), func() time.Time { return now }, ExtendedSchemaVersion, filepath.Join(root, "archive"))
	defer s.Close()
	v := 0.0
	a := history2Fixture(1, &v, nil)
	b := history2Fixture(2, nil, &a.Snapshot)
	c := history2Fixture(3, &v, &b.Snapshot)
	c.Snapshot.Devices[0].Firmware = "changed"
	d := history2Fixture(4, &v, &c.Snapshot)
	d.Snapshot.Devices[0].Firmware = "changed"
	for _, b := range []telemetry.Batch{a, b, c, d} {
		if err := s.AppendExtended(b, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.BuildArchive(context.Background()); err != nil {
		t.Fatal(err)
	}
	out := archivedRange(t, s, "archive_legacy", "30m")
	if len(out.Buckets) != 3 || out.Buckets[0].Valid != 1 || out.Buckets[1].Missing != 1 || out.Buckets[1].Min != nil ||
		out.Buckets[2].Valid != 2 || out.Buckets[0].Context == out.Buckets[2].Context {
		t.Fatalf("context/unknown mixed: %+v", out.Buckets)
	}
}

func TestRollupManualBoundedAndIdempotent(t *testing.T) {
	root := t.TempDir()
	now := testTime.Add(time.Minute)
	s := openWithArchive(filepath.Join(root, "raw"), DefaultLimits(), func() time.Time { return now }, ExtendedSchemaVersion, filepath.Join(root, "archive"))
	defer s.Close()
	for i := 1; i <= 6; i++ {
		if err := s.AppendExtended(fixture(i), nil, nil); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Hour)
	}
	v, err := s.BuildArchive(context.Background())
	if err != nil || v.AddedRuns != 4 || v.Remaining != 2 || !v.Limited {
		t.Fatalf("manual limit: %+v %v", v, err)
	}
	v, err = s.BuildArchive(context.Background())
	if err != nil || v.AddedRuns != 2 || v.Remaining != 0 || v.Limited {
		t.Fatalf("manual resume: %+v %v", v, err)
	}
	v, err = s.BuildArchive(context.Background())
	if err != nil || v.AddedRuns != 0 || s.Status().Records != 6 || s.Status().Pruned != 0 {
		t.Fatal("manual archive not idempotent")
	}
}

func TestRollupCapacityPreservesRaw(t *testing.T) {
	root := t.TempDir()
	now := testTime.Add(time.Minute)
	s := openWithArchive(filepath.Join(root, "raw"), Limits{Days: 30, Records: 1, Bytes: 8 << 20}, func() time.Time { return now }, ExtendedSchemaVersion, filepath.Join(root, "archive"))
	defer s.Close()
	if err := s.AppendExtended(fixture(1), nil, nil); err != nil {
		t.Fatal(err)
	}
	s.archive.total = archiveMaxBytes
	if err := s.AppendExtended(fixture(2), nil, nil); err == nil || s.Status().Records != 2 || s.Status().Pruned != 0 {
		t.Fatal("archive cap discarded raw")
	}
}

func TestRollupPolicyValidationAndReduction(t *testing.T) {
	root := t.TempDir()
	raw := filepath.Join(root, "history-v2")
	s := OpenExtended(raw)
	for i := 1; i <= 2; i++ {
		if err := s.AppendExtended(fixture(i), nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	path := filepath.Join(root, "history-v2-policy.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"limits":{"days":0,"records":1,"bytes":8388608}}`), 0600); err != nil {
		t.Fatal(err)
	}
	s = OpenExtended(raw)
	if s.Status().Error != "history_policy_invalid" {
		t.Fatal("invalid retention policy accepted")
	}
	s.Close()
	for i := 1; i <= 2; i++ {
		if _, err := os.Stat(filepath.Join(raw, fixture(i).Snapshot.RunID+suffix)); err != nil {
			t.Fatal("invalid policy modified raw data")
		}
	}
	p, _ := json.Marshal(rawPolicy{Version: 1, Limits: Limits{Days: 30, Records: 1, Bytes: 8 << 20}})
	if err := os.WriteFile(path, p, 0600); err != nil {
		t.Fatal(err)
	}
	s = OpenExtended(raw)
	defer s.Close()
	ready(t, s)
	if v := s.Status(); v.Records != 1 || v.Archive.Runs != 2 || v.Limits.Records != 1 {
		t.Fatalf("safe reduction failed: %+v %+v", v, v.Archive)
	}
	files, err := os.ReadDir(filepath.Join(root, "history-rollup-v1"))
	if err != nil || len(files) != 2 {
		t.Fatal("archive not persisted")
	}
	b, err := json.Marshal(s.Status())
	if err != nil || bytes.Contains(b, []byte(root)) {
		t.Fatal("local path leaked")
	}
}

func TestArchiveOversizeDoesNotPoisonStore(t *testing.T) {
	a := openRollup(t.TempDir())
	defer a.close()
	// Deliberately large fully valid chunk: repeated rows are valid contributions
	// in the rollup envelope validator. Exercise actual serialized size, not count.
	value := 1.0
	id := strings.Repeat("a", 32)
	scope := "dev-" + strings.Repeat("b", 24)
	c := rollupChunk{Version: 1, Hour: testTime.Truncate(time.Hour), Runs: []rollupRun{{ID: id, Digest: strings.Repeat("c", 64), At: testTime}}}
	sample := rollupRow{Series: RangeSeries{Kind: "legacy", MasterID: scope, ID: strings.Repeat("d", 64), Metric: "phy_rate", Unit: "Mbit/s", Scope: "link", ScopeID: "link-" + strings.Repeat("e", 24), From: scope, To: "dev-" + strings.Repeat("f", 24), Band: "5 GHz", Direction: "tx", Source: "mesh_json"}, Context: strings.Repeat("1", 64), SourceCommit: strings.Repeat("2", 40), FirstRun: id, LastRun: id, First: testTime, Last: testTime, Valid: 1, Min: &value, Max: &value}
	// Use a real validated sample meta rather than assuming a schema.
	r := Record{Version: ExtendedSchemaVersion, StoredAt: testTime, Batch: history2Fixture(1, &value, nil)}
	samples := rangeSamples(r, "legacy")
	if len(samples) == 0 {
		t.Fatal("missing test fixture series")
	}
	sample.Series = samples[0].meta
	sample.First, sample.Last = samples[0].point.At, samples[0].point.At
	for i := 0; i < archiveMaxRows; i++ {
		c.Rows = append(c.Rows, sample)
	}
	if !validRollup(c, id) {
		t.Fatal("invalid fixture")
	}
	if err := a.commit(c); !errors.Is(err, errArchiveChunkLimit) || a.state != "ready" || len(a.files) != 0 {
		t.Fatalf("oversize poisoned archive: %v %s", err, a.state)
	}
	c.Rows = c.Rows[:1]
	if err := a.commit(c); err != nil || len(a.files) != 1 {
		t.Fatalf("smaller retry failed: %v", err)
	}
}

func TestRollupScanMetadataRejectsReplacedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "record")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("replaced"), 0600); err != nil {
		t.Fatal(err)
	}
	var d rollupDecoder
	defer d.close()
	if _, _, _, err = d.readInfo(path, "", info); err == nil {
		t.Fatal("replaced scan entry accepted")
	}
}
