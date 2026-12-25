package app

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

// Additional work fits inside the existing master-cycle deadline. Counts are
// logical operations (the existing transport owns its bounded auth handshake).
const (
	collectorExtraBudget = 8 * time.Second
	collectorMaxOps      = 48
	collectorMaxQueries  = 16
)

type collectorBudget struct {
	ops      int
	cache    *CollectorServiceCache
	firmware map[string]string
	state    string
	audit    *PeerReadAudit
	lists    []wlanListTarget
	masterID string
	hops     map[string]meshHopEvidence

	qualification *qualificationReferenceAudit
}

func (b *collectorBudget) take(ctx context.Context) bool {
	if b.state == "blocked" || b.state == "budget_exhausted" {
		return false
	}
	if b.ops >= collectorMaxOps {
		b.exhaust("operation_limit")
		return false
	}
	if ctx.Err() != nil {
		b.exhaustContext(ctx)
		return false
	}
	b.ops++
	return true
}

func collectorTerminal(err error) bool {
	return tr064.AuthTerminal(err) || errors.Is(err, tr064.ErrPinMismatch) || errors.Is(err, tr064.ErrPinInvalid) ||
		errors.Is(err, tr064.ErrTLSUntrusted) || errors.Is(err, tr064.ErrTLSHostname) || errors.Is(err, tr064.ErrTLSCertificate) ||
		errors.Is(err, tr064.ErrTLSHandshake) || errors.Is(err, tr064.ErrTrustStore) || errors.Is(err, tr064.ErrRedirect) ||
		errors.Is(err, tr064.ErrTarget) || errors.Is(err, tr064.ErrDenied)
}

func (b *collectorBudget) record(err error) { b.recordAt(err, "", "", 0) }

func (b *collectorBudget) recordAt(err error, stage, id string, position int) {
	if collectorTerminal(err) {
		b.state = "blocked"
		b.cache.reset()
		if b.audit != nil && b.audit.BlockedReason == "" {
			b.audit.BlockedReason = tr064.Code(err)
			b.audit.BlockedStage = stage
			if auditID.MatchString(id) {
				b.audit.BlockedDevice = id
			}
			b.audit.BlockedTarget = position
		}
	} else if b.state == "complete" {
		b.state = "partial"
	}
}

func collectorTarget(mesh discovery.Mesh, address string, stable map[string]bool) discovery.Candidate {
	var out discovery.Candidate
	count := 0
	for _, c := range mesh.Candidates {
		if c.Address == address {
			count++
			out = c
		}
	}
	if count != 1 || !stable[out.ID] || out.Model == "unknown" {
		return discovery.Candidate{}
	}
	return out
}

func collectorTrust(c Transport) bool {
	addr := c.Address()
	return addr.IsValid() && addr.Is4() && addr.IsPrivate() && !addr.IsLoopback() &&
		(c.TrustMode() == "https_pki" || c.TrustMode() == "https_pinned")
}

