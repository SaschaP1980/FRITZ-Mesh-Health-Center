package history

// OpenWrt cold retention. The bounded hot index remains in RAM; older records
// are kept byte-identical in UTC day directories. Authenticated filenames are
// the disk index, and each read still verifies the original record envelope.
import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const coldName = "cold-v1"
const coldDayFormat = "20060102"
const coldTimeFormat = "20060102T150405.000000000Z"
const coldMaxDays = 400
const coldMaxDayRecords = 10000
const coldRetentionDays = 365
const historyTotalBytes int64 = 32 << 30

var errCold = errors.New("history_cold_integrity_failed")

type coldDay struct {
	name                     string
	count                    int
	bytes                    int64
	oldest, newest           time.Time
	minObserved, maxObserved time.Time
}
type coldStore struct {
	dir    string
	days   []coldDay
	key    []byte
	schema int
	count  int
	bytes  int64
}

func (c *coldStore) mac(s string) string {
	m := hmac.New(sha256.New, c.key)
	fmt.Fprintf(m, "fmhc-cold-v1:%d:%s", c.schema, s)
	return hex.EncodeToString(m.Sum(nil))
}
func (c *coldStore) name(e entry) string {
	prefix := e.at.UTC().Format(coldTimeFormat) + "_" + e.observed.UTC().Format(coldTimeFormat) + "_" + e.id + "_" + hex.EncodeToString(e.compressed[:])
	return prefix + "_" + c.mac(prefix) + suffix
}
func (c *coldStore) parse(day string, f os.DirEntry) (entry, error) {
	var e entry
	n := f.Name()
	if !strings.HasSuffix(n, suffix) {
		return e, errCold
	}
	parts := strings.Split(strings.TrimSuffix(n, suffix), "_")
	if len(parts) != 5 || !validRunID.MatchString(parts[2]) || len(parts[3]) != 64 || len(parts[4]) != 64 {
		return e, errCold
	}
	prefix := strings.Join(parts[:4], "_")
	if !hmac.Equal([]byte(c.mac(prefix)), []byte(parts[4])) {
		return e, errCold
	}
	at, err := time.Parse(coldTimeFormat, parts[0])
	if err != nil || at.Format(coldDayFormat) != day {
		return e, errCold
	}
	observed, err := time.Parse(coldTimeFormat, parts[1])
	if err != nil {
		return e, errCold
	}
	info, err := f.Info()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxCompressed {
		return e, errCold
	}
	fp, err := hex.DecodeString(parts[3])
	if err != nil {
		return e, errCold
	}
	e = entry{id: parts[2], at: at, observed: observed, size: info.Size(), coldPath: filepath.Join(c.dir, day, n)}
	copy(e.compressed[:], fp)
	return e, nil
}

// scanDay shares the authenticated filename, duplicate and cancellation
// checks between sorted reads and the startup-only aggregate index.
func (c *coldStore) scanDay(ctx context.Context, day string, prepare func(int), visit func(entry)) error {
	if !backupDirectory(filepath.Join(c.dir, day)) {
		return errCold
	}
	list, err := backupList(filepath.Join(c.dir, day), coldMaxDayRecords)
	if err != nil {
		return errCold
	}
	if prepare != nil {
		prepare(len(list))
	}
	seen := make(map[string]bool, len(list))
	for _, f := range list {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		e, err := c.parse(day, f)
		if err != nil || seen[e.id] {
			return errCold
		}
		seen[e.id] = true
		visit(e)
	}
	return nil
}

func (c *coldStore) loadDay(ctx context.Context, day string) ([]entry, error) {
	var out []entry
	if err := c.scanDay(ctx, day, func(n int) { out = make([]entry, 0, n) }, func(e entry) { out = append(out, e) }); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].at.Equal(out[j].at) {
			return out[i].id < out[j].id
		}
		return out[i].at.Before(out[j].at)
	})
	return out, nil
}

