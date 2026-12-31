package history

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func coldFixtureStore(t *testing.T, dir string, now *time.Time, schema int) *Store {
	t.Helper()
	s := beginOpenMode(context.Background(), dir, Limits{Days: 30, Records: 3, Bytes: 128 << 20}, func() time.Time { return *now }, schema, "", true)
	s.EnableQualifiedStartupCache(bytes.Repeat([]byte{7}, 32))
	s.ValidateStartup(context.Background())
	ready(t, s)
	return s
}
func TestColdRetentionRestartAndCursor(t *testing.T) {
	for _, schema := range []int{SchemaVersion, ExtendedSchemaVersion} {
		t.Run(string(rune('0'+schema)), func(t *testing.T) {
			dir := t.TempDir()
			now := testTime
			s := coldFixtureStore(t, dir, &now, schema)
			for i := 1; i <= 12; i++ {
				now = testTime.Add(time.Duration(i) * time.Hour)
				b := fixture(i)
				var err error
				if schema == SchemaVersion {
					err = s.Append(b)
				} else {
					err = s.AppendExtended(b, nil, nil)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			v := s.Status()
			if v.Records != 12 || v.ColdRecords != 9 || len(s.entries) != 3 {
				t.Fatalf("unexpected retention %+v", v)
			}
			id := fixture(1).Snapshot.RunID
			e, found, err := s.cold.lookup(id)
			if err != nil || !found {
				t.Fatal(err)
			}
			before, err := os.ReadFile(e.coldPath)
			if err != nil {
				t.Fatal(err)
			}
			s.Close()
			s = coldFixtureStore(t, dir, &now, schema)
			defer s.Close()
			v = s.Status()
			if v.Records != 12 || v.ColdRecords != 9 || len(s.entries) != 3 {
				t.Fatalf("restart %+v", v)
			}
			e, found, err = s.cold.lookup(id)
			if err != nil || !found {
				t.Fatal(err)
			}
			after, _ := os.ReadFile(e.coldPath)
			if !bytes.Equal(before, after) {
				t.Fatal("cold data changed")
			}
			if schema == SchemaVersion {
				if err := s.Append(fixture(1)); err != nil || s.Status().LastWrite != "duplicate" {
					t.Fatal("old duplicate rejected", err)
				}
				q := SamplePageRequest{Kind: "topology", MasterID: fixture(1).Snapshot.MasterID, DeviceID: fixture(1).Snapshot.MasterID, From: testTime.Add(-time.Hour), To: now}
				p, err := s.SamplePage(context.Background(), q)
				if err != nil || p.Complete || len(p.Rows) != 6 {
					t.Fatalf("page %+v %v", p, err)
				}
				q.Before = p.Next
				p2, err := s.SamplePage(context.Background(), q)
				if err != nil || !p2.Complete || len(p2.Rows) != 6 || p2.Rows[5].RunID != id {
					t.Fatalf("second page %+v %v", p2, err)
				}
			}
			out, err := s.DiagnosticWindow(context.Background(), []string{id})
			if err != nil || len(out.Records) != 1 {
				t.Fatalf("diag %+v %v", out, err)
			}
			if err := os.WriteFile(e.coldPath, []byte("broken"), 0600); err != nil {
				t.Fatal(err)
			}
			out, err = s.DiagnosticWindow(context.Background(), []string{id})
			if err != nil || len(out.Records) != 0 || out.Missing[id] == "" {
				t.Fatalf("corruption not reported %+v %v", out, err)
			}
		})
	}
}
func TestColdInterruptedLinkRecovery(t *testing.T) {
	dir := t.TempDir()
	now := testTime
	s := coldFixtureStore(t, dir, &now, SchemaVersion)
	add(t, s, fixture(1))
	e := s.entries[0]
	day := e.at.UTC().Format(coldDayFormat)
	p := filepath.Join(s.cold.dir, day)
	if err := os.MkdirAll(p, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(s.entryPath(e), filepath.Join(p, s.cold.name(e))); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = coldFixtureStore(t, dir, &now, SchemaVersion)
	defer s.Close()
	if s.Status().Records != 1 || s.Status().ColdRecords != 1 || len(s.entries) != 0 {
		t.Fatalf("duplicate or lost record %+v", s.Status())
	}
	if _, found, err := s.cold.lookup(e.id); err != nil || !found {
		t.Fatalf("pointer not repaired %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, e.id+suffix)); !os.IsNotExist(err) {
		t.Fatal("hot duplicate remains")
	}
}
func TestColdExpiredRecordAndBudget(t *testing.T) {
	dir := t.TempDir()
	now := testTime
	s := coldFixtureStore(t, dir, &now, SchemaVersion)
	for i := 1; i <= 4; i++ {
		now = testTime.Add(time.Duration(i) * time.Hour)
		add(t, s, fixture(i))
	}
	now = now.AddDate(0, 0, 366)
	add(t, s, fixture(5))
	if s.Status().ColdRecords != 0 || s.Status().Records != 1 {
		t.Fatalf("expired %+v", s.Status())
	}
	s.Close()
	root := t.TempDir()
	b := NewStorageBudget(context.Background(), root)
	defer budgets.Delete(root)
	b.limit = 10
	done, err := ReserveFileWrite(filepath.Join(root, "one"), 9)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReserveFileWrite(filepath.Join(root, "two"), 2); err == nil {
		t.Fatal("shared limit exceeded")
	}
	done(false)
	if _, err := ReserveFileWrite(filepath.Join(root, "two"), 2); err != nil {
		t.Fatal(err)
	}
}

func TestColdSummaryMatchesValidatedSortedDay(t *testing.T) {
	dir := t.TempDir()
	now := testTime
	s := coldFixtureStore(t, dir, &now, SchemaVersion)
	defer s.Close()
	for i := 1; i <= 12; i++ {
		now = testTime.Add(time.Duration(i) * time.Minute)
		add(t, s, fixture(i))
	}
	for _, day := range s.cold.days {
		rows, err := s.cold.loadDay(context.Background(), day.name)
		if err != nil || len(rows) == 0 {
			t.Fatal(err)
		}
		got, err := s.cold.summarizeDay(context.Background(), day.name)
		if err != nil || got != day {
			t.Fatalf("summary mismatch: %+v / %+v: %v", got, day, err)
		}
		if got.oldest != rows[0].at || got.newest != rows[len(rows)-1].at {
			t.Fatal("summary time bounds differ from sorted read")
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := s.cold.summarizeDay(ctx, day.name); err == nil {
			t.Fatal("cancelled scan succeeded")
		}
	}
}