func (e *Engine) collectPeerWidths(parent context.Context, ext *discovery.ExtendedReport, mesh discovery.Mesh, master Transport, desc tr064.DeviceDescription, masterID string, targets []Target) (string, int, *PeerReadAudit) {
	stable := map[string]bool{}
	for _, i := range mesh.Identities {
		stable[i.ID] = true
	}
	if !stable[masterID] || (ext.MeshState != "observed_subset" && ext.MeshState != "documented_subset") {
		return "identity_unverified", 0, nil
	}
	started := time.Now()
	deadline := started.Add(collectorExtraBudget)
	audit := &PeerReadAudit{SchemaVersion: 1, DeadlineScope: "collector_extra", BudgetStop: "none", Services: []PeerServiceAudit{}}
	audit.CandidatePrefilters, audit.Truncated = ext.PeerPrefilterAudits(stable)
	if d, ok := parent.Deadline(); ok && d.Add(-time.Second).Before(deadline) {
		deadline = d.Add(-time.Second)
		audit.DeadlineScope = "parent_reserve"
	}
	ctx, cancel := context.WithDeadline(parent, deadline)
	defer cancel()
	b := &collectorBudget{state: "complete", audit: audit, masterID: masterID, hops: collectorMeshHops(mesh, masterID, stable)}
	b.cache = serviceCacheFrom(ctx)
	b.firmware = map[string]string{}
	for _, d := range mesh.Devices {
		b.firmware[d.ID] = d.Firmware
	}
	var retained []Transport
	defer func() {
		for _, c := range retained {
			c.Close()
		}
	}()
	seen := map[string]bool{masterID: true}
	if ext.HasCollectorPeer(masterID, stable) {
		collectDeviceWidths(ctx, ext, master, desc, masterID, stable, b)
	}
	for i, t := range targets {
		// Stop all optional requests on an auth/trust failure or budget limit.
		if !b.take(ctx) {
			break
		}
		c, err := e.connect(ctx, t)
		if err != nil {
			b.recordAt(err, "connect", "", i+1)
			continue
		}
		func() {
			keep := false
			defer func() {
				if !keep {
					c.Close()
				}
			}()
			if !collectorTrust(c) {
				b.state = "blocked"
				b.cache.reset()
				b.audit.BlockedReason = "collector_transport_unqualified"
				b.audit.BlockedStage = "transport_trust"
				b.audit.BlockedTarget = i + 1
				return
			}
			candidate := collectorTarget(mesh, c.Address().String(), stable)
			if candidate.ID == "" || seen[candidate.ID] || !ext.HasCollectorPeer(candidate.ID, stable) {
				return
			}
			seen[candidate.ID] = true
			if !b.take(ctx) {
				return
			}
			d, _, err := c.Describe(ctx)
			if err != nil {
				b.recordAt(err, "describe", candidate.ID, i+1)
				return
			}
			if d.UDN == "" || discovery.Product(d.Model) != candidate.Model || ext.BoundDevice(c.Address().String(), candidate.Model) != candidate.ID {
				return
			}
			before := len(b.lists)
			collectDeviceWidths(ctx, ext, c, d, candidate.ID, stable, b)
			if len(b.lists) > before {
				keep = true
				retained = append(retained, c)
			}
		}()
	}
	b.probeWLANLists(ctx, ext, stable)
	if ctx.Err() != nil && b.state != "blocked" {
		b.exhaustContext(ctx)
	}
	if ext.PeerQueries == 0 && b.state == "complete" {
		b.state = "no_eligible_read"
	}
	audit.ElapsedMS = time.Since(started).Milliseconds()
	return b.state, b.ops, audit
}

type collectorMatch struct {
	peer    discovery.ExtendedPeer
	service tr064.Service
}

// AllServices is bounded by both depth and service count. An incomplete
// inventory cannot prove that a device's candidate scan finished.
func completeCollectorInventory(d tr064.DeviceDescription, depth int) bool {
	if depth > 16 {
		return false
	}
	for _, child := range d.Children {
		if !completeCollectorInventory(child, depth+1) {
			return false
		}
	}
	return true
}

