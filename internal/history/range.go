package history

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

const (
	rangeCatalogLimit = 1024
	rangeGroupLimit   = 512
	rangePointLimit   = 200
	rangeScanBudget   = 5 * time.Second
)

var seriesID = regexp.MustCompile("^[0-9a-f]{64}$")

type RangeRequest struct {
	Kind     string `json:"kind"`
	Window   string `json:"window"`
	MasterID string `json:"master_id,omitempty"`
	SeriesID string `json:"series_id,omitempty"`
}

type RangeSeries struct {
	Kind      string `json:"kind"`
	MasterID  string `json:"master_id"`
	ID        string `json:"id"`
	Metric    string `json:"metric"`
	Unit      string `json:"unit"`
	Scope     string `json:"scope"`
	ScopeID   string `json:"scope_id"`
	From      string `json:"from,omitempty"`
	To        string `json:"to,omitempty"`
	Band      string `json:"band,omitempty"`
	Direction string `json:"direction,omitempty"`
	Source    string `json:"source"`
}

type RangePoint struct {
	RunID    string    `json:"run_id"`
	At       time.Time `json:"at"`
	State    string    `json:"state"`
	Segment  int       `json:"segment"`
	Value    *float64  `json:"value,omitempty"`
	Category string    `json:"category,omitempty"`
}

type RangeBucket struct {
	Start        time.Time      `json:"start"`
	End          time.Time      `json:"end"`
	First        time.Time      `json:"first"`
	Last         time.Time      `json:"last"`
	Segment      int            `json:"segment"`
	Valid        int            `json:"valid"`
	Missing      int            `json:"missing"`
	Min          *float64       `json:"min,omitempty"`
	Max          *float64       `json:"max,omitempty"`
	Median       *float64       `json:"median,omitempty"`
	Categories   map[string]int `json:"categories,omitempty"`
	Context      string         `json:"context,omitempty"`
	SourceCommit string         `json:"source_commit,omitempty"`
	ArchiveChunk string         `json:"archive_chunk,omitempty"`
	values       []float64
}

type RangeResult struct {
	SchemaVersion   int           `json:"schema_version"`
	Request         RangeRequest  `json:"request"`
	From            time.Time     `json:"from"`
	To              time.Time     `json:"to"`
	BucketSeconds   int           `json:"bucket_seconds"`
	Status          Status        `json:"status"`
	Scanned         int           `json:"scanned"`
	UnscopedGaps    int           `json:"unscoped_gaps"`
	LimitReason     string        `json:"limit_reason,omitempty"`
	Truncated       bool          `json:"truncated"`
	PointsTruncated bool          `json:"points_truncated"`
	OldestScanned   *time.Time    `json:"oldest_scanned,omitempty"`
	NewestScanned   *time.Time    `json:"newest_scanned,omitempty"`
	Catalog         []RangeSeries `json:"catalog"`
	Selected        *RangeSeries  `json:"selected,omitempty"`
	Buckets         []RangeBucket `json:"buckets"`
	Points          []RangePoint  `json:"points"`
	Archived        bool          `json:"archived,omitempty"`
	ArchiveChunks   int           `json:"archive_chunks,omitempty"`
	BoundarySkipped int           `json:"boundary_skipped,omitempty"`
}

func rangeWindow(v string) (time.Duration, time.Duration) {
	switch v {
	case "30m":
		return 30 * time.Minute, time.Minute
	case "6h":
		return 6 * time.Hour, 5 * time.Minute
	case "24h":
		return 24 * time.Hour, 15 * time.Minute
	case "7d":
		return 7 * 24 * time.Hour, time.Hour
	case "30d":
		return 30 * 24 * time.Hour, 6 * time.Hour
	case "90d":
		return 90 * 24 * time.Hour, time.Hour
	case "180d":
		return 180 * 24 * time.Hour, time.Hour
	case "365d":
		return 365 * 24 * time.Hour, time.Hour
	}
	return 0, 0
}

func ValidRangeRequest(q RangeRequest) bool {
	d, _ := rangeWindow(q.Window)
	return d != 0 && slices.Contains([]string{"legacy", "collector", "path"}, strings.TrimPrefix(q.Kind, "archive_")) &&
		(q.SeriesID == "" && q.MasterID == "" || seriesID.MatchString(q.SeriesID) && validDeviceID.MatchString(q.MasterID))
}

