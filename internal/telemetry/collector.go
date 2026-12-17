package telemetry

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

// CollectorCycle is the last acquired P0 observation only. It is not persisted
// in the v1 History, a baseline or a health verdict. Values and scopes remain
// separate from the M02 numeric series.
type CollectorCycle struct {
	SchemaVersion int                    `json:"schema_version"`
	RunID         string                 `json:"run_id"`
	MasterID      string                 `json:"master_id,omitempty"`
	SourceCommit  string                 `json:"source_commit"`
	State         string                 `json:"state"`
	Reason        string                 `json:"reason,omitempty"`
	AcquiredAt    *time.Time             `json:"acquired_at,omitempty"`
	PeerState     string                 `json:"peer_state"`
	PeerQueries   int                    `json:"peer_queries"`
	Operations    int                    `json:"operations"`
	Truncated     bool                   `json:"truncated"`
	Rows          []CollectorObservation `json:"rows"`
}

type CollectorObservation struct {
	ID         string    `json:"id"`
	DeviceID   string    `json:"device_id"`
	PeerID     string    `json:"peer_id,omitempty"`
	Scope      string    `json:"scope"`
	ScopeID    string    `json:"scope_id"`
	Band       string    `json:"band"`
	Metric     string    `json:"metric"`
	Direction  string    `json:"direction,omitempty"`
	Source     string    `json:"source"`
	State      string    `json:"state"`
	Value      string    `json:"value,omitempty"`
	Unit       string    `json:"unit,omitempty"`
	Reason     string    `json:"reason"`
	ObservedAt time.Time `json:"observed_at"`
}

const collectorRowsLimit = 1024

var collectorWidths = []string{"20 MHz", "40 MHz", "80 MHz", "160 MHz", "80+80 MHz", "320 MHz"}

func collectorBand(s string) bool {
	return slices.Contains([]string{"2.4 GHz", "5 GHz", "6 GHz"}, s)
}

func collectorInteger(s string, min, max int64) bool {
	n, err := strconv.ParseInt(s, 10, 64)
	return err == nil && n >= min && n <= max && strconv.FormatInt(n, 10) == s
}

