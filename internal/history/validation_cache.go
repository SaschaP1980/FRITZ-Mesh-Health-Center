package history

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"time"
)

// Cache is derived evidence, not authoritative history: every file is read and
// hashed on every startup. Only an authenticated match with an earlier complete
// validation may bypass decompression. Version the contract with the build ID.
const cacheMagic = "FMHC-history-validation-v1\x00"
const cacheEntrySize = 16 + 32 + 32 + 12 + 12 + 4
const cacheRecordLimit = 10000 + 3
const cacheCheckpointInterval = 10 * time.Minute

type validationCache struct {
	key                []byte
	revision           string
	compatibleRevision string
	dirty              bool
	clock              func() time.Time
	lastAttempt        time.Time
	lastSaved          time.Time
}

// compatibleRevision is opt-in for one explicitly qualified predecessor with
// identical validation rules. All newly written manifests use revision.
func (s *Store) EnableStartupCache(key []byte, revision string, compatibleRevision ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == "validating" && len(key) == 32 && revision != "" && len(revision) <= 128 {
		s.cache = &validationCache{key: bytes.Clone(key), revision: revision, dirty: true, clock: time.Now}
		if len(compatibleRevision) == 1 && len(compatibleRevision[0]) <= 128 {
			s.cache.compatibleRevision = compatibleRevision[0]
		}
	}
}

func (s *Store) cachePath() string { return s.dir + ".validation-cache" }
func (s *Store) cacheHeader() []byte {
	return s.cacheHeaderFor(s.cache.revision)
}
func (s *Store) cacheHeaderFor(revision string) []byte {
	return []byte(cacheMagic + string(rune(s.schema)) + "\x00" + revision + "\x00")
}
func (s *Store) cacheMAC(b []byte) []byte {
	m := hmac.New(sha256.New, s.cache.key)
	m.Write(b)
	return m.Sum(nil)
}
func appendTime(b []byte, t time.Time) []byte {
	b = binary.BigEndian.AppendUint64(b, uint64(t.Unix()))
	return binary.BigEndian.AppendUint32(b, uint32(t.Nanosecond()))
}
func cacheTime(b []byte) time.Time {
	return time.Unix(int64(binary.BigEndian.Uint64(b)), int64(binary.BigEndian.Uint32(b[8:]))).UTC()
}

func (s *Store) loadValidationCache() map[string]entry {
	if s.cache == nil {
		return nil
	}
	header := s.cacheHeader()
	var previous []byte
	if s.cache.compatibleRevision != "" {
		previous = s.cacheHeaderFor(s.cache.compatibleRevision)
	}
	limit := int64(max(len(header), len(previous)) + cacheRecordLimit*cacheEntrySize + sha256.Size)
	minHeader := len(header)
	if len(previous) > 0 {
		minHeader = min(minHeader, len(previous))
	}
	path := s.cachePath()
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit || info.Size() < int64(minHeader+sha256.Size) {
		return nil
	}
	f, err := openRecordFile(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(raw)) != info.Size() {
		return nil
	}
	if !bytes.HasPrefix(raw, header) {
		if len(previous) == 0 || !bytes.HasPrefix(raw, previous) {
			return nil
		}
		header = previous
	}
	if len(raw) < len(header)+sha256.Size {
		return nil
	}
	body, tag := raw[:len(raw)-sha256.Size], raw[len(raw)-sha256.Size:]
	if !hmac.Equal(tag, s.cacheMAC(body)) {
		return nil
	}
	rows := body[len(header):]
	if len(rows)%cacheEntrySize != 0 {
		return nil
	}
	out := make(map[string]entry, len(rows)/cacheEntrySize)
	for len(rows) > 0 {
		b := rows[:cacheEntrySize]
		rows = rows[cacheEntrySize:]
		id := hex.EncodeToString(b[:16])
		digest := hex.EncodeToString(b[16:48])
		var fingerprint [32]byte
		copy(fingerprint[:], b[48:80])
		at, observed := cacheTime(b[80:92]), cacheTime(b[92:104])
		size := int64(binary.BigEndian.Uint32(b[104:]))
		if _, ok := out[id]; ok || at.IsZero() || size < 1 || size > maxCompressed || fingerprint == ([32]byte{}) {
			return nil
		}
		out[id] = entry{id: id, digest: digest, at: at, observed: observed, size: size, compressed: fingerprint}
	}
	return out
}

// Called after a successful durable append and retention, while holding the
// existing store lock. A monotonic process clock avoids wall-clock jumps.
// Failed attempts are rate limited; dirty state survives and shutdown retries.
func (s *Store) checkpointValidationCacheLocked() {
	if s.cache == nil || !s.cache.dirty || s.state != "ready" {
		return
	}
	if !s.cache.lastAttempt.IsZero() && s.cache.clock().Sub(s.cache.lastAttempt) < cacheCheckpointInterval {
		return
	}
	s.saveValidationCacheLocked()
}

// Bounded atomic snapshot after full startup validation, at a due durable
// append, or clean shutdown. Losing it costs time, not history. No per-cycle
// flash write and no cache files inside the record store.
func (s *Store) saveValidationCacheLocked() {
	if s.cache == nil || !s.cache.dirty || s.state != "ready" || len(s.entries) > cacheRecordLimit {
		return
	}
	s.cache.lastAttempt = s.cache.clock()
	s.cacheState = "write_failed"
	header := s.cacheHeader()
	raw := make([]byte, 0, len(header)+len(s.entries)*cacheEntrySize+sha256.Size)
	raw = append(raw, header...)
	for _, e := range s.entries {
		if e.compressed == ([32]byte{}) {
			return
		}
		id, err := hex.DecodeString(e.id)
		if err != nil || len(id) != 16 {
			return
		}
		digest, err := hex.DecodeString(e.digest)
		if err != nil || len(digest) != 32 {
			return
		}
		raw = append(raw, id...)
		raw = append(raw, digest...)
		raw = append(raw, e.compressed[:]...)
		raw = appendTime(raw, e.at)
		raw = appendTime(raw, e.observed)
		raw = binary.BigEndian.AppendUint32(raw, uint32(e.size))
	}
	raw = append(raw, s.cacheMAC(raw)...)
	// Only the explicitly reserved derived-cache temporary file is cleaned.
	tmp := s.cachePath() + ".pending"
	if info, err := os.Lstat(tmp); err == nil {
		if !info.Mode().IsRegular() || os.Remove(tmp) != nil {
			return
		}
	} else if !os.IsNotExist(err) {
		return
	}
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer os.Remove(tmp)
	n, err := f.Write(raw)
	if err == nil && n != len(raw) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return
	}
	if os.Rename(tmp, s.cachePath()) != nil {
		return
	}
	if syncDirectory(filepath.Dir(s.cachePath())) != nil {
		return
	}
	s.cache.dirty = false
	s.cache.lastSaved = s.cache.clock()
	s.cacheState = "saved"
}
