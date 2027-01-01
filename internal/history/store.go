// Package history stores only normalized, sanitized telemetry batches locally.
// Each run is an immutable, checksummed, compressed record. No device IO.
package history

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

const (
	SchemaVersion = 1
	maxRaw        = 2 << 20
	maxCompressed = 256 << 10
	exportLimit   = 20
	exportBytes   = 8 << 20
	suffix        = ".json.gz"
	pending       = ".pending"
	lockName      = ".lock"
)

var validRunID = regexp.MustCompile("^[0-9a-f]{32}$")

type Limits struct {
	Days    int   `json:"days"`
	Records int   `json:"records"`
	Bytes   int64 `json:"bytes"`
}

func DefaultLimits() Limits { return Limits{Days: 30, Records: 10000, Bytes: 128 << 20} }

type Status struct {
	EngineVersion                  int            `json:"engine_version,omitempty"`
	CanonicalSource                string         `json:"canonical_source,omitempty"`
	LegacyV1Policy                 string         `json:"legacy_v1_policy,omitempty"`
	AppendReady                    bool           `json:"append_ready"`
	StartupPhase                   string         `json:"startup_phase,omitempty"`
	StartupID                      string         `json:"startup_id,omitempty"`
	StartupTotal                   int            `json:"startup_total"`
	StartupValidated               int            `json:"startup_validated,omitempty"`
	StartupCacheHits               int            `json:"startup_cache_hits"`
	StartupFullChecks              int            `json:"startup_full_checks"`
	StartupDurationMS              int64          `json:"startup_duration_ms"`
	StartupReadHashMS              int64          `json:"startup_read_hash_ms"`
	StartupDecodeMS                int64          `json:"startup_decode_ms"`
	StartupArchiveTotal            int            `json:"startup_archive_total"`
	StartupArchiveValidated        int            `json:"startup_archive_validated"`
	StartupArchiveMS               int64          `json:"startup_archive_ms"`
	StartupFinalizeMS              int64          `json:"startup_finalize_ms"`
	StartupCacheLoadReason         string         `json:"startup_cache_load_reason,omitempty"`
	StartupCacheState              string         `json:"startup_cache_state,omitempty"`
	CacheCheckpointIntervalSeconds int            `json:"cache_checkpoint_interval_seconds,omitempty"`
	CacheLastCheckpointAt          *time.Time     `json:"cache_last_checkpoint_at,omitempty"`
	CacheLastAttemptAt             *time.Time     `json:"cache_last_attempt_at,omitempty"`
	CacheDirty                     bool           `json:"cache_dirty"`
	State                          string         `json:"state"`
	Error                          string         `json:"error,omitempty"`
	LastWrite                      string         `json:"last_write,omitempty"`
	Records                        int            `json:"records"`
	Bytes                          int64          `json:"bytes"`
	Oldest                         *time.Time     `json:"oldest_stored_at,omitempty"`
	Newest                         *time.Time     `json:"newest_stored_at,omitempty"`
	Pruned                         int            `json:"pruned_this_process"`
	Limits                         Limits         `json:"limits"`
	ExportLimit                    int            `json:"export_limit"`
	StorageBudgetUsed              int64          `json:"storage_budget_used,omitempty"`
	StorageBudgetLimit             int64          `json:"storage_budget_limit,omitempty"`
	StorageBudgetError             string         `json:"storage_budget_error,omitempty"`
	StorageBudgetReady             *bool          `json:"storage_budget_ready,omitempty"`
	ColdRetentionError             string         `json:"cold_retention_error,omitempty"`
	ColdRecords                    int            `json:"cold_records,omitempty"`
	ColdBytes                      int64          `json:"cold_bytes,omitempty"`
	HotLimits                      *Limits        `json:"hot_limits,omitempty"`
	Archive                        *ArchiveStatus `json:"archive,omitempty"`
}

type Record struct {
	Version   int                       `json:"version"`
	StoredAt  time.Time                 `json:"stored_at"`
	Batch     telemetry.Batch           `json:"batch"`
	Collector *telemetry.CollectorCycle `json:"collector,omitempty"`
	Path      *PathObservation          `json:"path,omitempty"`
}

type envelope struct {
	Payload json.RawMessage `json:"payload"`
	SHA256  string          `json:"sha256"`
}

type entry struct {
	id, digest string
	at         time.Time
	observed   time.Time
	size       int64
	compressed [32]byte
	coldPath   string
}

