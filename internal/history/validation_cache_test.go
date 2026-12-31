package history

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func cacheStore(dir string, schema int, key []byte, rev string) *Store {
	s := beginOpen(context.Background(), dir, DefaultLimits(), func() time.Time { return testTime }, schema, "")
	s.EnableStartupCache(key, rev)
	return s
}
func TestValidationCacheWarmAndFallback(t *testing.T) {
	for _, schema := range []int{SchemaVersion, ExtendedSchemaVersion} {
		t.Run(string(rune('0'+schema)), func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "history")
			key := bytes.Repeat([]byte{7}, 32)
			s := cacheStore(dir, schema, key, "build1")
			s.ValidateStartup(context.Background())
			for i := 1; i <= 3; i++ {
				r := Record{Version: schema, Batch: fixture(i)}
				if schema == ExtendedSchemaVersion {
					zero := 0.0
					r.Batch = history2Fixture(i, &zero, nil)
					r.Collector = history2Width(r.Batch, "80 MHz")
				}
				if err := s.appendRecord(r); err != nil {
					t.Fatal(err)
				}
			}
			s.Close()
			s = cacheStore(dir, schema, key, "build1")
			s.ValidateStartup(context.Background())
			if st := s.Status(); st.State != "ready" || st.StartupCacheHits != 3 || st.StartupFullChecks != 0 || st.Records != 3 {
				t.Fatal(st)
			}
			if err := s.appendRecord(Record{Version: schema, Batch: fixture(4)}); err != nil {
				t.Fatal(err)
			}
			// Simulate process death before a clean cache checkpoint.
			s.cache.dirty = false
			s.Close()
			s = cacheStore(dir, schema, key, "build1")
			s.ValidateStartup(context.Background())
			if st := s.Status(); st.State != "ready" || st.StartupCacheHits != 3 || st.StartupFullChecks != 1 || st.Records != 4 {
				t.Fatal(st)
			}
			s.Close()
			// Invalid cache doesn't make good history inaccessible.
			path := dir + ".validation-cache"
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			raw[len(raw)-1] ^= 1
			if err = os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			s = cacheStore(dir, schema, key, "build1")
			s.ValidateStartup(context.Background())
			if st := s.Status(); st.State != "ready" || st.StartupCacheHits != 0 || st.StartupFullChecks != 4 {
				t.Fatal(st)
			}
			s.Close()
			s = cacheStore(dir, schema, key, "build2")
			s.ValidateStartup(context.Background())
			if st := s.Status(); st.State != "ready" || st.StartupCacheHits != 0 || st.StartupFullChecks != 4 {
				t.Fatal(st)
			}
			s.Close()
			s = cacheStore(dir, schema, bytes.Repeat([]byte{8}, 32), "build2")
			s.ValidateStartup(context.Background())
			if st := s.Status(); st.State != "ready" || st.StartupCacheHits != 0 || st.StartupFullChecks != 4 {
				t.Fatal(st)
			}
			s.Close()
		})
	}
}
func TestValidationCacheDetectsChangedRecord(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "history")
	key := bytes.Repeat([]byte{7}, 32)
	s := cacheStore(dir, SchemaVersion, key, "build")
	s.ValidateStartup(context.Background())
	if err := s.Append(fixture(1)); err != nil {
		t.Fatal(err)
	}
	s.Close()
	path := filepath.Join(dir, fixture(1).Snapshot.RunID+suffix)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)/2] ^= 1
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	s = cacheStore(dir, SchemaVersion, key, "build")
	defer s.Close()
	s.ValidateStartup(context.Background())
	if st := s.Status(); st.State != "blocked" || st.Error != "history_record_corrupt" {
		t.Fatal(st)
	}
	actual, _ := os.ReadFile(path)
	if !bytes.Equal(data, actual) {
		t.Fatal("corrupt bytes modified")
	}
}
func TestRecentTypedWindowEquivalenceAndCorruption(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "history")
	s := cacheStore(dir, SchemaVersion, bytes.Repeat([]byte{1}, 32), "build")
	s.ValidateStartup(context.Background())
	defer s.Close()
	for i := 1; i <= 25; i++ {
		if err := s.Append(fixture(i)); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := s.ExportRecent()
	if err != nil {
		t.Fatal(err)
	}
	var exported Export
	if err = json.Unmarshal(raw, &exported); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		got, truncated, err := s.RecentBatchesContext(context.Background())
		if err != nil || truncated != exported.Truncated || len(got) != len(exported.Records) {
			t.Fatal(err, len(got), truncated)
		}
		for n, b := range got {
			var r Record
			if err = json.Unmarshal(exported.Records[n], &r); err != nil {
				t.Fatal(err)
			}
			x, _ := json.Marshal(b)
			y, _ := json.Marshal(r.Batch)
			if !bytes.Equal(x, y) {
				t.Fatal("window differs")
			}
		}
	}
	if len(s.recent) == 0 || len(s.recent) > exportLimit {
		t.Fatal("cache bounds")
	}
	path := filepath.Join(dir, fixture(25).Snapshot.RunID+suffix)
	data, _ := os.ReadFile(path)
	data[len(data)/2] ^= 1
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.RecentBatchesContext(context.Background()); err == nil || s.Status().State != "blocked" {
		t.Fatal("cached batch accepted corrupt file")
	}
}

