package history

import (
	"bytes"
	"context"
	"crypto/sha256"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Snapshot the entire inactive source, including names, bytes and directories.
func unifiedTree(t *testing.T, root string) map[string][32]byte {
	t.Helper()
	out := map[string][32]byte{}
	if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			out[rel+"/"] = [32]byte{}
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out[rel] = sha256.Sum256(raw)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestUnifiedV2OnlyIgnoresLegacyAndRetainsColdOnRestart(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	now := time.Now().UTC().Add(-time.Hour)
	key := bytes.Repeat([]byte{7}, 32)
	legacy := filepath.Join(root, "history-v1")
	v1 := coldFixtureStore(t, legacy, &now, SchemaVersion)
	for i := 1; i <= 5; i++ {
		add(t, v1, fixture(i))
		now = now.Add(time.Second)
	}
	v1.Close()
	// Even corrupt or crash-pending V1 data cannot block the active V2 history.
	if err := os.WriteFile(filepath.Join(legacy, fixture(4).Snapshot.RunID+suffix), []byte("invalid inactive V1"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, pending), []byte("inactive pending"), 0600); err != nil {
		t.Fatal(err)
	}
	before := unifiedTree(t, legacy)
	dir := filepath.Join(root, "history-v2")
	v2 := coldFixtureStore(t, dir, &now, ExtendedSchemaVersion)
	// 1 overlaps V1; 6,7,8,9 are V2-only (including prior valid imports).
	for _, i := range []int{1, 6, 7, 8, 9} {
		if err := v2.AppendExtended(fixture(i), nil, nil); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Second)
	}
	v2.Close()
	canonicalBefore := unifiedTree(t, dir)
	for restart := 0; restart < 2; restart++ {
		s := BeginUnifiedContext(ctx, root, true, nil, key)
		s.ValidateStartup(ctx)
		st := s.Status()
		if st.EngineVersion != 3 || st.CanonicalSource != "history-v2" || st.LegacyV1Policy != "ignored" || st.State != "ready" || st.Records != 5+restart || st.ColdRecords != 2 || st.StartupFullChecks != 0 {
			t.Fatalf("unexpected canonical state %+v", st)
		}
		_, rows := exported(t, s)
		for _, r := range rows {
			for _, i := range []int{2, 3, 4, 5} {
				if r.Batch.Snapshot.RunID == fixture(i).Snapshot.RunID {
					t.Fatal("V1-only run imported")
				}
			}
		}
		window, err := s.DiagnosticWindow(ctx, []string{fixture(1).Snapshot.RunID, fixture(6).Snapshot.RunID, fixture(3).Snapshot.RunID})
		if err != nil || len(window.Records) != 2 || window.Missing[fixture(3).Snapshot.RunID] == "" {
			t.Fatalf("canonical window %+v %v", window, err)
		}
		q := SamplePageRequest{Kind: "topology", MasterID: fixture(1).Snapshot.MasterID, DeviceID: fixture(1).Snapshot.MasterID, From: testTime.Add(-time.Hour), To: testTime.Add(time.Hour)}
		page, err := s.SamplePage(ctx, q)
		if err != nil || len(page.Rows) != 5+restart {
			t.Fatalf("topology %+v %v", page, err)
		}
		if restart == 0 {
			if err := s.AppendExtended(fixture(10), nil, nil); err != nil {
				t.Fatal(err)
			}
		}
		s.Close()
		canonicalAfter := unifiedTree(t, dir)
		for name, digest := range canonicalBefore {
			if strings.HasSuffix(name, suffix) && canonicalAfter[name] != digest {
				t.Fatalf("canonical payload changed: %s", name)
			}
		}
		if !reflect.DeepEqual(before, unifiedTree(t, legacy)) {
			t.Fatal("legacy files modified")
		}
	}
}

func TestUnifiedV2OnlyKeepsArchiveAndRejectsRealConflict(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	now := time.Now().UTC().Add(-time.Hour)
	v1 := Open(filepath.Join(root, "history-v1"))
	zero := 0.0
	first := history2Fixture(1, &zero, nil)
	add(t, v1, first)
	add(t, v1, fixture(3))
	v1.Close()
	archive := filepath.Join(root, "history-rollup-v1")
	v2 := openWithArchive(filepath.Join(root, "history-v2"), Limits{Days: 30, Records: 1, Bytes: 8 << 20}, func() time.Time { return now }, ExtendedSchemaVersion, archive)
	collector := history2Width(first, "80 MHz")
	if err := v2.AppendExtended(first, collector, nil); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	if err := v2.AppendExtended(fixture(2), nil, nil); err != nil {
		t.Fatal(err)
	}
	v2.Close()
	before := unifiedTree(t, archive)
	s := BeginUnifiedContext(ctx, root, false, nil, nil)
	defer s.Close()
	s.ValidateStartup(ctx)
	st := s.Status()
	if st.State != "ready" || st.Records != 1 || st.Archive.State != "ready" || st.Archive.Runs != 2 {
		t.Fatalf("canonical archive %+v %+v", st, st.Archive)
	}
	if _, err := s.ExportRecent(); err != nil {
		t.Fatal(err)
	}
	// Use a deterministic query clock relative to the fixture observations.
	s.now = func() time.Time { return testTime.Add(time.Hour) }
	archived, err := s.Range(ctx, RangeRequest{Kind: "archive_legacy", Window: "90d"})
	if err != nil || !archived.Archived || archived.Scanned != 2 || len(archived.Catalog) == 0 {
		t.Fatalf("archive query %+v %v", archived, err)
	}
	// An already archived V2 run must remain a duplicate, not be imported again.
	if err := s.AppendExtended(first, collector, nil); err != nil || s.Status().LastWrite != "duplicate" || s.Status().Records != 1 {
		t.Fatal("archive duplicate not recognized", err)
	}
	if !reflect.DeepEqual(before, unifiedTree(t, archive)) {
		t.Fatal("archive changed")
	}
	if err := s.AppendExtended(first, history2Width(first, "20 MHz"), nil); err == nil || s.Status().State != "blocked" {
		t.Fatal("actual V2 conflict was accepted")
	}
}

func TestUnifiedV2OnlyDoesNotBypassCanonicalCorruption(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	v2 := OpenExtended(filepath.Join(root, "history-v2"))
	if err := v2.AppendExtended(fixture(1), nil, nil); err != nil {
		t.Fatal(err)
	}
	v2.Close()
	if err := os.WriteFile(filepath.Join(root, "history-v2", fixture(1).Snapshot.RunID+suffix), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	s := BeginUnifiedContext(ctx, root, false, nil, nil)
	defer s.Close()
	s.ValidateStartup(ctx)
	if s.Status().State != "blocked" {
		t.Fatal("corrupt V2 accepted")
	}
	if _, err := s.ExportRecent(); err == nil {
		t.Fatal("corrupt V2 exposed")
	}
}

func TestUnifiedV2OnlyCorruptArchiveNotExposed(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	raw := filepath.Join(root, "history-v2")
	archive := filepath.Join(root, "history-rollup-v1")
	v2 := OpenExtended(raw)
	if err := v2.AppendExtended(fixture(1), nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := v2.BuildArchive(ctx); err != nil {
		t.Fatal(err)
	}
	v2.Close()
	file := filepath.Join(archive, fixture(1).Snapshot.RunID+archiveSuffix)
	if err := os.WriteFile(file, []byte("corrupt archive"), 0600); err != nil {
		t.Fatal(err)
	}
	before := unifiedTree(t, raw)
	s := BeginUnifiedContext(ctx, root, false, nil, nil)
	defer s.Close()
	s.ValidateStartup(ctx)
	st := s.Status()
	if st.Archive == nil || st.Archive.State != "blocked" {
		t.Fatalf("archive corruption not detected %+v", st)
	}
	if _, err := s.Range(ctx, RangeRequest{Kind: "archive_legacy", Window: "90d"}); err == nil {
		t.Fatal("corrupt archive exposed")
	}
	if !reflect.DeepEqual(before, unifiedTree(t, raw)) {
		t.Fatal("canonical raw changed on archive corruption")
	}
}