type Store struct {
	unified                 bool
	mu                      sync.Mutex
	validationMu            sync.Mutex
	startupPhase            string
	uiFinalizing            atomic.Pointer[Status]
	startupID               string
	startup                 []entry
	startupBytes            int64
	startupValidated        int
	startupPending          bool
	storageReserve          bool
	longRetention           bool
	cold                    *coldStore
	coldRetentionError      string
	budget                  *StorageBudget
	cache                   *validationCache
	startupCacheHits        int
	startupFullChecks       int
	startupDuration         time.Duration
	startupReadHash         time.Duration
	startupDecode           time.Duration
	startupFinalize         time.Duration
	startupArchiveTotal     int
	startupArchiveValidated int
	startupArchiveDuration  time.Duration
	cacheState              string
	cacheLoadReason         string
	recent                  map[string]recentRecord
	archiveDir              string
	dir                     string
	lock                    *os.File
	limits                  Limits
	schema                  int
	now                     func() time.Time
	entries                 []entry
	state                   string
	code                    string
	lastWrite               string
	pruned                  int
	total                   int64
	archive                 *rollupStore
}

// Open never silently recreates a damaged or newer history. A blocked store
// exposes a fixed diagnostic code but does not prevent read-only collection.
func Open(dir string) *Store { return OpenContext(context.Background(), dir) }
func OpenContext(ctx context.Context, dir string) *Store {
	s := BeginOpenContext(ctx, dir)
	s.ValidateStartup(ctx)
	return s
}

func BeginOpenContext(ctx context.Context, dir string) *Store {
	return beginOpen(ctx, dir, DefaultLimits(), time.Now, SchemaVersion, "")
}

func open(dir string, limits Limits, now func() time.Time) *Store {
	return openVersion(dir, limits, now, SchemaVersion)
}

// OpenExtended owns an independent directory and does not migrate V1.
func OpenExtended(dir string) *Store { return OpenExtendedContext(context.Background(), dir) }
func OpenExtendedContext(ctx context.Context, dir string) *Store {
	s := BeginOpenExtendedContext(ctx, dir)
	s.ValidateStartup(ctx)
	return s
}
func BeginOpenExtendedContext(ctx context.Context, dir string) *Store {
	if ctx.Err() != nil {
		return &Store{dir: dir, schema: ExtendedSchemaVersion, state: "blocked", code: "history_startup_cancelled", limits: DefaultLimits(), now: time.Now}
	}
	limits, err := loadRawPolicy(filepath.Join(filepath.Dir(dir), policyName))
	if err != nil {
		return &Store{dir: dir, schema: ExtendedSchemaVersion, state: "blocked", code: "history_policy_invalid", limits: DefaultLimits(), now: time.Now}
	}
	return beginOpen(ctx, dir, limits, time.Now, ExtendedSchemaVersion, filepath.Join(filepath.Dir(dir), "history-rollup-v1"))
}

func openVersion(dir string, limits Limits, now func() time.Time, schema int) *Store {
	return openWithArchive(dir, limits, now, schema, "")
}

func openWithArchive(dir string, limits Limits, now func() time.Time, schema int, archiveDir string) *Store {
	return openWithArchiveContext(context.Background(), dir, limits, now, schema, archiveDir)
}
func openWithArchiveContext(ctx context.Context, dir string, limits Limits, now func() time.Time, schema int, archiveDir string) *Store {
	s := beginOpen(ctx, dir, limits, now, schema, archiveDir)
	s.ValidateStartup(ctx)
	return s
}

