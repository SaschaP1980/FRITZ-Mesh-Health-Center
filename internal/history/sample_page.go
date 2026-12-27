package history

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
	"time"
)

// SamplePageRequest fixes an absolute range for all pages. Cursor is an
// exclusive retained run, never a path. No long-running lock or scan.
type SamplePageRequest struct {
	Kind     string    `json:"kind"`
	MasterID string    `json:"master_id"`
	SeriesID string    `json:"series_id"`
	DeviceID string    `json:"device_id,omitempty"`
	From     time.Time `json:"from"`
	To       time.Time `json:"to"`
	Before   string    `json:"before,omitempty"`
}
type SamplePageRow struct {
	RunID      string          `json:"run_id"`
	At         time.Time       `json:"at"`
	Previous   string          `json:"previous_run_id,omitempty"`
	Comparison string          `json:"comparison"`
	Point      *RangePoint     `json:"point,omitempty"`
	State      string          `json:"state"`
	Topology   *SampleTopology `json:"topology,omitempty"`
}
type SampleTopology struct {
	Device     telemetry.Device      `json:"device"`
	Links      []telemetry.Link      `json:"links"`
	Interfaces []telemetry.Interface `json:"interfaces"`
	Truncated  bool                  `json:"truncated"`
}

func sampleTopology(s telemetry.Snapshot, id string) *SampleTopology {
	var out *SampleTopology
	for _, d := range s.Devices {
		if d.ID == id {
			out = &SampleTopology{Device: d, Links: []telemetry.Link{}, Interfaces: []telemetry.Interface{}}
			break
		}
	}
	if out == nil {
		return nil
	}
	wanted := map[string]bool{}
	for _, l := range s.Links {
		if l.Endpoints[0].DeviceID == id || l.Endpoints[1].DeviceID == id {
			if len(out.Links) >= 32 {
				out.Truncated = true
				break
			}
			out.Links = append(out.Links, l)
			for _, e := range l.Endpoints {
				wanted[e.InterfaceID] = true
			}
		}
	}
	for _, i := range s.Interfaces {
		if wanted[i.ID] {
			out.Interfaces = append(out.Interfaces, i)
		}
	}
	return out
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
	return ((q.Kind == "topology" && validDeviceID.MatchString(q.DeviceID) && q.SeriesID == "") || ((q.Kind == "legacy" || q.Kind == "collector" || q.Kind == "path") && q.DeviceID == "" && seriesID.MatchString(q.SeriesID))) && validDeviceID.MatchString(q.MasterID) &&
		!q.From.IsZero() && q.To.After(q.From) && q.To.Sub(q.From) <= 365*24*time.Hour && (q.Before == "" || validRunID.MatchString(q.Before))
}
func (s *Store) SamplePage(ctx context.Context, q SamplePageRequest) (SamplePage, error) {
	out := SamplePage{Request: q, Rows: []SamplePageRow{}}
	if !ValidSamplePage(q) {
		return out, errors.New("history_page_invalid")
	}
	s.mu.Lock()
	if !s.historicalReadyLocked() || (!s.longRetention && q.To.Sub(q.From) > 30*24*time.Hour) || (!s.unified && (q.Kind == "legacy" || q.Kind == "topology") != (s.schema == SchemaVersion)) {
		s.mu.Unlock()
		return out, errors.New("history_page_unavailable")
	}
	out.Epoch = s.startupID
	const pageRecords = 6
	selected := make([]entry, 0, pageRecords+1)
	it := s.iterator(ctx)
	it.from, it.to = q.From.Add(-time.Minute), q.To
	cursor := q.Before == ""
	// Jump directly to a cold partition for a cold cursor; the hot index is bounded.
	if q.Before != "" && s.cold != nil {
		foundHot := false
		for _, e := range s.entries {
			if e.id == q.Before {
				foundHot = true
				break
			}
		}
		if !foundHot {
			e, found, err := s.cold.lookup(q.Before)
			if err != nil || !found {
				s.mu.Unlock()
				return out, errors.New("history_cursor_expired")
			}
			it.hot = -1
			for it.days >= 0 && s.cold.days[it.days].name > e.at.UTC().Format(coldDayFormat) {
				it.days--
			}
		}
	}
	for {
		e, ok, err := it.next()
		if err != nil {
			s.mu.Unlock()
			if ctx.Err() != nil {
				out.Reason = "time_budget"
				return out, nil
			}
			return out, err
		}
		if !ok {
			break
		}
		if !cursor {
			if e.id == q.Before {
				cursor = true
			}
			continue
		}
		if e.observed.Before(q.From.Add(-time.Minute)) || e.observed.After(q.To) {
			continue
		}
		selected = append(selected, e)
		if len(selected) > pageRecords {
			break
		}
	}
	if !cursor {
		s.mu.Unlock()
		return out, errors.New("history_cursor_expired")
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
		} else if q.Kind == "topology" {
			row.Topology = sampleTopology(snap, q.DeviceID)
			if row.Topology != nil {
				row.State = "observed_topology"
			} else {
				row.State = "device_not_observed"
			}
		} else {
			for _, sample := range rangeSamplesSelected(r, q.Kind, q.SeriesID) {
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