func TestValidationCachePeriodicCheckpoint(t *testing.T) {
	for _, schema := range []int{SchemaVersion, ExtendedSchemaVersion} {
		t.Run(string(rune('0'+schema)), func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "history")
			key := bytes.Repeat([]byte{7}, 32)
			s := cacheStore(dir, schema, key, "build")
			clock := testTime
			s.cache.clock = func() time.Time { return clock }
			s.ValidateStartup(context.Background())
			// No checkpoint before the interval, even if dirty.
			if err := s.appendRecord(Record{Version: schema, Batch: fixture(1)}); err != nil {
				t.Fatal(err)
			}
			if len(s.loadValidationCache()) != 0 || !s.Status().CacheDirty {
				t.Fatal("unexpected checkpoint")
			}
			clock = clock.Add(9 * time.Minute)
			if err := s.appendRecord(Record{Version: schema, Batch: fixture(2)}); err != nil {
				t.Fatal(err)
			}
			if len(s.loadValidationCache()) != 0 {
				t.Fatal("checkpoint too early")
			}
			clock = clock.Add(time.Minute)
			if err := s.appendRecord(Record{Version: schema, Batch: fixture(3)}); err != nil {
				t.Fatal(err)
			}
			if st := s.Status(); len(s.loadValidationCache()) != 3 || st.CacheDirty || st.CacheLastCheckpointAt == nil || !st.CacheLastCheckpointAt.Equal(clock) {
				t.Fatal(st)
			}
			clock = clock.Add(time.Minute)
			if err := s.appendRecord(Record{Version: schema, Batch: fixture(4)}); err != nil {
				t.Fatal(err)
			}
			// Simulated crash during a new checkpoint: committed raw record and
			// partially written temporary manifest survive, previous snapshot remains.
			if err := os.WriteFile(s.cachePath()+".pending", []byte("partial"), 0600); err != nil {
				t.Fatal(err)
			}
			// Simulated crash: leave the committed raw record but not its cache entry.
			s.cache.dirty = false
			s.Close()
			s = cacheStore(dir, schema, key, "build")
			defer s.Close()
			s.ValidateStartup(context.Background())
			if st := s.Status(); st.State != "ready" || st.StartupCacheHits != 3 || st.StartupFullChecks != 1 || st.Records != 4 {
				t.Fatal(st)
			}
		})
	}
}

func TestValidationCachePeriodicFailureRetryAndShutdown(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "history")
	key := bytes.Repeat([]byte{7}, 32)
	s := cacheStore(dir, SchemaVersion, key, "build")
	clock := testTime
	s.cache.clock = func() time.Time { return clock }
	s.ValidateStartup(context.Background())
	// A non-regular reserved temp path must not be removed or overwrite history.
	tmp := s.cachePath() + ".pending"
	if err := os.Mkdir(tmp, 0700); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(10 * time.Minute)
	if err := s.Append(fixture(1)); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(); st.State != "ready" || st.LastWrite != "saved" || st.StartupCacheState != "write_failed" || !st.CacheDirty || st.CacheLastCheckpointAt == nil || !st.CacheLastCheckpointAt.Equal(testTime) {
		t.Fatal(st)
	}
	if err := os.Remove(tmp); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(time.Minute)
	if err := s.Append(fixture(2)); err != nil {
		t.Fatal(err)
	}
	if len(s.loadValidationCache()) != 0 {
		t.Fatal("unexpected retry")
	}
	clock = clock.Add(9 * time.Minute)
	if err := s.Append(fixture(3)); err != nil {
		t.Fatal(err)
	}
	if len(s.loadValidationCache()) != 3 || s.Status().CacheDirty {
		t.Fatal("retry failed")
	}
	if err := s.Append(fixture(4)); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = cacheStore(dir, SchemaVersion, key, "build")
	defer s.Close()
	s.ValidateStartup(context.Background())
	if st := s.Status(); st.StartupCacheHits != 4 || st.StartupFullChecks != 0 || st.Records != 4 {
		t.Fatal(st)
	}
}