// Begin holds the exclusive directory lock and freezes the set of old records.
func beginOpen(ctx context.Context, dir string, limits Limits, now func() time.Time, schema int, archiveDir string) *Store {
	return beginOpenMode(ctx, dir, limits, now, schema, archiveDir, false)
}
func BeginOpenLongContext(ctx context.Context, dir string, extended bool, budget *StorageBudget) *Store {
	schema, archive, limits := SchemaVersion, "", DefaultLimits()
	if extended {
		schema = ExtendedSchemaVersion
		archive = filepath.Join(filepath.Dir(dir), "history-rollup-v1")
		var err error
		limits, err = loadRawPolicy(filepath.Join(filepath.Dir(dir), policyName))
		if err != nil {
			return &Store{dir: dir, schema: schema, limits: limits, now: time.Now, state: "blocked", code: "history_policy_invalid"}
		}
	}
	s := beginOpenMode(ctx, dir, limits, time.Now, schema, archive, true)
	s.storageReserve = true
	s.budget = budget
	return s
}
func beginOpenMode(ctx context.Context, dir string, limits Limits, now func() time.Time, schema int, archiveDir string, long bool) *Store {
	s := &Store{startupID: rand.Text(), dir: dir, limits: limits, now: now, state: "blocked", schema: schema, archiveDir: archiveDir, longRetention: long}
	fail := func(code string) *Store {
		s.state, s.code = "blocked", code
		if s.lock != nil {
			s.lock.Close()
			s.lock = nil
		}
		if s.archive != nil {
			s.archive.close()
		}
		return s
	}
	if ctx.Err() != nil {
		return fail("history_startup_cancelled")
	}
	if limits.Days < 1 || limits.Records < 1 || limits.Bytes < 1 {
		return fail("history_limits_invalid")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fail("history_directory_unavailable")
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fail("history_directory_invalid")
	}
	var err error
	s.lock, err = acquireLock(filepath.Join(dir, lockName))
	if err != nil {
		return fail("history_locked_or_unavailable")
	}
	f, err := os.Open(dir)
	if err != nil {
		return fail("history_directory_unavailable")
	}
	// A crash can leave at most one extra completed record and one pending
	// file. Do not iterate an unbounded directory or erase unknown files.
	readLimits := limits
	if archiveDir != "" {
		readLimits = DefaultLimits() // allow a validated reduction of policy
	}
	extra := 0
	if long {
		extra = 1
	}
	list, err := f.ReadDir(readLimits.Records + 5 + extra)
	f.Close()
	if err != nil && err != io.EOF || len(list) > readLimits.Records+3+extra {
		return fail("history_directory_limit")
	}

	for _, file := range list {
		if ctx.Err() != nil {
			return fail("history_startup_cancelled")
		}
		name := file.Name()
		if long && name == coldName && backupDirectory(filepath.Join(dir, name)) {
			continue
		}
		info, err := file.Info()
		if err != nil || !info.Mode().IsRegular() {
			return fail("history_unrecognized_file")
		}
		switch name {
		case lockName:
			continue
		case pending:
			s.startupPending = true
			continue
		}
		id := strings.TrimSuffix(name, suffix)
		if name != id+suffix || !validRunID.MatchString(id) {
			return fail("history_unrecognized_file")
		}
		s.startupBytes += info.Size()
		if s.startupBytes > readLimits.Bytes+maxCompressed || info.Size() > maxCompressed {
			return fail("history_size_limit")
		}
		s.startup = append(s.startup, entry{id: id, size: info.Size()})
	}
	s.state = "validating"
	return s
}

