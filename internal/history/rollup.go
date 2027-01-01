package history

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	archiveSuffix    = ".rollup.json.gz"
	archiveMaxFiles  = 4096
	archiveMaxRuns   = 100000
	archiveMaxBytes  = 128 << 20
	archiveMaxRaw    = 4 << 20
	archiveMaxFile   = 1 << 20
	archiveChunkRuns = 64
	archiveMaxRows   = 8192
)

var errArchiveChunkLimit = errors.New("history_archive_chunk_limit")

var archiveCommit = regexp.MustCompile("^(unknown|[0-9a-f]{40})$")

type ArchiveStatus struct {
	State    string `json:"state"`
	Error    string `json:"error,omitempty"`
	Files    int    `json:"files"`
	Runs     int    `json:"runs"`
	Bytes    int64  `json:"bytes"`
	MaxFiles int    `json:"max_files"`
	MaxRuns  int    `json:"max_runs"`
	MaxBytes int64  `json:"max_bytes"`
}

type rollupRun struct {
	ID     string    `json:"id"`
	Digest string    `json:"digest"`
	At     time.Time `json:"at"`
	Gap    bool      `json:"gap"`
}

type rollupRow struct {
	Series       RangeSeries    `json:"series"`
	Context      string         `json:"context"`
	SourceCommit string         `json:"source_commit"`
	FirstRun     string         `json:"first_run"`
	First        time.Time      `json:"first"`
	Last         time.Time      `json:"last"`
	LastRun      string         `json:"last_run"`
	Valid        int            `json:"valid"`
	Missing      int            `json:"missing"`
	Min          *float64       `json:"min,omitempty"`
	Max          *float64       `json:"max,omitempty"`
	Categories   map[string]int `json:"categories,omitempty"`
}

type rollupChunk struct {
	Version int         `json:"version"`
	Hour    time.Time   `json:"stored_hour"`
	Runs    []rollupRun `json:"runs"`
	Gaps    int         `json:"unscoped_gaps"`
	Rows    []rollupRow `json:"rows"`
}

type rollupEntry struct {
	id, digest string
	size       int64
	first      time.Time
	last       time.Time
}

type rollupStore struct {
	dir   string
	lock  *os.File
	state string
	code  string
	total int64
	files map[string]rollupEntry
	runs  map[string]string // run -> immutable chunk ID
}

func (a *rollupStore) status() ArchiveStatus {
	return ArchiveStatus{State: a.state, Error: a.code, Files: len(a.files), Runs: len(a.runs), Bytes: a.total,
		MaxFiles: archiveMaxFiles, MaxRuns: archiveMaxRuns, MaxBytes: archiveMaxBytes}
}

func (a *rollupStore) close() {
	if a.lock != nil {
		a.lock.Close()
		a.lock = nil
	}
}

func (a *rollupStore) block(code string) error {
	a.state, a.code = "blocked", code
	return errors.New(code)
}

func openRollup(dir string) *rollupStore { return openRollupContext(context.Background(), dir) }
func openRollupContext(ctx context.Context, dir string) *rollupStore {
	return openRollupProgress(ctx, dir, nil)
}

