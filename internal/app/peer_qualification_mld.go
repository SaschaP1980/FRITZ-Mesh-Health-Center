package app

import (
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

// FMHC-29 is diagnostic only. Never transfer an opposite-side measurement
// into the local reference or infer a shared width from numerical equality.
type MLDUplinkResearch struct {
	SchemaVersion         int             `json:"schema_version"`
	State                 string          `json:"state"`
	MeshSchema            string          `json:"mesh_schema"`
	SourceAuthority       string          `json:"source_authority"`
	SharedWidthSemantics  string          `json:"shared_width_semantics"`
	ManufacturerFreshness string          `json:"manufacturer_freshness"`
	Sides                 []MLDUplinkSide `json:"sides"`
}

type MLDUplinkSide struct {
	DeviceID               string                        `json:"device_id"`
	PeerID                 string                        `json:"peer_id"`
	LinkID                 string                        `json:"link_id"`
	Band                   string                        `json:"band"`
	Model                  string                        `json:"model"`
	Firmware               string                        `json:"firmware"`
	ParentRelation         string                        `json:"parent_relation"`
	Topology               discovery.MLDTopologyContext  `json:"topology"`
	RoleState              string                        `json:"role_state"`
	StationBinding         string                        `json:"station_binding"`
	StationLinkComparison  string                        `json:"station_link_comparison"`
	LocalServiceScope      PeerQualificationServiceScope `json:"local_service_scope"`
	PeerServiceScope       PeerQualificationServiceScope `json:"peer_service_scope"`
	LocalReferenceState    string                        `json:"local_reference_state"`
	PeerReferenceState     string                        `json:"peer_reference_state"`
	StationWidthMHz        int                           `json:"station_width_mhz,omitempty"`
	PeerStationWidthMHz    int                           `json:"peer_station_width_mhz,omitempty"`
	LocalReferenceMHz      int                           `json:"local_reference_mhz,omitempty"`
	ReciprocalReferenceMHz int                           `json:"reciprocal_reference_mhz,omitempty"`
	StationCompletedAt     *time.Time                    `json:"station_completed_at,omitempty"`
	PeerStationCompletedAt *time.Time                    `json:"peer_station_completed_at,omitempty"`
	ReciprocalReferenceAt  *time.Time                    `json:"reciprocal_reference_at,omitempty"`
	Timing                 string                        `json:"timing"`
	StationToReferenceMS   *int64                        `json:"station_to_reference_ms,omitempty"`
	State                  string                        `json:"state"`
}

func mldSafeLinkComparison(v string) string {
	switch v {
	case "missing", "invalid", "topology_unknown", "both_equal", "local_equal", "peer_equal", "different":
		return v
	default:
		return "not_available"
	}
}

func mldRole(x MLDUplinkSide, s, reverse PeerQualificationSide) string {
	if x.ParentRelation == "different_parent" || x.Topology.Local.Upstream == "reported_false" || x.Topology.Peer.Upstream == "reported_true" ||
		s.Evidence.APState == "0" || s.Evidence.RepeaterState == "1" || reverse.Evidence.APState == "1" || reverse.Evidence.RepeaterState == "0" ||
		x.Topology.Peer.StationAggregates > 0 || x.Topology.Local.APAggregates > 0 {
		return "conflict"
	}
	if x.ParentRelation != "inferred_wlan_parent" || s.Evidence.APState != "1" || s.Evidence.RepeaterState != "0" ||
		s.Evidence.RemoteState != "0" || reverse.Evidence.APState != "0" || reverse.Evidence.RepeaterState != "1" ||
		reverse.Evidence.RemoteState != "0" {
		return "unproven"
	}
	switch x.Topology.Local.Mode {
	case "REPEATER", "STATION", "WDS_REPEATER":
	default:
		return "unproven"
	}
	switch x.Topology.Peer.Mode {
	case "AP", "AP_UNSPECIFIED", "AP_OWE":
		return "consistent_candidate"
	default:
		return "unproven"
	}
}

func (r *PeerQualificationReport) mldUplinkResearch(ext *discovery.ExtendedReport, mesh discovery.Mesh, stable map[string]bool, finished time.Time) *MLDUplinkResearch {
	out := &MLDUplinkResearch{
		SchemaVersion: 1, State: "diagnostic_only", MeshSchema: ext.MeshSchema, SourceAuthority: "not_qualified",
		SharedWidthSemantics: "unproven", ManufacturerFreshness: "unknown", Sides: []MLDUplinkSide{},
	}
	if r.State != "diagnostic_only" || r.ReferenceState != "complete" || r.ReferenceAuditTruncated || r.ReferenceBudgetStop != "none" {
		out.State = "partial"
	}
	devices := map[string]model.Device{}
	for _, d := range mesh.Devices {
		devices[d.ID] = d
	}
	for _, d := range r.Devices {
		for _, s := range d.Sides {
			if !researchMLD(s) || !stable[d.DeviceID] || !stable[s.PeerID] || !auditID.MatchString(d.DeviceID) ||
				!auditID.MatchString(s.PeerID) || !auditID.MatchString(s.LinkID) {
				continue
			}
			parent := researchParent(devices[d.DeviceID], s.PeerID)
			if parent != "inferred_wlan_parent" && !(s.Evidence.APState == "1" && s.Evidence.RepeaterState == "0") {
				continue
			}
			x := MLDUplinkSide{
				DeviceID: d.DeviceID, PeerID: s.PeerID, LinkID: s.LinkID, Band: s.Band,
				Model: discovery.Product(devices[d.DeviceID].Model), Firmware: discovery.Firmware(devices[d.DeviceID].Firmware),
				ParentRelation: parent, Topology: discovery.MLDTopologyContext{State: "unavailable"},
				StationBinding: researchStationBinding(s), StationLinkComparison: mldSafeLinkComparison(s.Evidence.MLDLinkComparison),
				StationWidthMHz: s.Comparison.CandidateWidthMHz, StationCompletedAt: d.StationReadCompletedAt,
				LocalServiceScope: s.ReferenceServiceScope, LocalReferenceState: s.Comparison.ReferenceState, PeerReferenceState: "not_available",
			}
			var scope discovery.PeerStationScope
			scopeCount := 0
			for _, candidate := range ext.PeerStationScopes(d.DeviceID, stable) {
				p := candidate.Peer
				if p.DeviceID == d.DeviceID && p.PeerID == s.PeerID && p.LinkID == s.LinkID && p.Band == s.Band && candidate.MLDAlias == s.MLDAlias {
					scope, scopeCount = candidate, scopeCount+1
				}
			}
			if scopeCount == 1 {
				x.Topology = ext.MLDTopology(scope)
			}
			if s.Comparison.ReferenceState == "verified_read" {
				x.LocalReferenceMHz = s.Comparison.ReferenceWidthMHz
			}
			var reverse PeerQualificationSide
			count := 0
			for _, other := range r.Devices {
				if other.DeviceID != s.PeerID || other.DeviceID == d.DeviceID {
					continue
				}
				for _, p := range other.Sides {
					if p.PeerID == d.DeviceID && p.LinkID == s.LinkID && p.Band == s.Band {
						count++
						reverse = p
						x.PeerStationCompletedAt = other.StationReadCompletedAt
					}
				}
			}
			if count == 1 {
				x.PeerStationWidthMHz = reverse.Comparison.CandidateWidthMHz
				x.PeerServiceScope, x.PeerReferenceState = reverse.ReferenceServiceScope, reverse.Comparison.ReferenceState
				if reverse.Comparison.ReferenceState == "verified_read" && reverse.ReferenceServiceScope.ExactMatches == 1 &&
					reverse.ReferenceServiceScope.State == "scan_complete" {
					x.ReciprocalReferenceMHz = reverse.Comparison.ReferenceWidthMHz
					x.ReciprocalReferenceAt = reverse.Comparison.ReferenceObservedAt
				}
			} else {
				x.PeerStationCompletedAt = nil
			}
			x.RoleState = mldRole(x, s, reverse)
			timing := RegularUplinkSide{StationCompletedAt: x.StationCompletedAt, PeerStationCompletedAt: x.PeerStationCompletedAt, ReciprocalReferenceAt: x.ReciprocalReferenceAt}
			researchTiming(&timing, r.AcquiredAt, finished)
			x.Timing, x.StationToReferenceMS = timing.Timing, timing.StationToReferenceMS
			switch {
			case scopeCount != 1 || count != 1 || x.Topology.State != "snapshot_only":
				x.State = "scope_unproven"
			case x.RoleState == "conflict" || x.StationBinding == "conflict" || reverse.Evidence.BSSIDState == "mismatch":
				x.State = "role_or_binding_conflict"
			case s.Comparison.Qualification == "candidate_conflict":
				x.State = "width_conflict"
			case x.StationWidthMHz == 0:
				x.State = "station_unavailable"
			case out.State != "diagnostic_only":
				x.State = "partial_run"
			case x.RoleState != "consistent_candidate":
				x.State = "role_unproven"
			case x.Topology.Peer.AggregateCount != 1 || x.Topology.Peer.APAggregates != 1 || x.Topology.Peer.Affiliation != "match" ||
				x.Topology.Peer.LinkIDState != "reported" || x.Topology.Peer.LinkOccurrences != 1:
				x.State = "topology_multiplicity_unproven"
			case x.StationLinkComparison == "different" || x.StationLinkComparison == "invalid":
				x.State = "link_id_value_unproven"
			case x.ReciprocalReferenceMHz == 0:
				x.State = "reference_unavailable"
			case x.Timing != "ordered_local_acquisition":
				x.State = "timing_unproven"
			case s.Comparison.ReciprocalCandidateCompare == "match" && x.StationWidthMHz == x.ReciprocalReferenceMHz:
				x.State = "corroborated_identity_unproven"
			default:
				x.State = "candidate_only"
			}
			out.Sides = append(out.Sides, x)
		}
	}
	return out
}
