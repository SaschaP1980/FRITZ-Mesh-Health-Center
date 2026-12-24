package history

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

var testTime = time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

func fixture(n int) telemetry.Batch {
	at := testTime.Add(time.Duration(n) * time.Second)
	zero := 0.0
	master := "dev-" + strings.Repeat("a", 24)
	return telemetry.Batch{
		Snapshot: telemetry.Snapshot{
			SchemaVersion: 1, RunID: fmt.Sprintf("%032x", n), SourceCommit: strings.Repeat("b", 40),
			RunStatus: "complete", StartedAt: at.Add(-time.Second), EndedAt: at.Add(time.Second),
			AcquiredAt: &at, Freshness: "unknown", Source: "manufacturer_mesh_schema", MeshSchema: "9.5",
			SchemaCoverage: "observed_subset", Status: "available", MasterID: master, TopologyID: strings.Repeat("c", 64),
			Devices: []telemetry.Device{{ID: master, Role: "master", Reachability: model.VerifiedRead}},
			Series: []telemetry.Series{{ID: strings.Repeat("d", 64), Metric: "channel_utilization", Unit: "percent", Status: model.VerifiedRead,
				Value: &zero, Quality: "reported", Observations: []telemetry.Observation{{DeviceID: master, Status: model.VerifiedRead, Value: &zero}}},
				{ID: strings.Repeat("e", 64), Metric: "rsni", Status: model.Unknown, Quality: "unavailable"}},
		},
		ComparisonStatus: "baseline", Events: []telemetry.Event{},
	}
}

func failed(n int) telemetry.Batch {
	b := fixture(n)
	x := &b.Snapshot
	x.RunStatus, x.Status, x.Reason = "failed", "unavailable", "no_complete_snapshot"
	x.AcquiredAt, x.Devices, x.Series = nil, nil, nil
	x.MasterID, x.TopologyID = "", ""
	b.ComparisonStatus = "snapshot_unavailable"
	return b
}

func ready(t *testing.T, s *Store) {
	t.Helper()
	if v := s.Status(); v.State != "ready" || v.Error != "" {
		t.Fatalf("store not ready: %+v", v)
	}
}

func add(t *testing.T, s *Store, b telemetry.Batch) {
	t.Helper()
	if err := s.Append(b); err != nil {
		t.Fatal(err)
	}
}

func exported(t *testing.T, s *Store) (Export, []Record) {
	t.Helper()
	raw, err := s.ExportRecent()
	if err != nil || len(raw) > exportBytes {
		t.Fatalf("export failed: %v", err)
	}
	var out Export
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	records := []Record{}
	for _, raw := range out.Records {
		var r Record
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		records = append(records, r)
	}
	return out, records
}

func TestHistoryRestartAndEvidence(t *testing.T) {
	dir := t.TempDir()
	now := testTime
	s := open(dir, DefaultLimits(), func() time.Time { return now })
	defer s.Close()
	ready(t, s)
	if s.Status().Records != 0 {
		t.Fatal("fresh M02 upgrade not empty")
	}
	a := fixture(1)
	add(t, s, a)
	add(t, s, a)
	if v := s.Status(); v.Records != 1 || v.LastWrite != "duplicate" || v.Bytes == 0 {
		t.Fatalf("duplicate stored: %+v", v)
	}
	now = now.Add(time.Second)
	b := fixture(2)
	b.Snapshot.Devices = append(b.Snapshot.Devices, telemetry.Device{ID: "dev-" + strings.Repeat("b", 24), Role: "slave", ParentID: a.Snapshot.MasterID})
	b = telemetry.Compare(&a.Snapshot, b.Snapshot)
	if len(b.Events) != 1 {
		t.Fatal("fixture event absent")
	}
	add(t, s, b)
	now = now.Add(time.Second)
	add(t, s, failed(3))
	s.Close()
	// Interrupted uncommitted write is discarded only on validated startup.
	if err := os.WriteFile(filepath.Join(dir, pending), []byte("incomplete"), 0600); err != nil {
		t.Fatal(err)
	}
	s = open(dir, DefaultLimits(), func() time.Time { return now })
	defer s.Close()
	ready(t, s)
	if _, err := os.Lstat(filepath.Join(dir, pending)); !os.IsNotExist(err) {
		t.Fatal("pending file retained")
	}
	out, records := exported(t, s)
	if out.Truncated || out.Status.Records != 3 || len(records) != 3 || records[0].Batch.Snapshot.RunID != a.Snapshot.RunID || records[1].Batch.PreviousRunID != a.Snapshot.RunID || len(records[1].Batch.Events) != 1 || records[2].Batch.Snapshot.Status != "unavailable" {
		t.Fatalf("restart history lost: %+v", out.Status)
	}
	for i, expected := range []telemetry.Batch{a, b, failed(3)} {
		if batchDigest(records[i].Batch) != batchDigest(expected) {
			t.Fatal("measurement or event semantics changed")
		}
	}
	zero := records[0].Batch.Snapshot.Series[0].Value
	if zero == nil || *zero != 0 || records[0].Batch.Snapshot.Series[1].Value != nil {
		t.Fatal("unknown/zero semantics lost")
	}
}

