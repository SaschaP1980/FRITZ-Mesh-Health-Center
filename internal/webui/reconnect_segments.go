package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
)

// Closed audit rows are moved to protected per-identity files before they
// can disappear from the hot book. Historical reads never authorize actions.
const reconnectRetention = 365 * 24 * time.Hour

func (s *Server) reconnectSegmentDir(id discovery.WatchIdentity) string {
	return filepath.Join(filepath.Dir(s.profile.path), "client-reconnect-segments-v1", observationScopeKey(id, "reconnect"))
}
func (s *Server) archiveReconnectEntry(e reconnectEntry, diagnostic bool) error {
	if s.profile == nil || !s.profile.available() {
		return errors.New("reconnect_archive_unavailable")
	}
	dir := s.reconnectSegmentDir(e.Identity)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	for _, path := range []string{dir, filepath.Dir(dir)} {
		st, err := os.Lstat(path)
		if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return errors.New("reconnect_archive_directory")
		}
	}
	book := reconnectBook{Version: 1, Entries: []reconnectEntry{}}
	if diagnostic {
		book.Diagnostics = []reconnectEntry{e}
	} else {
		book.Entries = []reconnectEntry{e}
	}
	raw, err := json.Marshal(book)
	if err != nil {
		return err
	}
	defer clear(raw)
	st := &profileStore{path: filepath.Join(dir, e.At.UTC().Format("20060102")+"_"+e.ID+s.profile.protector.Info().Extension), protector: s.profile.protector}
	if _, err := os.Lstat(st.path); os.IsNotExist(err) {
		if err := st.writeProtected(raw); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	got, err := loadReconnect(st)
	if err != nil {
		return err
	}
	verified, err := json.Marshal(got)
	defer clear(verified)
	if err != nil || !bytes.Equal(verified, raw) {
		return errors.New("reconnect_archive_conflict")
	}
	for _, path := range []string{dir, filepath.Dir(dir), filepath.Dir(filepath.Dir(dir))} {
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
func (s *Server) preserveEvictedReconnect(b reconnectBook) error {
	keep := map[string]bool{}
	for _, entries := range [][]reconnectEntry{b.Entries, b.Diagnostics} {
		for _, e := range entries {
			keep[e.ID] = true
		}
	}
	for i, entries := range [][]reconnectEntry{s.reconnectBook.Entries, s.reconnectBook.Diagnostics} {
		for _, e := range entries {
			if keep[e.ID] {
				continue
			}
			if i == 0 && time.Since(e.At) < reconnectCooldown {
				return errors.New("reconnect_archive_cooldown")
			}
			if err := s.archiveReconnectEntry(e, i == 1); err != nil {
				return err
			}
			s.pruneReconnectSegments(e.Identity, time.Now().UTC())
		}
	}
	return nil
}
func (s *Server) readReconnectSegments(ctx context.Context, id discovery.WatchIdentity, from, to time.Time, hot []reconnectEntry) ([]reconnectEntry, bool) {
	if s.profile == nil || !s.profile.available() {
		return hot, false
	}
	dir := s.reconnectSegmentDir(id)
	st, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return hot, true
	}
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return hot, false
	}
	f, err := os.Open(dir)
	if err != nil {
		return hot, false
	}
	defer f.Close()
	seen := map[string]bool{}
	for _, e := range hot {
		seen[e.ID] = true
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
			n := file.Name()
			parts := strings.Split(strings.TrimSuffix(n, ext), "_")
			if !file.Type().IsRegular() || !strings.HasSuffix(n, ext) || len(parts) != 2 || !managedIDValid(parts[1]) {
				return hot, false
			}
			day, e := time.Parse("20060102", parts[0])
			if e != nil {
				return hot, false
			}
			if day.AddDate(0, 0, 1).Before(from) || day.After(to) {
				continue
			}
			if seen[parts[1]] {
				continue
			}
			b, e := loadReconnect(&profileStore{path: filepath.Join(dir, n), protector: s.profile.protector})
			if e != nil || len(b.Entries)+len(b.Diagnostics) != 1 {
				return hot, false
			}
			for _, entries := range [][]reconnectEntry{b.Entries, b.Diagnostics} {
				for _, row := range entries {
					if row.Identity != id || row.ID != parts[1] || row.At.UTC().Format("20060102") != parts[0] {
						return hot, false
					}
					if !row.At.Before(from) && !row.At.After(to) {
						hot = append(hot, row)
						seen[row.ID] = true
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

// Cleanup is scoped to a verified protected entry, never by file age alone.
// A small batch on action writes avoids a full walk on every monitoring cycle.
func (s *Server) pruneReconnectSegments(id discovery.WatchIdentity, now time.Time) {
	if s.profile == nil {
		return
	}
	dir := s.reconnectSegmentDir(id)
	if st, err := os.Lstat(dir); err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return
	}
	f, err := os.Open(dir)
	if err != nil {
		return
	}
	defer f.Close()
	files, _ := f.ReadDir(32)
	for _, file := range files {
		if !file.Type().IsRegular() {
			continue
		}
		n := file.Name()
		parts := strings.Split(strings.TrimSuffix(n, s.profile.protector.Info().Extension), "_")
		if len(parts) != 2 || !managedIDValid(parts[1]) {
			continue
		}
		day, err := time.Parse("20060102", parts[0])
		if err != nil || day.AddDate(0, 0, 1).After(now.Add(-reconnectRetention)) {
			continue
		}
		path := filepath.Join(dir, n)
		b, err := loadReconnect(&profileStore{path: path, protector: s.profile.protector})
		if err != nil || len(b.Entries)+len(b.Diagnostics) != 1 {
			continue
		}
		for _, entries := range [][]reconnectEntry{b.Entries, b.Diagnostics} {
			for _, e := range entries {
				if e.Identity != id || e.ID != parts[1] || e.At.UTC().Format("20060102") != parts[0] || !e.At.Before(now.Add(-reconnectRetention)) {
					continue
				}
				info, err := file.Info()
				if err == nil && os.Remove(path) == nil {
					history.ReleaseFileBytes(path, info.Size())
				}
			}
		}
	}
}
