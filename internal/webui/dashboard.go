package webui

import (
	"math"
	"net/http"
	"sort"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/health"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

const dashboardSeriesLimit = 1024
const dashboardEventLimit = 512

// Dashboard data is an immutable, bounded presentation projection of the same
// verified history window used by M06. It is not a second health engine.
type dashboardSeries struct {
	ID           string   `json:"id"`
	Scope        string   `json:"scope"`
	ScopeID      string   `json:"scope_id"`
	Metric       string   `json:"metric"`
	Unit         string   `json:"unit"`
	From         string   `json:"from_device_id,omitempty"`
	To           string   `json:"to_device_id,omitempty"`
	InterfaceIDs []string `json:"interface_ids,omitempty"`
	DeviceIDs    []string `json:"device_ids,omitempty"`
	MasterID     string   `json:"master_id,omitempty"`
}

type dashboardEvent struct {
	Kind   string    `json:"kind"`
	Entity string    `json:"entity"`
	ID     string    `json:"id"`
	At     time.Time `json:"at"`
}

type dashboardFrame struct {
	RunID     string             `json:"run_id"`
	At        time.Time          `json:"at"`
	Available bool               `json:"available"`
	Reason    string             `json:"reason,omitempty"`
	Boundary  string             `json:"boundary,omitempty"`
	Values    map[string]float64 `json:"values"`
	Events    []dashboardEvent   `json:"events,omitempty"`
	MasterID  string             `json:"master_id,omitempty"`
}

type dashboardView struct {
	TopologyPreview *topologyPreview      `json:"topology_preview,omitempty"`
	SchemaVersion   int                   `json:"schema_version"`
	State           string                `json:"state"`
	RunID           string                `json:"run_id,omitempty"`
	SnapshotRunID   string                `json:"snapshot_run_id,omitempty"`
	MasterID        string                `json:"master_id,omitempty"`
	AcquiredAt      *time.Time            `json:"acquired_at,omitempty"`
	Truncated       bool                  `json:"truncated"`
	SeriesLimited   bool                  `json:"series_limited"`
	EventsLimited   bool                  `json:"events_limited"`
	Devices         []telemetry.Device    `json:"devices,omitempty"`
	Interfaces      []telemetry.Interface `json:"interfaces,omitempty"`
	Links           []telemetry.Link      `json:"links,omitempty"`
	Series          []dashboardSeries     `json:"series,omitempty"`
	Frames          []dashboardFrame      `json:"frames,omitempty"`
}

func dashboardUnavailable() dashboardView {
	return dashboardView{SchemaVersion: 1, State: "unavailable"}
}

func dashboardMetric(g telemetry.Series) bool {
	if g.ID == "" || g.ScopeID == "" {
		return false
	}
	switch g.Scope {
	case "directed_link":
		if g.FromDeviceID == "" || g.ToDeviceID == "" || g.FromDeviceID == g.ToDeviceID {
			return false
		}
		return g.Metric == "link_rate" && g.Unit == "kbit/s" ||
			g.Metric == "rcpi" && g.Unit == "dBm" ||
			g.Metric == "rsni" && g.Unit == "dB"
	case "interface", "radio_association":
		return g.Metric == "current_channel" && g.Unit == "channel" ||
			g.Metric == "channel_utilization" && g.Unit == "percent" ||
			g.Metric == "primary_freq" && g.Unit == "kHz"
	default:
		return false
	}
}

func dashboardNumber(g telemetry.Series) bool {
	if g.Status != model.VerifiedRead || (g.Quality != "reported" && g.Quality != "consistent_shared_evidence") ||
		g.Value == nil || g.Text != nil || math.IsNaN(*g.Value) || math.IsInf(*g.Value, 0) {
		return false
	}
	v := *g.Value
	switch g.Metric {
	case "link_rate":
		return v >= 0
	case "channel_utilization":
		return v >= 0 && v <= 100
	case "current_channel", "primary_freq":
		return v > 0
	default:
		return true
	}
}

func dashboardMeta(g telemetry.Series) dashboardSeries {
	m := dashboardSeries{ID: g.ID, Scope: g.Scope, ScopeID: g.ScopeID, Metric: g.Metric, Unit: g.Unit, From: g.FromDeviceID, To: g.ToDeviceID}
	devices, interfaces := map[string]bool{}, map[string]bool{}
	for _, o := range g.Observations {
		if o.DeviceID != "" {
			devices[o.DeviceID] = true
		}
		if o.InterfaceID != "" {
			interfaces[o.InterfaceID] = true
		}
	}
	for id := range devices {
		m.DeviceIDs = append(m.DeviceIDs, id)
	}
	for id := range interfaces {
		m.InterfaceIDs = append(m.InterfaceIDs, id)
	}
	sort.Strings(m.DeviceIDs)
	sort.Strings(m.InterfaceIDs)
	return m
}

func dashboardSameSeries(a dashboardSeries, g telemetry.Series) bool {
	return a.ID == g.ID && a.Scope == g.Scope && a.ScopeID == g.ScopeID && a.Metric == g.Metric &&
		a.Unit == g.Unit && a.From == g.FromDeviceID && a.To == g.ToDeviceID
}

func dashboardMetricKey(g telemetry.Series) [4]string {
	return [4]string{g.ScopeID, g.Metric, g.FromDeviceID, g.ToDeviceID}
}

func projectDashboard(batches []telemetry.Batch, truncated bool, pause int) dashboardView {
	out := dashboardUnavailable()
	if len(batches) > health.WindowLimit {
		batches = batches[len(batches)-health.WindowLimit:]
		truncated = true
	}
	out.Truncated = truncated
	if len(batches) == 0 {
		return out
	}
	out.State, out.RunID = "ready", batches[len(batches)-1].Snapshot.RunID
	// Reuse M06's exact boundary and acquisition-validation contract on each
	// adjacent pair. At most 20 evaluations of one or two snapshots per append.
	// No IO and no per-poll calculation; duration/resource qualification is M08.
	out.Frames = make([]dashboardFrame, len(batches))
	for i, b := range batches {
		start := max(0, i-1)
		pair := health.Evaluate(batches[start:i+1], false, pause)
		s := b.Snapshot
		f := dashboardFrame{RunID: s.RunID, At: s.EndedAt, Values: map[string]float64{}, Reason: s.Reason, Available: pair.AcquiredAt != nil, Boundary: pair.Boundary}
		if f.Available {
			f.At = *pair.AcquiredAt
			f.MasterID = s.MasterID
			out.MasterID = s.MasterID
			out.SnapshotRunID, out.AcquiredAt = s.RunID, pair.AcquiredAt
			out.Devices, out.Interfaces, out.Links = s.Devices, s.Interfaces, s.Links
		} else {
			f.Boundary = "snapshot_gap"
			if f.Reason == "" {
				f.Reason = "latest_snapshot_unavailable"
			}
		}
		if i == 0 && f.Available {
			f.Boundary = "window_start"
		}
		out.Frames[i] = f
	}
	// Prioritize the most recent metadata if the union exceeds the cap.
	// Series IDs and semantic tuple must both match; duplicates are absent.
	metadata := map[string]dashboardSeries{}
	eventCount := 0
	for i := len(batches) - 1; i >= 0; i-- {
		b := batches[i]
		f := &out.Frames[i]
		for _, e := range b.Events {
			if eventCount >= dashboardEventLimit {
				out.EventsLimited = true
				break
			}
			f.Events = append(f.Events, dashboardEvent{Kind: e.Kind, Entity: e.Entity, ID: e.ID, At: e.ObservedAt})
			eventCount++
		}
		if !f.Available {
			continue
		}
		counts := map[string]int{}
		keys := map[[4]string]int{}
		for _, g := range b.Snapshot.Series {
			counts[g.ID]++
			if dashboardMetric(g) {
				keys[dashboardMetricKey(g)]++
			}
		}
		for _, g := range b.Snapshot.Series {
			if !dashboardMetric(g) || counts[g.ID] != 1 || keys[dashboardMetricKey(g)] != 1 {
				continue
			}
			m, ok := metadata[g.ID]
			if !ok {
				if len(metadata) >= dashboardSeriesLimit {
					out.SeriesLimited = true
					continue
				}
				m = dashboardMeta(g)
				m.MasterID = b.Snapshot.MasterID
				metadata[g.ID] = m
			} else if m.MasterID != b.Snapshot.MasterID {
				m.MasterID = "" // mixed master scopes: do not resolve an alias
				metadata[g.ID] = m
			}
			if dashboardSameSeries(m, g) && dashboardNumber(g) {
				f.Values[g.ID] = *g.Value
			}
		}
	}
	for _, m := range metadata {
		out.Series = append(out.Series, m)
	}
	sort.Slice(out.Series, func(i, j int) bool { return out.Series[i].ID < out.Series[j].ID })
	return out
}

// The same host, origin and token gates as /api/status apply before this
// handler is reached. Only the cached projection is returned; never credentials
// or raw evidence. A failed storage gate suppresses even a cached old view.
func (s *Server) dashboardRequest(w http.ResponseWriter) {
	s.mu.Lock()
	v := dashboardUnavailable()
	if s.history != nil {
		status, ok := s.history.TryUIStatus()
		if ok && (status.State == "ready" || status.State == "validating") && status.LastWrite != "not_saved" && status.LastWrite != "committed_with_error" &&
			s.dashboard.RunID != "" && s.dashboard.RunID == s.healthReport.RunID {
			v = s.dashboard
		}
	}
	if v.State != "ready" && s.topologyPreview != nil {
		if s.monitor.status.Active && s.monitor.status.ProfileRevision == s.topologyPreview.Revision {
			v.TopologyPreview = s.topologyPreview
		}
	}
	s.mu.Unlock()
	writeJSON(w, v)
}
