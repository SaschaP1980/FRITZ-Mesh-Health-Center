package webui

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
)

// Overflow blocks are immutable, protected with the same credential protector
// and read back before the hot book can discard any row. Content-addressing
// makes a crash between the two commits safe to retry.
func observationScopeKey(identity discovery.WatchIdentity, target string) string {
	x := sha256.Sum256([]byte(identity.MasterID + "\x00" + identity.ClientID + "\x00" + target))
	return hex.EncodeToString(x[:])
}
func (s *Server) observationSegmentRoot() string {
	return filepath.Join(filepath.Dir(s.profile.path), "client-observation-segments-v1")
}
func observationDigest(raw []byte) string {
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}
func observationSegmentName(b watchObservationBook, raw []byte, ext string) string {
	first, last := b.Rows[0].First, b.Rows[0].Last
	for _, p := range b.Rows {
		if p.First.Before(first) {
			first = p.First
		}
		if p.Last.After(last) {
			last = p.Last
		}
	}
	return fmt.Sprintf("%s_%s_%s%s", first.UTC().Format("20060102"), last.UTC().Format("20060102"), observationDigest(raw), ext)
}
func (s *Server) persistObservationSegment(rows []watchObservationPeriod) error {
	if len(rows) == 0 {
		return nil
	}
	b := watchObservationBook{Version: 1, Rows: rows}
	raw, err := json.Marshal(b)
	if err != nil || len(raw) > watchHistoryMaxBytes || !b.valid() {
		return errors.New("observation_segment_invalid")
	}
	defer clear(raw)
	key := observationScopeKey(rows[0].Scope.WatchIdentity, rows[0].Scope.TargetID)
	for _, r := range rows {
		if observationScopeKey(r.Scope.WatchIdentity, r.Scope.TargetID) != key {
			return errors.New("observation_segment_scope")
		}
	}
	root := s.observationSegmentRoot()
	dir := filepath.Join(root, key)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	for _, path := range []string{root, dir} {
		st, err := os.Lstat(path)
		if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return errors.New("observation_segment_directory")
		}
	}
	st := &profileStore{path: filepath.Join(dir, observationSegmentName(b, raw, s.profile.protector.Info().Extension)), protector: s.profile.protector}
	if _, err := os.Lstat(st.path); os.IsNotExist(err) {
		if s.profile.protector.Info().Provider == "linux_aes256_gcm" {
			if err = history.CheckStorageReserve(dir, int64(len(raw)+4096)); err != nil {
				return err
			}
		}
		if err = st.writeProtected(raw); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	check, err := readWatchObservations(st)
	if err != nil {
		return err
	}
	verified, err := json.Marshal(check)
	defer clear(verified)
	if err != nil || !bytes.Equal(raw, verified) {
		return errors.New("observation_segment_readback")
	}
	// Ensure renamed directory entry survives before committing the smaller book.
	for _, path := range []string{dir, root, filepath.Dir(root)} {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		err = f.Sync()
		f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// Flush closed older periods in batches. The latest row of every identity
// stays hot, so an interrupted flush cannot introduce an overlapping extension.
func (s *Server) spillWatchObservations(b *watchObservationBook) error {
	last := map[discovery.WatchIdentity]int{}
	for i, r := range b.Rows {
		last[r.Scope.WatchIdentity] = i
	}
	groups := map[string][]watchObservationPeriod{}
	keep := make([]watchObservationPeriod, 0, len(b.Rows))
	for i, r := range b.Rows {
		if i >= len(b.Rows)/2 || last[r.Scope.WatchIdentity] == i {
			keep = append(keep, r)
			continue
		}
		key := observationScopeKey(r.Scope.WatchIdentity, r.Scope.TargetID)
		groups[key] = append(groups[key], r)
	}
	if len(keep) == len(b.Rows) {
		return errors.New("observation_segment_capacity")
	}
	for _, rows := range groups {
		if err := s.persistObservationSegment(rows); err != nil {
			return err
		}
		s.pruneExpiredObservationSegments(rows[0].Scope.WatchIdentity, rows[0].Scope.TargetID, time.Now().UTC())
	}
	b.Rows = keep
	return nil
}

// Read only the explicitly requested identity. The result is bounded, and
// incomplete reads are signalled instead of claiming complete coverage.
func (s *Server) readObservationSegments(ctx context.Context, identity discovery.WatchIdentity, target string, from, to time.Time, hot []watchObservationPeriod) ([]watchObservationPeriod, bool) {
	if s.profile == nil {
		return hot, false
	}
	dir := filepath.Join(s.observationSegmentRoot(), observationScopeKey(identity, target))
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return hot, true
	}
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return hot, false
	}
	f, err := os.Open(dir)
	if err != nil {
		return hot, false
	}
	defer f.Close()
	seen := map[string]bool{}
	digest := func(p watchObservationPeriod) string { raw, _ := json.Marshal(p); return observationDigest(raw) }
	for _, p := range hot {
		seen[digest(p)] = true
	}
	ext := s.profile.protector.Info().Extension
	for {
		if ctx.Err() != nil {
			return hot, false
		}
		files, err := f.ReadDir(32)
		for _, file := range files {
			if ctx.Err() != nil || len(hot) >= 10000 {
				return hot, false
			}
			if !file.Type().IsRegular() || !strings.HasSuffix(file.Name(), ext) {
				return hot, false
			}
			parts := strings.Split(strings.TrimSuffix(file.Name(), ext), "_")
			if len(parts) != 3 || len(parts[2]) != 64 {
				return hot, false
			}
			fday, e1 := time.Parse("20060102", parts[0])
			lday, e2 := time.Parse("20060102", parts[1])
			if e1 != nil || e2 != nil || lday.Before(fday) {
				return hot, false
			}
			if !lday.AddDate(0, 0, 1).After(from) || fday.After(to) {
				continue
			}
			b, e := readWatchObservations(&profileStore{path: filepath.Join(dir, file.Name()), protector: s.profile.protector})
			if e != nil {
				return hot, false
			}
			raw, e := json.Marshal(b)
			if e != nil || len(b.Rows) == 0 || observationSegmentName(b, raw, ext) != file.Name() {
				return hot, false
			}
			for _, p := range b.Rows {
				if p.Scope.WatchIdentity != identity || p.Scope.TargetID != target {
					return hot, false
				}
				if !p.Last.Before(from) && !p.First.After(to) {
					k := digest(p)
					if !seen[k] {
						if len(hot) >= 10000 {
							return hot, false
						}
						hot = append(hot, p)
						seen[k] = true
					}
				}
			}
		}
		if err == io.EOF {
			return hot, true
		}
		if err != nil {
			return hot, false
		}
	}
}

