package app

import (
	"context"
	"errors"
	"net/netip"
	"net/url"
	"sort"
	"sync"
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
	mu            sync.Mutex
	cancel        context.CancelFunc
	primaryActive int

	ops      int
	maxOps   int
	cache    *CollectorServiceCache
	firmware map[string]string
	state    string
	audit    *PeerReadAudit
	lists    []wlanListTarget
	masterID string
	hops     map[string]meshHopEvidence

	qualification *qualificationReferenceAudit
}

func (b *collectorBudget) operationLimit() int {
	if b.maxOps == 0 {
		return collectorMaxOps
	}
	return b.maxOps
}

func (b *collectorBudget) take(ctx context.Context) bool {
	if b.state == "blocked" || b.state == "budget_exhausted" {
		return false
	}
	if b.ops >= b.operationLimit() {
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

// Count actual logical calls, not admission reservations or cache hits.
func (b *collectorBudget) countOperation(err error) {
	if b.audit == nil {
		return
	}
	b.audit.OperationsStarted++
	switch {
	case err == nil:
		b.audit.OperationsSucceeded++
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		b.audit.OperationsAborted++
	default:
		b.audit.OperationsFailed++
	}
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
		if b.cancel != nil {
			b.cancel()
		}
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
	options := collectorOptions(parent)
	deadline := started.Add(options.budget())
	audit := &PeerReadAudit{SchemaVersion: 1, DeadlineScope: "collector_extra", BudgetStop: "none", Services: []PeerServiceAudit{}}
	audit.CandidatePrefilters, audit.Truncated = ext.PeerPrefilterAudits(stable)
	if d, ok := parent.Deadline(); ok && d.Add(-time.Second).Before(deadline) {
		deadline = d.Add(-time.Second)
		audit.DeadlineScope = "parent_reserve"
	}
	audit.ConfiguredBudgetMS = options.budget().Milliseconds()
	audit.OperationLimit = options.operationLimit()
	audit.EffectiveBudgetMS = max(0, deadline.Sub(started).Milliseconds())
	ctx, cancel := context.WithDeadline(parent, deadline)
	defer cancel()
	b := &collectorBudget{state: "complete", maxOps: options.operationLimit(), audit: audit, cancel: cancel, masterID: masterID, hops: collectorMeshHops(mesh, masterID, stable)}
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
	// A transport is retained until all workers and subsequent list reads join.
	// Shared projection, cache and budget mutations are serialized. Only network
	// operations on different, prequalified device addresses overlap.
	var prepareMu sync.Mutex
	literalMatches := map[string]int{}
	for _, t := range targets {
		if addr := clientLiteralAddress(t.Endpoint); addr.IsValid() {
			if candidate := collectorTarget(mesh, addr.String(), stable); candidate.ID != "" {
				literalMatches[candidate.ID]++
			}
		}
	}
	runPeer := func(i int, t Target) {
		expectedAddress := netip.Addr{}
		b.mu.Lock()
		if t.Preparation != nil {
			expectedAddress = clientLiteralAddress(t.Endpoint)
			candidate := collectorTarget(mesh, expectedAddress.String(), stable)
			if !expectedAddress.IsValid() || candidate.ID == "" || seen[candidate.ID] || literalMatches[candidate.ID] != 1 ||
				ext.BoundDevice(expectedAddress.String(), candidate.Model) != candidate.ID || !ext.HasCollectorPeer(candidate.ID, stable) {
				b.mu.Unlock()
				return
			}
			// Reserve the extra credential-free TLS observation under the same budget.
			if !b.take(ctx) {
				b.mu.Unlock()
				return
			}
		}
		if !b.take(ctx) {
			b.mu.Unlock()
			return
		}
		b.mu.Unlock()
		// Managed automatic pin preparation shares a mutable profile revision.
		// Never run two of these hooks concurrently.
		if t.Preparation != nil {
			prepareMu.Lock()
			attempted := false
			pin, err := func() (string, error) {
				if ctx.Err() != nil {
					return "", ctx.Err()
				}
				attempted = true
				return t.Preparation.Pin(ctx)
			}()
			prepareMu.Unlock()
			if err == nil && pin == "" {
				err = tr064.ErrPinInvalid
			}
			b.mu.Lock()
			if attempted {
				b.countOperation(err)
			}
			b.mu.Unlock()
			if err != nil {
				b.mu.Lock()
				b.recordAt(err, "connect", "", i+1)
				b.mu.Unlock()
				return
			}
			t.Fingerprint, t.Preparation = pin, nil
		}
		if ctx.Err() != nil {
			return
		}
		c, err := e.connect(ctx, t)
		b.mu.Lock()
		b.countOperation(err)
		if err != nil {
			b.recordAt(err, "connect", "", i+1)
			b.mu.Unlock()
			return
		}
		keep := false
		defer func() {
			if !keep {
				c.Close()
			}
		}()
		if ctx.Err() != nil || b.state == "blocked" {
			b.mu.Unlock()
			return
		}
		if !collectorTrust(c) || expectedAddress.IsValid() && c.Address() != expectedAddress {
			b.state = "blocked"
			b.cache.reset()
			cancel()
			b.audit.BlockedReason = "collector_transport_unqualified"
			b.audit.BlockedStage = "transport_trust"
			b.audit.BlockedTarget = i + 1
			b.mu.Unlock()
			return
		}
		candidate := collectorTarget(mesh, c.Address().String(), stable)
		if candidate.ID == "" || seen[candidate.ID] || !ext.HasCollectorPeer(candidate.ID, stable) {
			b.mu.Unlock()
			return
		}
		seen[candidate.ID] = true
		if !b.take(ctx) {
			b.mu.Unlock()
			return
		}
		b.beginPrimaryIO()
		d, _, err := c.Describe(ctx)
		b.endPrimaryIO()
		b.countOperation(err)
		if err != nil {
			b.recordAt(err, "describe", candidate.ID, i+1)
			b.mu.Unlock()
			return
		}
		if ctx.Err() != nil || b.state == "blocked" || d.UDN == "" || discovery.Product(d.Model) != candidate.Model || ext.BoundDevice(c.Address().String(), candidate.Model) != candidate.ID {
			b.mu.Unlock()
			return
		}
		b.mu.Unlock()
		collectDeviceWidths(ctx, ext, c, d, candidate.ID, stable, b)
		b.mu.Lock()
		for _, l := range b.lists {
			if l.id == candidate.ID {
				keep = true
				retained = append(retained, c)
				break
			}
		}
		b.mu.Unlock()
	}
	type primaryJob struct {
		address netip.Addr
		run     func()
	}
	jobs := []primaryJob{}
	if ext.HasCollectorPeer(masterID, stable) {
		jobs = append(jobs, primaryJob{master.Address(), func() { collectDeviceWidths(ctx, ext, master, desc, masterID, stable, b) }})
	}
	for i, t := range targets {
		u, err := url.Parse(t.Endpoint)
		var addr netip.Addr
		if err == nil {
			addr, _ = netip.ParseAddr(u.Hostname())
		}
		// DNS and ambiguous addresses are conservative sequential fallback.
		if !addr.Is4() || collectorTarget(mesh, addr.String(), stable).ID == "" {
			addr = netip.Addr{}
		}
		jobs = append(jobs, primaryJob{addr, func() { runPeer(i, t) }})
	}
	audit.PrimaryWorkers = options.workers()
	// Admit consecutive distinct qualified addresses to a bounded, work-
	// conserving pool. Ambiguous/DNS/duplicate addresses remain barriers.
	for i := 0; i < len(jobs); {
		if ctx.Err() != nil || b.state == "blocked" || b.state == "budget_exhausted" {
			break
		}
		if audit.PrimaryWorkers == 1 || !jobs[i].address.IsValid() {
			jobs[i].run()
			i++
			continue
		}
		end := i
		addresses := map[netip.Addr]bool{}
		for end < len(jobs) && jobs[end].address.IsValid() && !addresses[jobs[end].address] {
			addresses[jobs[end].address] = true
			end++
		}
		queue := make(chan primaryJob)
		var wg sync.WaitGroup
		for range min(audit.PrimaryWorkers, end-i) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := range queue {
					b.mu.Lock()
					ok := ctx.Err() == nil && b.state != "blocked" && b.state != "budget_exhausted"
					b.mu.Unlock()
					if ok {
						j.run()
					}
				}
			}()
		}
		for _, j := range jobs[i:end] {
			queue <- j
		}
		close(queue)
		wg.Wait()
		i = end
	}
	if audit.PrimaryWorkers > 1 {
		sort.SliceStable(b.lists, func(i, j int) bool { return b.lists[i].id < b.lists[j].id })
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

// Enter/leave with budget mutex held. No shared projection is accessed in IO.
func (b *collectorBudget) beginPrimaryIO() {
	b.primaryActive++
	if b.audit != nil {
		b.audit.PrimaryPeakInFlight = max(b.audit.PrimaryPeakInFlight, b.primaryActive)
	}
	b.mu.Unlock()
}
func (b *collectorBudget) endPrimaryIO() { b.mu.Lock(); b.primaryActive-- }

func collectDeviceWidths(ctx context.Context, ext *discovery.ExtendedReport, c Transport, desc tr064.DeviceDescription, id string, stable map[string]bool, b *collectorBudget) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if ctx.Err() != nil || b.state == "blocked" {
		return
	}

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
			b.beginPrimaryIO()
			actions, _, err = c.DescribeService(ctx, s)
			b.endPrimaryIO()
			b.countOperation(err)
			if err == nil && (ctx.Err() != nil || b.state == "blocked") {
				return
			}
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
		b.beginPrimaryIO()
		values, _, err := c.Read(ctx, s, "GetInfo")
		b.endPrimaryIO()
		b.countOperation(err)
		if err == nil && (ctx.Err() != nil || b.state == "blocked") {
			return
		}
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
		b.beginPrimaryIO()
		values, err := reader.ReadSpecificAssociated(ctx, m.service, m.peer.MAC)
		b.endPrimaryIO()
		b.countOperation(err)
		if err == nil && (ctx.Err() != nil || b.state == "blocked") {
			return
		}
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
