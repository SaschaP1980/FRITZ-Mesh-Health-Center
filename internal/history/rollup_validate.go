package history

import (
	"strings"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

// Exact anchored ASCII hexadecimal validation avoids regex-machine work
// in the archive's per-row hot path. The old regex contracts are unchanged.
func validLowerHex(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func validRollupDeviceID(s string) bool {
	return strings.HasPrefix(s, "dev-") && validLowerHex(s[4:], 24)
}

func validRollupCommit(s string) bool {
	return s == "unknown" || validLowerHex(s, 40)
}

func validRollupSeries(m RangeSeries) bool {
	if !validRollupDeviceID(m.MasterID) || !validLowerHex(m.ID, 64) ||
		(!validRollupDeviceID(m.ScopeID) && !validLowerHex(m.ScopeID, 64)) ||
		(m.From != "" && !validRollupDeviceID(m.From)) || (m.To != "" && !validRollupDeviceID(m.To)) {
		return false
	}
	switch m.Kind {
	case "legacy":
		return m.Source == "manufacturer_mesh_schema" && m.Band == "" && m.Direction == "" &&
			legacyMetric(telemetry.Series{Metric: m.Metric, Unit: m.Unit, Scope: m.Scope, ScopeID: m.ScopeID,
				FromDeviceID: m.From, ToDeviceID: m.To})
	case "path":
		return m.Source == "central_host_icmp" && m.Scope == "configured_endpoint" && validRollupDeviceID(m.ScopeID) &&
			m.To == m.ScopeID && m.From == "" && m.Band == "" && m.Direction == "" &&
			(m.Metric == "icmp_mean_rtt" && m.Unit == "ms" || m.Metric == "icmp_loss" && m.Unit == "percent")
	case "collector":
		if m.From == "" || (m.Band != "2.4 GHz" && m.Band != "5 GHz" && m.Band != "6 GHz") {
			return false
		}
		switch m.Scope {
		case "interface":
			if m.To != "" || m.Source != "mesh_json" {
				return false
			}
			if m.Metric == "radio_channel_width" {
				return m.Unit == "width_text" && m.Direction == ""
			}
			if strings.HasPrefix(m.Metric, "supported_streams_at_") {
				width := strings.ReplaceAll(strings.TrimPrefix(m.Metric, "supported_streams_at_"), "_", " ")
				return validWidth("radio_channel_width", width) && m.Unit == "streams" && (m.Direction == "tx" || m.Direction == "rx")
			}
		case "link":
			return m.To != "" && m.To != m.From && m.Source == "mesh_json" && m.Unit == "kbit/s" &&
				(m.Metric == "max_data_rate_tx" && m.Direction == "node1_to_node2" || m.Metric == "max_data_rate_rx" && m.Direction == "node2_to_node1")
		case "peer":
			return m.To != "" && m.To != m.From && m.Source == "tr064/GetSpecificAssociatedDeviceInfo" &&
				m.Metric == "peer_channel_width" && m.Unit == "MHz" && m.Direction == "query_side"
		}
	}
	return false
}