type rangeSample struct {
	meta  RangeSeries
	point RangePoint
}

func rangeSamples(r Record, kind string) []rangeSample { return rangeSamplesSelected(r, kind, "") }
func rangeSamplesSelected(r Record, kind, selected string) []rangeSample {
	s := r.Batch.Snapshot
	if s.Status != "available" || s.AcquiredAt == nil || !validDeviceID.MatchString(s.MasterID) {
		return nil
	}
	out := []rangeSample{}
	switch kind {
	case "legacy":
		for _, g := range s.Series {
			if (selected != "" && g.ID != selected) || !seriesID.MatchString(g.ID) || !legacyMetric(g) {
				continue
			}
			m := RangeSeries{Kind: kind, MasterID: s.MasterID, ID: g.ID, Metric: g.Metric, Unit: g.Unit, Scope: g.Scope, ScopeID: g.ScopeID,
				From: g.FromDeviceID, To: g.ToDeviceID, Source: "manufacturer_mesh_schema"}
			p := RangePoint{RunID: s.RunID, At: *s.AcquiredAt, State: "unknown"}
			if g.Status == "verified_read" && (g.Quality == "reported" || g.Quality == "consistent_shared_evidence") &&
				g.Text == nil && legacyNumber(g) {
				p.Value, p.State = g.Value, "verified_read"
			}
			out = append(out, rangeSample{m, p})
		}
	case "collector":
		if r.Collector == nil {
			return nil
		}
		for _, g := range r.Collector.Rows {
			if selected != "" && g.ID != selected {
				continue
			}
			m := RangeSeries{Kind: kind, MasterID: s.MasterID, ID: g.ID, Metric: g.Metric, Unit: g.Unit, Scope: g.Scope, ScopeID: g.ScopeID,
				From: g.DeviceID, To: g.PeerID, Band: g.Band, Direction: g.Direction, Source: g.Source}
			p := RangePoint{RunID: s.RunID, At: g.ObservedAt, State: g.State}
			if g.State == "reported" || g.State == "verified_read" {
				if g.Metric == "peer_channel_width" || g.Metric == "radio_channel_width" {
					p.Category = g.Value
				} else if v, err := strconv.ParseFloat(g.Value, 64); err == nil {
					p.Value = &v
				}
			}
			out = append(out, rangeSample{m, p})
		}
	case "path":
		if r.Path == nil {
			return nil
		}
		p := r.Path
		for _, g := range []struct {
			metric, unit string
			value        *float64
		}{{"icmp_mean_rtt", "ms", p.MeanRTT}, {"icmp_loss", "percent", p.LossPercent}} {
			m := RangeSeries{Kind: kind, MasterID: s.MasterID, ID: hash([]byte("central_endpoint_icmp|" + p.TargetID + "|" + g.metric)),
				Metric: g.metric, Unit: g.unit, Scope: "configured_endpoint", ScopeID: p.TargetID, To: p.TargetID, Source: "central_host_icmp"}
			if selected != "" && m.ID != selected {
				continue
			}
			point := RangePoint{RunID: s.RunID, At: p.At, State: p.Status}
			if p.RunStatus == "complete" && p.Status == "verified_read" && p.Errors == 0 {
				point.Value = g.value
			}
			if point.Value == nil {
				point.State = "probe_value_unavailable"
			}
			out = append(out, rangeSample{m, point})
		}
	}
	return out
}

func legacyNumber(g telemetry.Series) bool {
	if g.Value == nil || math.IsNaN(*g.Value) || math.IsInf(*g.Value, 0) {
		return false
	}
	switch g.Metric {
	case "link_rate":
		return *g.Value >= 0
	case "channel_utilization":
		return *g.Value >= 0 && *g.Value <= 100
	case "current_channel", "primary_freq":
		return *g.Value > 0
	default:
		return true
	}
}

func legacyMetric(g telemetry.Series) bool {
	switch g.Scope {
	case "directed_link":
		return validDeviceID.MatchString(g.FromDeviceID) && validDeviceID.MatchString(g.ToDeviceID) && g.FromDeviceID != g.ToDeviceID &&
			(g.Metric == "link_rate" && g.Unit == "kbit/s" || g.Metric == "rcpi" && g.Unit == "dBm" || g.Metric == "rsni" && g.Unit == "dB")
	case "interface", "radio_association":
		return g.Metric == "current_channel" && g.Unit == "channel" || g.Metric == "channel_utilization" && g.Unit == "percent" || g.Metric == "primary_freq" && g.Unit == "kHz"
	default:
		return false
	}
}