// ValidateStartup verifies every pre-existing record without holding the append
// lock. New records use the original durable atomic write protocol; historical
// reads and destructive retention remain disabled until verification succeeds.
func (s *Store) ValidateStartup(ctx context.Context) {
	s.validationMu.Lock()
	defer s.validationMu.Unlock()
	s.mu.Lock()
	if s.state != "validating" {
		s.mu.Unlock()
		return
	}
	old := append([]entry(nil), s.startup...)
	s.startupPhase = "raw_validation"
	started := time.Now()
	s.mu.Unlock()
	fail := func(code string) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.state == "validating" {
			s.state, s.code = "blocked", code
		}
		s.startupDuration = time.Since(started)
		if s.lock != nil {
			s.lock.Close()
			s.lock = nil
		}
		if s.archive != nil {
			s.archive.close()
		}
	}
	cached, loadReason := s.loadValidationCacheWithReason()
	s.mu.Lock()
	s.cacheLoadReason = loadReason
	if s.cache != nil {
		if cached != nil {
			s.cacheState = "loaded"
		} else {
			s.cacheState = "full_scan"
		}
	}
	s.mu.Unlock()
	buffer := make([]byte, maxCompressed+1)
	var decoder recordDecoder
	defer decoder.close()
	for i, e := range old {
		if ctx.Err() != nil {
			fail("history_startup_cancelled")
			return
		}
		path := filepath.Join(s.dir, e.id+suffix)
		readStart := time.Now()
		data, err := readCompressed(path, buffer)
		if err != nil || int64(len(data)) != e.size {
			fail("history_record_corrupt")
			return
		}
		fingerprint := sha256.Sum256(data)
		readTime := time.Since(readStart)
		decodeStart := time.Now()
		prior, hit := cached[e.id]
		if hit {
			if prior.compressed != fingerprint || prior.size != e.size {
				fail("history_record_corrupt")
				return
			}
			old[i] = prior
		} else {
			rec, digest, err := decoder.decode(data, e.id, s.schema)
			if err != nil {
				fail(err.Error())
				return
			}
			old[i] = entry{id: e.id, digest: digest, at: rec.StoredAt, observed: observedAt(rec), size: e.size, compressed: fingerprint}
		}
		s.mu.Lock()
		s.startupValidated = i + 1
		s.startupReadHash += readTime
		if !hit {
			s.startupDecode += time.Since(decodeStart)
		}
		if hit {
			s.startupCacheHits++
		} else {
			s.startupFullChecks++
		}
		s.startupDuration = time.Since(started)
		blocked := s.state != "validating"
		s.mu.Unlock()
		if blocked {
			fail("history_record_corrupt")
			return
		}
	}
	s.mu.Lock()
	s.startupPhase = "cold_index"
	s.mu.Unlock()
	if err := s.initCold(ctx); err != nil {
		fail(err.Error())
		return
	}
	cached = nil
	decoder.close()
	buffer = nil
	s.mu.Lock()
	s.startupPhase = "archive_validation"
	s.mu.Unlock()
	var archive *rollupStore
	if s.archiveDir != "" {
		archiveStarted := time.Now()
		archive = openRollupProgress(ctx, s.archiveDir, func(done, total int) {
			s.mu.Lock()
			s.startupArchiveTotal, s.startupArchiveValidated = total, done
			s.startupArchiveDuration = time.Since(archiveStarted)
			s.mu.Unlock()
		})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	finalStart := time.Now()
	s.startupPhase = "finalizing"
	view := s.statusLocked()
	view.AppendReady = false
	s.uiFinalizing.Store(&view)
	defer s.uiFinalizing.Store(nil)
	if s.state != "validating" || ctx.Err() != nil {
		if archive != nil {
			archive.close()
		}
		if s.state == "validating" {
			s.state, s.code = "blocked", "history_startup_cancelled"
		}
		return
	}
	s.archive = archive
	if archive != nil {
		if err := archive.verifyOverlaps(ctx, s.entries); err != nil {
			s.state, s.code = "blocked", "history_archive_integrity_failed"
			return
		}
	}
	if s.startupPending {
		if err := os.Remove(filepath.Join(s.dir, pending)); err != nil {
			s.state, s.code = "blocked", "history_pending_cleanup_failed"
			return
		}
	}
	s.entries = append(old, s.entries...)
	s.total += s.startupBytes
	s.startup = nil
	s.startupBytes = 0
	s.startupValidated = 0
	s.sort()

	if s.cold != nil {
		if err := s.reconcileCold(); err != nil {
			s.state, s.code = "blocked", err.Error()
			return
		}
	}
	if err := s.pruneContext(ctx, s.now().UTC()); err != nil {
		s.state, s.code = "blocked", err.Error()
		return
	}
	s.state, s.code = "ready", ""
	s.startupPhase = ""
	s.saveValidationCacheLocked()
	s.startupDuration = time.Since(started)
	s.startupFinalize = time.Since(finalStart)
}

func (s *Store) appendReadyLocked() bool {
	return s.state == "ready" || (s.state == "validating" && !s.startupPending &&
		len(s.startup)+len(s.entries) < s.limits.Records && s.startupBytes+s.total+maxCompressed <= s.limits.Bytes)
}

func (s *Store) sort() {
	sort.Slice(s.entries, func(i, j int) bool {
		a, b := s.entries[i], s.entries[j]
		if a.at.Equal(b.at) {
			return a.id < b.id
		}
		return a.at.Before(b.at)
	})
}

