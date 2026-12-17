package app

import (
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

// FMHC-28 is a read-only research projection. Agreement across a link does
// not establish local source authority or a shared channel-width contract.
type RegularUplinkResearch struct {
	SchemaVersion         int                 `json:"schema_version"`
	State                 string              `json:"state"`
	SourceAuthority       string              `json:"source_authority"`
	ManufacturerFreshness string              `json:"manufacturer_freshness"`
	ExcludedMLD           int                 `json:"excluded_mld"`
	Sides                 []RegularUplinkSide `json:"sides"`
}

type RegularUplinkSide struct {
	DeviceID               string                                `json:"device_id"`
	PeerID                 string                                `json:"peer_id"`
	LinkID                 string                                `json:"link_id"`
	Band                   string                                `json:"band"`
	Model                  string                                `json:"model"`
	Firmware               string                                `json:"firmware"`
	PeerModel              string                                `json:"peer_model"`
	PeerFirmware           string                                `json:"peer_firmware"`
	ParentRelation         string                                `json:"parent_relation"`
	Local                  discovery.PeerStationInterfaceContext `json:"local"`
	Peer                   discovery.PeerStationInterfaceContext `json:"peer"`
	RoleState              string                                `json:"role_state"`
	StationBinding         string                                `json:"station_binding"`
	StationWidthMHz        int                                   `json:"station_width_mhz,omitempty"`
	LocalReferenceMHz      int                                   `json:"local_reference_mhz,omitempty"`
	ReciprocalReferenceMHz int                                   `json:"reciprocal_reference_mhz,omitempty"`
	StationCompletedAt     *time.Time                            `json:"station_completed_at,omitempty"`
	PeerStationCompletedAt *time.Time                            `json:"peer_station_completed_at,omitempty"`
	ReciprocalReferenceAt  *time.Time                            `json:"reciprocal_reference_at,omitempty"`
	StationToReferenceMS   *int64                                `json:"station_to_reference_ms,omitempty"`
	Timing                 string                                `json:"timing"`
	Service4               string                                `json:"service_4"`
	State                  string                                `json:"state"`
}

func regularScope(ext *discovery.ExtendedReport, stable map[string]bool, id string, side PeerQualificationSide) (discovery.PeerStationInterfaceContext, bool) {
	var scope discovery.PeerStationScope
	count := 0
	for _, s := range ext.PeerStationScopes(id, stable) {
		p := s.Peer
		if p.DeviceID == id && p.PeerID == side.PeerID && p.LinkID == side.LinkID && p.Band == side.Band {
			count++
			scope = s
		}
	}
	if count != 1 || scope.MLDAlias {
		return discovery.PeerStationInterfaceContext{State: "unavailable", Mode: "unknown", Upstream: "unknown"}, false
	}
	c := ext.PeerStationInterface(scope)
	return c, c.State == "snapshot_bound"
}

func researchMLD(s PeerQualificationSide) bool {
	return s.MLDAlias || s.Comparison.MatchKind == "mld_only" || s.Comparison.MatchKind == "direct_and_mld"
}

func researchParent(d model.Device, peer string) string {
	switch {
	case d.ParentEvidence == "inferred_unique_shortest_path" && d.ParentID == peer && d.Uplink == "WLAN":
		return "inferred_wlan_parent"
	case d.Role == "master" || d.ParentID != "" && d.ParentID != peer:
		return "different_parent"
	default:
		return "unproven"
	}
}

func researchStationBinding(e PeerQualificationSide) string {
	switch e.Evidence.BSSIDState {
	case "candidate_match":
		return "station_bssid_candidate"
	case "mismatch":
		return "conflict"
	case "missing":
		return "snapshot_only"
	default:
		return "unproven"
	}
}

func researchRole(s RegularUplinkSide, side PeerQualificationSide) string {
	if s.ParentRelation == "different_parent" || s.Local.Upstream == "reported_false" || s.Peer.Upstream == "reported_true" ||
		side.Evidence.APState == "0" || side.Evidence.RepeaterState == "1" || s.StationBinding == "conflict" {
		return "conflict"
	}
	if s.ParentRelation != "inferred_wlan_parent" || side.Evidence.APState != "1" || side.Evidence.RepeaterState != "0" ||
		side.Evidence.RemoteState != "0" || s.Local.State != "snapshot_bound" || s.Peer.State != "snapshot_bound" {
		return "unproven"
	}
	switch s.Local.Mode {
	case "REPEATER", "STATION", "WDS_REPEATER":
	default:
		return "unproven"
	}
	switch s.Peer.Mode {
	case "AP", "AP_UNSPECIFIED", "AP_OWE":
		return "consistent_candidate"
	default:
		return "unproven"
	}
}

func researchTiming(s *RegularUplinkSide, acquired, finished time.Time) {
	s.Timing = "unavailable"
	if s.StationCompletedAt == nil || s.PeerStationCompletedAt == nil || s.ReciprocalReferenceAt == nil {
		return
	}
	a, b, c := *s.StationCompletedAt, *s.PeerStationCompletedAt, *s.ReciprocalReferenceAt
	if acquired.IsZero() || finished.Before(acquired) || a.Before(acquired) || b.Before(acquired) ||
		c.Before(a) || c.Before(b) || c.After(finished) {
		s.Timing = "invalid_order"
		return
	}
	ms := c.Sub(a).Milliseconds()
	s.StationToReferenceMS = &ms
	s.Timing = "ordered_local_acquisition"
}

func (r *PeerQualificationReport) regularUplinkResearch(ext *discovery.ExtendedReport, mesh discovery.Mesh, stable map[string]bool, finished time.Time) *RegularUplinkResearch {
	out := &RegularUplinkResearch{SchemaVersion: 1, State: "diagnostic_only", SourceAuthority: "not_qualified", ManufacturerFreshness: "unknown", Sides: []RegularUplinkSide{}}
	if r.State != "diagnostic_only" || r.ReferenceState != "complete" || r.ReferenceAuditTruncated || r.ReferenceBudgetStop != "none" {
		out.State = "partial"
	}
	devices := map[string]model.Device{}
	for _, d := range mesh.Devices {
		devices[d.ID] = d
	}
	for i := range r.Devices {
		d := &r.Devices[i]
		for _, side := range d.Sides {
			if !stable[d.DeviceID] || !stable[side.PeerID] || !auditID.MatchString(d.DeviceID) || !auditID.MatchString(side.PeerID) || !auditID.MatchString(side.LinkID) {
				continue
			}
			parent := researchParent(devices[d.DeviceID], side.PeerID)
			if parent != "inferred_wlan_parent" && !(side.Evidence.APState == "1" && side.Evidence.RepeaterState == "0") {
				continue
			}
			if researchMLD(side) {
				out.ExcludedMLD++
				continue
			}
			local, localOK := regularScope(ext, stable, d.DeviceID, side)
			x := RegularUplinkSide{
				DeviceID: d.DeviceID, PeerID: side.PeerID, LinkID: side.LinkID, Band: side.Band,
				Model: discovery.Product(devices[d.DeviceID].Model), Firmware: discovery.Firmware(devices[d.DeviceID].Firmware),
				PeerModel: discovery.Product(devices[side.PeerID].Model), PeerFirmware: discovery.Firmware(devices[side.PeerID].Firmware),
				ParentRelation: parent, Local: local, StationBinding: researchStationBinding(side),
				StationWidthMHz: side.Comparison.CandidateWidthMHz, StationCompletedAt: d.StationReadCompletedAt,
				Service4: "not_seen_in_audit",
			}
			for _, s := range r.ReferenceServices {
				if s.DeviceID == d.DeviceID && s.ServiceVersion == 4 {
					x.Service4 = "advertised_not_tested"
				}
			}
			if side.Comparison.ReferenceState == "verified_read" {
				x.LocalReferenceMHz = side.Comparison.ReferenceWidthMHz
			}
			var reverse PeerQualificationSide
			count := 0
			for _, other := range r.Devices {
				if other.DeviceID != side.PeerID || other.DeviceID == d.DeviceID {
					continue
				}
				for _, p := range other.Sides {
					if p.PeerID == d.DeviceID && p.LinkID == side.LinkID && p.Band == side.Band {
						count++
						reverse = p
						x.PeerStationCompletedAt = other.StationReadCompletedAt
					}
				}
			}
			if count == 1 && researchMLD(reverse) {
				out.ExcludedMLD++
				continue
			}
			peerOK := false
			x.Peer = discovery.PeerStationInterfaceContext{State: "unavailable", Mode: "unknown", Upstream: "unknown"}
			if count == 1 {
				x.Peer, peerOK = regularScope(ext, stable, side.PeerID, reverse)
				if reverse.Comparison.ReferenceState == "verified_read" && reverse.ReferenceServiceScope.ExactMatches == 1 &&
					reverse.ReferenceServiceScope.State == "scan_complete" {
					x.ReciprocalReferenceMHz = reverse.Comparison.ReferenceWidthMHz
					x.ReciprocalReferenceAt = reverse.Comparison.ReferenceObservedAt
				}
			}
			if strings.Contains(x.Local.Mode, "MLD") || strings.Contains(x.Peer.Mode, "MLD") {
				out.ExcludedMLD++
				continue
			}
			x.RoleState = researchRole(x, side)
			researchTiming(&x, r.AcquiredAt, finished)
			switch {
			case !localOK || !peerOK || count != 1:
				x.State = "scope_unproven"
			case x.RoleState == "conflict":
				x.State = "role_conflict"
			case side.Comparison.CandidateState == "width_conflict":
				x.State = "conflicting_candidate"
			case x.StationWidthMHz == 0:
				x.State = "station_unavailable"
			case x.RoleState != "consistent_candidate":
				x.State = "role_unproven"
			case out.State != "diagnostic_only":
				x.State = "partial_run"
			case x.ReciprocalReferenceMHz == 0:
				x.State = "reference_unavailable"
			case x.Timing != "ordered_local_acquisition":
				x.State = "timing_unproven"
			case side.Comparison.Qualification == "candidate_conflict":
				x.State = "conflicting_candidate"
			case side.Comparison.ReciprocalCandidateCompare == "match" && x.StationWidthMHz == x.ReciprocalReferenceMHz:
				x.State = "corroborated_candidate"
			default:
				x.State = "candidate_only"
			}
			out.Sides = append(out.Sides, x)
		}
	}
	return out
}