func (c *coldStore) summarizeDay(ctx context.Context, day string) (coldDay, error) {
	d := coldDay{name: day}
	err := c.scanDay(ctx, day, nil, func(e entry) {
		d.count++
		d.bytes += e.size
		if d.oldest.IsZero() || e.at.Before(d.oldest) {
			d.oldest = e.at
		}
		if d.newest.IsZero() || e.at.After(d.newest) {
			d.newest = e.at
		}
		if d.minObserved.IsZero() || e.observed.Before(d.minObserved) {
			d.minObserved = e.observed
		}
		if e.observed.After(d.maxObserved) {
			d.maxObserved = e.observed
		}
	})
	return d, err
}

func (c *coldStore) refresh(ctx context.Context) error {
	list, err := backupList(c.dir, coldMaxDays+1)
	if err != nil {
		return errCold
	}
	c.days = nil
	c.count = 0
	c.bytes = 0
	for _, f := range list {
		if f.Name() == "ids" {
			if !backupDirectory(filepath.Join(c.dir, "ids")) {
				return errCold
			}
			continue
		}
		if _, err := time.Parse(coldDayFormat, f.Name()); err != nil || !f.IsDir() {
			return errCold
		}
		d, err := c.summarizeDay(ctx, f.Name())
		if err != nil {
			return err
		}
		if d.count == 0 {
			continue
		}
		c.days = append(c.days, d)
		c.count += d.count
		c.bytes += d.bytes
	}
	sort.Slice(c.days, func(i, j int) bool { return c.days[i].name < c.days[j].name })
	return nil
}
func (s *Store) initCold(ctx context.Context) error {
	if !s.longRetention {
		return nil
	}
	if s.cache == nil || len(s.cache.key) != 32 {
		return errors.New("history_cold_key_unavailable")
	}
	c := &coldStore{dir: filepath.Join(s.dir, coldName), key: s.cache.key, schema: s.schema}
	if err := os.MkdirAll(filepath.Join(c.dir, "ids"), 0700); err != nil {
		return errCold
	}
	if !backupDirectory(c.dir) || !backupDirectory(filepath.Join(c.dir, "ids")) {
		return errCold
	}
	if err := c.refresh(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	s.cold = c
	s.mu.Unlock()
	return nil
}
func (c *coldStore) pointer(id string) string { return filepath.Join(c.dir, "ids", id[:2], id) }
func (c *coldStore) lookup(id string) (entry, bool, error) {
	var e entry
	path := c.pointer(id)
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return e, false, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 512 || !backupDirectory(filepath.Dir(path)) {
		return e, false, errCold
	}
	raw, err := regularBytes(path, 512)
	if err != nil {
		return e, false, errCold
	}
	parts := strings.Split(string(raw), "/")
	if len(parts) != 2 || filepath.Base(parts[1]) != parts[1] || strings.Contains(parts[1], "\\") {
		return e, false, errCold
	}
	if _, err := time.Parse(coldDayFormat, parts[0]); err != nil {
		return e, false, errCold
	}
	dir := filepath.Join(c.dir, parts[0])
	if !backupDirectory(dir) {
		return e, false, errCold
	}
	f, err := os.Lstat(filepath.Join(dir, parts[1]))
	if err != nil {
		return e, false, errCold
	}
	e, err = c.parse(parts[0], fileInfoEntry{f})
	if err != nil || e.id != id {
		return e, false, errCold
	}
	return e, true, nil
}

type fileInfoEntry struct{ os.FileInfo }

func (f fileInfoEntry) Type() os.FileMode          { return f.Mode().Type() }
func (f fileInfoEntry) Info() (os.FileInfo, error) { return f.FileInfo, nil }

// Move a verified immutable hot record to cold storage without decoding or
// re-encoding it. A hard link (same USB filesystem) is committed and synced
// before the hot name is ever removed. Interrupted moves are idempotent.
func (s *Store) spillCold(e entry) error {
	c := s.cold
	if c == nil {
		return errCold
	}
	day := e.at.UTC().Format(coldDayFormat)
	dir := filepath.Join(c.dir, day)
	name := c.name(e)
	dst := filepath.Join(dir, name)
	ptr := c.pointer(e.id)
	if err := os.MkdirAll(dir, 0700); err != nil || !backupDirectory(dir) {
		return errCold
	}
	if err := os.MkdirAll(filepath.Dir(ptr), 0700); err != nil || !backupDirectory(filepath.Dir(ptr)) {
		return errCold
	}
	existing, err := os.Lstat(dst)
	created := os.IsNotExist(err)
	if created {
		for _, d := range c.days {
			if d.name == day && d.count >= coldMaxDayRecords {
				return errors.New("history_cold_day_limit")
			}
		}
		if len(c.days) >= coldMaxDays {
			found := false
			for _, d := range c.days {
				if d.name == day {
					found = true
				}
			}
			if !found {
				return errors.New("history_cold_day_limit")
			}
		}
		if err := os.Link(s.entryPath(e), dst); err != nil {
			return errors.New("history_cold_link_failed")
		}
	} else if err != nil || !existing.Mode().IsRegular() {
		return errCold
	}
	data, err := readCompressed(dst, nil)
	if err != nil || sha256.Sum256(data) != e.compressed {
		return errCold
	}
	if syncDirectory(dir) != nil || syncDirectory(c.dir) != nil || syncDirectory(s.dir) != nil {
		return errCold
	}
	// A crash before publishing the pointer leaves the hot name intact; retry
	// recreates the pointer, never creates a second record or overwrites it.
	want := []byte(day + "/" + name)
	if _, err := os.Lstat(ptr); os.IsNotExist(err) {
		done, err := ReserveFileWrite(ptr, int64(len(want)))
		if err != nil {
			return err
		}
		committed := false
		defer func() { done(committed) }()
		tmp := ptr + ".pending"
		if st, err := os.Lstat(tmp); err == nil {
			if !st.Mode().IsRegular() || os.Remove(tmp) != nil {
				return errCold
			}
		} else if !os.IsNotExist(err) {
			return errCold
		}
		if writeNewFile(tmp, want) != nil || os.Rename(tmp, ptr) != nil {
			return errCold
		}
		committed = true
	} else if err != nil {
		return errCold
	}
	got, err := regularBytes(ptr, 512)
	if err != nil || string(got) != string(want) {
		return errCold
	}
	if syncDirectory(filepath.Dir(ptr)) != nil || syncDirectory(filepath.Join(c.dir, "ids")) != nil {
		return errCold
	}
	if created {
		c.count++
		c.bytes += e.size
		found := false
		for i := range c.days {
			d := &c.days[i]
			if d.name != day {
				continue
			}
			d.count++
			d.bytes += e.size
			if e.observed.Before(d.minObserved) {
				d.minObserved = e.observed
			}
			if e.observed.After(d.maxObserved) {
				d.maxObserved = e.observed
			}
			if e.at.Before(d.oldest) {
				d.oldest = e.at
			}
			if e.at.After(d.newest) {
				d.newest = e.at
			}
			found = true
			break
		}
		if !found {
			c.days = append(c.days, coldDay{name: day, count: 1, bytes: e.size, oldest: e.at, newest: e.at, minObserved: e.observed, maxObserved: e.observed})
			sort.Slice(c.days, func(i, j int) bool { return c.days[i].name < c.days[j].name })
		}
	}
	return nil
}
func (s *Store) entryPath(e entry) string {
	if e.coldPath != "" {
		return e.coldPath
	}
	return filepath.Join(s.dir, e.id+suffix)
}

// A crash after linking but before removing hot is reconciled from the
// already verified hot entry, recreating the pointer before unlinking it.
func (s *Store) reconcileCold() error {
	keep := s.entries[:0]
	for _, e := range s.entries {
		dst := filepath.Join(s.cold.dir, e.at.UTC().Format(coldDayFormat), s.cold.name(e))
		_, err := os.Lstat(dst)
		if os.IsNotExist(err) {
			keep = append(keep, e)
			continue
		}
		if err != nil {
			return errCold
		}
		if err := s.spillCold(e); err != nil {
			return err
		}
		if err := os.Remove(s.entryPath(e)); err != nil {
			return err
		}
		s.total -= e.size
		if s.cache != nil {
			s.cache.dirty = true
		}
	}
	s.entries = keep
	return syncDirectory(s.dir)
}

type entryIterator struct {
	from, to time.Time
	s        *Store
	ctx      context.Context
	hot      int
	days     int
	rows     []entry
	row      int
	seen     map[string]bool
}

func (s *Store) iterator(ctx context.Context) *entryIterator {
	it := &entryIterator{s: s, ctx: ctx, hot: len(s.entries) - 1, days: -1, row: -1}
	if s.cold != nil {
		it.days = len(s.cold.days) - 1
		it.seen = map[string]bool{}
	}
	return it
}
func (it *entryIterator) next() (entry, bool, error) {
	for {
		if it.ctx.Err() != nil {
			return entry{}, false, it.ctx.Err()
		}
		if it.hot >= 0 {
			e := it.s.entries[it.hot]
			it.hot--
			if it.seen != nil {
				it.seen[e.id] = true
			}
			return e, true, nil
		}
		if it.row >= 0 {
			e := it.rows[it.row]
			it.row--
			if it.seen[e.id] {
				continue
			}
			return e, true, nil
		}
		if it.days < 0 {
			return entry{}, false, nil
		}
		day := it.s.cold.days[it.days]
		it.days--
		if (!it.from.IsZero() && day.maxObserved.Before(it.from)) || (!it.to.IsZero() && day.minObserved.After(it.to)) {
			continue
		}
		rows, err := it.s.cold.loadDay(it.ctx, day.name)
		if err != nil {
			return entry{}, false, err
		}
		it.rows = rows
		it.row = len(rows) - 1
	}
}

// Expire at most eight oldest records per retention pass. V2 keeps the
// original durable rollup-before-deletion gate, even for cold records.
// A blocked archive is exposed separately; ordinary writes can continue
// until the shared budget is exhausted. No younger raw data is sacrificed.
func (s *Store) expireCold(ctx context.Context, now time.Time) error {
	c := s.cold
	cut := now.AddDate(0, 0, -coldRetentionDays)
	if len(c.days) == 0 || !c.days[0].oldest.Before(cut) {
		return nil
	}
	d := &c.days[0]
	rows, err := c.loadDay(ctx, d.name)
	if err != nil {
		return err
	}
	if len(rows) != d.count {
		return errCold
	}
	removed := 0
	for _, e := range rows {
		if removed >= 8 || !e.at.Before(cut) {
			break
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		r, err := s.verify(e)
		if err != nil {
			return err
		}
		e.digest = recordDigest(r)
		if s.archive != nil {
			if err := s.archiveHourContext(ctx, e); err != nil {
				return err
			}
		}
		p, found, err := c.lookup(e.id)
		if err != nil || !found || p.coldPath != e.coldPath {
			return errCold
		}
		ptr := c.pointer(e.id)
		info, err := os.Lstat(ptr)
		if err != nil {
			return errCold
		}
		if err := os.Remove(e.coldPath); err != nil {
			return err
		}
		if syncDirectory(filepath.Dir(e.coldPath)) != nil {
			return errCold
		}
		if err := os.Remove(ptr); err != nil {
			return errCold
		}
		if syncDirectory(filepath.Dir(ptr)) != nil {
			return errCold
		}
		ReleaseFileBytes(s.dir, e.size+info.Size())
		c.count--
		c.bytes -= e.size
		d.count--
		d.bytes -= e.size
		s.pruned++
		removed++
	}
	if d.count == 0 {
		if err := os.Remove(filepath.Join(c.dir, d.name)); err != nil {
			return err
		}
		if syncDirectory(c.dir) != nil {
			return errCold
		}
		c.days = c.days[1:]
	} else if removed > 0 {
		d.oldest = rows[removed].at
	}
	return nil
}