func TestHistoryLockChild(t *testing.T) {
	dir := os.Getenv("FMHC_HISTORY_TEST_LOCK_DIR")
	if dir == "" {
		return
	}
	s := Open(dir)
	defer s.Close()
	if s.Status().State != "blocked" || s.Status().Error != "history_locked_or_unavailable" {
		t.Fatal("second process acquired exclusive history")
	}
}

func TestHistoryProcessLock(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	defer s.Close()
	ready(t, s)
	cmd := exec.Command(os.Args[0], "-test.run=^TestHistoryLockChild$")
	cmd.Env = append(os.Environ(), "FMHC_HISTORY_TEST_LOCK_DIR="+dir)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("lock subprocess failed: %v %s", err, b)
	}
	s.Close()
	again := Open(dir)
	defer again.Close()
	ready(t, again)
}

func TestHistoryRetention(t *testing.T) {
	now := testTime
	clock := func() time.Time { return now }
	dir := t.TempDir()
	limits := Limits{Days: 2, Records: 2, Bytes: 1 << 20}
	s := open(dir, limits, clock)
	defer s.Close()
	for i := 1; i <= 3; i++ {
		now = now.Add(time.Hour)
		add(t, s, fixture(i))
	}
	out, rec := exported(t, s)
	if out.Status.Records != 2 || out.Status.Pruned != 1 || rec[0].Batch.Snapshot.RunID != fixture(2).Snapshot.RunID {
		t.Fatal("oldest-first record cap failed")
	}
	s.Close()
	now = now.AddDate(0, 0, 3)
	s = open(dir, limits, clock)
	defer s.Close()
	ready(t, s)
	if v := s.Status(); v.Records != 0 || v.Bytes != 0 || v.Pruned != 2 {
		t.Fatalf("age retention on restart failed: %+v", v)
	}
	now = testTime
	one, err := encodeRecord(Record{Version: 1, StoredAt: now, Batch: fixture(1)})
	if err != nil {
		t.Fatal(err)
	}
	two, err := encodeRecord(Record{Version: 1, StoredAt: now.Add(time.Second), Batch: fixture(2)})
	if err != nil {
		t.Fatal(err)
	}
	cap := int64(max(len(one), len(two)))
	bounded := open(t.TempDir(), Limits{Days: 30, Records: 10, Bytes: cap}, clock)
	defer bounded.Close()
	add(t, bounded, fixture(1))
	now = now.Add(time.Second)
	add(t, bounded, fixture(2))
	out, rec = exported(t, bounded)
	if out.Status.Bytes > cap || out.Status.Records != 1 || rec[0].Batch.Snapshot.RunID != fixture(2).Snapshot.RunID {
		t.Fatal("byte cap failed")
	}
}