func (s *Store) statusLocked() Status {
	v := Status{AppendReady: s.appendReadyLocked(), StartupTotal: len(s.startup), StartupValidated: s.startupValidated, StartupCacheHits: s.startupCacheHits, StartupFullChecks: s.startupFullChecks, StartupDurationMS: s.startupDuration.Milliseconds(), StartupReadHashMS: s.startupReadHash.Milliseconds(), StartupDecodeMS: s.startupDecode.Milliseconds(), StartupFinalizeMS: s.startupFinalize.Milliseconds(), StartupCacheState: s.cacheState, StartupCacheLoadReason: s.cacheLoadReason, State: s.state, Error: s.code, LastWrite: s.lastWrite, Records: len(s.entries),
		Bytes: s.total, Pruned: s.pruned, Limits: s.limits, ExportLimit: exportLimit}
	v.StartupArchiveTotal = s.startupArchiveTotal
	v.StartupArchiveValidated = s.startupArchiveValidated
	v.StartupArchiveMS = s.startupArchiveDuration.Milliseconds()
	v.StartupID = s.startupID
	v.StartupPhase = s.startupPhase
	if s.unified {
		v.EngineVersion = 3
		v.CanonicalSource = "history-v2"
		v.LegacyV1Policy = "ignored"
	}
	if s.budget != nil {
		s.budget.mu.Lock()
		used, limit, ready := s.budget.used, s.budget.limit, s.budget.ready
		v.StorageBudgetError = s.budget.scanError
		s.budget.mu.Unlock()
		v.StorageBudgetUsed, v.StorageBudgetLimit, v.StorageBudgetReady = used, limit, &ready
	}
	if s.state == "ready" {
		v.StartupValidated = s.startupCacheHits + s.startupFullChecks
		v.StartupTotal = v.StartupValidated
	}
	if s.cache != nil {
		v.CacheCheckpointIntervalSeconds = int(cacheCheckpointInterval / time.Second)
		v.CacheDirty = s.cache.dirty
		if !s.cache.lastSaved.IsZero() {
			at := s.cache.lastSaved.UTC()
			v.CacheLastCheckpointAt = &at
		}
		if !s.cache.lastAttempt.IsZero() {
			at := s.cache.lastAttempt.UTC()
			v.CacheLastAttemptAt = &at
		}
	}
	if len(s.entries) > 0 {
		a, b := s.entries[0].at, s.entries[len(s.entries)-1].at
		v.Oldest, v.Newest = &a, &b
	}
	if s.cold != nil {
		v.ColdRecords, v.ColdBytes = s.cold.count, s.cold.bytes
		v.ColdRetentionError = s.coldRetentionError
		v.Records += s.cold.count
		v.Bytes += s.cold.bytes
		hot := s.limits
		v.HotLimits = &hot
		v.Limits = Limits{Days: coldRetentionDays, Records: coldMaxDays * coldMaxDayRecords, Bytes: historyTotalBytes}
		if len(s.cold.days) > 0 {
			old := s.cold.days[0].oldest
			newest := s.cold.days[len(s.cold.days)-1].newest
			if v.Oldest == nil || old.Before(*v.Oldest) {
				v.Oldest = &old
			}
			if v.Newest == nil || newest.After(*v.Newest) {
				v.Newest = &newest
			}
		}
	}
	if s.archive != nil {
		status := s.archive.status()
		v.Archive = &status
	}
	return v
}

func (s *Store) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statusLocked()
}

// TryUIStatus is observational only. A status poll must not hold the
// server mutex while waiting for on-disk retention or manifest writes.
func (s *Store) TryUIStatus() (Status, bool) {
	if s.mu.TryLock() {
		defer s.mu.Unlock()
		return s.statusLocked(), true
	}
	if view := s.uiFinalizing.Load(); view != nil {
		return *view, true
	}
	return Status{}, false
}

func (s *Store) Close() {
	s.validationMu.Lock()
	defer s.validationMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saveValidationCacheLocked()
	if s.cache != nil {
		clear(s.cache.key)
		s.cache = nil
	}
	s.recent = nil
	if s.lock != nil {
		s.lock.Close()
		s.lock = nil
	}
	if s.archive != nil {
		s.archive.close()
	}
	s.state = "closed"
}

func validBatch(b telemetry.Batch) bool {
	x := b.Snapshot
	if x.SchemaVersion != telemetry.SchemaVersion || !validRunID.MatchString(x.RunID) ||
		x.StartedAt.IsZero() || x.EndedAt.Before(x.StartedAt) {
		return false
	}
	if x.Status == "available" {
		return x.RunStatus == "complete" && x.AcquiredAt != nil && x.MasterID != "" && x.TopologyID != "" &&
			!x.AcquiredAt.Before(x.StartedAt) && !x.AcquiredAt.After(x.EndedAt)
	}
	return x.Status == "unavailable" && x.Reason != "" && x.AcquiredAt == nil &&
		len(x.Series) == 0 && len(x.Devices) == 0 && len(x.Interfaces) == 0 && len(x.Links) == 0 && len(b.Events) == 0
}

func hash(b []byte) string {
	x := sha256.Sum256(b)
	return hex.EncodeToString(x[:])
}

func batchDigest(b telemetry.Batch) string {
	raw, _ := json.Marshal(b)
	return hash(raw)
}

func strictDecode(raw []byte, dst any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("trailing_data")
	}
	return nil
}

func readRecord(path, id string) (Record, string, error) {
	return readRecordVersion(path, id, SchemaVersion)
}