func openRollupProgress(ctx context.Context, dir string, progress func(int, int)) *rollupStore {
	a := &rollupStore{dir: dir, state: "blocked", files: map[string]rollupEntry{}, runs: map[string]string{}}
	if ctx.Err() != nil {
		a.block("history_startup_cancelled")
		return a
	}
	if os.MkdirAll(dir, 0700) != nil {
		a.block("history_archive_directory")
		return a
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		a.block("history_archive_directory")
		return a
	}
	var err error
	a.lock, err = acquireLock(filepath.Join(dir, lockName))
	if err != nil {
		a.block("history_archive_locked")
		return a
	}
	f, err := os.Open(dir)
	if err != nil {
		a.block("history_archive_directory")
		return a
	}
	list, err := f.ReadDir(archiveMaxFiles + 3)
	f.Close()
	if err != nil && err != io.EOF || len(list) > archiveMaxFiles+2 {
		a.block("history_archive_limit")
		return a
	}
	tmp := false
	var decoder rollupDecoder
	defer decoder.close()
	total, done := 0, 0
	for _, file := range list {
		if file.Name() != lockName && file.Name() != pending {
			total++
		}
	}
	if progress != nil {
		progress(done, total)
	}
	for _, file := range list {
		if ctx.Err() != nil {
			a.block("history_startup_cancelled")
			a.close()
			return a
		}
		info, err := file.Info()
		if err != nil || !info.Mode().IsRegular() {
			a.block("history_archive_corrupt")
			return a
		}
		switch file.Name() {
		case lockName:
			continue
		case pending:
			tmp = true
			continue
		}
		id := strings.TrimSuffix(file.Name(), archiveSuffix)
		if !validLowerHex(id, 32) || file.Name() != id+archiveSuffix {
			a.block("history_archive_corrupt")
			return a
		}
		c, digest, size, err := decoder.readInfo(filepath.Join(dir, file.Name()), id, info)
		if err != nil || a.index(c, digest, size) != nil {
			a.block("history_archive_corrupt_or_limit")
			return a
		}
		done++
		if progress != nil {
			progress(done, total)
		}
	}
	if ctx.Err() != nil {
		a.block("history_startup_cancelled")
		a.close()
		return a
	}
	if tmp && os.Remove(filepath.Join(dir, pending)) != nil {
		a.block("history_archive_pending_cleanup")
		return a
	}
	a.state, a.code = "ready", ""
	return a
}

func (a *rollupStore) index(c rollupChunk, digest string, size int64) error {
	id := c.Runs[0].ID
	if len(a.files) >= archiveMaxFiles || len(a.runs)+len(c.Runs) > archiveMaxRuns || a.total+size > archiveMaxBytes {
		return errors.New("history_archive_limit")
	}
	for _, run := range c.Runs {
		if _, exists := a.runs[run.ID]; exists {
			return errors.New("history_archive_duplicate")
		}
	}
	e := rollupEntry{id: id, digest: digest, size: size}
	for _, run := range c.Runs {
		if e.first.IsZero() || run.At.Before(e.first) {
			e.first = run.At
		}
		if e.last.IsZero() || run.At.After(e.last) {
			e.last = run.At
		}
	}
	for _, row := range c.Rows {
		if e.first.IsZero() || row.First.Before(e.first) {
			e.first = row.First
		}
		if e.last.IsZero() || row.Last.After(e.last) {
			e.last = row.Last
		}
	}
	a.files[id] = e
	for _, run := range c.Runs {
		a.runs[run.ID] = id
	}
	a.total += size
	return nil
}

// Validate every committed chunk on read, including the semantic bounds.
// V2 retains the original full record until the exact chunk is read back.
func readRollup(path, id string) (rollupChunk, string, int64, error) {
	var d rollupDecoder
	defer d.close()
	return d.read(path, id)
}

type rollupDecoder struct {
	z   *gzip.Reader
	raw bytes.Buffer
}

func (d *rollupDecoder) close() {
	if d.z != nil {
		d.z.Close()
	}
	d.z = nil
	d.raw = bytes.Buffer{}
}

func (d *rollupDecoder) read(path, id string) (rollupChunk, string, int64, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return rollupChunk{}, "", 0, errors.New("history_archive_corrupt")
	}
	return d.readInfo(path, id, info)
}

// Reuse the directory scan's metadata, but independently match the actual
// opened descriptor before decoding. No cache or integrity check is bypassed.
func (d *rollupDecoder) readInfo(path, id string, info os.FileInfo) (rollupChunk, string, int64, error) {
	var c rollupChunk
	bad := errors.New("history_archive_corrupt")
	if info == nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > archiveMaxFile {
		return c, "", 0, bad
	}
	f, err := openRecordFile(path)
	if err != nil {
		return c, "", 0, bad
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) || opened.Size() != info.Size() {
		return c, "", 0, bad
	}
	source := io.LimitReader(f, archiveMaxFile+1)
	if d.z == nil {
		d.z, err = gzip.NewReader(source)
	} else {
		err = d.z.Reset(source)
	}
	if err != nil {
		return c, "", 0, bad
	}
	d.raw.Reset()
	_, err = io.Copy(&d.raw, io.LimitReader(d.z, archiveMaxRaw+1))
	raw := d.raw.Bytes()
	var env envelope
	if err != nil || len(raw) > archiveMaxRaw || strictDecode(raw, &env) != nil || hash(env.Payload) != env.SHA256 ||
		strictDecode(env.Payload, &c) != nil || !validRollup(c, id) {
		return rollupChunk{}, "", 0, bad
	}
	return c, env.SHA256, info.Size(), nil
}

