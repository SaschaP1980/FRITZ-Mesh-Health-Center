package discovery

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// These are source-shape observations, not qualified telemetry. Only fixed
// field names and categorical shape labels leave the parser.
func evidenceShape(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return "missing"
	}
	if !json.Valid(raw) {
		return "invalid"
	}
	switch s[0] {
	case 'n':
		return "null"
	case '[':
		return "array"
	case '{':
		return "object"
	case '"':
		return "string"
	case 't', 'f':
		return "boolean"
	default:
		return "number"
	}
}

// A zero entry is not a known usable stream count. Preserve other explicitly
// reported widths only if the whole table is structurally unambiguous.
func (r *ExtendedReport) captureStreamProfile(base ExtendedField, direction string, raw json.RawMessage) {
	shape := base
	shape.Source, shape.Field, shape.Direction = "mesh_json_shape", "supported_streams_shape", direction
	shape.State, shape.Value, shape.Limit = "reported", evidenceShape(raw), "shape_only_not_active_streams"
	defer func() { r.Add(shape) }()
	if shape.Value != "array" {
		return
	}
	var rows [][]json.RawMessage
	if json.Unmarshal(raw, &rows) != nil || len(rows) > 16 {
		shape.Value = "invalid_table"
		return
	}
	if len(rows) == 0 {
		shape.Value = "empty_table"
		return
	}
	type entry struct{ width, count string }
	entries := make([]entry, 0, len(rows))
	seen := map[string]bool{}
	for _, pair := range rows {
		if len(pair) != 2 {
			shape.Value = "invalid_pair"
			return
		}
		width := rawText(pair[0])
		count, ok := integer(pair[1], 0, 16)
		if !validWidth(width) {
			shape.Value = "invalid_width"
			return
		}
		if !ok {
			shape.Value = "invalid_count"
			return
		}
		if seen[width] {
			shape.Value = "duplicate_width"
			return
		}
		seen[width] = true
		entries = append(entries, entry{width, count})
	}
	shape.Value = "valid_table"
	for _, e := range entries {
		f := base
		f.Field, f.Direction, f.Unit = "supported_streams_at_"+strings.ReplaceAll(e.width, " ", "_"), direction, "streams"
		f.State, f.Value, f.Limit = "reported", e.count, "supported_not_active"
		if e.count == "0" {
			f.State, f.Value, f.Limit = "unknown", "", "zero_count_semantics_unverified"
			shape.Value = "table_contains_zero_count"
		}
		r.Add(f)
	}
}

// Exact hypotheses only: never copy unrecognized keys, strings, values,
// identifiers or nested objects into the report. Missing candidates are not
// evidence of lack of device support.
var discoveryCandidateKeys = []string{
	"active_spatial_streams", "active_streams_tx", "active_streams_rx",
	"spatial_streams_tx", "spatial_streams_rx", "cur_streams_tx", "cur_streams_rx",
	"qos_wmm", "wmm", "stbc", "ldpc", "mu_mimo", "pmf", "wds", "phy_mode",
	"retransmissions", "tx_retries", "rx_retries", "tx_retry_count", "rx_retry_count",
	"transmission_errors", "tx_errors", "rx_errors", "tx_failed",
	"peer_traffic_bytes", "peer_traffic_packets", "tx_bytes", "rx_bytes", "tx_packets", "rx_packets",
	"traffic_counters", "error_counters", "retry_counters", "signal_properties",
}

func (r *ExtendedReport) captureCandidateShapes(base ExtendedField, location string, obj rawObject) {
	for _, key := range discoveryCandidateKeys {
		raw, exists := obj[key]
		if !exists {
			continue
		}
		f := base
		f.Source, f.Field = "mesh_json_candidate", location+"."+key
		f.State, f.Limit = "not_tested", "present_"+evidenceShape(raw)+"_semantics_unverified"
		r.Add(f)
	}
}

func boolDecoder(raw json.RawMessage) (string, bool) {
	s := string(raw)
	return s, s == "true" || s == "false"
}

