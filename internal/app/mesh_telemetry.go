package app

import (
	"context"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/adaptive"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/report"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

const meshTelemetryBudget = 30 * time.Second

// One explicitly requested master snapshot. The independent, explicitly
// enabled peer collector may add bounded read-only requests; no full discovery,
// probing, scheduler, profile mutation or throughput experiment.
func (e *Engine) runMeshTelemetry(parent context.Context, t Target, r Result, progress func(Progress), collectPeers bool, peerTargets []Target, collectClients bool, selection *discovery.ClientSelection, clientPlan *ClientAPPlan, clientTest bool, watch []discovery.WatchIdentity, networkClients bool, networkPlan *ClientAPPlan, plans ...*ReconnectPlan) (out Result) {
	var reconnect *ReconnectPlan
	if len(plans) == 1 {
		reconnect = plans[0]
	}
	budget := meshTelemetryBudget
	if clientTest {
		budget = adaptive.Budget
	}
	if reconnect != nil {
		budget = 3 * time.Minute
	}
	ctx, cancel := context.WithTimeout(parent, budget)
	defer cancel()
	out = r
	profileStarted := time.Now()
	profile := &CollectorProfile{PhasesMS: make(map[string]int64, 10)}
	out.CollectorProfile = profile
	var clientStarted time.Time
	if collectClients {
		clientStarted = time.Now()
	}
	var extended *discovery.ExtendedReport
	var peerAudit *PeerReadAudit
	peerState, peerOps := "disabled", 0
	id := discovery.Pseudonym(e.Key, "unverified_target", t.Endpoint)
	d := model.Device{ID: id, Model: "unknown", Firmware: "unknown", Role: "manual", Reachability: model.Unknown, Uplink: "unknown", ParentEvidence: "unknown"}
	attempt := model.TargetAttempt{Index: 1, DeviceID: id, IdentityEvidence: "unverified", TR064Status: model.NotTested, ProbeStatus: model.NotTested}
	inv := LocalInventory{DeviceID: id}
	defer func() {
		finalStarted := time.Now()
		defer func() { profile.record("finalization", finalStarted); profile.finish(profileStarted) }()
		if ctx.Err() != nil {
			out.Report.CompletionStatus = "cancelled"
			if attempt.ErrorClass == "" {
				attempt.ErrorClass = errClass(ctx.Err())
			}
			// A cancelled run cannot expose a snapshot as completed evidence.
			out.Report.TargetScope.MeshSnapshotAvailable = false
			out.Report.TargetScope.MeshMembers = 0
			out.Report.TargetScope.DirectlyVerifiedMeshMembers = 0
			out.Report.Devices = nil
			out.Report.MeshSchema = ""
			out.Report.MeshSchemaCompatibility = ""
			out.Candidates = nil
			out.Identities = nil
			out.Clients = nil
			out.WatchedClients = nil
			out.NetworkClients = nil
			out.PeerQualification = nil
			extended = nil
			out.Local.Mesh = nil
			attempt.CandidateID = ""
			attempt.IdentityEvidence = "unverified"
			attempt.DeviceID = id
			inv.DeviceID = id
			d.ID = id
			d.Role = "manual"
		}
		if len(out.Report.Devices) == 0 {
			out.Report.Devices = []model.Device{d}
		}
		out.Report.TargetAttempts = []model.TargetAttempt{attempt}
		out.Local.Inventory = []LocalInventory{inv}
		out.Report.EndedAt = time.Now().UTC()
		out.Report = report.Sanitize(out.Report)
		if extended != nil {
			out.Collector = telemetry.ProjectCollector(telemetry.Normalize(out.Report), extended, out.Identities, peerState, peerOps)
			out.PeerDiagnostics = telemetry.PeerDiagnostics(out.Collector, extended)
			if peerAudit != nil && out.Collector != nil && out.Collector.AcquiredAt != nil && out.Collector.State == "available" {
				peerAudit.RunID = out.Collector.RunID
				peerAudit.MasterID = out.Collector.MasterID
				peerAudit.SourceCommit = out.Collector.SourceCommit
				peerAudit.AcquiredAt = *out.Collector.AcquiredAt
				bindWLANListAudit(peerAudit, out.Collector, out.PeerDiagnostics)
				out.PeerServiceAudit = peerAudit
			}
		}
		if out.Clients != nil && out.Clients.Timing != nil {
			out.Clients.Timing.EngineElapsedUS = time.Since(clientStarted).Microseconds()
		}
		progress(Progress{1, 1, "mesh_telemetry_complete"})
	}()
	fail := func(field string, st model.Status, code string) {
		q := capability("Hosts", "X_AVM-DE_GetMeshListPath", field, st, code)
		d.Capabilities = append(d.Capabilities, q)
		attempt.ErrorClass = code
		profile.ErrorClass = code
	}
	progress(Progress{0, 1, "mesh_telemetry"})
	if ctx.Err() != nil {
		return
	}
	out.Report.TargetScope.Attempted = 1
	phaseStarted := time.Now()
	c, err := e.connect(ctx, t)
	profile.record("connect", phaseStarted)
	if err != nil {
		d.Reachability = errorStatus(err)
		attempt.TR064Status = d.Reachability
		fail("auth_transport", d.Reachability, errClass(err))
		return
	}
	defer c.Close()
	addr := c.Address()
	if !addr.IsValid() || !addr.Is4() || !addr.IsPrivate() || addr.IsLoopback() || (c.TrustMode() != "https_pki" && c.TrustMode() != "https_pinned") {
		fail("auth_transport", model.Inaccessible, "target_not_approved")
		return
	}
	inv.Address = addr.String()
	if ctx.Err() != nil {
		return
	}
	phaseStarted = time.Now()
	desc, _, err := c.Describe(ctx)
	profile.record("device_description", phaseStarted)
	if err != nil {
		d.Reachability = errorStatus(err)
		attempt.TR064Status = d.Reachability
		fail("service_description", d.Reachability, errClass(err))
		return
	}
	d.Reachability = model.VerifiedRead
	attempt.TR064Status = model.VerifiedRead
	d.Model = discovery.Product(desc.Model)
	if d.Model == "unknown" || desc.UDN == "" {
		fail("master_identity", model.Unknown, "identity_conflict")
		return
	}
	var service tr064.Service
	count := 0
	for _, candidate := range desc.AllServices() {
		if candidate.Type == "urn:dslforum-org:service:Hosts:1" {
			service = candidate
			count++
		}
	}
	if count != 1 {
		if count == 0 {
			fail("mesh_topology", model.NotTested, "not_advertised")
		} else {
			fail("service_description", model.Error, "identity_conflict")
		}
		return
	}
	if ctx.Err() != nil {
		return
	}
	phaseStarted = time.Now()
	actions, _, err := c.DescribeService(ctx, service)
	profile.record("service_description", phaseStarted)
	if err != nil {
		fail("service_description", errorStatus(err), errClass(err))
		return
	}
	service.Actions = actions
	instance := discovery.Pseudonym(e.Key, "mesh_telemetry_service", desc.UDN)
	local := LocalService{Type: service.Type, Status: model.VerifiedRead, Instance: instance}
	count = 0
	for _, action := range actions {
		local.Actions = append(local.Actions, action.Name)
		if action.Name == "X_AVM-DE_GetMeshListPath" {
			count++
		}
	}
	inv.Services = []LocalService{local}
	if count != 1 {
		if count == 0 {
			fail("mesh_topology", model.NotTested, "not_advertised")
		} else {
			fail("mesh_topology", model.Error, "identity_conflict")
		}
		return
	}
	if ctx.Err() != nil {
		return
	}
	if clientTest {
		out.AD01 = e.runAD01(ctx, c, service, d.Model, *selection, progress)
		if out.AD01.State == "complete" {
			out.Report.CompletionStatus = "complete"
		}
		return
	}
	readStarted := time.Now()
	var raw []byte
	if timed, ok := c.(interface {
		ReadMeshTimed(context.Context, tr064.Service, *tr064.MeshReadTiming) ([]byte, error)
	}); ok {
		var timing tr064.MeshReadTiming
		raw, err = timed.ReadMeshTimed(ctx, service, &timing)
		profile.PhasesMS["mesh_soap"] = timing.SOAP.Milliseconds()
		if timing.Download != nil {
			profile.PhasesMS["mesh_download"] = timing.Download.Milliseconds()
		}
	} else {
		raw, err = c.ReadMesh(ctx, service)
		profile.record("mesh_read", readStarted)
	}
	profile.MeshBytes = len(raw)
	d.AuthPreflight = lastAuthentication(c, err)
	if err != nil {
		fail("mesh_topology", errorStatus(err), errClass(err))
		return
	}
	readFinished := time.Now()
	acquired := readFinished.UTC()
	phaseStarted = time.Now()
	mesh, err := discovery.ParseMesh(raw, e.Key, acquired)
	profile.record("mesh_parse", phaseStarted)
	if err != nil {
		fail("mesh_topology", model.Error, "mesh_schema_invalid")
		return
	}
	phaseStarted = time.Now()
	master := -1
	matches := 0
	for i, member := range mesh.Devices {
		if member.Role != "master" || member.Model != d.Model {
			continue
		}
		for _, candidate := range mesh.Candidates {
			if candidate.ID == member.ID && candidate.Address == inv.Address && candidate.Model == d.Model {
				master = i
				matches++
			}
		}
	}
	// Reject ambiguous endpoint mappings, including another member claiming
	// the same management address. Do not assign telemetry to a guessed master.
	addressMatches := 0
	for _, candidate := range mesh.Candidates {
		if candidate.Address == inv.Address {
			addressMatches++
		}
	}
	profile.record("master_identity_validation", phaseStarted)
	if matches != 1 || addressMatches != 1 {
		fail("master_identity", model.Unknown, "identity_conflict")
		return
	}
	if ctx.Err() != nil {
		return
	}
	d.ID = mesh.Devices[master].ID
	d.Role = "master"
	inv.DeviceID = d.ID
	attempt.DeviceID = d.ID
	attempt.CandidateID = d.ID
	attempt.IdentityEvidence = "direct_model_and_address"
	q := capability("Hosts", "X_AVM-DE_GetMeshListPath", "mesh_topology", model.VerifiedRead, "")
	q.Source = "tr064_soap"
	q.Instance = instance
	q.EvidenceRef = instance
	q.ObservedAt = acquired
	q.Authentication = d.AuthPreflight
	mesh.Devices[master].Capabilities = append(mesh.Devices[master].Capabilities, q)
	mesh.Devices[master].AuthPreflight = d.AuthPreflight
	mesh.Devices[master].Reachability = model.VerifiedRead
	out.Report.Devices = mesh.Devices
	out.Report.MeshSchema = mesh.Schema
	out.Report.MeshSchemaCompatibility = mesh.Compatibility
	out.Report.TargetScope.MeshSnapshotAvailable = true
	out.Report.TargetScope.MeshMembers = len(mesh.Devices)
	out.Report.TargetScope.DirectlyVerifiedMeshMembers = 1
	out.Local.Mesh = mesh.LocalEvidence
	out.Candidates = mesh.Candidates
	if mesh.Compatibility != "unverified_subset" {
		out.Report.CompletionStatus = "complete"
		out.Identities = mesh.Identities
		if collectClients {
			out.Clients, _ = discovery.ParseClients(raw, e.Key, mesh, d.ID, acquired)
			if out.Clients != nil {
				prepareClientReadiness(out.Clients, mesh, clientPlan)
				out.Clients.Timing = &discovery.ClientTiming{
					EngineStartedAt:          clientStarted.UTC(),
					MasterReadStartedAt:      readStarted.UTC(),
					MasterReadDurationUS:     readFinished.Sub(readStarted).Microseconds(),
					MasterAcquiredElapsedUS:  readFinished.Sub(clientStarted).Microseconds(),
					ProjectionReadyElapsedUS: time.Since(clientStarted).Microseconds(),
				}
				if selection != nil {
					selectedStarted := time.Now()
					if reconnect != nil {
						v := e.runClientReconnect(ctx, out.Clients, *selection, mesh, raw, c, desc, service, clientPlan, reconnect)
						out.Reconnect = &v
					} else {
						e.readClientAssociation(ctx, out.Clients, *selection, mesh, c, desc, clientPlan)
					}
					duration := time.Since(selectedStarted).Microseconds()
					out.Clients.Timing.SelectedReadDurationUS = &duration
				}
			}
			// Dedicated read: do not produce collector/history evidence.
			return
		}
		phaseStarted = time.Now()
		if networkClients {
			out.NetworkClients, _ = discovery.ParseClients(raw, e.Key, mesh, d.ID, acquired)
			if out.NetworkClients != nil {
				prepareClientReadiness(out.NetworkClients, mesh, networkPlan)
			}
		}
		if len(watch) != 0 {
			if out.NetworkClients != nil {
				out.WatchedClients, _ = discovery.WatchFromClients(out.NetworkClients, watch)
			} else {
				out.WatchedClients, _ = discovery.ParseWatchedClients(raw, e.Key, mesh, d.ID, acquired, watch)
			}
		}
		profile.record("network_watch_projection", phaseStarted)
		phaseStarted = time.Now()
		extended = discovery.NewExtendedReport()
		if collectPeers || r.Report.RunKind == "peer_qualification" {
			extended.EnablePeerAudit()
		}
		if r.Report.RunKind == "peer_qualification" {
			extended.EnableMLDResearch()
		}
		extended.CaptureMesh(raw, mesh, e.Key, inv.Address, d.Model, acquired, acquired.Sub(readStarted))
		profile.record("capture_mesh", phaseStarted)
		if r.Report.RunKind == "peer_qualification" {
			out.PeerQualification = e.qualifyPeerStations(ctx, extended, mesh, c, desc, d.ID, peerTargets, acquired)
			out.PeerQualification.RunID = out.Report.RunID
			extended = nil
			return
		}
		if collectPeers {
			phaseStarted = time.Now()
			peerState, peerOps, peerAudit = e.collectPeerWidths(ctx, extended, mesh, c, desc, d.ID, peerTargets)
			profile.record("peer_reads", phaseStarted)
		}
		phaseStarted = time.Now()
		extended.Finalize()
		profile.record("extended_finalize", phaseStarted)
	}
	return
}
