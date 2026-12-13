// Package telemetry normalizes already sanitized mesh evidence. It performs no IO.
package telemetry

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

const SchemaVersion = 1

var deviceID = regexp.MustCompile("^dev-[0-9a-f]{24}$")
var runID = regexp.MustCompile("^[0-9a-f]{32}$")

type Device struct {
	ID             string       `json:"id"`
	Model          string       `json:"model"`
	Firmware       string       `json:"firmware"`
	Role           string       `json:"role"`
	ParentID       string       `json:"parent_id,omitempty"`
	Uplink         string       `json:"uplink"`
	ParentEvidence string       `json:"parent_evidence"`
	Reachability   model.Status `json:"reachability"`
}

type Interface struct {
	ID             string   `json:"id"`
	DeviceID       string   `json:"device_id"`
	RadioIDs       []string `json:"radio_ids,omitempty"`
	Mode           string   `json:"mode"`
	Band           string   `json:"band"`
	ChannelContext string   `json:"channel_context"`
}

type Endpoint struct {
	DeviceID    string `json:"device_id"`
	InterfaceID string `json:"interface_id,omitempty"`
}

type Link struct {
	ID        string      `json:"id"`
	Medium    string      `json:"medium"`
	Endpoints [2]Endpoint `json:"endpoints"`
}

// Observation retains a local perspective; it is not an independent sample
// when another perspective in the same series describes the same quantity.
type Observation struct {
	DeviceID    string       `json:"device_id"`
	InterfaceID string       `json:"interface_id,omitempty"`
	Direction   string       `json:"direction,omitempty"`
	Status      model.Status `json:"status"`
	Value       *float64     `json:"value,omitempty"`
	Text        *string      `json:"text,omitempty"`
	Limits      string       `json:"limits,omitempty"`
}

// Series is one candidate time series per normalized quantity. All observations
// share Snapshot.AcquiredAt and the manufacturer mesh source. Grouping by radio
// associations does not assert physical radio identity.
type Series struct {
	ID           string        `json:"id"`
	Scope        string        `json:"scope"`
	ScopeID      string        `json:"scope_id"`
	Metric       string        `json:"metric"`
	Unit         string        `json:"unit,omitempty"`
	FromDeviceID string        `json:"from_device_id,omitempty"`
	ToDeviceID   string        `json:"to_device_id,omitempty"`
	Status       model.Status  `json:"status"`
	Quality      string        `json:"quality"`
	Value        *float64      `json:"value,omitempty"`
	Text         *string       `json:"text,omitempty"`
	Observations []Observation `json:"observations"`
}

type Snapshot struct {
	SchemaVersion  int         `json:"schema_version"`
	RunID          string      `json:"run_id"`
	SourceCommit   string      `json:"source_commit"`
	RunStatus      string      `json:"run_status"`
	StartedAt      time.Time   `json:"started_at"`
	EndedAt        time.Time   `json:"ended_at"`
	AcquiredAt     *time.Time  `json:"acquired_at,omitempty"`
	DeviceSampleAt *time.Time  `json:"device_sample_at"`
	Freshness      string      `json:"freshness"`
	Source         string      `json:"source"`
	MeshSchema     string      `json:"mesh_schema,omitempty"`
	SchemaCoverage string      `json:"schema_coverage,omitempty"`
	Status         string      `json:"status"`
	Reason         string      `json:"reason,omitempty"`
	MasterID       string      `json:"master_id,omitempty"`
	TopologyID     string      `json:"topology_id,omitempty"`
	Devices        []Device    `json:"devices,omitempty"`
	Interfaces     []Interface `json:"interfaces,omitempty"`
	Links          []Link      `json:"links,omitempty"`
	Series         []Series    `json:"series,omitempty"`
}