func (r *ExtendedReport) captureInterfaceProperties(base ExtendedField, obj, channel rawObject, validChannel bool) {
	for _, name := range []string{"steering_enabled", "11k_friendly", "11v_friendly", "legacy_friendly", "rrm_compliant"} {
		r.addRaw(base, name, "", "", "interface_property_not_peer_negotiation", obj[name], boolDecoder)
	}
	r.addRaw(base, "blocking_state", "", "", "loop_prevention_not_peer_health", obj["blocking_state"], enumDecoder("NOT_BLOCKED|BLOCKED"))
	r.addRaw(base, "client_position", "", "", "manufacturer_uplink_rcpi_rating_not_health", obj["client_position"], enumDecoder("too_close|too_far|ok"))
	if !validChannel {
		channel = nil
	}
	r.addRaw(base, "puncturing_map", "", "", "radio_bitmap_not_peer_width", channel["puncturing_map"], intDecoder(0, 65535))
	r.addRaw(base, "max_regulatory_power", "dBm", "", "regulatory_limit_not_actual_tx_power", channel["max_regulatory_power"], intDecoder(-100, 100))
}

// Same authenticated, identity-bound association response as the established
// width read. The manufacturer documents integer types but not a usable
// signal scale or unambiguous speed direction in this action. Keep raw
// numeric evidence separate from RCPI, percentages and directional rates.
func (r *ExtendedReport) ObservePeerProperties(p ExtendedPeer, values map[string]string, at time.Time, d time.Duration) {
	if values["NewAssociatedDeviceAuthState"] != "1" && values["NewAssociatedDeviceAuthState"] != "true" {
		r.PeerResult(p, "unknown", "association_not_authenticated", "", at, d)
		return
	}
	r.PeerResult(p, "verified_read", "associated_peer_not_radio", values["NewX_AVM-DE_ChannelWidth"], at, d)
	for _, entry := range []struct {
		field, key, limit string
		bits              int
	}{
		{"peer_speed_raw", "NewX_AVM-DE_Speed", "manufacturer_ui2_direction_unit_unqualified", 16},
		{"peer_signal_strength_raw", "NewX_AVM-DE_SignalStrength", "manufacturer_ui1_scale_unqualified", 8},
	} {
		f := ExtendedField{DeviceID: p.DeviceID, PeerID: p.PeerID, Scope: "peer", ScopeID: p.LinkID, Band: p.Band, Source: "tr064/GetSpecificAssociatedDeviceInfo", Field: entry.field, State: "unknown", Limit: "zero_missing_or_invalid", ObservedAt: at, DurationMS: d.Milliseconds()}
		if n, err := strconv.ParseUint(values[entry.key], 10, entry.bits); err == nil && n > 0 {
			f.State, f.Value, f.Limit = "verified_read", strconv.FormatUint(n, 10), entry.limit
		}
		r.Add(f)
	}
}

// These are service/AP properties; they must never be treated as the
// negotiated PHY mode or encryption of the specific peer.
func (r *ExtendedReport) ObserveWLANService(id, instance string, values map[string]string, at time.Time, d time.Duration) {
	for _, entry := range []struct{ field, key, choices, limit string }{
		{"ap_highest_active_standard", "NewStandard", "a|b|g|n|ac|ax|be", "ap_highest_active_mode_not_peer_mode"},
		{"ap_frequency_band", "NewX_AVM-DE_FrequencyBand", "2400|5000|6000", "service_band_not_peer_identity"},
		{"ap_status", "NewStatus", "Up|Disabled", "service_state_not_peer_health"},
		{"ap_beacon_type", "NewBeaconType", "None|Basic|WPA|11i|WPAand11i|WPA3|11iandWPA3|OWE|OWETrans", "ap_security_configuration_not_peer_negotiation"},
	} {
		f := ExtendedField{DeviceID: id, Scope: "service", ScopeID: instance, Source: "tr064/WLANConfiguration/GetInfo", Field: entry.field, State: "unknown", Limit: entry.limit, ObservedAt: at, DurationMS: d.Milliseconds()}
		if v := values[entry.key]; v != "" && oneOf(v, entry.choices) {
			f.State, f.Value = "verified_read", v
		}
		r.Add(f)
	}
}
