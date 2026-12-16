package app

import (
	"context"
	"sort"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

// Q5 is a second, diagnostic-only phase, within the original primary
// collector's deadline and operation limit. One list per bound device.
const wlanListMaxProbes = 5
const wlanListProbeBudget = 700 * time.Millisecond
const wlanListReserve = 150 * time.Millisecond

type wlanListReader interface {
	ReadWLANDeviceList(context.Context, tr064.Service) ([]byte, int, error)
}

type wlanListTarget struct {
	reader  wlanListReader
	service tr064.Service
	row     int
	id      string
	missing bool
}

type WLANListProbe struct {
	DeviceID        string                       `json:"device_id"`
	ServiceVersion  int                          `json:"service_version"`
	ControlInstance int                          `json:"control_instance"`
	State           string                       `json:"state"`
	Operations      int                          `json:"operations"`
	FailureClass    string                       `json:"failure_class"`
	RowCount        int                          `json:"row_count"`
	Sides           []discovery.PeerWLANListSide `json:"sides"`
}

func (b *collectorBudget) queueWLANList(ext *discovery.ExtendedReport, c Transport, id string, stable map[string]bool, s tr064.Service, row int) {
	reader, ok := c.(wlanListReader)
	if !ok || b.audit == nil || row < 0 || row >= len(b.audit.Services) ||
		len(b.lists) >= wlanListMaxProbes || !collectorTrust(c) || !tr064.WLANDeviceListAllowed(s) ||
		!ext.HasWLANListCandidate(id, stable) {
		return
	}
	for _, existing := range b.lists {
		if existing.id == id {
			return
		}
	}
	b.lists = append(b.lists, wlanListTarget{reader: reader, service: s, row: row, id: id, missing: ext.WLANListMissingPrimary(id, stable)})
}

func (b *collectorBudget) probeWLANLists(ctx context.Context, ext *discovery.ExtendedReport, stable map[string]bool) {
	if b.audit == nil || len(b.lists) == 0 {
		return
	}
	sort.Slice(b.lists, func(i, j int) bool {
		a, z := b.lists[i], b.lists[j]
		if a.missing != z.missing {
			return a.missing
		}
		return a.id < z.id
	})
	// Rotate equally prioritized missing-side targets across ordinary minute
	// cycles without persisting raw addresses or a scheduling cursor.
	n := 0
	for _, t := range b.lists {
		if t.missing {
			n++
		}
	}
	if n > 1 {
		offset := int(ext.ObservedAt.Unix()/60) % n
		if offset < 0 {
			offset += n
		}
		missing := append([]wlanListTarget{}, b.lists[:n]...)
		copy(b.lists[:n], append(missing[offset:], missing[:offset]...))
	}
	stopped := false
	for _, t := range b.lists {
		s := b.audit.Services[t.row]
		p := WLANListProbe{DeviceID: t.id, ServiceVersion: s.ServiceVersion, ControlInstance: s.ControlInstance, State: "skipped_primary", Sides: []discovery.PeerWLANListSide{}}
		if !stopped && b.state == "complete" {
			p.State = "skipped_budget"
			deadline, ok := ctx.Deadline()
			if ok && ctx.Err() == nil && b.ops <= collectorMaxOps-2 && time.Until(deadline) >= wlanListProbeBudget+wlanListReserve {
				probeCtx, cancel := context.WithTimeout(ctx, wlanListProbeBudget)
				raw, ops, err := t.reader.ReadWLANDeviceList(probeCtx, t.service)
				expired := probeCtx.Err() != nil
				cancel()
				if ops < 0 || ops > 2 {
					ops, err = 2, tr064.ErrDenied
				}
				p.Operations = ops
				b.ops += ops
				switch {
				case collectorTerminal(err):
					p.State, b.state, stopped = "terminal_error", "blocked", true
					p.FailureClass = tr064.Code(err)
				case expired:
					p.State, stopped = "deadline", true
					p.FailureClass = "budget_exceeded"
				case err != nil:
					p.State, p.FailureClass = "read_error", tr064.Code(err)
				case ops != 2:
					p.State, b.state, stopped = "terminal_error", "blocked", true
					p.FailureClass = "action_not_allowlisted"
				default:
					p.State = "invalid_list"
					rows, sides, err := ext.ObserveWLANList(t.id, stable, raw)
					if err == nil {
						p.State, p.RowCount, p.Sides = "complete", rows, sides
					}
				}
			}
		}
		b.audit.WLANListProbes = append(b.audit.WLANListProbes, p)
	}
}

// Bind the transient list evidence to the exact final collector projection.
// If a normalized link/side was omitted or conflicted, discard this list's
// candidates rather than silently exporting a partial or different scope.
func bindWLANListAudit(a *PeerReadAudit, c *telemetry.CollectorCycle, diagnostics map[string]string) {
	if a == nil || c == nil {
		return
	}
	for i := range a.WLANListProbes {
		p := &a.WLANListProbes[i]
		if p.State != "complete" {
			continue
		}
		valid := true
		for j := range p.Sides {
			s := &p.Sides[j]
			count := 0
			for _, row := range c.Rows {
				if row.Scope != "peer" || row.Metric != "peer_channel_width" || row.DeviceID != p.DeviceID ||
					row.PeerID != s.PeerID || row.ScopeID != s.LinkID || row.Band != s.Band {
					continue
				}
				count++
				if s.MLDAlias != (row.State == "not_tested" && row.Reason == "peer_mac_ambiguous" && diagnostics[row.ID] == "remote_mld_alias_candidate") {
					valid = false
				}
				s.PrimaryCompare = "not_available"
				if s.State == "channel_candidate" && row.State == "verified_read" {
					s.PrimaryCompare = "different"
					if row.Value == s.CandidateWidth {
						s.PrimaryCompare = "match"
					}
				}
			}
			if count != 1 {
				valid = false
			}
		}
		if !valid {
			p.State, p.RowCount, p.Sides = "scope_unavailable", 0, []discovery.PeerWLANListSide{}
		}
	}
}
