package history

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Unified is the V3 engine. Its canonical on-disk records intentionally retain
// the V2 envelope/digest contract (including optional collector and path).
// The legacy directory is never pruned or overwritten by migration.
func BeginUnifiedContext(ctx context.Context, root string, long bool, budget *StorageBudget, key []byte) *Store {
	dir := filepath.Join(root, "history-v2")
	var s *Store
	if long {
		s = BeginOpenLongContext(ctx, dir, true, budget)
	} else {
		s = BeginOpenExtendedContext(ctx, dir)
	}
	s.unified = true
	if len(key) != 0 {
		s.EnableQualifiedStartupCache(key)
	}
	if _, err := os.Lstat(filepath.Join(root, "history-v1")); !os.IsNotExist(err) {
		s.migration.State = "pending"
	}
	return s
}

var errMigrationArchiveOverlap = errors.New("history_migration_archive_conflict")
var errMigrationBatchConflict = errors.New("history_migration_batch_conflict")

type MigrationStatus struct {
	State             string `json:"state"`
	Total             int    `json:"total,omitempty"`
	DurationMS        int64  `json:"duration_ms"`
	ArchiveUnresolved int    `json:"archive_unresolved"`
	BatchConflicts    int    `json:"batch_conflicts"`
	Checked           int    `json:"checked"`
	Matched           int    `json:"matched"`
	Imported          int    `json:"imported"`
	Error             string `json:"error,omitempty"`
	Retired           string `json:"retired_directory,omitempty"`
}

func (s *Store) Unified() bool { return s.unified }

func (s *Store) historicalReadyLocked() bool {
	return s.state == "ready" && (!s.unified || s.migration.State == "" || s.migration.State == "complete")
}

