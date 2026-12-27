package history

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUnifiedMigrationAndRestart(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	now := time.Now().UTC().Add(-time.Hour)
	key := bytes.Repeat([]byte{7}, 32)
	v1 := coldFixtureStore(t, filepath.Join(root, "history-v1"), &now, SchemaVersion)
	for i := 1; i <= 5; i++ {
		add(t, v1, fixture(i))
		now = now.Add(time.Second)
	}
	v1.Close()
	v2 := OpenExtended(filepath.Join(root, "history-v2"))
	// Matched V1/V2, one V2-only, and V1-only in both hot and cold storage.
	for _, i := range []int{1, 3, 6} {
		if err := v2.AppendExtended(fixture(i), nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	v2.Close()
	s := BeginUnifiedContext(ctx, root, true, nil, key)
	s.ValidateStartup(ctx)
	if _, err := s.ExportRecent(); err == nil {
		t.Fatal("incomplete migration exposed as complete")
	}
	if err := s.MigrateLegacy(ctx, key); err != nil {
		t.Fatal(err)
	}
	st := s.Status()
	if st.EngineVersion != 3 || st.Records != 6 || st.Migration.Matched != 2 || st.Migration.Imported != 3 || st.Migration.State != "complete" {
		t.Fatalf("%+v %+v", st, st.Migration)
	}
	if _, err := os.Stat(filepath.Join(root, st.Migration.Retired)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "history-v1")); !os.IsNotExist(err) {
		t.Fatal("legacy not retired")
	}
	_, records := exported(t, s)
	for _, r := range records {
		if r.Batch.Snapshot.RunID == fixture(2).Snapshot.RunID && (!r.StoredAt.Before(now) || r.Collector != nil || r.Path != nil) {
			t.Fatal("legacy provenance lost")
		}
	}
	q := SamplePageRequest{Kind: "topology", MasterID: fixture(1).Snapshot.MasterID, DeviceID: fixture(1).Snapshot.MasterID, From: testTime.Add(-time.Hour), To: testTime.Add(time.Hour)}
	page, err := s.SamplePage(ctx, q)
	if err != nil || len(page.Rows) != 6 {
		t.Fatalf("topology %+v %v", page, err)
	}
	if err := s.AppendExtended(fixture(7), nil, nil); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = BeginUnifiedContext(ctx, root, true, nil, key)
	defer s.Close()
	s.ValidateStartup(ctx)
	if err := s.MigrateLegacy(ctx, key); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(); st.Records != 7 || st.Migration.State != "" {
		t.Fatalf("restart %+v", st)
	}
	if _, _, err := s.RecentBatchesContext(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestUnifiedMigrationConflictAndCancellation(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	v1 := Open(filepath.Join(root, "history-v1"))
	add(t, v1, fixture(1))
	v1.Close()
	original, err := os.ReadFile(filepath.Join(root, "history-v1", fixture(1).Snapshot.RunID+suffix))
	if err != nil {
		t.Fatal(err)
	}
	v2 := OpenExtended(filepath.Join(root, "history-v2"))
	if err := v2.AppendExtended(failed(1), nil, nil); err != nil {
		t.Fatal(err)
	}
	v2.Close()
	s := BeginUnifiedContext(ctx, root, false, nil, nil)
	defer s.Close()
	s.ValidateStartup(ctx)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := s.MigrateLegacy(cancelled, nil); err == nil {
		t.Fatal("cancel ignored")
	}
	if err := s.MigrateLegacy(ctx, nil); err == nil || err.Error() != "history_migration_batch_conflict" {
		t.Fatalf("conflict %v", err)
	}
	after, err := os.ReadFile(filepath.Join(root, "history-v1", fixture(1).Snapshot.RunID+suffix))
	if err != nil || !bytes.Equal(original, after) {
		t.Fatal("source changed")
	}
	if _, err := s.ExportRecent(); err == nil {
		t.Fatal("conflict hidden")
	}
	if err := s.AppendExtended(fixture(2), nil, nil); err != nil {
		t.Fatal("live recording stopped", err)
	}
}

func TestUnifiedRestoresRawWhenOnlyRollupMatches(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	now := time.Now().UTC().Add(-time.Hour)
	v1 := Open(filepath.Join(root, "history-v1"))
	add(t, v1, fixture(1))
	v1.Close()
	v2 := openWithArchive(filepath.Join(root, "history-v2"), Limits{Days: 30, Records: 1, Bytes: 8 << 20}, func() time.Time { return now }, ExtendedSchemaVersion, filepath.Join(root, "history-rollup-v1"))
	for _, i := range []int{1, 2} {
		if err := v2.AppendExtended(fixture(i), nil, nil); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Second)
	}
	if v2.Status().Records != 1 {
		t.Fatal("fixture has not pruned")
	}
	v2.Close()
	s := BeginUnifiedContext(ctx, root, false, nil, nil)
	defer s.Close()
	s.ValidateStartup(ctx)
	if err := s.MigrateLegacy(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if s.Status().Records != 2 {
		t.Fatal("raw replaced by rollup")
	}
	_, r := exported(t, s)
	if len(r) != 2 {
		t.Fatal("raw missing")
	}
}

func TestUnifiedArchiveOverlapDoesNotPoisonOtherImports(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	now := time.Now().UTC().Add(-time.Hour)
	v1 := Open(filepath.Join(root, "history-v1"))
	zero := 0.0
	first := history2Fixture(1, &zero, nil)
	if err := v1.Append(first); err != nil {
		t.Fatal(err)
	}
	add(t, v1, fixture(3))
	v1.Close()
	v2 := openWithArchive(filepath.Join(root, "history-v2"), Limits{Days: 30, Records: 1, Bytes: 8 << 20}, func() time.Time { return now }, ExtendedSchemaVersion, filepath.Join(root, "history-rollup-v1"))
	if err := v2.AppendExtended(first, history2Width(first, "80 MHz"), nil); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	if err := v2.AppendExtended(fixture(2), nil, nil); err != nil {
		t.Fatal(err)
	}
	v2.Close()
	s := BeginUnifiedContext(ctx, root, false, nil, nil)
	defer s.Close()
	s.ValidateStartup(ctx)
	if err := s.MigrateLegacy(ctx, nil); err == nil {
		t.Fatal("unprovable archived digest must not be accepted")
	}
	st := s.Status()
	if st.Archive.State != "ready" || st.Records != 2 || st.Migration.Imported != 1 || st.Migration.Checked != 2 || st.Migration.ArchiveUnresolved != 1 || st.Migration.BatchConflicts != 0 {
		t.Fatalf("other imports or archive poisoned: %+v / %+v / %+v", st, st.Archive, st.Migration)
	}
	if _, err := os.Stat(filepath.Join(root, "history-v1", first.Snapshot.RunID+suffix)); err != nil {
		t.Fatal("source lost", err)
	}
	if err := s.AppendExtended(fixture(4), nil, nil); err != nil {
		t.Fatal("live writes poisoned", err)
	}
	if _, err := s.ExportRecent(); err == nil {
		t.Fatal("incomplete migration falsely exposed as complete")
	}
}
