package history

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"
)

type ArchiveBuildResult struct {
	Archive   ArchiveStatus `json:"archive"`
	AddedRuns int           `json:"added_runs"`
	Remaining int           `json:"remaining_raw_runs"`
	Limited   bool          `json:"limited"`
}

// BuildArchive explicitly creates bounded summaries from retained raw records
// without deleting them. It is not invoked by polling or collection.
func (s *Store) BuildArchive(parent context.Context) (ArchiveBuildResult, error) {
	ctx, cancel := context.WithTimeout(parent, rangeScanBudget)
	defer cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	var out ArchiveBuildResult
	a := s.archive
	if !s.historicalReadyLocked() || a == nil || a.state != "ready" || a.lock == nil {
		return out, errors.New("history_archive_not_ready")
	}
	start := len(a.runs)
	chunks := len(a.files)
	for _, e := range s.entries {
		if _, exists := a.runs[e.id]; exists {
			continue
		}
		if ctx.Err() != nil || len(a.files)-chunks >= 4 {
			break
		}
		if err := s.archiveHourContext(ctx, e); err != nil {
			if ctx.Err() != nil && a.state == "ready" {
				break
			}
			return out, err
		}
	}
	for _, e := range s.entries {
		if _, exists := a.runs[e.id]; !exists {
			out.Remaining++
		}
	}
	out.Archive, out.AddedRuns, out.Limited = a.status(), len(a.runs)-start, out.Remaining > 0
	return out, nil
}

func (s *Store) rangeArchive(ctx context.Context, out RangeResult) (RangeResult, error) {
	a := s.archive
	if a == nil || a.lock == nil || a.state != "ready" {
		return out, errors.New("history_archive_not_ready")
	}
	q := out.Request
	kind := strings.TrimPrefix(q.Kind, "archive_")
	d, _ := rangeWindow(q.Window)
	out.Archived, out.To = true, s.now().UTC()
	out.From, out.BucketSeconds, out.Status = out.To.Add(-d), 3600, s.statusLocked()
	catalog := map[string]RangeSeries{}
	for _, e := range a.ordered() {
		if ctx.Err() != nil {
			out.Truncated = true
			break
		}
		if e.last.Before(out.From) || e.first.After(out.To) {
			continue
		}
		c, err := a.verify(e.id)
		if err != nil {
			return RangeResult{}, err
		}
		out.ArchiveChunks++
		for _, run := range c.Runs {
			if run.At.Before(out.From) || run.At.After(out.To) {
				continue
			}
			out.Scanned++
			if run.Gap {
				out.UnscopedGaps++
			}
		}
		// Newest rows first for deterministic bounded output.
		sort.SliceStable(c.Rows, func(i, j int) bool { return c.Rows[i].Last.After(c.Rows[j].Last) })
		for _, row := range c.Rows {
			m := row.Series
			if m.Kind != kind || (q.SeriesID != "" && (m.MasterID != q.MasterID || m.ID != q.SeriesID)) ||
				row.Last.Before(out.From) || row.First.After(out.To) {
				continue
			}
			// Partial archived aggregates cannot be clipped or interpolated.
			if row.First.Before(out.From) || row.Last.After(out.To) {
				out.BoundarySkipped++
				continue
			}
			if q.SeriesID == "" {
				key := m.MasterID + "|" + m.ID
				if existing, ok := catalog[key]; ok {
					if existing != m {
						out.Truncated = true
					}
					continue
				}
				if len(catalog) == rangeCatalogLimit {
					out.Truncated = true
					continue
				}
				catalog[key] = m
			} else {
				if out.Selected == nil {
					copy := m
					out.Selected = &copy
				}
				if *out.Selected != m {
					out.Truncated = true
					continue
				}
				if len(out.Buckets) == rangeGroupLimit {
					out.Truncated = true
					break
				}
				start := row.First.Truncate(time.Hour)
				// Every immutable segment remains separate; no approximate
				// recombination of different contexts or medians.
				out.Buckets = append(out.Buckets, RangeBucket{Start: start, End: start.Add(time.Hour), First: row.First, Last: row.Last,
					Segment: len(out.Buckets) + 1, Valid: row.Valid, Missing: row.Missing, Min: row.Min, Max: row.Max, Categories: row.Categories,
					Context: row.Context, SourceCommit: row.SourceCommit, ArchiveChunk: e.id})
			}
			if out.OldestScanned == nil || row.First.Before(*out.OldestScanned) {
				at := row.First
				out.OldestScanned = &at
			}
			if out.NewestScanned == nil || row.Last.After(*out.NewestScanned) {
				at := row.Last
				out.NewestScanned = &at
			}
		}
		if len(out.Buckets) == rangeGroupLimit {
			out.Truncated = true
			break
		}
	}
	for _, m := range catalog {
		out.Catalog = append(out.Catalog, m)
	}
	sort.Slice(out.Catalog, func(i, j int) bool {
		a, b := out.Catalog[i], out.Catalog[j]
		return a.MasterID+"|"+a.ID < b.MasterID+"|"+b.ID
	})
	sort.SliceStable(out.Buckets, func(i, j int) bool { return out.Buckets[i].First.Before(out.Buckets[j].First) })
	return out, nil
}