func TestHistoryConflictAndAtomicFailure(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	defer s.Close()
	b := fixture(1)
	add(t, s, b)
	path := filepath.Join(dir, b.Snapshot.RunID+suffix)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	conflict := b
	conflict.ComparisonStatus = "compared"
	if err := s.Append(conflict); err == nil || s.Status().Error != "history_run_id_conflict" {
		t.Fatal("conflicting duplicate accepted")
	}
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) {
		t.Fatal("conflicting duplicate overwrote record")
	}
	s.Close()
	s = Open(dir)
	defer s.Close()
	ready(t, s)
	if err := os.Mkdir(filepath.Join(dir, pending), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.Append(fixture(2)); err == nil || s.Status().LastWrite != "not_saved" {
		t.Fatal("write failure presented as success")
	}
	if _, err := os.Lstat(filepath.Join(dir, fixture(2).Snapshot.RunID+suffix)); !os.IsNotExist(err) {
		t.Fatal("uncommitted record published")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != string(before) {
		t.Fatal("prior record modified")
	}
}

func TestHistoryCorruptionAndFutureSchemaPreserved(t *testing.T) {
	for _, future := range []bool{false, true} {
		dir := t.TempDir()
		s := Open(dir)
		b := fixture(1)
		add(t, s, b)
		s.Close()
		path := filepath.Join(dir, b.Snapshot.RunID+suffix)
		raw := []byte("broken record")
		want := "history_record_corrupt"
		if future {
			var err error
			raw, err = encodeRecord(Record{Version: 2, StoredAt: testTime, Batch: b})
			if err != nil {
				t.Fatal(err)
			}
			want = "history_schema_unsupported"
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		s = Open(dir)
		defer s.Close()
		if v := s.Status(); v.State != "blocked" || v.Error != want {
			t.Fatalf("invalid record accepted: %+v", v)
		}
		if err := s.Append(fixture(2)); err == nil {
			t.Fatal("write to damaged history accepted")
		}
		if _, err := s.ExportRecent(); err == nil {
			t.Fatal("corrupt history exported")
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != string(raw) {
			t.Fatal("invalid record silently changed")
		}
	}
}

func TestHistoryExportBoundedAndRuntimeIntegrity(t *testing.T) {
	dir := t.TempDir()
	now := testTime
	s := open(dir, DefaultLimits(), func() time.Time { return now })
	defer s.Close()
	for i := 1; i <= 22; i++ {
		now = now.Add(time.Second)
		add(t, s, fixture(i))
	}
	out, rec := exported(t, s)
	if !out.Truncated || out.Status.Records != 22 || len(rec) != 20 || rec[0].Batch.Snapshot.RunID != fixture(3).Snapshot.RunID {
		t.Fatal("bounded export incorrect")
	}
	path := filepath.Join(dir, fixture(22).Snapshot.RunID+suffix)
	if err := os.WriteFile(path, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ExportRecent(); err == nil || s.Status().State != "blocked" {
		t.Fatal("runtime corruption exported")
	}
	large := open(t.TempDir(), DefaultLimits(), func() time.Time { return now })
	defer large.Close()
	for i := 1; i <= 6; i++ {
		now = now.Add(time.Second)
		b := fixture(i)
		b.Snapshot.Series[0].Observations[0].Limits = strings.Repeat("x", 1500000)
		add(t, large, b)
	}
	out, rec = exported(t, large)
	if !out.Truncated || len(rec) != 5 || out.Status.Records != 6 {
		t.Fatal("export byte cap failed")
	}
}

func TestStartupAppendAndIntegrity(t *testing.T) {
	dir := t.TempDir()
	now := func() time.Time { return testTime }
	s := open(dir, DefaultLimits(), now)
	add(t, s, fixture(1))
	s.Close()
	s = beginOpen(context.Background(), dir, DefaultLimits(), now, SchemaVersion, "")
	defer s.Close()
	if st := s.Status(); st.State != "validating" || !st.AppendReady || st.StartupTotal != 1 {
		t.Fatalf("%+v", st)
	}
	if _, err := s.ExportRecent(); err == nil {
		t.Fatal("unvalidated history exported")
	}
	add(t, s, fixture(2))
	s.ValidateStartup(context.Background())
	ready(t, s)
	_, r := exported(t, s)
	if len(r) != 2 {
		t.Fatalf("lost records: %d", len(r))
	}
}

func TestStartupCorruptionPreservesNewRecord(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, fixture(1).Snapshot.RunID+suffix)
	if err := os.WriteFile(old, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	s := beginOpen(context.Background(), dir, DefaultLimits(), func() time.Time { return testTime }, SchemaVersion, "")
	defer s.Close()
	add(t, s, fixture(2))
	s.ValidateStartup(context.Background())
	if st := s.Status(); st.State != "blocked" || st.Error != "history_record_corrupt" {
		t.Fatalf("%+v", st)
	}
	if _, err := os.Stat(filepath.Join(dir, fixture(2).Snapshot.RunID+suffix)); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(old); err != nil || string(b) != "corrupt" {
		t.Fatal("old data modified")
	}
}

func TestStartupPendingAndCapacity(t *testing.T) {
	dir := t.TempDir()
	limits := Limits{Days: 30, Records: 1, Bytes: 1 << 20}
	now := func() time.Time { return testTime }
	s := open(dir, limits, now)
	add(t, s, fixture(1))
	s.Close()
	if err := os.WriteFile(filepath.Join(dir, pending), []byte("pending"), 0600); err != nil {
		t.Fatal(err)
	}
	s = beginOpen(context.Background(), dir, limits, now, SchemaVersion, "")
	defer s.Close()
	if s.Status().AppendReady {
		t.Fatal("unsafe startup write allowed")
	}
	s.ValidateStartup(context.Background())
	ready(t, s)
	add(t, s, fixture(2))
	_, r := exported(t, s)
	if len(r) != 1 || r[0].Batch.Snapshot.RunID != fixture(2).Snapshot.RunID {
		t.Fatal("retention failed")
	}
}