func TestValidationCacheQualifiedPredecessor(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "history")
	key := bytes.Repeat([]byte{7}, 32)
	s := cacheStore(dir, SchemaVersion, key, "old-qualified")
	s.ValidateStartup(context.Background())
	if err := s.Append(fixture(1)); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = beginOpen(context.Background(), dir, DefaultLimits(), func() time.Time { return testTime }, SchemaVersion, "")
	s.EnableStartupCache(key, "new", "old-qualified")
	s.ValidateStartup(context.Background())
	if st := s.Status(); st.State != "ready" || st.StartupCacheHits != 1 || st.StartupFullChecks != 0 {
		t.Fatal(st)
	}
	// The new snapshot must be signed with the current revision, not the old.
	raw, err := os.ReadFile(s.cachePath())
	if err != nil || !bytes.HasPrefix(raw, s.cacheHeaderFor("new")) {
		t.Fatal("revision not migrated", err)
	}
	s.Close()
	s = cacheStore(dir, SchemaVersion, key, "new")
	defer s.Close()
	s.ValidateStartup(context.Background())
	if st := s.Status(); st.StartupCacheHits != 1 || st.StartupFullChecks != 0 {
		t.Fatal(st)
	}
}

// Exercise the actual production policy, not a test-only revision string.
func TestQualifiedStartupCacheAcrossUpgrades(t *testing.T) {
	for _, schema := range []int{SchemaVersion, ExtendedSchemaVersion} {
		for _, legacy := range []string{
			"0.8.2:d1ddbda9c538b896e3bf36b687cf66f5e8bba38f",
			"0.8.3:4e8801bb95ec75a0300442e318a9fd82d25b4a31",
			"0.9.0:f1a57451d7a89a9c308bd6a376631fe286aef62b",
			"0.9.0:a74d1b7c7c38d21e557f074eafa1efa300575839",
			"0.9.1:52e8cedde17949127925cbe75094539efe729584",
			"0.9.1:unqualified",
		} {
			t.Run(string(rune('0'+schema))+"/"+legacy, func(t *testing.T) {
				dir := filepath.Join(t.TempDir(), "history")
				key := bytes.Repeat([]byte{7}, 32)
				s := cacheStore(dir, schema, key, legacy)
				s.ValidateStartup(context.Background())
				if err := s.appendRecord(Record{Version: schema, Batch: fixture(1)}); err != nil {
					t.Fatal(err)
				}
				s.Close()
				s = beginOpen(context.Background(), dir, DefaultLimits(), func() time.Time { return testTime }, schema, "")
				s.EnableQualifiedStartupCache(key)
				s.ValidateStartup(context.Background())
				want, reason := 1, "qualified_predecessor"
				if legacy == "0.9.1:unqualified" {
					want, reason = 0, "contract_mismatch"
				}
				if st := s.Status(); st.State != "ready" || st.StartupCacheHits != want || st.StartupFullChecks != 1-want || st.StartupCacheLoadReason != reason {
					t.Fatal(st)
				}
				s.Close()
				// Stable manifest survives subsequent application builds.
				s = beginOpen(context.Background(), dir, DefaultLimits(), func() time.Time { return testTime }, schema, "")
				s.EnableQualifiedStartupCache(key)
				s.ValidateStartup(context.Background())
				if st := s.Status(); st.State != "ready" || st.StartupCacheHits != 1 || st.StartupFullChecks != 0 || st.StartupCacheLoadReason != "contract_match" {
					t.Fatal(st)
				}
				s.Close()
			})
		}
	}
}

func TestQualifiedCacheRejectsTamperAndChangedContract(t *testing.T) {
	for _, schema := range []int{SchemaVersion, ExtendedSchemaVersion} {
		t.Run(string(rune('0'+schema)), func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "history")
			key := bytes.Repeat([]byte{7}, 32)
			s := cacheStore(dir, schema, key, "0.9.1:52e8cedde17949127925cbe75094539efe729584")
			s.ValidateStartup(context.Background())
			if err := s.appendRecord(Record{Version: schema, Batch: fixture(1)}); err != nil {
				t.Fatal(err)
			}
			s.Close()
			raw, err := os.ReadFile(s.cachePath())
			if err != nil {
				t.Fatal(err)
			}
			raw[len(raw)-1] ^= 1
			if err := os.WriteFile(s.cachePath(), raw, 0600); err != nil {
				t.Fatal(err)
			}
			s = beginOpen(context.Background(), dir, DefaultLimits(), func() time.Time { return testTime }, schema, "")
			s.EnableQualifiedStartupCache(key)
			s.ValidateStartup(context.Background())
			if st := s.Status(); st.State != "ready" || st.StartupCacheHits != 0 || st.StartupFullChecks != 1 || st.StartupCacheLoadReason != "authentication_failed" {
				t.Fatal(st)
			}
			s.Close()
			s = cacheStore(dir, schema, key, "changed-contract")
			s.ValidateStartup(context.Background())
			if st := s.Status(); st.State != "ready" || st.StartupCacheHits != 0 || st.StartupFullChecks != 1 || st.StartupCacheLoadReason != "contract_mismatch" {
				t.Fatal(st)
			}
			s.Close()
		})
	}
}
