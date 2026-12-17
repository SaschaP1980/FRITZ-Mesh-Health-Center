package app

import (
	"net/netip"
	"net/url"
	"strings"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

// ClientAPPlan is server-owned, transient, and never serialized. It contains
// only already saved targets and their existing eligibility/binding evidence.
// Resolving a plan never connects, resolves DNS, enrolls trust or saves a
// new binding. A selected read re-runs resolution on the new master payload.
type ClientAPPlan struct {
	Targets   []ClientAPTarget
	State     string
	MasterID  string
	Models    map[string]string
	Conflicts map[string]bool
}

type ClientAPTarget struct {
	Target
	BoundID string
	Gate    string
	Prepare *TargetPreparation
}

func clientLiteralAddress(endpoint string) netip.Addr {
	u, err := url.Parse(endpoint)
	if err != nil {
		return netip.Addr{}
	}
	a, err := netip.ParseAddr(u.Hostname())
	if err != nil || !a.Is4() || !a.IsPrivate() || a.IsLoopback() {
		return netip.Addr{}
	}
	return a
}

func clientRouteEligible(state string) bool {
	return state == "eligible_master" || state == "eligible_bound" || state == "eligible_fresh_pinned"
}

// The fresh authenticated master candidate and unique stable MAC identity
// must agree. A cached binding is a route hint, not proof of current identity.
// A missing binding can be repaired for this read only with a unique already
// configured literal address AND existing explicit certificate fingerprint.
// Hostnames without a binding are not probed or guessed.
func resolveClientAP(snap *discovery.ClientSnapshot, row *discovery.ClientRow, mesh discovery.Mesh, plan *ClientAPPlan) (*Target, string) {
	if row.Medium == "LAN" || row.Medium == "PLC" {
		return nil, "not_applicable"
	}
	if !row.QueryReady {
		return nil, "association_not_qualified"
	}
	if row.APID == snap.MasterID {
		return nil, "eligible_master"
	}
	if plan == nil {
		return nil, "ap_binding_missing"
	}
	if plan.State == "identity_store_blocked" {
		return nil, "ap_identity_store_blocked"
	}
	if plan.MasterID != "" && plan.MasterID != snap.MasterID {
		return nil, "ap_binding_master_mismatch"
	}
	if plan.Conflicts[snap.MasterID] || plan.Conflicts[row.APID] ||
		(plan.Models[row.APID] != "" && plan.Models[row.APID] != row.APModel) {
		return nil, "ap_binding_conflict"
	}
	stable := map[string]bool{}
	for _, id := range mesh.Identities {
		stable[id.ID] = true
	}
	addresses := map[string]bool{}
	for _, candidate := range mesh.Candidates {
		if candidate.ID != row.APID || candidate.Model != row.APModel {
			continue
		}
		a, err := netip.ParseAddr(candidate.Address)
		if err == nil && a.Is4() && a.IsPrivate() && !a.IsLoopback() &&
			collectorTarget(mesh, candidate.Address, stable).ID == row.APID {
			addresses[candidate.Address] = true
		}
	}
	if len(addresses) == 0 {
		return nil, "ap_address_unqualified"
	}
	var matches []ClientAPTarget
	for _, t := range plan.Targets {
		literal := clientLiteralAddress(t.Endpoint)
		addressMatch := literal.IsValid() && addresses[literal.String()]
		bound := t.BoundID == row.APID
		if addressMatch && t.BoundID != "" && !bound {
			return nil, "ap_binding_conflict"
		}
		if bound && literal.IsValid() && !addressMatch {
			return nil, "ap_address_changed"
		}
		if bound || addressMatch {
			matches = append(matches, t)
		}
	}
	if len(matches) > 1 {
		return nil, "ap_target_ambiguous"
	}
	if len(matches) == 0 {
		return nil, "ap_binding_missing"
	}
	t := matches[0]
	if t.Gate != "eligible" {
		switch t.Gate {
		case "ap_https_required", "ap_trust_pending", "ap_pin_missing", "ap_credentials_missing":
			return nil, t.Gate
		default:
			return nil, "ap_binding_missing"
		}
	}
	if t.Preparation != nil || !strings.HasPrefix(t.Endpoint, "https://") {
		return nil, "ap_https_required"
	}
	// Only a previously pinned, uniquely matched literal AP can prepare
	// trust in this scoped read. A bound hostname uses its existing pin.
	if t.Prepare != nil && t.Fingerprint != "" && addresses[clientLiteralAddress(t.Endpoint).String()] {
		t.Target.Preparation = t.Prepare
	}
	if t.BoundID == row.APID {
		return &t.Target, "eligible_bound"
	}
	if t.Fingerprint == "" {
		return nil, "ap_unbound_requires_pin"
	}
	return &t.Target, "eligible_fresh_pinned"
}

func prepareClientReadiness(snap *discovery.ClientSnapshot, mesh discovery.Mesh, plan *ClientAPPlan) {
	snap.BindingState = "not_available"
	if plan != nil {
		snap.BindingState = plan.State
	}
	for i := range snap.Rows {
		_, snap.Rows[i].Readiness = resolveClientAP(snap, &snap.Rows[i], mesh, plan)
	}
}