// Conservative global segment boundary, not a Health 2.0 verdict. A change
// elsewhere can split the selected series rather than mix incompatible data.
func rangeContext(r Record, kind string) string {
	s := r.Batch.Snapshot
	type channel struct {
		Status  string
		Quality string
		Value   *float64
		Text    *string
	}
	fw, interfaces, channels := map[string]string{}, map[string]string{}, map[string]channel{}
	for _, d := range s.Devices {
		fw[d.ID] = d.Firmware
	}
	for _, i := range s.Interfaces {
		interfaces[i.ID] = i.ChannelContext
	}
	for _, g := range s.Series {
		if g.Metric == "current_channel" || g.Metric == "primary_freq" || g.Metric == "channel_width" {
			channels[g.ID] = channel{string(g.Status), g.Quality, g.Value, g.Text}
		}
	}
	session := ""
	if kind == "path" && r.Path != nil {
		session = r.Path.SessionID
	}
	raw, _ := json.Marshal([]any{s.MasterID, s.MeshSchema, s.SchemaCoverage, s.Source, s.SourceCommit, s.TopologyID, fw, interfaces, channels, session})
	return hash(raw)
}

// Range is an explicitly requested, bounded disk query; never called from a
// monitoring cycle or UI poll. It scans immutable records newest first,
// reporting a partial result rather than hiding scan or output budget limits.
func (s *Store) Range(parent context.Context, q RangeRequest) (RangeResult, error) {
	out := RangeResult{SchemaVersion: 1, Request: q, Catalog: []RangeSeries{}, Buckets: []RangeBucket{}, Points: []RangePoint{}}
	if !ValidRangeRequest(q) {
		return out, errors.New("history_range_invalid")
	}
	ctx, cancel := context.WithTimeout(parent, rangeScanBudget)
	defer cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.HasPrefix(q.Kind, "archive_") {
		if s.unified && !s.historicalReadyLocked() {
			return out, errors.New("history_range_unavailable")
		}
		return s.rangeArchive(ctx, out)
	}
	if !s.historicalReadyLocked() || (!s.unified && (q.Kind == "legacy") != (s.schema == SchemaVersion)) {
		return out, errors.New("history_range_unavailable")
	}
	duration, width := rangeWindow(q.Window)
	if !s.longRetention && duration > 30*24*time.Hour {
		return out, errors.New("history_range_unavailable")
	}
	out.To = s.now().UTC()
	out.From = out.To.Add(-duration)
	out.BucketSeconds, out.Status = int(width.Seconds()), s.statusLocked()
	catalog := map[string]RangeSeries{}
	type bucketKey struct {
		start   time.Time
		segment int
	}
	groups := map[bucketKey]*RangeBucket{}
	segment := 0
	nextRun, nextPrevious, nextComparison, nextContext := "", "", "", ""
	var nextAt time.Time
	nextValid := false
	var decoder recordDecoder
	defer decoder.close()
	it := s.iterator(ctx)
	it.from, it.to = out.From.Add(-time.Minute), out.To
	for {
		e, ok, iterErr := it.next()
		if ctx.Err() != nil {
			out.Truncated = true
			out.LimitReason = "time_budget"
			break
		}
		if iterErr != nil {
			return RangeResult{}, iterErr
		}
		if !ok {
			break
		}
		// Optional observations may be acquired shortly after the master.
		if e.observed.Before(out.From.Add(-time.Minute)) || e.observed.After(out.To) {
			continue
		}
		r, err := s.readVerifiedProjection(e, &decoder)
		if err != nil {
			s.state, s.code = "blocked", "history_record_corrupt"
			return RangeResult{}, errors.New(s.code)
		}
		out.Scanned++
		at := observedAt(r)
		if out.OldestScanned == nil || at.Before(*out.OldestScanned) {
			v := at
			out.OldestScanned = &v
		}
		if out.NewestScanned == nil || at.After(*out.NewestScanned) {
			v := at
			out.NewestScanned = &v
		}
		snap := r.Batch.Snapshot
		samples := rangeSamplesSelected(r, q.Kind, q.SeriesID)
		if q.SeriesID == "" {
			for _, sample := range samples {
				if sample.point.At.Before(out.From) || sample.point.At.After(out.To) {
					continue
				}
				key := sample.meta.MasterID + "|" + sample.meta.ID
				if _, exists := catalog[key]; exists {
					continue
				}
				if len(catalog) == rangeCatalogLimit {
					out.Truncated = true
					out.LimitReason = "catalog_limit"
					continue
				}
				catalog[key] = sample.meta
			}
			continue
		}
		if snap.Status != "available" || snap.MasterID != q.MasterID {
			if snap.Status != "available" {
				out.UnscopedGaps++
			}
			nextRun = ""
			continue
		}
		point := RangePoint{RunID: snap.RunID, At: at, State: "not_observed"}
		metaConflict := false
		for _, sample := range samples {
			if sample.meta.ID == q.SeriesID && !sample.point.At.Before(out.From) && !sample.point.At.After(out.To) {
				if out.Selected == nil {
					m := sample.meta
					out.Selected = &m
				}
				if *out.Selected != sample.meta {
					metaConflict = true
					break
				}
				point = sample.point
				break
			}
		}
		if point.At.Before(out.From) || point.At.After(out.To) {
			continue
		}
		if metaConflict {
			point = RangePoint{RunID: snap.RunID, At: at, State: "metadata_conflict"}
		}
		valid := point.Value != nil || point.Category != ""
		contextKey := rangeContext(r, q.Kind)
		if nextRun == "" || nextPrevious != snap.RunID || nextComparison != "compared" || nextContext != contextKey ||
			!nextAt.After(point.At) || nextAt.Sub(point.At) > 75*time.Minute || nextValid != valid || metaConflict {
			segment++
		}
		point.Segment = segment
		nextRun, nextPrevious, nextComparison, nextContext, nextAt, nextValid = snap.RunID, r.Batch.PreviousRunID, r.Batch.ComparisonStatus, contextKey, point.At, valid
		start := point.At.Truncate(width)
		key := bucketKey{start, segment}
		b := groups[key]
		if b == nil {
			if len(groups) == rangeGroupLimit {
				out.Truncated = true
				out.LimitReason = "group_limit"
				break
			}
			b = &RangeBucket{Start: start, End: start.Add(width), First: point.At, Last: point.At, Segment: segment}
			groups[key] = b
		}
		if point.At.Before(b.First) {
			b.First = point.At
		}
		if point.At.After(b.Last) {
			b.Last = point.At
		}
		if valid {
			b.Valid++
			if point.Value != nil {
				b.values = append(b.values, *point.Value)
			} else {
				if b.Categories == nil {
					b.Categories = map[string]int{}
				}
				b.Categories[point.Category]++
			}
		} else {
			b.Missing++
		}
		if len(out.Points) < rangePointLimit {
			out.Points = append(out.Points, point)
		} else {
			out.PointsTruncated = true
		}
	}
	if q.SeriesID != "" && out.Selected == nil {
		// Never present an arbitrary nonexistent series as observed.
		out.Buckets, out.Points = []RangeBucket{}, []RangePoint{}
		return out, nil
	}
	for _, m := range catalog {
		out.Catalog = append(out.Catalog, m)
	}
	sort.Slice(out.Catalog, func(i, j int) bool {
		a, b := out.Catalog[i], out.Catalog[j]
		return a.MasterID+"|"+a.ID < b.MasterID+"|"+b.ID
	})
	for _, b := range groups {
		if n := len(b.values); n != 0 {
			sort.Float64s(b.values)
			min, max, median := b.values[0], b.values[n-1], b.values[n/2]
			if n%2 == 0 {
				median = b.values[n/2-1]/2 + b.values[n/2]/2
			}
			b.Min, b.Max, b.Median = &min, &max, &median
		}
		b.values = nil
		out.Buckets = append(out.Buckets, *b)
	}
	sort.Slice(out.Buckets, func(i, j int) bool {
		a, b := out.Buckets[i], out.Buckets[j]
		if a.Start.Equal(b.Start) {
			return a.Segment > b.Segment
		}
		return a.Start.Before(b.Start)
	})
	slices.Reverse(out.Points)
	return out, nil
}
