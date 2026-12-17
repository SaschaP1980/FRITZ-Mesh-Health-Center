package app

import (
	"context"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/adaptive"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

// Reuse only the authenticated master transport and the unique advertised
// Hosts mesh action. No AP trust changes, per-sample service discovery,
// additional association requests, or new endpoints.
func (e *Engine) runAD01(ctx context.Context, master Transport, service tr064.Service, model string, scope discovery.ClientSelection, progress func(Progress)) *adaptive.Result {
	read := func(child context.Context) (adaptive.Observation, error) {
		raw, err := master.ReadMesh(child, service)
		if err != nil || child.Err() != nil {
			return adaptive.Observation{}, adaptive.MeshReadFailed
		}
		at := time.Now()
		mesh, err := discovery.ParseMesh(raw, e.Key, at)
		if err != nil || mesh.Compatibility == "unverified_subset" {
			return adaptive.Observation{}, adaptive.MeshUnqualified
		}
		// Repeat the master identity check on every snapshot, including
		// other members claiming the same management address.
		addressMatches, masterMatches := 0, 0
		for _, candidate := range mesh.Candidates {
			if candidate.Address != master.Address().String() {
				continue
			}
			addressMatches++
			for _, d := range mesh.Devices {
				if d.Role == "master" && d.ID == scope.MasterID && candidate.ID == d.ID && candidate.Model == model && d.Model == model {
					masterMatches++
				}
			}
		}
		if addressMatches != 1 || masterMatches != 1 {
			return adaptive.Observation{}, adaptive.MasterIdentityChanged
		}
		snap, err := discovery.ParseClients(raw, e.Key, mesh, scope.MasterID, at)
		if err != nil {
			return adaptive.Observation{}, adaptive.MeshUnqualified
		}
		row := snap.Selected(scope)
		if row == nil {
			return adaptive.Observation{}, adaptive.ClientSelectionChanged
		}
		if !row.TestReady || !row.DiagnosticAddress.IsValid() || row.DiagnosticAddress == master.Address() {
			return adaptive.Observation{}, adaptive.ClientAddressBlocked
		}
		return adaptive.Observation{Scope: scope, Address: row.DiagnosticAddress, Row: *row, At: at}, nil
	}
	r := adaptive.Run(ctx, true, scope, read, e.AD01Echo, func(n int) {
		progress(Progress{n, adaptive.Cycles, "client_ad01"})
	})
	return &r
}