func collectDeviceWidths(ctx context.Context, ext *discovery.ExtendedReport, c Transport, desc tr064.DeviceDescription, id string, stable map[string]bool, b *collectorBudget) {
	reader, ok := c.(associatedReader)
	if !ok || !collectorTrust(c) || !stable[id] {
		b.qualification.mark(id, "collector_ineligible")
		return
	}
	product := discovery.Product(desc.Model)
	if product == "unknown" || ext.BoundDevice(c.Address().String(), product) != id {
		b.qualification.mark(id, "target_binding_unverified")
		return
	}
	b.qualification.mark(id, "scan_incomplete")
	services := desc.AllServices()
	counts := map[string]int{}
	auditRows := make([]int, len(services))
	for i, s := range services {
		auditRows[i] = b.audit.addService(id, s)
		if s.Type == "urn:dslforum-org:service:WLANConfiguration:1" || s.Type == "urn:dslforum-org:service:WLANConfiguration:2" || s.Type == "urn:dslforum-org:service:WLANConfiguration:3" {
			counts[s.ControlURL]++
		}
	}
	matches := map[string][]collectorMatch{}
	// Reuse only successful, identical advertised SCPD paths on this bound
	// device and transport. All service-specific checks and GetInfo remain fresh.
	descriptions := map[string][]tr064.Action{}
	scanComplete := len(services) < 128 && completeCollectorInventory(desc, 0)
	successfulInfo := false
	var listService tr064.Service
	listRow := -1
	for i, s := range services {
		row := auditRows[i]
		if s.Type != "urn:dslforum-org:service:WLANConfiguration:1" &&
			s.Type != "urn:dslforum-org:service:WLANConfiguration:2" && s.Type != "urn:dslforum-org:service:WLANConfiguration:3" {
			b.audit.mark(row, "unsupported_type")
			continue
		}
		if counts[s.ControlURL] != 1 {
			b.audit.mark(row, "duplicate_control")
			continue
		}
		actions, cached := descriptions[s.DescriptionURL]
		cacheKey := serviceCacheKey{Master: b.masterID, Device: id, Firmware: b.firmware[id], Model: product, UDN: desc.UDN, Address: c.Address().String(), Trust: c.TrustMode(), Type: s.Type, Control: s.ControlURL, Description: s.DescriptionURL}
		if !cached {
			actions, cached = b.cache.get(cacheKey)
			if cached && b.audit != nil {
				b.audit.ServiceCacheHits++
				b.audit.ServiceCacheMaxAgeMS = max(b.audit.ServiceCacheMaxAgeMS, b.cache.age(cacheKey).Milliseconds())
			}
		}
		if !cached {
			if b.cache != nil {
				b.audit.ServiceCacheMisses++
			}
			if !b.take(ctx) {
				return
			}
			var err error
			actions, _, err = c.DescribeService(ctx, s)
			if err != nil {
				scanComplete = false
				b.audit.mark(row, "description_error")
				b.recordAt(err, "service_description", id, 0)
				if b.state == "blocked" {
					return
				}
				continue
			}
			if s.DescriptionURL != "" {
				descriptions[s.DescriptionURL] = actions
				b.cache.put(cacheKey, actions)
			}
		}
		s.Actions = actions
		b.audit.observeAlternativeActions(row, actions)
		infoCount, valid := 0, true
		for _, a := range actions {
			if a.Name == "GetInfo" {
				infoCount++
				for _, arg := range a.Arguments {
					if arg.Direction != "out" {
						valid = false
					}
				}
			}
		}
		if infoCount != 1 || !valid || !tr064.SpecificAssociatedAllowed(s) {
			b.audit.mark(row, "action_contract_rejected")
			continue
		}
		b.audit.mark(row, "info_not_examined")
		if !b.take(ctx) {
			return
		}
		values, _, err := c.Read(ctx, s, "GetInfo")
		if err != nil {
			scanComplete = false
			b.audit.mark(row, "info_error")
			b.recordAt(err, "get_info", id, 0)
			if b.state == "blocked" {
				return
			}
			continue
		}
		successfulInfo = true
		b.qualification.observe(id, values["NewBSSID"], values["NewChannel"])
		b.audit.mark(row, "no_candidate_match")
		peers := ext.PeerTargets(c.Address().String(), product, values["NewBSSID"], values["NewChannel"])
		if row >= 0 {
			b.audit.observeCorrelation(row, ext.PeerCorrelation(id, values["NewBSSID"], values["NewChannel"], peers, stable))
			if listRow < 0 && tr064.WLANDeviceListAllowed(s) {
				listService, listRow = s, row
			}
		}
		for _, p := range peers {
			if p.DeviceID == id && stable[p.PeerID] {
				b.audit.match(row, p.LinkID)
				key := p.DeviceID + "|" + p.LinkID + "|" + p.InterfaceID
				matches[key] = append(matches[key], collectorMatch{peer: p, service: s})
			}
		}
	}
	if scanComplete && ctx.Err() == nil {
		b.qualification.mark(id, "scan_no_verified_info")
		if successfulInfo {
			b.qualification.mark(id, "scan_complete")
		}
	}
	if scanComplete && successfulInfo && ctx.Err() == nil {
		matched := make([]discovery.ExtendedPeer, 0, len(matches))
		for _, ms := range matches {
			matched = append(matched, ms[0].peer)
		}
		ext.MarkCollectorServiceScanComplete(id, stable, matched)
	}
	// Match all advertised eligible services before issuing a peer query.
	// Ambiguous service-to-peer correlation must never select the first hit.
	keys := make([]string, 0, len(matches))
	for key := range matches {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		ms := matches[key]
		if len(ms) != 1 {
			ext.SkipCollectorPeer(ms[0].peer, "ambiguous_service_match")
			continue
		}
		if ext.PeerQueries >= collectorMaxQueries {
			b.exhaust("query_limit")
			return
		}
		if !b.take(ctx) {
			return
		}
		m := ms[0]
		if !ext.BeginPeer(m.peer) {
			continue
		}
		start := time.Now()
		values, err := reader.ReadSpecificAssociated(ctx, m.service, m.peer.MAC)
		at := time.Now()
		if err != nil {
			state := "error"
			if tr064.AccessError(err) {
				state = "inaccessible"
			}
			ext.PeerResult(m.peer, state, tr064.Code(err), "", at.UTC(), at.Sub(start))
			b.recordAt(err, "associated_device", id, 0)
			if b.state == "blocked" {
				return
			}
			continue
		}
		ext.ObservePeerProperties(m.peer, values, at.UTC(), at.Sub(start))
	}
	if b.qualification == nil && scanComplete && successfulInfo && listRow >= 0 {
		b.queueWLANList(ext, c, id, stable, listService, listRow)
	}
}