func stableID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func fingerprint(v any) string {
	b, _ := json.Marshal(v) // typed topology structs contain no floats or unsupported types
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Normalize consumes the trusted output of report.Sanitize, never raw SOAP,
// raw MeshList, credentials or user-entered endpoint strings. No guessed
// physical identity, source measurement time or missing numeric value.
func Normalize(r model.Report) Snapshot {
	base := Snapshot{
		SchemaVersion: SchemaVersion, RunID: r.RunID, SourceCommit: r.SourceCommit,
		RunStatus: r.CompletionStatus, StartedAt: r.StartedAt.UTC(), EndedAt: r.EndedAt.UTC(),
		Freshness: "unknown", Source: "manufacturer_mesh_schema", MeshSchema: r.MeshSchema,
		SchemaCoverage: r.MeshSchemaCompatibility, Status: "unavailable",
	}
	reject := func(reason string) Snapshot {
		out := base
		out.Reason = reason
		return out
	}
	if r.RunKind != "mesh_telemetry" || r.CompletionStatus != "complete" || !r.TargetScope.MeshSnapshotAvailable {
		return reject("no_complete_snapshot")
	}
	if r.MeshSchemaCompatibility != "observed_subset" && r.MeshSchemaCompatibility != "documented_subset" {
		return reject("unsupported_schema")
	}
	if !runID.MatchString(r.RunID) || r.StartedAt.IsZero() || r.EndedAt.Before(r.StartedAt) ||
		len(r.Devices) == 0 || len(r.Devices) > 32 || r.TargetScope.MeshMembers != len(r.Devices) ||
		r.TargetScope.DirectlyVerifiedMeshMembers != 1 {
		return reject("invalid_snapshot_scope")
	}
	devices := map[string]Device{}
	master := ""
	for _, d := range r.Devices {
		if !deviceID.MatchString(d.ID) || devices[d.ID].ID != "" || (d.Role != "master" && d.Role != "slave") {
			return reject("ambiguous_device_identity")
		}
		if d.Role == "master" {
			if master != "" || d.Reachability != model.VerifiedRead || d.ParentID != "" {
				return reject("ambiguous_master_identity")
			}
			master = d.ID
		}
		devices[d.ID] = Device{ID: d.ID, Model: d.Model, Firmware: d.Firmware, Role: d.Role,
			ParentID: d.ParentID, Uplink: d.Uplink, ParentEvidence: d.ParentEvidence, Reachability: d.Reachability}
	}
	if master == "" || len(r.TargetAttempts) != 1 || r.TargetAttempts[0].DeviceID != master ||
		r.TargetAttempts[0].CandidateID != master || r.TargetAttempts[0].IdentityEvidence != "direct_model_and_address" {
		return reject("unverified_master_identity")
	}
	for _, d := range devices {
		if d.ParentID != "" && (d.ParentID == d.ID || devices[d.ParentID].ID == "") {
			return reject("invalid_parent_identity")
		}
	}
	interfaces := map[string]Interface{}
	links := map[string]Link{}
	series := map[string]Series{}
	var acquired time.Time
	for _, d := range r.Devices {
		for _, c := range d.Capabilities {
			if c.Source != "manufacturer_mesh_schema" || c.Service != "MeshTopology" || c.Action != "snapshot" {
				continue
			}
			if !deviceID.MatchString(c.Instance) || c.ObservedAt.IsZero() || c.ObservedAt.Before(r.StartedAt) || c.ObservedAt.After(r.EndedAt) {
				return reject("invalid_observation")
			}
			if acquired.IsZero() {
				acquired = c.ObservedAt.UTC()
			} else if !acquired.Equal(c.ObservedAt) {
				return reject("mixed_acquisition_times")
			}
			var iface Interface
			if c.Interface != nil {
				x := c.Interface
				if !deviceID.MatchString(x.ID) {
					return reject("invalid_interface_identity")
				}
				radios := slices.Clone(x.RadioIDs)
				sort.Strings(radios)
				radios = slices.Compact(radios)
				for _, id := range radios {
					if !deviceID.MatchString(id) {
						return reject("invalid_radio_identity")
					}
				}
				iface = Interface{ID: x.ID, DeviceID: d.ID, RadioIDs: radios, Mode: x.Mode, Band: x.Band, ChannelContext: x.ChannelContext}
				if prior, ok := interfaces[x.ID]; ok && fingerprint(prior) != fingerprint(iface) {
					return reject("ambiguous_interface_identity")
				}
				interfaces[x.ID] = iface
			}
			g := Series{Metric: c.Field, Unit: c.Unit}
			if c.PeerID != "" {
				peer := c.PeerID
				if peer == d.ID || devices[peer].ID == "" || !slices.Contains([]string{"WLAN", "LAN", "PLC"}, c.LinkMedium) {
					return reject("invalid_link_identity")
				}
				first, second := d.ID, peer
				if first > second {
					first, second = second, first
				}
				l, ok := links[c.Instance]
				if !ok {
					l = Link{ID: c.Instance, Medium: c.LinkMedium, Endpoints: [2]Endpoint{{DeviceID: first}, {DeviceID: second}}}
				}
				if l.Medium != c.LinkMedium || l.Endpoints[0].DeviceID != first || l.Endpoints[1].DeviceID != second {
					return reject("ambiguous_link_identity")
				}
				for i := range l.Endpoints {
					if l.Endpoints[i].DeviceID == d.ID && iface.ID != "" {
						if l.Endpoints[i].InterfaceID != "" && l.Endpoints[i].InterfaceID != iface.ID {
							return reject("ambiguous_link_endpoint")
						}
						l.Endpoints[i].InterfaceID = iface.ID
					}
				}
				links[c.Instance] = l
				g.Scope, g.ScopeID = "directed_link", c.Instance
				switch c.Field {
				case "current_link_rate_rx", "current_link_rate_tx":
					g.Metric = "link_rate"
					g.FromDeviceID, g.ToDeviceID = peer, d.ID
					if c.Direction == "tx" && c.Field == "current_link_rate_tx" {
						g.FromDeviceID, g.ToDeviceID = d.ID, peer
					} else if c.Direction != "rx" || c.Field != "current_link_rate_rx" {
						return reject("invalid_link_direction")
					}
				case "rcpi", "rsni":
					if c.Direction != "rx" {
						return reject("invalid_link_direction")
					}
					g.FromDeviceID, g.ToDeviceID = peer, d.ID
				default:
					return reject("unknown_link_metric")
				}
			} else {
				if iface.ID == "" || c.Instance != iface.ID || !slices.Contains([]string{"current_channel", "channel_utilization", "primary_freq", "channel_width"}, c.Field) {
					return reject("invalid_interface_metric")
				}
				g.Scope, g.ScopeID = "interface", iface.ID
				if len(iface.RadioIDs) > 0 && iface.Band != "unknown" && iface.ChannelContext == "valid" {
					g.Scope = "radio_association"
					g.ScopeID = stableID(append([]string{"radio_association", d.ID, iface.Band, iface.ChannelContext}, iface.RadioIDs...)...)
				}
			}
			g.ID = stableID(g.Scope, g.ScopeID, g.Metric, g.Unit, g.FromDeviceID, g.ToDeviceID, c.LinkMedium)
			if old, ok := series[g.ID]; ok {
				g = old
			}
			o := Observation{DeviceID: d.ID, InterfaceID: iface.ID, Direction: c.Direction, Status: c.Status, Limits: c.Limits}
			if c.Status == model.VerifiedRead {
				o.Value, o.Text = c.Value, c.Text
			}
			g.Observations = append(g.Observations, o)
			series[g.ID] = g
		}
	}
	if acquired.IsZero() {
		return reject("no_metric_evidence")
	}
	out := base
	out.Status, out.MasterID, out.AcquiredAt = "available", master, &acquired
	for _, k := range sortedKeys(devices) {
		out.Devices = append(out.Devices, devices[k])
	}
	for _, k := range sortedKeys(interfaces) {
		out.Interfaces = append(out.Interfaces, interfaces[k])
	}
	for _, k := range sortedKeys(links) {
		out.Links = append(out.Links, links[k])
	}
	for _, k := range sortedKeys(series) {
		g := series[k]
		finishSeries(&g)
		out.Series = append(out.Series, g)
	}
	out.TopologyID = fingerprint(topologyRecords(out))
	return out
}

func finishSeries(g *Series) {
	// Sort and collapse exact duplicate evidence, but retain conflicting values.
	sort.Slice(g.Observations, func(i, j int) bool {
		return fingerprint(g.Observations[i]) < fingerprint(g.Observations[j])
	})
	g.Observations = slices.CompactFunc(g.Observations, func(a, b Observation) bool { return fingerprint(a) == fingerprint(b) })
	g.Status, g.Quality = model.Unknown, "unavailable"
	var first *Observation
	missing, conflict := false, false
	for i := range g.Observations {
		o := &g.Observations[i]
		if o.Limits == "conflicting_link_evidence" {
			conflict = true
		}
		if o.Status != model.VerifiedRead || (o.Value == nil) == (o.Text == nil) {
			missing = true
			continue
		}
		if first == nil {
			first = o
			continue
		}
		if fingerprint(o.Value) != fingerprint(first.Value) || fingerprint(o.Text) != fingerprint(first.Text) {
			conflict = true
		}
	}
	switch {
	case conflict:
		g.Quality = "conflicting_evidence"
	case first != nil && missing:
		g.Quality = "partial_evidence"
	case first != nil:
		g.Status, g.Quality, g.Value, g.Text = model.VerifiedRead, "reported", first.Value, first.Text
		if len(g.Observations) > 1 {
			g.Quality = "consistent_shared_evidence"
		}
	default:
		// Preserve a common non-reading status; mixtures remain unknown.
		status := g.Observations[0].Status
		if status != model.VerifiedRead {
			g.Status = status
			for _, o := range g.Observations {
				if o.Status != status {
					g.Status = model.Unknown
				}
			}
		}
	}
}
