package history

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// SamplePageRequest fixes an absolute range for all pages. Cursor is an
// exclusive retained run, never a path. No long-running lock or scan.
type SamplePageRequest struct {
	Kind     string    `json:"kind"`
	MasterID string    `json:"master_id"`
	SeriesID string    `json:"series_id"`
	From     time.Time `json:"from"`
	To       time.Time `json:"to"`
	Before   string    `json:"before,omitempty"`
}
type SamplePageRow struct {
	RunID      string      `json:"run_id"`
	At         time.Time   `json:"at"`
	Previous   string      `json:"previous_run_id,omitempty"`
	Comparison string      `json:"comparison"`
	Point      *RangePoint `json:"point,omitempty"`
	State      string      `json:"state"`
}
type SamplePage struct {
	Request  SamplePageRequest `json:"request"`
	Rows     []SamplePageRow   `json:"rows"`
	Series   *RangeSeries      `json:"series,omitempty"`
	Next     string            `json:"next,omitempty"`
	Complete bool              `json:"complete"`
	Reason   string            `json:"reason,omitempty"`
	Epoch    string            `json:"epoch"`
}

func ValidSamplePage(q SamplePageRequest) bool {
	return (q.Kind == "legacy" || q.Kind == "collector" || q.Kind == "path") && validDeviceID.MatchString(q.MasterID) && seriesID.MatchString(q.SeriesID) &&
		!q.From.IsZero() && q.To.After(q.From) && q.To.Sub(q.From) <= 30*24*time.Hour && (q.Before == "" || validRunID.MatchString(q.Before))
}
func (s *Store) SamplePage(ctx context.Context, q SamplePageRequest) (SamplePage, error) {
	out := SamplePage{Request: q, Rows: []SamplePageRow{}}
	if !ValidSamplePage(q) {
		return out, errors.New("history_page_invalid")
	}
	s.mu.Lock()
	if s.state != "ready" || (q.Kind == "legacy") != (s.schema == SchemaVersion) {
		s.mu.Unlock()
		return out, errors.New("history_page_unavailable")
	}
	out.Epoch = s.startupID
	start := len(s.entries) - 1
	if q.Before != "" {
		for start >= 0 && s.entries[start].id != q.Before {
			start--
		}
		if start < 0 {
			s.mu.Unlock()
			return out, errors.New("history_cursor_expired")
		}
		start--
	}
	const pageRecords = 6
	selected := make([]entry, 0, pageRecords+1)
	for i := start; i >= 0; i-- {
		e := s.entries[i]
		if e.observed.Before(q.From.Add(-time.Minute)) || e.observed.After(q.To) {
			continue
		}
		selected = append(selected, e)
		if len(selected) > pageRecords {
			break
		}
	}
	s.mu.Unlock()
	var decoder recordDecoder
	defer decoder.close()
	// ≤6 immutable records, 5 s caller deadline. A completed record advances
	// cursor even if budget expired during its decode; a subsequent call resumes.
	for _, e := range selected[:min(pageRecords, len(selected))] {
		if ctx.Err() != nil {
			out.Reason = "time_budget"
			break
		}
		r, err := s.readVerifiedProjection(e, &decoder)
		if err != nil {
			out.Reason = "record_unreadable_or_removed"
			break
		}
		snap := r.Batch.Snapshot
		row := SamplePageRow{RunID: e.id, At: observedAt(r), Previous: r.Batch.PreviousRunID, Comparison: r.Batch.ComparisonStatus, State: "not_observed"}
		if snap.Status != "available" {
			row.State = "snapshot_unavailable"
		} else if snap.MasterID != q.MasterID {
			row.State = "scope_mismatch"
		} else {
			for _, sample := range rangeSamples(r, q.Kind) {
				if sample.meta.ID != q.SeriesID || sample.point.At.Before(q.From) || sample.point.At.After(q.To) {
					continue
				}
				if row.Point != nil || out.Series != nil && *out.Series != sample.meta {
					row.Point = nil
					row.State = "metadata_conflict"
					break
				}
				m := sample.meta
				out.Series = &m
				p := sample.point
				row.Point = &p
				row.State = p.State
			}
		}
		out.Rows = append(out.Rows, row)
		out.Next = e.id
	}
	out.Complete = len(selected) == len(out.Rows)
	if out.Complete {
		out.Next = ""
	}
	// Bounded serialization. Page projection has no raw payload, credentials or private identities.
	if raw, err := json.Marshal(out); err != nil || len(raw) > 128*1024 {
		return SamplePage{}, errors.New("history_page_output_limit")
	}
	return out, nil
}
