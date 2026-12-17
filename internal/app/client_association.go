package app

import (
	"context"
	"net"
	"strings"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

// One selected client, at most one previously approved infrastructure target.
// No network traffic is sent to the client address itself.
func (e *Engine) readClientAssociation(parent context.Context, snap *discovery.ClientSnapshot, selection discovery.ClientSelection, mesh discovery.Mesh, master Transport, desc tr064.DeviceDescription, plan *ClientAPPlan) {
	snap.SelectedScope = &selection
	started := time.Now()
	step := func(stage, state, code string, ops int) {
		if len(snap.ReadSteps) < 128 {
			snap.ReadSteps = append(snap.ReadSteps, discovery.ClientReadStep{Stage: stage, State: state, Code: code, Operations: ops, ElapsedUS: time.Since(started).Microseconds()})
		}
	}
	row := snap.Selected(selection)
	if row == nil {
		snap.SelectedState = "selection_changed_or_unqualified"
		step("selection", "blocked", snap.SelectedState, 0)
		return
	}
	step("selection", "pass", "", 0)
	target, route := resolveClientAP(snap, row, mesh, plan)
	snap.SelectedRoute = route
	if !clientRouteEligible(route) {
		snap.SelectedState = route
		step("route", "blocked", route, 0)
		return
	}
	step("route", "pass", route, 0)
	deadline := time.Now().Add(collectorExtraBudget)
	if d, ok := parent.Deadline(); ok && d.Add(-time.Second).Before(deadline) {
		deadline = d.Add(-time.Second)
	}
	ctx, cancel := context.WithDeadline(parent, deadline)
	defer cancel()
	b := &collectorBudget{state: "complete"}
	failure := func(stage string, err error) {
		b.record(err)
		step(stage, "failed", tr064.Code(err), b.ops)
	}
	defer func() {
		snap.Operations = b.ops
		if (ctx.Err() != nil || b.state == "budget_exhausted") && b.state != "blocked" {
			snap.SelectedState = "budget_exhausted"
			step("budget", "blocked", "budget_exhausted", b.ops)
		}
		if b.state == "blocked" {
			snap.SelectedState = "blocked"
		}
	}()
	snap.SelectedState = "no_eligible_service"
	c, d := master, desc
	if selection.APID != snap.MasterID {
		if target == nil {
			snap.SelectedState = "ap_binding_missing"
			step("route", "blocked", snap.SelectedState, b.ops)
			return
		}
		if target.Preparation != nil {
			if !b.take(ctx) {
				return
			}
			pin, err := target.Preparation.Pin(ctx)
			if err == nil && pin == "" {
				err = tr064.ErrPinInvalid
			}
			if err != nil {
				failure("ap_trust_prepare", err)
				snap.SelectedState = "ap_read_failed"
				return
			}
			target.Fingerprint, target.Preparation = pin, nil
			step("ap_trust_prepare", "pass", "trust_policy_applied", b.ops)
		}
		if !b.take(ctx) {
			return
		}
		var err error
		c, err = e.connect(ctx, *target)
		if err != nil {
			failure("ap_connect", err)
			snap.SelectedState = "ap_read_failed"
			return
		}
		step("ap_connect", "pass", "transport_initialized", b.ops)
		defer c.Close()
		stable := map[string]bool{}
		for _, v := range mesh.Identities {
			stable[v.ID] = true
		}
		if !collectorTrust(c) {
			b.state = "blocked"
			step("ap_transport_scope", "blocked", clientTrustReason(c), b.ops)
			return
		}
		step("ap_transport_scope", "pass", "", b.ops)
		candidate := collectorTarget(mesh, c.Address().String(), stable)
		if candidate.ID != row.APID || candidate.Model != row.APModel {
			snap.SelectedState = "ap_identity_changed"
			step("ap_address_identity", "blocked", snap.SelectedState, b.ops)
			return
		}
		step("ap_address_identity", "pass", "", b.ops)
		if !b.take(ctx) {
			return
		}
		d, _, err = c.Describe(ctx)
		if err != nil {
			failure("ap_describe", err)
			snap.SelectedState = "ap_read_failed"
			return
		}
		step("ap_describe", "pass", "", b.ops)
		if d.UDN == "" || discovery.Product(d.Model) != candidate.Model {
			snap.SelectedState = "ap_identity_changed"
			step("ap_description_identity", "blocked", snap.SelectedState, b.ops)
			return
		}
		step("ap_description_identity", "pass", "", b.ops)
	}
	if !collectorTrust(c) {
		b.state = "blocked"
		step("ap_verified_trust", "blocked", clientTrustReason(c), b.ops)
		return
	}
	step("ap_verified_trust", "pass", "", b.ops)
	reader, ok := c.(associatedReader)
	if !ok {
		step("association_reader", "blocked", "association_reader_unavailable", b.ops)
		return
	}
	counts := map[string]int{}
	for _, service := range d.AllServices() {
		counts[service.ControlURL]++
	}
	var matches []tr064.Service
	for _, service := range d.AllServices() {
		if counts[service.ControlURL] != 1 || !tr064.ReadAllowed(service.Type, "GetInfo") ||
			(service.Type != "urn:dslforum-org:service:WLANConfiguration:1" && service.Type != "urn:dslforum-org:service:WLANConfiguration:2" && service.Type != "urn:dslforum-org:service:WLANConfiguration:3") {
			continue
		}
		if !b.take(ctx) {
			return
		}
		actions, _, err := c.DescribeService(ctx, service)
		if err != nil {
			failure("wlan_service_describe", err)
			// A failed service inspection cannot exclude ambiguous matches.
			snap.SelectedState = "service_inspection_incomplete"
			return
		}
		step("wlan_service_describe", "pass", "", b.ops)
		service.Actions = actions
		info, valid := 0, true
		for _, a := range actions {
			if a.Name == "GetInfo" {
				info++
				for _, arg := range a.Arguments {
					if arg.Direction != "out" {
						valid = false
					}
				}
			}
		}
		if info != 1 || !valid || !tr064.SpecificAssociatedAllowed(service) {
			step("wlan_action_contract", "skipped", "action_contract_unqualified", b.ops)
			continue
		}
		if !b.take(ctx) {
			return
		}
		v, _, err := c.Read(ctx, service, "GetInfo")
		if err != nil {
			failure("wlan_get_info", err)
			snap.SelectedState = "service_inspection_incomplete"
			return
		}
		if mac, err := net.ParseMAC(v["NewBSSID"]); err == nil && len(mac) == 6 && strings.ToLower(mac.String()) == row.Query.BSSID && v["NewChannel"] == row.Query.Channel {
			matches = append(matches, service)
			step("wlan_get_info", "pass", "bssid_channel_match", b.ops)
		} else {
			step("wlan_get_info", "skipped", "bssid_or_channel_mismatch", b.ops)
		}
	}
	if len(matches) != 1 {
		if len(matches) > 1 {
			snap.SelectedState = "ambiguous_service_match"
		}
		step("wlan_service_match", "blocked", snap.SelectedState, b.ops)
		return
	}
	step("wlan_service_match", "pass", "", b.ops)
	if !b.take(ctx) {
		return
	}
	values, err := reader.ReadSpecificAssociated(ctx, matches[0], row.Query.MAC)
	if err != nil {
		failure("association_read", err)
		snap.SelectedState = "association_read_failed"
		return
	}
	if row.ObserveAssociation(values, time.Now().UTC()) {
		snap.SelectedState = "verified_read"
		step("association_read", "pass", "verified_read", b.ops)
	} else {
		snap.SelectedState = "association_not_authenticated"
		step("association_read", "blocked", snap.SelectedState, b.ops)
	}
}

// This diagnostic does not change collectorTrust or the transport policy.
func clientTrustReason(c Transport) string {
	addr := c.Address()
	if !addr.IsValid() || !addr.Is4() || !addr.IsPrivate() || addr.IsLoopback() {
		return "transport_address_unqualified"
	}
	return "transport_trust_mode_unqualified"
}