// MigrateLegacy runs once per legacy directory, after canonical validation.
// A crash before retirement is safely retryable: each imported record is
// compared to the canonical record on the next attempt. No source deletion.
func (s *Store) MigrateLegacy(ctx context.Context, key []byte) error {
	s.mu.Lock()
	if !s.unified || s.migration.State == "" || s.migration.State == "complete" {
		s.mu.Unlock()
		return nil
	}
	if s.state != "ready" {
		s.mu.Unlock()
		return errors.New("history_migration_target_unavailable")
	}
	started := time.Now()
	s.migration = MigrationStatus{State: "running"}
	s.mu.Unlock()
	fail := func(err error) error {
		s.mu.Lock()
		s.migration.State = "failed"
		s.migration.Error = err.Error()
		s.migration.DurationMS = time.Since(started).Milliseconds()
		s.mu.Unlock()
		return err
	}
	root := filepath.Dir(s.dir)
	legacy := filepath.Join(root, "history-v1")
	// beginOpen only inventories committed hot names and locks the source;
	// do NOT ValidateStartup: it would apply retention to the original files.
	if !backupDirectory(legacy) {
		return fail(errors.New("history_migration_source_invalid"))
	}
	src := beginOpenMode(ctx, legacy, DefaultLimits(), time.Now, SchemaVersion, "", true)
	defer src.Close()
	if src.state != "validating" {
		return fail(errors.New("history_migration_source_" + src.code))
	}
	var decoder, targetDecoder recordDecoder
	defer decoder.close()
	defer targetDecoder.close()
	buffer := make([]byte, maxCompressed+1)
	s.mu.Lock()
	s.migration.Total = len(src.startup)
	s.mu.Unlock()
	var unresolved error
	hot := map[string][32]byte{}
	migrate := func(e entry, path string, cold bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		data, err := readCompressed(path, buffer)
		if err != nil || int64(len(data)) != e.size {
			return errors.New("history_migration_source_corrupt")
		}
		fp := sha256.Sum256(data)
		if cold && fp != e.compressed {
			return errors.New("history_migration_source_corrupt")
		}
		r, _, err := decoder.decode(data, e.id, SchemaVersion)
		if err != nil || (cold && (!r.StoredAt.Equal(e.at) || !observedAt(r).Equal(e.observed))) {
			return errors.New("history_migration_source_corrupt")
		}
		if cold {
			if prev, ok := hot[e.id]; ok {
				if prev != fp {
					return errors.New("history_migration_source_conflict")
				}
				s.mu.Lock()
				s.migration.Total--
				s.mu.Unlock()
				return nil
			}
		} else {
			hot[e.id] = fp
		}
		matched, err := s.mergeLegacy(r, &targetDecoder)
		if err != nil && !errors.Is(err, errMigrationArchiveOverlap) && !errors.Is(err, errMigrationBatchConflict) {
			return err
		}
		s.mu.Lock()
		s.migration.Checked++
		s.migration.DurationMS = time.Since(started).Milliseconds()
		if errors.Is(err, errMigrationArchiveOverlap) {
			s.migration.ArchiveUnresolved++
			unresolved = err
		} else if errors.Is(err, errMigrationBatchConflict) {
			s.migration.BatchConflicts++
			unresolved = err
		} else if matched {
			s.migration.Matched++
		} else {
			s.migration.Imported++
		}
		s.mu.Unlock()
		return nil
	}
	for _, e := range src.startup {
		if err := migrate(e, filepath.Join(legacy, e.id+suffix), false); err != nil {
			return fail(err)
		}
	}
	coldDir := filepath.Join(legacy, coldName)
	if _, err := os.Lstat(coldDir); !os.IsNotExist(err) {
		if len(key) != 32 || !backupDirectory(coldDir) {
			return fail(errors.New("history_migration_cold_key_or_directory"))
		}
		c := &coldStore{dir: coldDir, key: key, schema: SchemaVersion}
		if err := c.refresh(ctx); err != nil {
			return fail(err)
		}
		s.mu.Lock()
		s.migration.Total += c.count
		s.mu.Unlock()
		for _, day := range c.days {
			rows, err := c.loadDay(ctx, day.name)
			if err != nil {
				return fail(err)
			}
			for _, e := range rows {
				if _, inHot := hot[e.id]; !inHot {
					indexed, found, err := c.lookup(e.id)
					if err != nil || !found || indexed.coldPath != e.coldPath {
						return fail(errors.New("history_migration_cold_index_conflict"))
					}
				}
				if err := migrate(e, e.coldPath, true); err != nil {
					return fail(err)
				}
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	// Keep the entire old source for conflicts/unverifiable overlap. We
	// can still import the remaining provably independent records, without
	// overwriting archived evidence or pretending the migration completed.
	if unresolved != nil {
		return fail(unresolved)
	}
	// Atomic retirement: only after every source record was verified and
	// matched or durably imported. A later old-version run creates a fresh V1
	// source, which can be migrated again without overwriting this copy.
	retired := "history-v1-retired-" + time.Now().UTC().Format("20060102T150405.000000000Z")
	dst := filepath.Join(root, retired)
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		return fail(errors.New("history_migration_retirement_conflict"))
	}
	if err := os.Rename(legacy, dst); err != nil {
		return fail(errors.New("history_migration_retirement_failed"))
	}
	if err := syncDirectory(root); err != nil {
		return fail(errors.New("history_migration_retirement_sync"))
	}
	s.mu.Lock()
	s.migration.State = "complete"
	s.migration.Retired = retired
	s.migration.DurationMS = time.Since(started).Milliseconds()
	s.mu.Unlock()
	return nil
}

func (s *Store) mergeLegacy(r Record, decoder *recordDecoder) (bool, error) {
	s.mu.Lock()
	id := r.Batch.Snapshot.RunID
	var found *entry
	for _, e := range s.entries {
		if e.id == id {
			found = &e
			break
		}
	}
	if found == nil && s.cold != nil {
		e, ok, err := s.cold.lookup(id)
		if err != nil {
			s.mu.Unlock()
			return false, err
		}
		if ok {
			found = &e
		}
	}
	if found != nil {
		other, err := s.verifyWithDecoder(*found, decoder)
		s.mu.Unlock()
		if err != nil {
			return false, err
		}
		if batchDigest(other.Batch) != batchDigest(r.Batch) {
			return false, errMigrationBatchConflict
		}
		return true, nil
	}
	s.mu.Unlock()
	r.Version = ExtendedSchemaVersion
	// Preserve the original storage timestamp, not the migration date.
	return false, s.appendRecord(r)
}
