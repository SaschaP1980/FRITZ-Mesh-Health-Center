package app

import (
	"context"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

type PeerQualificationReport struct {
	RunID        string                    `json:"run_id"`
	MasterID     string                    `json:"master_id"`
	SourceCommit string                    `json:"source_commit"`
	AcquiredAt   time.Time                 `json:"acquired_at"`
	State        string                    `json:"state"`
	Devices      []PeerQualificationDevice `json:"devices"`
}

type PeerQualificationDevice struct {
	DeviceID string                  `json:"device_id,omitempty"`
	State    string                  `json:"state"`
	Sides    []PeerQualificationSide `json:"sides,omitempty"`
}

type PeerQualificationSide struct {
	PeerID   string                    `json:"peer_id"`
	LinkID   string                    `json:"link_id"`
	Band     string                    `json:"band"`
	MLDAlias bool                      `json:"mld_alias"`
	Evidence tr064.PeerStationEvidence `json:"evidence"`
}

type stationEvidenceReader interface {
	ReadPeerStationEvidence(context.Context, []tr064.PeerStationTarget) ([]tr064.PeerStationEvidence, error)
}

func stationQualificationDevice(ctx context.Context, c Transport, scopes []discovery.PeerStationScope, id string) PeerQualificationDevice {
	d := PeerQualificationDevice{DeviceID: id, State: "not_tested"}
	if len(scopes) == 0 {
		d.State = "no_scoped_sides"
		return d
	}
	reader, ok := c.(stationEvidenceReader)
	if !ok {
		d.State = "unsupported_transport"
		return d
	}
	var targets []tr064.PeerStationTarget
	for _, s := range scopes {
		p := s.Peer
		targets = append(targets, tr064.PeerStationTarget{MAC: p.MAC, LocalInterfaceMAC: p.BSSID, Band: p.Band, Channel: p.Channel})
	}
	evidence, err := reader.ReadPeerStationEvidence(ctx, targets)
	if err != nil || len(evidence) != len(scopes) {
		d.State = "station_read_failed"
		return d
	}
	d.State = "diagnostic_only"
	for i, s := range scopes {
		p := s.Peer
		d.Sides = append(d.Sides, PeerQualificationSide{PeerID: p.PeerID, LinkID: p.LinkID, Band: p.Band, MLDAlias: s.MLDAlias, Evidence: evidence[i]})
	}
	return d
}

// Independent manual diagnostic: one station-list read per bound target, no
// new monitoring traffic, history writes or production measurement authority.
func (e *Engine) qualifyPeerStations(parent context.Context, ext *discovery.ExtendedReport, mesh discovery.Mesh, master Transport, masterID string, targets []Target, acquired time.Time) *PeerQualificationReport {
	r := &PeerQualificationReport{MasterID: masterID, SourceCommit: e.SourceCommit, AcquiredAt: acquired, State: "identity_unverified", Devices: []PeerQualificationDevice{}}
	stable := map[string]bool{}
	for _, i := range mesh.Identities {
		stable[i.ID] = true
	}
	if !stable[masterID] || ext.Truncated || (ext.MeshState != "observed_subset" && ext.MeshState != "documented_subset") {
		return r
	}
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	r.State = "diagnostic_only"
	read := func(c Transport, id string) {
		deviceCtx, stop := context.WithTimeout(ctx, 4*time.Second)
		defer stop()
		r.Devices = append(r.Devices, stationQualificationDevice(deviceCtx, c, ext.PeerStationScopes(id, stable), id))
	}
	read(master, masterID)
	seen := map[string]bool{masterID: true}
	for i, target := range targets {
		if i >= 4 || ctx.Err() != nil {
			r.State = "partial_budget"
			break
		}
		c, err := e.connect(ctx, target)
		if err != nil {
			r.Devices = append(r.Devices, PeerQualificationDevice{State: "target_connection_failed"})
			continue
		}
		func() {
			defer c.Close()
			if !collectorTrust(c) {
				r.Devices = append(r.Devices, PeerQualificationDevice{State: "target_not_approved"})
				return
			}
			candidate := collectorTarget(mesh, c.Address().String(), stable)
			if candidate.ID == "" || seen[candidate.ID] {
				r.Devices = append(r.Devices, PeerQualificationDevice{State: "target_identity_unverified"})
				return
			}
			seen[candidate.ID] = true
			deviceCtx, stop := context.WithTimeout(ctx, 4*time.Second)
			defer stop()
			desc, _, err := c.Describe(deviceCtx)
			if err != nil || desc.UDN == "" || discovery.Product(desc.Model) != candidate.Model || ext.BoundDevice(c.Address().String(), candidate.Model) != candidate.ID {
				r.Devices = append(r.Devices, PeerQualificationDevice{DeviceID: candidate.ID, State: "target_identity_unverified"})
				return
			}
			r.Devices = append(r.Devices, stationQualificationDevice(deviceCtx, c, ext.PeerStationScopes(candidate.ID, stable), candidate.ID))
		}()
	}
	if ctx.Err() != nil {
		r.State = "partial_budget"
	}
	return r
}