func validRollup(c rollupChunk, id string) bool {
	if c.Version != 1 || c.Hour.IsZero() || !c.Hour.Equal(c.Hour.Truncate(time.Hour)) || len(c.Runs) < 1 ||
		len(c.Runs) > archiveChunkRuns || c.Runs[0].ID != id || len(c.Rows) > archiveMaxRows || c.Gaps < 0 || c.Gaps > len(c.Runs) {
		return false
	}
	ids := map[string]bool{}
	gaps := 0
	for _, r := range c.Runs {
		if !validLowerHex(r.ID, 32) || !validLowerHex(r.Digest, 64) || r.At.IsZero() || ids[r.ID] {
			return false
		}
		ids[r.ID] = true
		if r.Gap {
			gaps++
		}
	}
	if gaps != c.Gaps {
		return false
	}
	for _, row := range c.Rows {
		if !validRollupSeries(row.Series) || !validLowerHex(row.Context, 64) || !validRollupCommit(row.SourceCommit) || !ids[row.FirstRun] || !ids[row.LastRun] ||
			row.First.IsZero() || row.Last.Before(row.First) || !row.First.Truncate(time.Hour).Equal(row.Last.Truncate(time.Hour)) ||
			row.Valid < 0 || row.Missing < 0 || row.Valid+row.Missing < 1 || row.Valid+row.Missing > len(c.Runs) ||
			row.Valid > 0 && row.Missing > 0 {
			return false
		}
		if row.Valid == 0 {
			if row.Min != nil || row.Max != nil || len(row.Categories) != 0 {
				return false
			}
			continue
		}
		switch row.Series.Metric {
		case "peer_channel_width", "radio_channel_width":
			n := 0
			for k, v := range row.Categories {
				if !validWidth(row.Series.Metric, k) || v < 1 || v > len(c.Runs) {
					return false
				}
				n += v
			}
			if n != row.Valid || row.Min != nil || row.Max != nil {
				return false
			}
		default:
			if row.Min == nil || row.Max == nil || math.IsNaN(*row.Min) || math.IsNaN(*row.Max) ||
				math.IsInf(*row.Min, 0) || math.IsInf(*row.Max, 0) || *row.Min > *row.Max || len(row.Categories) != 0 {
				return false
			}
		}
	}
	return true
}

func validWidth(metric, v string) bool {
	if metric == "peer_channel_width" {
		return v == "20" || v == "40" || v == "80" || v == "160" || v == "320"
	}
	return v == "20 MHz" || v == "40 MHz" || v == "80 MHz" || v == "160 MHz" || v == "80+80 MHz" || v == "320 MHz"
}

func (a *rollupStore) verify(id string) (rollupChunk, error) {
	e, ok := a.files[id]
	if !ok {
		return rollupChunk{}, a.block("history_archive_corrupt")
	}
	c, digest, size, err := readRollup(filepath.Join(a.dir, id+archiveSuffix), id)
	if err != nil || digest != e.digest || size != e.size {
		return rollupChunk{}, a.block("history_archive_corrupt")
	}
	return c, nil
}

func (a *rollupStore) has(id, digest string) (bool, error) {
	chunk, ok := a.runs[id]
	if !ok {
		return false, nil
	}
	if a.state != "ready" {
		return false, errors.New("history_archive_not_ready")
	}
	c, err := a.verify(chunk)
	if err != nil {
		return false, err
	}
	for _, r := range c.Runs {
		if r.ID == id {
			if r.Digest != digest {
				return false, a.block("history_archive_run_conflict")
			}
			return true, nil
		}
	}
	return false, a.block("history_archive_corrupt")
}