// Opportunistic, bounded age-only retention. Verify the complete immutable
// segment and scope before deleting; corrupt or mixed-age segments remain.
// This does not constitute a complete sweep of inactive identities.
func (s *Server) pruneExpiredObservationSegments(identity discovery.WatchIdentity, target string, now time.Time) {
	if s.profile == nil || !s.profile.available() {
		return
	}
	root := s.observationSegmentRoot()
	dir := filepath.Join(root, observationScopeKey(identity, target))
	for _, path := range []string{root, dir} {
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return
		}
	}
	f, err := os.Open(dir)
	if err != nil {
		return
	}
	defer f.Close()
	ext := s.profile.protector.Info().Extension
	cutoff := now.Add(-watchObservationMaxAge)
	files, _ := f.ReadDir(128)
	for _, file := range files {
		name := file.Name()
		if !file.Type().IsRegular() || !strings.HasSuffix(name, ext) {
			continue
		}
		parts := strings.Split(strings.TrimSuffix(name, ext), "_")
		if len(parts) != 3 || len(parts[2]) != 64 {
			continue
		}
		day, err := time.Parse("20060102", parts[1])
		if err != nil || !day.Before(cutoff) {
			continue
		}
		path := filepath.Join(dir, name)
		b, err := readWatchObservations(&profileStore{path: path, protector: s.profile.protector})
		if err != nil || len(b.Rows) == 0 {
			continue
		}
		raw, err := json.Marshal(b)
		verified := err == nil && observationSegmentName(b, raw, ext) == name
		clear(raw)
		if !verified {
			continue
		}
		for _, r := range b.Rows {
			if r.Scope.WatchIdentity != identity || r.Scope.TargetID != target || !r.Last.Before(cutoff) {
				verified = false
				break
			}
		}
		if !verified {
			continue
		}
		info, err := file.Info()
		if err == nil && os.Remove(path) == nil {
			history.ReleaseFileBytes(path, info.Size())
		}
	}
}