// readCompressed validates the regular file and reads at most maxCompressed
// bytes from the same descriptor used for the integrity check.
func readCompressed(path string, buffer []byte) ([]byte, error) {
	bad := errors.New("history_record_corrupt")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxCompressed {
		return nil, bad
	}
	f, err := openRecordFile(path)
	if err != nil {
		return nil, bad
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) || opened.Size() != info.Size() {
		return nil, bad
	}
	n := int(info.Size())
	if cap(buffer) < n+1 {
		buffer = make([]byte, n+1)
	}
	buffer = buffer[:n+1]
	got, err := io.ReadFull(f, buffer)
	if got != n || err != io.ErrUnexpectedEOF {
		return nil, bad
	}
	return buffer[:n], nil
}
func readRecordVersion(path, id string, schema int) (Record, string, error) {
	data, err := readCompressed(path, nil)
	if err != nil {
		return Record{}, "", err
	}
	return decodeRecord(data, id, schema)
}

type recordDecoder struct {
	z                *gzip.Reader
	raw              bytes.Buffer
	compressedBuffer []byte
}

func (d *recordDecoder) close() {
	if d.z != nil {
		d.z.Close()
	}
	d.z = nil
	d.raw = bytes.Buffer{}
	d.compressedBuffer = nil
}
func decodeRecord(data []byte, id string, schema int) (Record, string, error) {
	var d recordDecoder
	defer d.close()
	return d.decode(data, id, schema)
}
func (d *recordDecoder) decode(data []byte, id string, schema int) (Record, string, error) {
	return d.decodeWithDigest(data, id, schema, true)
}

func (d *recordDecoder) decodeWithDigest(data []byte, id string, schema int, recompute bool) (Record, string, error) {
	var r Record
	bad := errors.New("history_record_corrupt")
	var err error
	if d.z == nil {
		d.z, err = gzip.NewReader(bytes.NewReader(data))
	} else {
		err = d.z.Reset(bytes.NewReader(data))
	}
	if err != nil {
		return r, "", bad
	}
	d.raw.Reset()
	if _, err = io.Copy(&d.raw, io.LimitReader(d.z, maxRaw+1)); err != nil || d.raw.Len() > maxRaw {
		return r, "", bad
	}
	raw := d.raw.Bytes()
	var env envelope
	if strictDecode(raw, &env) != nil || hash(env.Payload) != env.SHA256 {
		return r, "", bad
	}
	var version struct {
		Version int `json:"version"`
	}
	// Decode the full record once on the normal path. Only fall back to
	// a version probe for incompatible or invalid records to preserve
	// the distinction between corruption and an unsupported schema.
	if err := strictDecode(env.Payload, &r); err != nil {
		if json.Unmarshal(env.Payload, &version) == nil && version.Version != schema {
			return r, "", errors.New("history_schema_unsupported")
		}
		return r, "", bad
	}
	if r.Version != schema {
		return r, "", errors.New("history_schema_unsupported")
	}
	if r.StoredAt.IsZero() || r.Batch.Snapshot.RunID != id || !validRecord(r, schema) {
		return r, "", bad
	}
	if !recompute {
		return r, "", nil
	}
	return r, recordDigest(r), nil
}

func (s *Store) verify(e entry) (Record, error) {
	var d recordDecoder
	defer d.close()
	return s.verifyWithDecoder(e, &d)
}
func (s *Store) verifyWithDecoder(e entry, d *recordDecoder) (Record, error) {
	path := s.entryPath(e)
	data, err := readCompressed(path, d.compressedBuffer)
	d.compressedBuffer = data
	if err != nil || int64(len(data)) != e.size || (e.compressed != ([32]byte{}) && sha256.Sum256(data) != e.compressed) {
		return Record{}, errors.New("history_record_corrupt")
	}
	r, digest, err := d.decode(data, e.id, s.schema)
	if err != nil || (e.digest != "" && digest != e.digest) || !r.StoredAt.Equal(e.at) || (e.coldPath != "" && !observedAt(r).Equal(e.observed)) {
		return Record{}, errors.New("history_record_corrupt")
	}

	return r, nil
}

// readVerifiedProjection retains strict schema/payload validation and requires
// the exact compressed fingerprint of a previously validated immutable record.
// Only the redundant canonical re-encoding for the batch digest is omitted.
func (s *Store) readVerifiedProjection(e entry, d *recordDecoder) (Record, error) {
	if e.compressed == ([32]byte{}) {
		return s.verifyWithDecoder(e, d)
	}
	data, err := readCompressed(s.entryPath(e), d.compressedBuffer)
	d.compressedBuffer = data
	if err != nil || int64(len(data)) != e.size || sha256.Sum256(data) != e.compressed {
		return Record{}, errors.New("history_record_corrupt")
	}
	r, _, err := d.decodeWithDigest(data, e.id, s.schema, false)
	if err != nil || !r.StoredAt.Equal(e.at) || (e.coldPath != "" && !observedAt(r).Equal(e.observed)) {
		return Record{}, errors.New("history_record_corrupt")
	}
	return r, nil
}