// Group references by immutable chunk; verify each referenced chunk once.
func (a *rollupStore) verifyOverlaps(ctx context.Context, groups ...[]entry) error {
	byChunk := map[string]map[string]string{}
	for _, group := range groups {
		for _, e := range group {
			chunk, ok := a.runs[e.id]
			if !ok {
				continue
			}
			if byChunk[chunk] == nil {
				byChunk[chunk] = map[string]string{}
			}
			byChunk[chunk][e.id] = e.digest
		}
	}
	if len(byChunk) != 0 && a.state != "ready" {
		return errors.New("history_archive_not_ready")
	}
	for chunk, wanted := range byChunk {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		c, err := a.verify(chunk)
		if err != nil {
			return err
		}
		for _, run := range c.Runs {
			if digest, ok := wanted[run.ID]; ok {
				if digest != run.Digest {
					return a.block("history_archive_run_conflict")
				}
				delete(wanted, run.ID)
			}
		}
		if len(wanted) != 0 {
			return a.block("history_archive_corrupt")
		}
	}
	return nil
}

func (a *rollupStore) commit(c rollupChunk) error {
	if a.state != "ready" {
		return errors.New("history_archive_not_ready")
	}
	id := c.Runs[0].ID
	if !validRollup(c, id) {
		return a.block("history_archive_invalid_rollup")
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return a.block("history_archive_invalid_rollup")
	}
	digest := hash(raw)
	env, err := json.Marshal(envelope{Payload: raw, SHA256: digest})
	if err != nil || len(env) > archiveMaxRaw {
		return errArchiveChunkLimit
	}
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	if _, err := z.Write(env); err != nil {
		z.Close()
		return a.block("history_archive_write")
	}
	if err := z.Close(); err != nil || buf.Len() > archiveMaxFile {
		return errArchiveChunkLimit
	}
	size := int64(buf.Len())
	if len(a.files) >= archiveMaxFiles || len(a.runs)+len(c.Runs) > archiveMaxRuns || a.total+size > archiveMaxBytes {
		a.code = "history_archive_limit"
		return errors.New(a.code)
	}
	for _, run := range c.Runs {
		if _, exists := a.runs[run.ID]; exists {
			return a.block("history_archive_duplicate")
		}
	}
	dst, tmp := filepath.Join(a.dir, id+archiveSuffix), filepath.Join(a.dir, pending)
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		return a.block("history_archive_destination")
	}
	done, err := ReserveFileWrite(dst, size)
	if err != nil {
		return err
	}
	committed := false
	defer func() { done(committed) }()
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return a.block("history_archive_write")
	}
	defer os.Remove(tmp)
	n, err := f.Write(buf.Bytes())
	if err == nil && n != buf.Len() {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil || os.Rename(tmp, dst) != nil {
		return a.block("history_archive_write")
	}
	committed = true
	if syncDirectory(a.dir) != nil {
		return a.block("history_archive_write")
	}
	got, readDigest, readSize, err := readRollup(dst, id)
	if err != nil || readDigest != digest || readSize != size || a.index(got, readDigest, readSize) != nil {
		return a.block("history_archive_readback")
	}
	return nil
}

// Archive a bounded group of same-storage-hour raw records. Some can remain
// in the raw tier; queries deliberately keep the tiers separate.
func (s *Store) archiveHour(first entry) error {
	return s.archiveHourContext(context.Background(), first)
}

