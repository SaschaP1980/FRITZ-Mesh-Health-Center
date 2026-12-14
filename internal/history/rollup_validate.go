package history

import (
	"strings"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

func validRollupSeries(m RangeSeries) bool {
	if !validDeviceID.MatchString(m.MasterID) || !seriesID.MatchString(m.ID) ||
		(!validDeviceID.MatchString(m.ScopeID) && !seriesID.MatchString(m.ScopeID)) ||
		(m.From != "" && !validDeviceID.MatchString(m.From)) || (m.To != "" && !validDeviceID.MatchString(m.To)) {
		return false
	}
	switch m.Kind {
	case "legacy":
		return m.Source == "manufacturer_mesh_schema" && m.Band == "" && m.Direction == "" &&
			legacyMetric(telemetry.Series{Metric: m.Metric, Unit: m.Unit, Scope: m.Scope, ScopeID: m.ScopeID,
				FromDeviceID: m.From, ToDeviceID: m.To})
	case "path":
		return m.Source == "central_host_icmp" && m.Scope == "configured_endpoint" && validDeviceID.MatchString(m.ScopeID) &&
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