func encodeRecord(r Record) ([]byte, error) {
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, errors.New("history_record_invalid")
	}
	b, err := json.Marshal(envelope{Payload: raw, SHA256: hash(raw)})
	if err != nil || len(b) > maxRaw {
		return nil, errors.New("history_record_too_large")
	}
	var out bytes.Buffer
	z := gzip.NewWriter(&out)
	if _, err := z.Write(b); err != nil {
		z.Close()
		return nil, errors.New("history_compression_failed")
	}
	if err := z.Close(); err != nil || out.Len() > maxCompressed {
		return nil, errors.New("history_record_too_large")
	}
	return out.Bytes(), nil
}

// Append is idempotent for identical run IDs and batch content. Conflicting
// duplicate IDs block subsequent writes; never overwrite committed records.
// EnableStorageReserve is used only by the explicit OpenWrt USB service.
func (s *Store) EnableStorageReserve() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.storageReserve = true
}
func (s *Store) Append(b telemetry.Batch) error {
	return s.appendRecord(Record{Version: SchemaVersion, Batch: b})
}

func (s *Store) AppendExtended(b telemetry.Batch, c *telemetry.CollectorCycle, p *PathObservation) error {
	return s.appendRecord(Record{Version: ExtendedSchemaVersion, Batch: b, Collector: c, Path: p})
}

func (s *Store) appendRecord(record Record) (retErr error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Import results have their own counters; do not make a historical
	// import appear to be the latest live monitoring write.
	if !record.StoredAt.IsZero() {
		prior := s.lastWrite
		defer func() {
			if retErr == nil {
				s.lastWrite = prior
			}
		}()
	}
	if !s.appendReadyLocked() {
		s.lastWrite = "not_saved"
		return errors.New("history_not_ready")
	}
	fail := func(code string, block bool) error {
		s.code, s.lastWrite = code, "not_saved"
		if block {
			s.state = "blocked"
		}
		return errors.New(code)
	}
	if !validRecord(record, s.schema) {
		return fail("history_record_invalid", false)
	}
	id, digest := record.Batch.Snapshot.RunID, recordDigest(record)
	for _, e := range s.entries {
		if e.id != id {
			continue
		}
		_, err := s.verify(e)
		if err != nil {
			return fail("history_record_corrupt", true)
		}
		if digest != e.digest {
			return fail("history_run_id_conflict", true)
		}
		s.code, s.lastWrite = "", "duplicate"
		return nil
	}
	if s.cold != nil {
		e, found, err := s.cold.lookup(id)
		if err != nil {
			return fail("history_cold_integrity_failed", true)
		}
		if found {
			r, err := s.verify(e)
			if err != nil {
				return fail("history_cold_integrity_failed", true)
			}
			if recordDigest(r) != digest {
				return fail("history_run_id_conflict", true)
			}
			s.code, s.lastWrite = "", "duplicate"
			return nil
		}
	}
	if s.archive != nil {
		found, err := s.archive.has(id, digest)
		if err != nil {
			return fail("history_archive_integrity_failed", true)
		}
		if found {
			s.code, s.lastWrite = "", "duplicate"
			return nil
		}
	}
	now := s.now().UTC()
	if record.StoredAt.IsZero() {
		record.StoredAt = now
	}
	compressed, err := encodeRecord(record)
	if err != nil {
		return fail(err.Error(), false)
	}
	if int64(len(compressed)) > s.limits.Bytes {
		return fail("history_record_exceeds_retention", false)
	}
	if s.storageReserve {
		if err := CheckStorageReserve(s.dir, int64(len(compressed))); err != nil {
			return fail(err.Error(), false)
		}
	}
	dst, tmp := filepath.Join(s.dir, id+suffix), filepath.Join(s.dir, pending)
	done, err := ReserveFileWrite(dst, int64(len(compressed)))
	if err != nil {
		return fail(err.Error(), false)
	}
	committed := false
	defer func() { done(committed) }()

	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		return fail("history_unexpected_destination", true)
	}
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fail("history_write_failed", true)
	}
	defer os.Remove(tmp)
	n, err := f.Write(compressed)
	if err == nil && n != len(compressed) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return fail("history_write_failed", true)
	}
	if err := os.Rename(tmp, dst); err != nil {
		return fail("history_commit_failed", true)
	}
	committed = true
	s.entries = append(s.entries, entry{id: id, digest: digest, at: record.StoredAt, observed: observedAt(record), size: int64(len(compressed)), compressed: sha256.Sum256(compressed)})
	if s.cache != nil {
		s.cache.dirty = true
	}
	s.total += int64(len(compressed))
	s.sort()
	s.code, s.lastWrite = "", "saved"
	if err := syncDirectory(s.dir); err != nil {
		s.state, s.code, s.lastWrite = "blocked", "history_directory_sync_failed", "committed_with_error"
		return errors.New(s.code)
	}
	if s.state == "validating" {
		return nil
	}
	if err := s.prune(now); err != nil {
		s.state, s.code, s.lastWrite = "blocked", err.Error(), "committed_with_error"
		return err
	}
	s.checkpointValidationCacheLocked()
	return nil
}

