package telemetry

import (
	"regexp"
	"slices"
	"strings"
)

var collectorCommit = regexp.MustCompile("^(unknown|[0-9a-f]{40})$")

// ValidCollectorCycle protects the versioned history boundary. No raw fields,
// names, addresses, credentials or inferred opposite direction may enter it.
func ValidCollectorCycle(s Snapshot, c *CollectorCycle) bool {
	if c == nil {
		return true
	}
	if c.SchemaVersion != 1 || c.RunID != s.RunID || c.SourceCommit != s.SourceCommit || !collectorCommit.MatchString(c.SourceCommit) ||
		c.PeerQueries < 0 || c.PeerQueries > 16 || c.Operations < 0 || c.Operations > 48 || len(c.Rows) > collectorRowsLimit ||
		!slices.Contains([]string{"disabled", "complete", "partial", "blocked", "budget_exhausted", "identity_unverified", "no_eligible_read"}, c.PeerState) {
		return false
	}
	if c.State == "unavailable" {
		return len(c.Rows) == 0 && slices.Contains([]string{"snapshot_unavailable", "master_identity_unverified", "no_qualified_scope"}, c.Reason) &&
			(c.MasterID == "" || c.MasterID == s.MasterID && deviceID.MatchString(c.MasterID)) &&
			(c.AcquiredAt == nil || s.AcquiredAt != nil && c.AcquiredAt.Equal(*s.AcquiredAt))
	}
	if s.Status != "available" || s.AcquiredAt == nil || c.AcquiredAt == nil || !c.AcquiredAt.Equal(*s.AcquiredAt) ||
		c.MasterID != s.MasterID || !deviceID.MatchString(c.MasterID) || len(c.Rows) == 0 ||
		!(c.State == "available" && c.Reason == "" && !c.Truncated || c.State == "partial" && c.Reason == "collector_limit" && c.Truncated) {
		return false
	}
	devices, interfaces, links, seen := map[string]bool{}, map[string]Interface{}, map[string]Link{}, map[string]bool{}
	for _, d := range s.Devices {
		devices[d.ID] = true
	}
	for _, i := range s.Interfaces {
		interfaces[i.ID] = i
	}
	for _, l := range s.Links {
		links[l.ID] = l
	}
	for _, r := range c.Rows {
		if !devices[r.DeviceID] || !deviceID.MatchString(r.DeviceID) || !collectorBand(r.Band) ||
			r.ObservedAt.Before(*s.AcquiredAt) || r.ObservedAt.After(s.EndedAt) || seen[r.ID] ||
			r.ID != stableID("collector_p0", s.MasterID, r.DeviceID, r.PeerID, r.Scope, r.ScopeID, r.Band, r.Metric, r.Direction, r.Unit) {
			return false
		}
		seen[r.ID] = true
		valid := false
		reason := ""
		switch r.Scope {
		case "interface":
			i := interfaces[r.ScopeID]
			if i.DeviceID != r.DeviceID || i.Band != r.Band || r.PeerID != "" || r.Source != "mesh_json" || !r.ObservedAt.Equal(*s.AcquiredAt) {
				return false
			}
			switch {
			case r.Metric == "radio_channel_width" && r.Unit == "width_text" && r.Direction == "":
				valid, reason = i.ChannelContext == "valid" && slices.Contains(collectorWidths, r.Value), "radio_not_peer_width"
			case strings.HasPrefix(r.Metric, "supported_streams_at_") && r.Unit == "streams" && (r.Direction == "tx" || r.Direction == "rx"):
				if !slices.Contains(collectorWidths, strings.ReplaceAll(strings.TrimPrefix(r.Metric, "supported_streams_at_"), "_", " ")) {
					return false
				}
				valid, reason = collectorInteger(r.Value, 1, 16), "supported_not_active"
			default:
				return false
			}
		case "link", "peer":
			l := links[r.ScopeID]
			if !devices[r.PeerID] || !deviceID.MatchString(r.PeerID) || r.DeviceID == r.PeerID || l.Medium != "WLAN" {
				return false
			}
			local, remote := Interface{}, Interface{}
			for _, e := range l.Endpoints {
				if e.DeviceID == r.DeviceID {
					local = interfaces[e.InterfaceID]
				}
				if e.DeviceID == r.PeerID {
					remote = interfaces[e.InterfaceID]
				}
			}
			if local.DeviceID != r.DeviceID || remote.DeviceID != r.PeerID || local.Band != r.Band || remote.Band != r.Band ||
				local.ChannelContext != "valid" || remote.ChannelContext != "valid" {
				return false
			}
			if r.Scope == "peer" && r.Metric == "peer_channel_width" && r.Unit == "MHz" && r.Direction == "query_side" && r.Source == "tr064/GetSpecificAssociatedDeviceInfo" {
				valid, reason = slices.Contains([]string{"20", "40", "80", "160", "320"}, r.Value), "associated_peer_not_radio"
			} else if r.Scope == "link" && r.Unit == "kbit/s" && r.Source == "mesh_json" && r.ObservedAt.Equal(*s.AcquiredAt) &&
				(r.Metric == "max_data_rate_tx" && r.Direction == "node1_to_node2" || r.Metric == "max_data_rate_rx" && r.Direction == "node2_to_node1") {
				valid, reason = collectorInteger(r.Value, 1, 1000000000), "maximum_phy_not_goodput"
			} else {
				return false
			}
		default:
			return false
		}
		if r.State == "reported" || r.State == "verified_read" {
			if !valid || r.Reason != reason || (r.Scope == "peer") != (r.State == "verified_read") {
				return false
			}
		} else if r.Value != "" || !slices.Contains([]string{"unknown", "not_tested", "conflicting", "unsupported", "inaccessible", "error"}, r.State) ||
			!collectorReasonAllowed(r.Reason, reason) {
			return false
		}
	}
	return true
}

func collectorReasonAllowed(s, original string) bool {
	return s == original || slices.Contains([]string{
		"duplicate_evidence_disagrees", "link_identity_conflict", "zero_missing_or_invalid", "zero_count_semantics_unverified",
		"invalid_or_unknown_value", "local_endpoint_interface_missing", "peer_endpoint_interface_missing", "duplicate_endpoint_uid",
		"local_mac_missing_or_invalid", "peer_mac_missing_or_invalid", "endpoint_mac_collision", "local_channel_context_unknown",
		"peer_channel_context_unknown", "endpoint_channel_context_disagrees", "local_mac_ambiguous", "peer_mac_ambiguous",
		"service_channel_missing_or_mismatch", "ambiguous_service_match", "peer_query_budget_exhausted", "association_not_authenticated",
		"authentication_required_or_rejected", "http_unauthorized", "auth_credentials_missing", "auth_challenge_unsupported",
		"auth_challenge_invalid", "auth_digest_rejected", "auth_retry_suppressed", "http_forbidden", "http_service_unavailable",
		"soap_not_authorized", "transport_timeout", "budget_exceeded", "tls_pin_mismatch",
		"peer_reads_disabled", "peer_reads_blocked", "source_value_unavailable",
	}, s)
}
