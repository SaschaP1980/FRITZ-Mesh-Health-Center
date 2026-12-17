package app

import (
	"context"
	"sort"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

type PeerQualificationReport struct {
	RunID            string                    `json:"run_id"`
	MasterID         string                    `json:"master_id"`
	SourceCommit     string                    `json:"source_commit"`
	AcquiredAt       time.Time                 `json:"acquired_at"`
	State            string                    `json:"state"`
	Devices          []PeerQualificationDevice `json:"devices"`
	ReferenceState   string                    `json:"reference_state"`
	ReferenceOps     int                       `json:"reference_operations"`
	ReferenceQueries int                       `json:"reference_queries"`

	ReferenceServices       []PeerServiceAudit             `json:"reference_services,omitempty"`
	ReferencePrefilters     []discovery.PeerPrefilterAudit `json:"reference_prefilters,omitempty"`
	ReferenceAuditTruncated bool                           `json:"reference_audit_truncated"`
	ReferenceBudgetStop     string                         `json:"reference_budget_stop"`

	RegularUplinkResearch *RegularUplinkResearch `json:"regular_uplink_research,omitempty"`
	MLDUplinkResearch     *MLDUplinkResearch     `json:"mld_uplink_research,omitempty"`
}

type PeerQualificationDevice struct {
	DeviceID    string                  `json:"device_id,omitempty"`
	State       string                  `json:"state"`
	Reason      string                  `json:"reason,omitempty"`
	TargetIndex int                     `json:"target_index,omitempty"`
	Sides       []PeerQualificationSide `json:"sides,omitempty"`

	StationReadCompletedAt *time.Time `json:"station_read_completed_at,omitempty"`
}

type PeerQualificationSide struct {
	PeerID     string                      `json:"peer_id"`
	LinkID     string                      `json:"link_id"`
	Band       string                      `json:"band"`
	MLDAlias   bool                        `json:"mld_alias"`
	Evidence   tr064.PeerStationEvidence   `json:"evidence"`
	Comparison PeerQualificationComparison `json:"comparison"`

	ReferenceServiceScope PeerQualificationServiceScope `json:"reference_service_scope"`
}

type stationEvidenceReader interface {
	ReadPeerStationEvidence(context.Context, []tr064.PeerStationTarget) ([]tr064.PeerStationEvidence, error)
}

func stationQualificationSides(scopes []discovery.PeerStationScope) []PeerQualificationSide {
	var sides []PeerQualificationSide
	for _, s := range scopes {
		p := s.Peer
		sides = append(sides, PeerQualificationSide{PeerID: p.PeerID, LinkID: p.LinkID, Band: p.Band, MLDAlias: s.MLDAlias, Evidence: tr064.PeerStationEvidence{State: "not_tested"}})
	}
	return sides
}

func stationQualificationDevice(ctx context.Context, c Transport, scopes []discovery.PeerStationScope, id string) (PeerQualificationDevice, error) {
	d := PeerQualificationDevice{DeviceID: id, State: "not_tested", Sides: stationQualificationSides(scopes)}
	if len(scopes) == 0 {
		d.State = "no_scoped_sides"
		return d, nil
	}
	reader, ok := c.(stationEvidenceReader)
	if !ok {
		d.State = "unsupported_transport"
		return d, nil
	}
	var targets []tr064.PeerStationTarget
	for _, s := range scopes {
		p := s.Peer
		targets = append(targets, tr064.PeerStationTarget{MAC: p.MAC, LocalInterfaceMAC: p.BSSID, Band: p.Band, Channel: p.Channel,
			MLDResearch: s.MLDAlias, MLDLocalLinkID: s.MLDLocalLinkID, MLDPeerLinkID: s.MLDPeerLinkID})
	}
	evidence, err := reader.ReadPeerStationEvidence(ctx, targets)
	if err != nil {
		d.State, d.Reason = "station_read_failed", tr064.Code(err)
		return d, err
	}
	if len(evidence) != len(scopes) {
		d.State, d.Reason = "station_read_failed", "result_count_mismatch"
		return d, nil
	}
	d.State = "diagnostic_only"
	completed := time.Now().UTC()
	d.StationReadCompletedAt = &completed
	for i := range d.Sides {
		d.Sides[i].Evidence = evidence[i]
	}
	return d, nil
}

func stationTargetReason(mesh discovery.Mesh, address string, stable map[string]bool) string {
	count := 0
	var candidate discovery.Candidate
	for _, c := range mesh.Candidates {
		if c.Address == address {
			count++
			candidate = c
		}
	}
	switch {
	case count == 0:
		return "address_not_in_snapshot"
	case count != 1:
		return "address_ambiguous"
	case !stable[candidate.ID]:
		return "device_identity_unstable"
	case candidate.Model == "unknown":
		return "model_unknown"
	default:
		return "identity_unverified"
	}
}

type stationReferenceTarget struct {
	transport Transport
	desc      tr064.DeviceDescription
	id        string
}

// Independent manual diagnostic: station-list reads followed by a bounded
// reference pass through the existing strict association reader. The extended
// report is discarded by the caller; no monitoring, history or metric authority.
func (e *Engine) qualifyPeerStations(parent context.Context, ext *discovery.ExtendedReport, mesh discovery.Mesh, master Transport, masterDesc tr064.DeviceDescription, masterID string, targets []Target, acquired time.Time) *PeerQualificationReport {
	r := &PeerQualificationReport{MasterID: masterID, SourceCommit: e.SourceCommit, AcquiredAt: acquired, State: "identity_unverified", ReferenceState: "not_tested", Devices: []PeerQualificationDevice{}}
	stable := map[string]bool{}
	for _, i := range mesh.Identities {
		stable[i.ID] = true
	}
	if !stable[masterID] || ext.Truncated || (ext.MeshState != "observed_subset" && ext.MeshState != "documented_subset") {
		return r
	}
	deadline := time.Now().Add(20 * time.Second)
	if d, ok := parent.Deadline(); ok && d.Add(-2*time.Second).Before(deadline) {
		deadline = d.Add(-2 * time.Second)
	}
	ctx, cancel := context.WithDeadline(parent, deadline)
	defer cancel()
	r.State = "diagnostic_only"
	var references []stationReferenceTarget
	var retained []Transport
	defer func() {
		for _, c := range retained {
			c.Close()
		}
	}()
	blocked := false
	read := func(deviceCtx context.Context, c Transport, desc tr064.DeviceDescription, id string, index int) {
		d, err := stationQualificationDevice(deviceCtx, c, ext.PeerStationScopes(id, stable), id)
		d.TargetIndex = index
		r.Devices = append(r.Devices, d)
		if collectorTerminal(err) {
			blocked = true
		}
		if d.State == "diagnostic_only" {
			references = append(references, stationReferenceTarget{transport: c, desc: desc, id: id})
		}
	}
	if collectorTrust(master) {
		deviceCtx, stop := context.WithTimeout(ctx, 4*time.Second)
		read(deviceCtx, master, masterDesc, masterID, 1)
		stop()
	} else {
		blocked = true
		r.Devices = append(r.Devices, PeerQualificationDevice{DeviceID: masterID, TargetIndex: 1, State: "target_not_approved", Sides: stationQualificationSides(ext.PeerStationScopes(masterID, stable))})
	}
	seen := map[string]bool{masterID: true}
	// Count configured literal routes before any additional trust observation.
	// An address or device ambiguity cannot authorize a replacement pin.
	literalMatches := map[string]int{}
	for _, target := range targets {
		if addr := clientLiteralAddress(target.Endpoint); addr.IsValid() {
			if candidate := collectorTarget(mesh, addr.String(), stable); candidate.ID != "" {
				literalMatches[candidate.ID]++
			}
		}
	}
	for i, target := range targets {
		if blocked || i >= 4 || ctx.Err() != nil {
			r.State = "partial_budget"
			break
		}
		index := i + 2
		expectedAddress := clientLiteralAddress(target.Endpoint)
		if target.Preparation != nil {
			// A TLS observation can change protected local trust. Qualify
			// this selected peer against the authenticated current master
			// before invoking the hook, not after contacting the peer.
			candidate := collectorTarget(mesh, expectedAddress.String(), stable)
			reason := ""
			switch {
			case !expectedAddress.IsValid():
				reason = "target_not_approved"
			case candidate.ID == "":
				reason = stationTargetReason(mesh, expectedAddress.String(), stable)
			case seen[candidate.ID] || literalMatches[candidate.ID] != 1:
				reason = "duplicate_target"
			case ext.BoundDevice(expectedAddress.String(), candidate.Model) != candidate.ID:
				reason = "snapshot_binding_mismatch"
			}
			if reason != "" {
				r.Devices = append(r.Devices, PeerQualificationDevice{TargetIndex: index, State: "target_identity_unverified", Reason: reason})
				continue
			}
		}
		c, err := e.connect(ctx, target)
		if err != nil {
			r.Devices = append(r.Devices, PeerQualificationDevice{TargetIndex: index, State: "target_connection_failed", Reason: tr064.Code(err)})
			blocked = collectorTerminal(err)
			continue
		}
		func() {
			keep := false
			defer func() {
				if !keep {
					c.Close()
				}
			}()
			if !collectorTrust(c) || target.Preparation != nil && c.Address() != expectedAddress {
				blocked = true
				r.Devices = append(r.Devices, PeerQualificationDevice{TargetIndex: index, State: "target_not_approved", Reason: "transport_trust_not_approved"})
				return
			}
			candidate := collectorTarget(mesh, c.Address().String(), stable)
			if candidate.ID == "" || seen[candidate.ID] {
				reason := "duplicate_target"
				if candidate.ID == "" {
					reason = stationTargetReason(mesh, c.Address().String(), stable)
				}
				r.Devices = append(r.Devices, PeerQualificationDevice{TargetIndex: index, State: "target_identity_unverified", Reason: reason})
				return
			}
			seen[candidate.ID] = true
			deviceCtx, stop := context.WithTimeout(ctx, 4*time.Second)
			defer stop()
			desc, _, err := c.Describe(deviceCtx)
			reason := ""
			switch {
			case err != nil:
				reason = tr064.Code(err)
				blocked = collectorTerminal(err)
			case desc.UDN == "":
				reason = "description_identity_missing"
			case discovery.Product(desc.Model) != candidate.Model:
				reason = "description_model_mismatch"
			case ext.BoundDevice(c.Address().String(), candidate.Model) != candidate.ID:
				reason = "snapshot_binding_mismatch"
			}
			if reason != "" {
				r.Devices = append(r.Devices, PeerQualificationDevice{DeviceID: candidate.ID, TargetIndex: index, State: "target_identity_unverified", Reason: reason, Sides: stationQualificationSides(ext.PeerStationScopes(candidate.ID, stable))})
				return
			}
			before := len(references)
			read(deviceCtx, c, desc, candidate.ID, index)
			if len(references) > before {
				keep = true
				retained = append(retained, c)
			}
		}()
	}
	if ctx.Err() != nil {
		r.State = "partial_budget"
	}
	cancel()
	// Explicit missing sides, not synthesized measurements. Only snapshot
	// scopes which already passed the diagnostic topology prefilter appear.
	ids := make([]string, 0, len(stable))
	for id := range stable {
		if !seen[id] {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		if sides := stationQualificationSides(ext.PeerStationScopes(id, stable)); len(sides) != 0 {
			r.Devices = append(r.Devices, PeerQualificationDevice{DeviceID: id, State: "target_not_read", Sides: sides})
		}
	}
	qualification := newQualificationReferenceAudit(r, ext, stable)
	r.ReferencePrefilters, r.ReferenceAuditTruncated = ext.PeerPrefilterAudits(stable)
	r.ReferenceBudgetStop = "not_tested"
	if blocked {
		r.State, r.ReferenceState = "blocked", "blocked"
	} else if len(references) != 0 {
		referenceDeadline := time.Now().Add(collectorExtraBudget)
		if d, ok := parent.Deadline(); ok && d.Add(-time.Second).Before(referenceDeadline) {
			referenceDeadline = d.Add(-time.Second)
		}
		refCtx, stop := context.WithDeadline(parent, referenceDeadline)
		audit := &PeerReadAudit{BudgetStop: "none", Services: []PeerServiceAudit{}}
		b := &collectorBudget{state: "complete", masterID: masterID, audit: audit, qualification: qualification}
		for _, target := range references {
			if b.state == "blocked" || b.state == "budget_exhausted" || refCtx.Err() != nil {
				break
			}
			if ext.HasCollectorPeer(target.id, stable) {
				collectDeviceWidths(refCtx, ext, target.transport, target.desc, target.id, stable, b)
			} else {
				qualification.mark(target.id, "no_eligible_peer")
			}
		}
		if refCtx.Err() != nil && b.state != "blocked" {
			b.exhaustContext(refCtx)
		}
		stop()
		if ext.PeerQueries == 0 && b.state == "complete" {
			b.state = "no_eligible_read"
		}
		r.ReferenceState, r.ReferenceOps, r.ReferenceQueries = b.state, b.ops, ext.PeerQueries
		r.ReferenceServices = audit.Services
		r.ReferenceAuditTruncated = r.ReferenceAuditTruncated || audit.Truncated
		r.ReferenceBudgetStop = audit.BudgetStop
	}
	ext.Finalize()
	r.compareSources(ext)
	finished := time.Now().UTC()
	r.RegularUplinkResearch = r.regularUplinkResearch(ext, mesh, stable, finished)
	r.MLDUplinkResearch = r.mldUplinkResearch(ext, mesh, stable, finished)
	return r
}
