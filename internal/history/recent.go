package history

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

// Internal live health window. Retain at most 20 records and 2 MiB of
// serialized record weight (not an exact heap estimate). The recent file is
// always read and authenticated against its in-process verified fingerprint
// before reusing a decoded batch. External exports use full validation.
const recentCacheBytes = 2 << 20

type recentRecord struct {
	batch       telemetry.Batch
	bytes       int
	cacheBytes  int
	fingerprint [32]byte
}

// RecentBatchesContext is the typed equivalent of the bounded V1 export
// window. The returned batches are read-only to internal consumers.
func (s *Store) RecentBatchesContext(ctx context.Context) ([]telemetry.Batch, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != "ready" || (s.schema != SchemaVersion && !s.unified) {
		return nil, false, errors.New("history_not_ready")
	}
	out := make([]telemetry.Batch, 0, exportLimit)
	next := make(map[string]recentRecord, exportLimit)
	used, retained := 4096, 0
	buffer := make([]byte, maxCompressed+1)
	var decoder recordDecoder
	defer decoder.close()
	it := s.iterator(ctx)
	for len(out) < exportLimit {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		e, ok, err := it.next()
		if err != nil {
			return nil, false, err
		}
		if !ok {
			break
		}
		data, err := readCompressed(s.entryPath(e), buffer)
		if err != nil || int64(len(data)) != e.size {
			s.state, s.code = "blocked", "history_record_corrupt"
			s.recent = nil
			return nil, false, errors.New(s.code)
		}
		fp := sha256.Sum256(data)
		if e.compressed != ([32]byte{}) && e.compressed != fp {
			s.state, s.code = "blocked", "history_record_corrupt"
			s.recent = nil
			return nil, false, errors.New(s.code)
		}
		r, ok := s.recent[e.id]
		if !ok || r.fingerprint != fp {
			qualified := e.compressed != ([32]byte{})
			rec, digest, err := decoder.decodeWithDigest(data, e.id, s.schema, !qualified)
			if err != nil || (!qualified && e.digest != "" && digest != e.digest) || !rec.StoredAt.Equal(e.at) || (e.coldPath != "" && !observedAt(rec).Equal(e.observed)) {
				s.state, s.code = "blocked", "history_record_corrupt"
				s.recent = nil
				return nil, false, errors.New(s.code)
			}
			raw, err := json.Marshal(rec)
			if err != nil {
				return nil, false, errors.New("history_export_failed")
			}
			batchRaw, err := json.Marshal(rec.Batch)
			if err != nil {
				return nil, false, errors.New("history_export_failed")
			}
			r = recentRecord{batch: rec.Batch, bytes: len(raw), cacheBytes: len(batchRaw), fingerprint: fp}
		}
		if used+r.bytes+1 > exportBytes {
			break
		}
		used += r.bytes + 1
		out = append(out, r.batch)
		if retained+r.cacheBytes <= recentCacheBytes {
			next[e.id] = r
			retained += r.cacheBytes
		}
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	s.recent = next
	return out, len(out) < s.statusLocked().Records, nil
}