// ProjectCollector consumes an accepted M02 snapshot and the same-acquisition
// extended evidence. Only reviewed field/source/scope tuples enter this
// projection. A reported MAC-based ID is required for every endpoint.
func ProjectCollector(s Snapshot, ext *discovery.ExtendedReport, identities []discovery.DeviceIdentity, peerState string, operations int) *CollectorCycle {
	out := &CollectorCycle{SchemaVersion: 1, RunID: s.RunID, SourceCommit: s.SourceCommit, State: "unavailable", Reason: "snapshot_unavailable",
		PeerState: peerState, Operations: operations, Rows: []CollectorObservation{}}
	if s.Status != "available" || s.AcquiredAt == nil || ext == nil || !ext.ObservedAt.Equal(*s.AcquiredAt) ||
		(ext.MeshState != "documented_subset" && ext.MeshState != "observed_subset") {
		return out
	}
	out.MasterID, out.AcquiredAt = s.MasterID, s.AcquiredAt
	out.PeerQueries, out.Truncated = ext.PeerQueries, ext.Truncated
	models, stable := map[string]string{}, map[string]bool{}
	for _, d := range s.Devices {
		models[d.ID] = d.Model
	}
	for _, i := range identities {
		if deviceID.MatchString(i.ID) && i.Model != "" && i.Model != "unknown" && models[i.ID] == i.Model {
			stable[i.ID] = true
		}
	}
	if !stable[s.MasterID] {
		out.Reason = "master_identity_unverified"
		return out
	}
	interfaces, links := map[string]Interface{}, map[string]Link{}
	for _, i := range s.Interfaces {
		interfaces[i.ID] = i
	}
	for _, l := range s.Links {
		links[l.ID] = l
	}
	rows := map[string]CollectorObservation{}
	for _, f := range ext.Fields {
		if !stable[f.DeviceID] || f.ObservedAt.Before(*s.AcquiredAt) || f.ObservedAt.After(s.EndedAt) {
			continue
		}
		r := CollectorObservation{DeviceID: f.DeviceID, PeerID: f.PeerID, Scope: f.Scope, ScopeID: f.ScopeID,
			Band: f.Band, Metric: f.Field, Direction: f.Direction, Source: f.Source, ObservedAt: f.ObservedAt, State: "unknown"}
		validValue := false
		switch {
		case f.Scope == "interface" && f.Source == "mesh_json" && f.PeerID == "" && f.ObservedAt.Equal(*s.AcquiredAt):
			i := interfaces[f.ScopeID]
			if i.DeviceID != f.DeviceID || i.Band != f.Band || !collectorBand(i.Band) {
				continue
			}
			switch {
			case f.Field == "radio_channel_width" && f.Direction == "":
				r.Unit, r.Reason = "width_text", "radio_not_peer_width"
				validValue = i.ChannelContext == "valid" && slices.Contains(collectorWidths, f.Value)
			case strings.HasPrefix(f.Field, "supported_streams_at_") && (f.Direction == "tx" || f.Direction == "rx"):
				width := strings.ReplaceAll(strings.TrimPrefix(f.Field, "supported_streams_at_"), "_", " ")
				if !slices.Contains(collectorWidths, width) {
					continue
				}
				r.Unit, r.Reason = "streams", "supported_not_active"
				validValue = collectorInteger(f.Value, 1, 16)
			default:
				continue
			}
		case f.Scope == "link" || f.Scope == "peer":
			l := links[f.ScopeID]
			if !stable[f.PeerID] || f.PeerID == f.DeviceID || l.Medium != "WLAN" || !collectorBand(f.Band) {
				continue
			}
			local, remote := Interface{}, Interface{}
			for _, e := range l.Endpoints {
				if e.DeviceID == f.DeviceID {
					local = interfaces[e.InterfaceID]
				}
				if e.DeviceID == f.PeerID {
					remote = interfaces[e.InterfaceID]
				}
			}
			if local.DeviceID != f.DeviceID || remote.DeviceID != f.PeerID || local.Band != f.Band || remote.Band != f.Band ||
				local.ChannelContext != "valid" || remote.ChannelContext != "valid" {
				continue
			}
			if f.Scope == "peer" && f.Source == "tr064/GetSpecificAssociatedDeviceInfo" && f.Field == "peer_channel_width" && f.Direction == "" {
				r.Direction, r.Unit, r.Reason = "query_side", "MHz", "associated_peer_not_radio"
				validValue = slices.Contains([]string{"20", "40", "80", "160", "320"}, f.Value)
			} else if f.Scope == "link" && f.Source == "mesh_json" && f.ObservedAt.Equal(*s.AcquiredAt) &&
				((f.Field == "max_data_rate_tx" && f.Direction == "node1_to_node2") || (f.Field == "max_data_rate_rx" && f.Direction == "node2_to_node1")) {
				r.Unit, r.Reason = "kbit/s", "maximum_phy_not_goodput"
				validValue = collectorInteger(f.Value, 1, 1000000000)
			} else {
				continue
			}
		default:
			continue
		}
		if f.State == "reported" && f.Source == "mesh_json" && validValue || f.State == "verified_read" && f.Scope == "peer" && validValue {
			r.State, r.Value = f.State, f.Value
		} else if slices.Contains([]string{"unknown", "not_tested", "conflicting", "unsupported", "inaccessible", "error"}, f.State) {
			r.State = f.State
		}
		if r.State != "reported" && r.State != "verified_read" {
			r.Reason = collectorUnavailableReason(f, peerState)
		}
		// Different manufacturer viewpoints are not interchangeable. No
		// inferred reverse direction and no alias in the key.
		r.ID = stableID("collector_p0", s.MasterID, r.DeviceID, r.PeerID, r.Scope, r.ScopeID, r.Band, r.Metric, r.Direction, r.Unit)
		if old, ok := rows[r.ID]; ok {
			if old.State != r.State || old.Value != r.Value {
				old.State, old.Value = "conflicting", ""
				rows[r.ID] = old
			}
			continue
		}
		if len(rows) >= collectorRowsLimit {
			out.Truncated = true
			continue
		}
		rows[r.ID] = r
	}
	for _, r := range rows {
		out.Rows = append(out.Rows, r)
	}
	sort.Slice(out.Rows, func(i, j int) bool { return out.Rows[i].ID < out.Rows[j].ID })
	out.State, out.Reason = "available", ""
	if len(out.Rows) == 0 {
		out.State, out.Reason = "unavailable", "no_qualified_scope"
	} else if out.Truncated {
		out.State, out.Reason = "partial", "collector_limit"
	}
	return out
}

