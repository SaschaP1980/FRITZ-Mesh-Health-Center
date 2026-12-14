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
	row := snap.Selected(selection)
	if row == nil {
		snap.SelectedState = "selection_changed_or_unqualified"
		return
	}
	target, route := resolveClientAP(snap, row, mesh, plan)
	snap.SelectedRoute = route
	if !clientRouteEligible(route) {
		snap.SelectedState = route
		return
	}
	deadline := time.Now().Add(collectorExtraBudget)
	if d, ok := parent.Deadline(); ok && d.Add(-time.Second).Before(deadline) {
		deadline = d.Add(-time.Second)
	}
	ctx, cancel := context.WithDeadline(parent, deadline)
	defer cancel()
	b := &collectorBudget{state: "complete"}
	defer func() {
		snap.Operations = b.ops
		if (ctx.Err() != nil || b.state == "budget_exhausted") && b.state != "blocked" {
			snap.SelectedState = "budget_exhausted"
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
			return
		}
		if !b.take(ctx) {
			return
		}
		var err error
		c, err = e.connect(ctx, *target)
		if err != nil {
			b.record(err)
			snap.SelectedState = "ap_read_failed"
			return
		}
		defer c.Close()
		stable := map[string]bool{}
		for _, v := range mesh.Identities {
			stable[v.ID] = true
		}
		if !collectorTrust(c) {
			b.state = "blocked"
			return
		}
		candidate := collectorTarget(mesh, c.Address().String(), stable)
		if candidate.ID != row.APID || candidate.Model != row.APModel {
			snap.SelectedState = "ap_identity_changed"
			return
		}
		if !b.take(ctx) {
			return
		}
		d, _, err = c.Describe(ctx)
		if err != nil {
			b.record(err)
			snap.SelectedState = "ap_read_failed"
			return
		}
		if d.UDN == "" || discovery.Product(d.Model) != candidate.Model {
			snap.SelectedState = "ap_identity_changed"
			return
		}
	}
	if !collectorTrust(c) {
		b.state = "blocked"
		return
	}
	reader, ok := c.(associatedReader)
	if !ok {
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
			b.record(err)
			// A failed service inspection cannot exclude ambiguous matches.
			snap.SelectedState = "service_inspection_incomplete"
			return
		}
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
			continue
		}
		if !b.take(ctx) {
			return
		}
		v, _, err := c.Read(ctx, service, "GetInfo")
		if err != nil {
			b.record(err)
			snap.SelectedState = "service_inspection_incomplete"
			return
		}
		if mac, err := net.ParseMAC(v["NewBSSID"]); err == nil && len(mac) == 6 && strings.ToLower(mac.String()) == row.Query.BSSID && v["NewChannel"] == row.Query.Channel {
			matches = append(matches, service)
		}
	}
	if len(matches) != 1 {
		if len(matches) > 1 {
			snap.SelectedState = "ambiguous_service_match"
		}
		return
	}
	if !b.take(ctx) {
		return
	}
	values, err := reader.ReadSpecificAssociated(ctx, matches[0], row.Query.MAC)
	if err != nil {
		b.record(err)
		snap.SelectedState = "association_read_failed"
		return
	}
	if row.ObserveAssociation(values, time.Now().UTC()) {
		snap.SelectedState = "verified_read"
	} else {
		snap.SelectedState = "association_not_authenticated"
	}
}