func (s *Store) prune(now time.Time) error { return s.pruneContext(context.Background(), now) }
func (s *Store) pruneContext(ctx context.Context, now time.Time) error {
	cut := now.AddDate(0, 0, -s.limits.Days)
	changed := false
	for len(s.entries) > 0 && (s.entries[0].at.Before(cut) || len(s.entries) > s.limits.Records || s.total > s.limits.Bytes) {
		if ctx.Err() != nil {
			if changed && syncDirectory(s.dir) != nil {
				return errors.New("history_directory_sync_failed")
			}
			return ctx.Err()
		}
		e := s.entries[0]
		// Check the exact record again before destructive retention. A changed
		// or corrupted file is preserved and blocks further writes.
		_, err := s.verify(e)
		if err != nil {
			return errors.New("history_retention_integrity_failed")
		}
		if s.cold != nil && !e.at.Before(now.AddDate(0, 0, -coldRetentionDays)) {
			if err := s.spillCold(e); err != nil {
				return err
			}
		} else if s.archive != nil {
			if err := s.archiveHour(e); err != nil {
				return err // never prune a raw record without durable rollup
			}
		}
		if err := os.Remove(filepath.Join(s.dir, e.id+suffix)); err != nil {
			return errors.New("history_retention_failed")
		}
		s.total -= e.size
		s.entries = s.entries[1:]
		if s.cold == nil || e.at.Before(now.AddDate(0, 0, -coldRetentionDays)) {
			ReleaseFileBytes(s.dir, e.size)
			s.pruned++
		}
		if s.cache != nil {
			s.cache.dirty = true
		}
		delete(s.recent, e.id)
		changed = true
	}
	if changed && syncDirectory(s.dir) != nil {
		return errors.New("history_directory_sync_failed")
	}
	if s.cold != nil {
		s.coldRetentionError = ""
		if err := s.expireCold(ctx, now); err != nil {
			s.coldRetentionError = err.Error()
		}
	}
	return nil
}

type Export struct {
	SchemaVersion int               `json:"schema_version"`
	Status        Status            `json:"status"`
	Truncated     bool              `json:"truncated"`
	Records       []json.RawMessage `json:"records"`
}

// ExportRecent is explicitly bounded by record count and encoded size.
// Retained records are verified again before being returned.
func (s *Store) ExportRecent() ([]byte, error) { return s.ExportRecentContext(context.Background()) }
func (s *Store) ExportRecentContext(ctx context.Context) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.historicalReadyLocked() {
		return nil, errors.New("history_not_ready")
	}
	out := Export{SchemaVersion: s.schema, Status: s.statusLocked(), Records: []json.RawMessage{}}
	used := 4096 // conservative allowance for fixed status metadata
	it := s.iterator(ctx)
	for len(out.Records) < exportLimit {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		e, ok, err := it.next()
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		r, err := s.verify(e)
		if err != nil {
			s.state, s.code = "blocked", "history_record_corrupt"
			return nil, errors.New(s.code)
		}
		raw, err := json.Marshal(r)
		if err != nil {
			return nil, errors.New("history_export_failed")
		}
		if used+len(raw)+1 > exportBytes {
			break
		}
		used += len(raw) + 1
		out.Records = append(out.Records, raw)
	}
	for i, j := 0, len(out.Records)-1; i < j; i, j = i+1, j-1 {
		out.Records[i], out.Records[j] = out.Records[j], out.Records[i]
	}
	out.Truncated = len(out.Records) < out.Status.Records
	raw, err := json.Marshal(out)
	if err != nil || len(raw) > exportBytes {
		return nil, errors.New("history_export_failed")
	}
	return raw, nil
}
