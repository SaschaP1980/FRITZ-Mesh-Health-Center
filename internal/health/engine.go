// Package health evaluates normalized, persisted observations. It has no IO,
// device commands, recovery policy or notion of a confirmed healthy device.
package health

import (
	"math"
	"reflect"
	"sort"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

const (
	SchemaVersion   = 1
	WindowLimit     = 20
	MinimumBaseline = 5
	RecentCount     = 3
	MADMultiplier   = 3
)

type Metric struct {
	SeriesID        string    `json:"series_id"`
	Name            string    `json:"metric"`
	Unit            string    `json:"unit"`
	From            string    `json:"from_device_id"`
	To              string    `json:"to_device_id"`
	State           string    `json:"state"`
	Reason          string    `json:"reason"`
	BaselineSamples int       `json:"baseline_samples"`
	Recent          []float64 `json:"recent,omitempty"`
	Median          *float64  `json:"median,omitempty"`
	MAD             *float64  `json:"mad,omitempty"`
	LowerBound      *float64  `json:"lower_bound,omitempty"`
	Trend           string    `json:"trend,omitempty"`
}

type Link struct {
	ID        string    `json:"id"`
	Medium    string    `json:"medium"`
	Endpoints [2]string `json:"endpoints"`
	State     string    `json:"state"`
	Reason    string    `json:"reason"`
	Coverage  string    `json:"coverage"`
	Metrics   []Metric  `json:"metrics"`
}

type Device struct {
	ID            string   `json:"id"`
	Model         string   `json:"model"`
	ParentID      string   `json:"parent_id,omitempty"`
	DirectState   string   `json:"direct_state"`
	PathState     string   `json:"path_state"`
	DirectLinks   []string `json:"direct_links,omitempty"`
	UpstreamHints []string `json:"upstream_hints,omitempty"`
}

type Utilization struct {
	SeriesID  string   `json:"series_id"`
	ScopeID   string   `json:"scope_id"`
	DeviceIDs []string `json:"device_ids"`
	Percent   float64  `json:"percent"`
}

type Report struct {
	SchemaVersion         int           `json:"schema_version"`
	State                 string        `json:"state"`
	Reason                string        `json:"reason"`
	RunID                 string        `json:"run_id,omitempty"`
	AcquiredAt            *time.Time    `json:"acquired_at,omitempty"`
	WindowRecords         int           `json:"window_records"`
	ContinuityRecords     int           `json:"continuity_records"`
	Boundary              string        `json:"boundary,omitempty"`
	HistoryTruncated      bool          `json:"history_truncated"`
	PauseSeconds          int           `json:"pause_seconds"`
	MaxAgeSeconds         int           `json:"max_age_seconds"`
	AgeSeconds            *int64        `json:"age_seconds,omitempty"`
	Freshness             string        `json:"freshness"`
	Mode                  string        `json:"mode"`
	DeviceSampleTimeKnown bool          `json:"device_sample_time_known"`
	Links                 []Link        `json:"links,omitempty"`
	Devices               []Device      `json:"devices,omitempty"`
	Utilization           []Utilization `json:"channel_utilization,omitempty"`
	Correlation           string        `json:"correlation,omitempty"`
}

func Unavailable(reason string, pause int) Report {
	if pause < 60 || pause > 3600 {
		pause = 300
	}
	return Report{SchemaVersion: SchemaVersion, State: "unknown", Reason: reason, PauseSeconds: pause, MaxAgeSeconds: pause + 75, Freshness: "unknown", Mode: "historical"}
}

// View evaluates local acquisition age without touching cached evidence. An
// expired or future acquisition must not expose a current assessment.
func (r Report) View(now time.Time, active bool) Report {
	r.Mode = "historical"
	if active {
		r.Mode = "active_session"
	}
	if r.AcquiredAt == nil {
		return r
	}
	age := now.Sub(*r.AcquiredAt)
	seconds := int64(age / time.Second)
	r.AgeSeconds = &seconds
	switch {
	case age < 0:
		r.State, r.Reason, r.Freshness = "unknown", "clock_not_ordered", "unknown"
	case age > time.Duration(r.MaxAgeSeconds)*time.Second:
		r.State, r.Reason, r.Freshness = "stale", "acquisition_too_old", "stale"
	default:
		r.Freshness = "recent_acquisition"
		return r
	}
	r.Links, r.Devices, r.Utilization, r.Correlation = nil, nil, nil, ""
	return r
}

func validSnapshot(s telemetry.Snapshot) bool {
	if s.SchemaVersion != telemetry.SchemaVersion || s.Status != "available" || s.RunStatus != "complete" || s.Source != "manufacturer_mesh_schema" || (s.SchemaCoverage != "observed_subset" && s.SchemaCoverage != "documented_subset") || s.AcquiredAt == nil || s.AcquiredAt.IsZero() || s.RunID == "" || s.TopologyID == "" || s.MasterID == "" || s.StartedAt.IsZero() || s.AcquiredAt.Before(s.StartedAt) || s.AcquiredAt.After(s.EndedAt) || len(s.Devices) == 0 || len(s.Devices) > 32 || len(s.Interfaces) > 256 || len(s.Links) > 128 || len(s.Series) > 1024 {
		return false
	}
	devices := map[string]bool{}
	for _, d := range s.Devices {
		if d.ID == "" || devices[d.ID] {
			return false
		}
		devices[d.ID] = true
	}
	if !devices[s.MasterID] {
		return false
	}
	links := map[string]bool{}
	for _, l := range s.Links {
		a, b := l.Endpoints[0].DeviceID, l.Endpoints[1].DeviceID
		if l.ID == "" || links[l.ID] || a == b || !devices[a] || !devices[b] {
			return false
		}
		links[l.ID] = true
	}
	return true
}

type contextValue struct {
	Status  model.Status
	Quality string
	Value   *float64
	Text    *string
}

type snapshotContext struct {
	Firmware   map[string]string
	Channels   map[string]contextValue
	Interfaces map[string]string
}

func contextOf(s telemetry.Snapshot) snapshotContext {
	c := snapshotContext{Firmware: map[string]string{}, Channels: map[string]contextValue{}, Interfaces: map[string]string{}}
	for _, d := range s.Devices {
		c.Firmware[d.ID] = d.Firmware
	}
	for _, i := range s.Interfaces {
		c.Interfaces[i.ID] = i.ChannelContext
	}
	for _, g := range s.Series {
		switch g.Metric {
		case "current_channel", "primary_freq", "channel_width":
			c.Channels[g.ID] = contextValue{g.Status, g.Quality, g.Value, g.Text}
		}
	}
	return c
}

func boundary(prior, next telemetry.Batch, maxGap time.Duration) string {
	a, b := prior.Snapshot, next.Snapshot
	if !validSnapshot(a) || !validSnapshot(b) {
		return "snapshot_gap"
	}
	if next.ComparisonStatus != "compared" || next.PreviousRunID != a.RunID || a.RunID == b.RunID {
		return "comparison_boundary"
	}
	if a.MasterID != b.MasterID || a.MeshSchema != b.MeshSchema || a.SchemaCoverage != b.SchemaCoverage || a.Source != b.Source || a.TopologyID != b.TopologyID || len(next.Events) != 0 {
		return "topology_or_source_changed"
	}
	if !reflect.DeepEqual(contextOf(a), contextOf(b)) {
		return "firmware_or_channel_changed"
	}
	delta := b.AcquiredAt.Sub(*a.AcquiredAt)
	if delta <= 0 || delta > maxGap {
		return "acquisition_gap"
	}
	return ""
}

func validNumber(g telemetry.Series) bool {
	return g.Status == model.VerifiedRead && (g.Quality == "reported" || g.Quality == "consistent_shared_evidence") && g.Value != nil && g.Text == nil && !math.IsNaN(*g.Value) && !math.IsInf(*g.Value, 0)
}

func family(g telemetry.Series) string {
	if g.Scope != "directed_link" || g.FromDeviceID == "" || g.ToDeviceID == "" || g.FromDeviceID == g.ToDeviceID {
		return ""
	}
	switch {
	case g.Metric == "link_rate" && g.Unit == "kbit/s":
		return "rate"
	case g.Metric == "rcpi" && g.Unit == "dBm", g.Metric == "rsni" && g.Unit == "dB":
		return "signal"
	default:
		return ""
	}
}

func sameSeries(a, b telemetry.Series) bool {
	return a.ID == b.ID && a.Scope == b.Scope && a.ScopeID == b.ScopeID && a.Metric == b.Metric && a.Unit == b.Unit && a.FromDeviceID == b.FromDeviceID && a.ToDeviceID == b.ToDeviceID
}

func metricKey(g telemetry.Series) [4]string {
	return [4]string{g.ScopeID, g.Metric, g.FromDeviceID, g.ToDeviceID}
}

type seriesIndex map[string]telemetry.Series

func index(s telemetry.Snapshot) seriesIndex {
	out := seriesIndex{}
	counts := map[string]int{}
	keys := map[[4]string]int{}
	for _, g := range s.Series {
		counts[g.ID]++
		if family(g) != "" {
			keys[metricKey(g)]++
		}
	}
	for _, g := range s.Series {
		if g.ID != "" && counts[g.ID] == 1 && (family(g) == "" || keys[metricKey(g)] == 1) {
			out[g.ID] = g
		}
	}
	return out
}

func median(values []float64) float64 {
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	n := len(sorted)
	if n%2 == 1 {
		return sorted[n/2]
	}
	return sorted[n/2-1]/2 + sorted[n/2]/2
}

// A metric uses only a contiguous suffix of valid samples. The last three
// are held out; they never lower their own reference distribution.
func assessMetric(g telemetry.Series, indexes []seriesIndex) Metric {
	m := Metric{SeriesID: g.ID, Name: g.Metric, Unit: g.Unit, From: g.FromDeviceID, To: g.ToDeviceID, State: "unknown", Reason: "missing_or_conflicting_value"}
	var backwards []float64
	for i := len(indexes) - 1; i >= 0; i-- {
		x, ok := indexes[i][g.ID]
		if !ok || !sameSeries(g, x) || !validNumber(x) || (family(x) == "rate" && *x.Value < 0) {
			break
		}
		backwards = append(backwards, *x.Value)
	}
	if len(backwards) == 0 {
		return m
	}
	for i, j := 0, len(backwards)-1; i < j; i, j = i+1, j-1 {
		backwards[i], backwards[j] = backwards[j], backwards[i]
	}
	n := len(backwards)
	start := max(0, n-RecentCount)
	m.Recent = append([]float64(nil), backwards[start:]...)
	m.BaselineSamples = start
	if start < MinimumBaseline {
		m.State, m.Reason = "learning", "insufficient_contiguous_samples"
		return m
	}
	baseline := backwards[:start]
	center := median(baseline)
	deviations := make([]float64, len(baseline))
	for i, v := range baseline {
		deviations[i] = math.Abs(v - center)
	}
	spread := median(deviations)
	lower := center - MADMultiplier*spread
	if math.IsInf(spread, 0) || math.IsInf(lower, 0) || math.IsNaN(lower) {
		m.State, m.Reason = "unknown", "invalid_statistic"
		return m
	}
	m.Median, m.MAD = &center, &spread
	if spread > 0 {
		m.LowerBound = &lower
	}
	m.Trend = "not_decreasing"
	a, b, c := m.Recent[0], m.Recent[1], m.Recent[2]
	if a >= b && b >= c && a > c && c < center {
		m.Trend = "decreasing"
	}
	allBelow := a < lower && b < lower && c < lower
	switch {
	case allBelow && spread > 0:
		m.State, m.Reason = "persistent", "three_below_reference_bound"
	case allBelow:
		m.State, m.Reason = "unscaled", "zero_mad_persistent_lower_values"
	case m.Trend == "decreasing":
		m.State, m.Reason = "trend", "decreasing_recent_values"
	case c < lower:
		m.State, m.Reason = "single_deviation", "latest_below_reference_bound"
	default:
		m.State, m.Reason = "observed", "no_persistent_lower_deviation"
	}
	return m
}

func rank(state string) int {
	switch state {
	case "correlated_deviation":
		return 5
	case "watch":
		return 4
	case "unknown":
		return 3
	case "learning":
		return 2
	case "observed":
		return 1
	default:
		return 0
	}
}

func assessLink(l telemetry.Link, series []telemetry.Series, indexes []seriesIndex) Link {
	out := Link{ID: l.ID, Medium: l.Medium, Endpoints: [2]string{l.Endpoints[0].DeviceID, l.Endpoints[1].DeviceID}, State: "unknown", Reason: "no_eligible_metrics", Metrics: []Metric{}}
	evidence := map[[2]string]map[string]bool{}
	coverage := map[[2]string]map[string]bool{}
	watch, unknown, learning, observed := false, false, false, false
	seen := map[[4]string]bool{}
	for _, g := range series {
		f := family(g)
		if g.ScopeID != l.ID || f == "" || (l.Medium != "WLAN" && f == "signal") {
			continue
		}
		if !((g.FromDeviceID == out.Endpoints[0] && g.ToDeviceID == out.Endpoints[1]) || (g.FromDeviceID == out.Endpoints[1] && g.ToDeviceID == out.Endpoints[0])) {
			continue
		}
		key := metricKey(g)
		if seen[key] {
			continue
		}
		seen[key] = true
		m := assessMetric(g, indexes)
		out.Metrics = append(out.Metrics, m)
		if m.State != "unknown" {
			dir := [2]string{m.From, m.To}
			if coverage[dir] == nil {
				coverage[dir] = map[string]bool{}
			}
			coverage[dir][f] = true
		}
		switch m.State {
		case "persistent":
			watch = true
			dir := [2]string{m.From, m.To}
			if evidence[dir] == nil {
				evidence[dir] = map[string]bool{}
			}
			evidence[dir][f] = true
		case "unscaled", "trend", "single_deviation":
			watch = true
		case "unknown":
			unknown = true
		case "learning":
			learning = true
		case "observed":
			observed = true
		}
	}
	sort.Slice(out.Metrics, func(i, j int) bool { return out.Metrics[i].SeriesID < out.Metrics[j].SeriesID })
	out.Coverage = "partial"
	both := true
	for _, dir := range [][2]string{{out.Endpoints[0], out.Endpoints[1]}, {out.Endpoints[1], out.Endpoints[0]}} {
		if !coverage[dir]["rate"] || (l.Medium == "WLAN" && !coverage[dir]["signal"]) {
			both = false
		}
	}
	if both {
		if l.Medium == "WLAN" {
			out.Coverage = "rate_and_signal_both_directions"
		} else {
			out.Coverage = "rate_both_directions_only"
		}
	}
	if !both {
		unknown = true
	}
	for _, v := range evidence {
		if v["rate"] && v["signal"] {
			out.State, out.Reason = "correlated_deviation", "same_direction_rate_and_signal_persistent"
			return out
		}
	}
	switch {
	case watch:
		out.State, out.Reason = "watch", "isolated_or_unscaled_observation"
	case learning && !observed:
		out.State, out.Reason = "learning", "insufficient_reference_samples"
	case unknown:
		out.State, out.Reason = "unknown", "incomplete_metric_evidence"
	case learning:
		out.State, out.Reason = "learning", "insufficient_reference_samples"
	case observed:
		out.State, out.Reason = "observed", "no_persistent_lower_deviation_observed"
	}
	return out
}

func assessDevices(s telemetry.Snapshot, links []Link) []Device {
	byID := map[string]telemetry.Device{}
	for _, d := range s.Devices {
		byID[d.ID] = d
	}
	out := make([]Device, 0, len(s.Devices))
	for _, d := range s.Devices {
		row := Device{ID: d.ID, Model: d.Model, ParentID: d.ParentID, DirectState: "unknown", PathState: "unknown"}
		if d.ID == s.MasterID {
			row.DirectState, row.PathState = "not_assessed", "master"
			out = append(out, row)
			continue
		}
		seen := map[string]bool{}
		current := d
		first := true
		complete := true
		for current.ID != s.MasterID {
			parent, ok := byID[current.ParentID]
			if seen[current.ID] || !ok || parent.ID == current.ID {
				complete = false
				break
			}
			seen[current.ID] = true
			found := false
			for _, l := range links {
				if !((l.Endpoints[0] == current.ID && l.Endpoints[1] == parent.ID) || (l.Endpoints[1] == current.ID && l.Endpoints[0] == parent.ID)) {
					continue
				}
				found = true
				if first {
					if len(row.DirectLinks) == 0 || rank(l.State) > rank(row.DirectState) {
						row.DirectState = l.State
					}
					row.DirectLinks = append(row.DirectLinks, l.ID)
				} else if l.State == "correlated_deviation" || l.State == "watch" {
					row.UpstreamHints = append(row.UpstreamHints, l.ID)
				}
			}
			if !found {
				complete = false
				break
			}
			current = parent
			first = false
		}
		if !complete {
			row.UpstreamHints = nil
		}
		if complete {
			row.PathState = "reported_parent_chain"
			if len(row.UpstreamHints) > 0 {
				row.PathState = "upstream_observation"
			}
		}
		sort.Strings(row.DirectLinks)
		sort.Strings(row.UpstreamHints)
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Evaluate expects history storage order, oldest first, and never bridges a
// discontinuity even when a prior topology happens to match again later.
func Evaluate(batches []telemetry.Batch, truncated bool, pause int) Report {
	r := Unavailable("no_history_records", pause)
	if len(batches) > WindowLimit {
		batches = batches[len(batches)-WindowLimit:]
		truncated = true
	}
	r.WindowRecords, r.HistoryTruncated = len(batches), truncated
	if len(batches) == 0 {
		return r
	}
	newest := batches[len(batches)-1].Snapshot
	r.RunID = newest.RunID
	if !validSnapshot(newest) {
		r.Reason = "latest_snapshot_unavailable"
		return r
	}
	r.AcquiredAt = newest.AcquiredAt
	start := len(batches) - 1
	for start > 0 {
		if why := boundary(batches[start-1], batches[start], time.Duration(r.MaxAgeSeconds)*time.Second); why != "" {
			r.Boundary = why
			break
		}
		start--
	}
	r.ContinuityRecords = len(batches) - start
	indexes := make([]seriesIndex, 0, r.ContinuityRecords)
	for _, b := range batches[start:] {
		indexes = append(indexes, index(b.Snapshot))
	}
	r.State, r.Reason = "unknown", "no_eligible_links"
	correlated := 0
	for _, l := range newest.Links {
		a := assessLink(l, newest.Series, indexes)
		if len(r.Links) == 0 || rank(a.State) > rank(r.State) {
			r.State, r.Reason = a.State, a.Reason
		}
		if a.State == "correlated_deviation" {
			correlated++
		}
		r.Links = append(r.Links, a)
	}
	sort.Slice(r.Links, func(i, j int) bool { return r.Links[i].ID < r.Links[j].ID })
	r.Devices = assessDevices(newest, r.Links)
	if correlated > 1 {
		r.Correlation = "multiple_links_observed_common_source_not_excluded"
	}
	for _, g := range newest.Series {
		if g.Metric != "channel_utilization" || g.Unit != "percent" || !validNumber(g) || *g.Value < 0 || *g.Value > 100 {
			continue
		}
		if _, ok := indexes[len(indexes)-1][g.ID]; !ok {
			continue
		}
		ids := map[string]bool{}
		for _, o := range g.Observations {
			if o.DeviceID != "" {
				ids[o.DeviceID] = true
			}
		}
		u := Utilization{SeriesID: g.ID, ScopeID: g.ScopeID, Percent: *g.Value, DeviceIDs: []string{}}
		for id := range ids {
			u.DeviceIDs = append(u.DeviceIDs, id)
		}
		sort.Strings(u.DeviceIDs)
		r.Utilization = append(r.Utilization, u)
	}
	sort.Slice(r.Utilization, func(i, j int) bool { return r.Utilization[i].SeriesID < r.Utilization[j].SeriesID })
	return r
}