func collectorUnavailableReason(f discovery.ExtendedField, peerState string) string {
	if peerState == "budget_exhausted" && f.Scope == "peer" && f.Field == "peer_channel_width" &&
		f.Source == "tr064/GetSpecificAssociatedDeviceInfo" && f.State == "not_tested" && f.Limit == discovery.CompletedServiceScanNoMatch {
		return "source_value_unavailable"
	}
	switch f.Limit {
	case "duplicate_evidence_disagrees", "link_identity_conflict", "zero_missing_or_invalid", "zero_count_semantics_unverified",
		"invalid_or_unknown_value", "local_endpoint_interface_missing", "peer_endpoint_interface_missing", "duplicate_endpoint_uid",
		"local_mac_missing_or_invalid", "peer_mac_missing_or_invalid", "endpoint_mac_collision", "local_channel_context_unknown",
		"peer_channel_context_unknown", "endpoint_channel_context_disagrees", "local_mac_ambiguous", "peer_mac_ambiguous",
		"service_channel_missing_or_mismatch", "ambiguous_service_match", "peer_query_budget_exhausted", "association_not_authenticated",
		"authentication_required_or_rejected", "http_unauthorized", "auth_credentials_missing", "auth_challenge_unsupported",
		"auth_challenge_invalid", "auth_digest_rejected", "auth_retry_suppressed", "http_forbidden", "http_service_unavailable",
		"soap_not_authorized", "transport_timeout", "budget_exceeded", "tls_pin_mismatch":
		return f.Limit
	}
	if f.Scope == "peer" && f.State == "not_tested" {
		switch peerState {
		case "disabled":
			return "peer_reads_disabled"
		case "budget_exhausted":
			return "peer_query_budget_exhausted"
		case "blocked":
			return "peer_reads_blocked"
		}
	}
	return "source_value_unavailable"
}

// PeerDiagnostics is transient evidence keyed only by already-qualified
// collector row IDs. Do not extend the persisted History V2 reason vocabulary:
// older readers must continue to accept new records. Never turn a hypothesis
// or a skipped read into a measured value.
func PeerDiagnostics(c *CollectorCycle, ext *discovery.ExtendedReport) map[string]string {
	if c == nil || ext == nil || c.AcquiredAt == nil || !ext.ObservedAt.Equal(*c.AcquiredAt) {
		return nil
	}
	type key struct{ device, peer, link, band string }
	type evidence struct{ mld, unmatched, completedUnmatched bool }
	bySide := map[key]evidence{}
	for _, f := range ext.Fields {
		if f.Scope != "peer" || f.State != "not_tested" || f.Value != "" || !f.ObservedAt.Equal(*c.AcquiredAt) {
			continue
		}
		k := key{f.DeviceID, f.PeerID, f.ScopeID, f.Band}
		v := bySide[k]
		if f.Field == "peer_identity_diagnostic" && f.Source == "mesh_json" && f.Limit == "remote_mld_alias_candidate" {
			v.mld = true
		}
		if f.Field == "peer_channel_width" && f.Source == "tr064/GetSpecificAssociatedDeviceInfo" {
			v.unmatched = f.Limit == "no_verified_eligible_service_match"
			v.completedUnmatched = f.Limit == discovery.CompletedServiceScanNoMatch
		}
		bySide[k] = v
	}
	var out map[string]string
	for _, r := range c.Rows {
		if r.Scope != "peer" || r.Metric != "peer_channel_width" || r.State != "not_tested" || r.Value != "" {
			continue
		}
		v := bySide[key{r.DeviceID, r.PeerID, r.ScopeID, r.Band}]
		reason := ""
		switch {
		case r.Reason == "peer_mac_ambiguous" && v.mld:
			reason = "remote_mld_alias_candidate"
		case r.Reason == "source_value_unavailable" &&
			(v.unmatched && slices.Contains([]string{"complete", "partial", "no_eligible_read"}, c.PeerState) ||
				v.completedUnmatched && slices.Contains([]string{"complete", "partial", "no_eligible_read", "budget_exhausted"}, c.PeerState)):
			reason = "no_verified_eligible_service_match"
		}
		if reason != "" {
			if out == nil {
				out = map[string]string{}
			}
			out[r.ID] = reason
		}
	}
	return out
}