func (s *Store) archiveHourContext(ctx context.Context, first entry) error {
	// Encoded envelope size is independent of the number of rows. A full
	// same-hour chunk can exceed the serialized limit even when each record
	// fits. Retry with fewer complete runs; never split a run or erase raw.
	for n := archiveChunkRuns; n >= 1; n /= 2 {
		err := s.archiveHourBounded(ctx, first, n)
		if !errors.Is(err, errArchiveChunkLimit) {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return s.archive.block("history_archive_chunk_limit")
}

func (s *Store) archiveHourBounded(ctx context.Context, first entry, maxRuns int) error {
	a := s.archive
	if a == nil || a.state != "ready" {
		return errors.New("history_archive_not_ready")
	}
	if found, err := a.has(first.id, first.digest); err != nil || found {
		return err
	}
	c := rollupChunk{Version: 1, Hour: first.at.Truncate(time.Hour)}
	last := map[RangeSeries]int{}
	entries := s.entries
	if first.coldPath != "" {
		entries = []entry{first}
	}
	for _, e := range entries {
		if ctx.Err() != nil {
			if len(c.Runs) == 0 {
				return ctx.Err()
			}
			break
		}
		if e.at.Before(c.Hour) {
			continue
		}
		if !e.at.Before(c.Hour.Add(time.Hour)) || len(c.Runs) >= maxRuns {
			break
		}
		if _, exists := a.runs[e.id]; exists {
			continue
		}
		r, err := s.verify(e)
		if err != nil {
			return a.block("history_archive_raw_integrity")
		}
		// Build one record's contribution before extending the chunk.
		samples := []rangeSample{}
		contexts := map[string]string{}
		for _, kind := range []string{"legacy", "collector", "path"} {
			samples = append(samples, rangeSamples(r, kind)...)
			contexts[kind] = rangeContext(r, kind)
		}
		if len(samples) > archiveMaxRows {
			return a.block("history_archive_chunk_limit")
		}
		if len(c.Rows)+len(samples) > archiveMaxRows && len(c.Runs) != 0 {
			break
		}
		c.Runs = append(c.Runs, rollupRun{ID: e.id, Digest: e.digest, At: observedAt(r), Gap: r.Batch.Snapshot.Status != "available"})
		if r.Batch.Snapshot.Status != "available" {
			c.Gaps++
		}
		seen := map[RangeSeries]bool{}
		for _, sample := range samples {
			if !validRollupSeries(sample.meta) || seen[sample.meta] {
				return a.block("history_archive_invalid_series")
			}
			seen[sample.meta] = true
			p, key := sample.point, contexts[sample.meta.Kind]
			valid := p.Value != nil || p.Category != ""
			i, exists := last[sample.meta]
			if !exists || c.Rows[i].Context != key || c.Rows[i].LastRun != r.Batch.PreviousRunID ||
				r.Batch.ComparisonStatus != "compared" || !p.At.After(c.Rows[i].Last) ||
				p.At.Sub(c.Rows[i].Last) > 75*time.Minute || !p.At.Truncate(time.Hour).Equal(c.Rows[i].Last.Truncate(time.Hour)) ||
				(c.Rows[i].Valid > 0) != valid {
				i = len(c.Rows)
				c.Rows = append(c.Rows, rollupRow{Series: sample.meta, Context: key, First: p.At, SourceCommit: r.Batch.Snapshot.SourceCommit, FirstRun: p.RunID})
				last[sample.meta] = i
			}
			row := &c.Rows[i]
			row.Last, row.LastRun = p.At, p.RunID
			if !valid {
				row.Missing++
			} else {
				row.Valid++
				if p.Category != "" {
					if row.Categories == nil {
						row.Categories = map[string]int{}
					}
					row.Categories[p.Category]++
				} else {
					v := *p.Value
					if row.Min == nil || v < *row.Min {
						row.Min = &v
					}
					if row.Max == nil || v > *row.Max {
						row.Max = &v
					}
				}
			}
		}
	}
	if len(c.Runs) == 0 {
		return a.block("history_archive_empty")
	}
	if err := a.commit(c); err != nil {
		return err
	}
	if found, err := a.has(first.id, first.digest); err != nil || !found {
		return a.block("history_archive_readback")
	}
	return nil
}

func (a *rollupStore) ordered() []rollupEntry {
	out := make([]rollupEntry, 0, len(a.files))
	for _, e := range a.files {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].last.Equal(out[j].last) {
			return out[i].id > out[j].id
		}
		return out[i].last.After(out[j].last)
	})
	return out
}
