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
const wlanListMultiHopBudget = 1500 * time.Millisecond

type wlanListReader interface {
	ReadWLANDeviceList(context.Context, tr064.Service) ([]byte, int, error)
}

type timedWLANListReader interface {
	ReadWLANDeviceListTimed(context.Context, tr064.Service, *tr064.WLANListTiming) ([]byte, int, error)
}

type wlanListTarget struct {
	reader  wlanListReader
	service tr064.Service
	row     int
	id      string
	missing bool
	hops    meshHopEvidence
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
	Q6              *WLANListQ6Audit             `json:"q6,omitempty"`
}

type WLANListQ6Audit struct {
	MeshHopCount      int                     `json:"mesh_hop_count"`
	WLANHopCount      int                     `json:"wlan_hop_count"`
	ProbeBudgetMS     int64                   `json:"probe_budget_ms"`
	RemainingBudgetMS int64                   `json:"remaining_budget_ms"`
	TotalElapsedMS    int64                   `json:"total_elapsed_ms"`
	ParseElapsedMS    int64                   `json:"parse_elapsed_ms"`
	TimeoutStage      string                  `json:"timeout_stage"`
	Transport         *tr064.WLANListTiming   `json:"transport,omitempty"`
	Qualification     []WLANListQualification `json:"qualification"`
}

type WLANListQualification struct {
	LinkID string `json:"link_id"`
	State  string `json:"state"`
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
	b.lists = append(b.lists, wlanListTarget{reader: reader, service: s, row: row, id: id, missing: ext.WLANListMissingPrimary(id, stable), hops: b.hops[id]})
}

func (b *collectorBudget) probeWLANLists(ctx context.Context, ext *discovery.ExtendedReport, stable map[string]bool) {
	if b.audit == nil || len(b.lists) == 0 {
		return
	}
	schedule := wlanListScheduleFrom(ctx)
	if schedule != nil {
		schedule.order(b.masterID, b.lists)
	} else {
		sort.Slice(b.lists, func(i, j int) bool {
			a, z := b.lists[i], b.lists[j]
			if a.missing != z.missing {
				return a.missing
			}
			return a.id < z.id
		})
		n := len(b.lists)
		offset := int(ext.ObservedAt.Unix()/60) % n
		if offset < 0 {
			offset += n
		}
		ordered := append([]wlanListTarget{}, b.lists...)
		copy(b.lists, append(ordered[offset:], ordered[:offset]...))
	}

	if collectorOptions(ctx).ParallelLists {
		b.probeWLANListsParallel(ctx, ext, stable, schedule)
		return
	}
	stopReason := ""
	for _, t := range b.lists {
		s := b.audit.Services[t.row]
		p := WLANListProbe{DeviceID: t.id, ServiceVersion: s.ServiceVersion, ControlInstance: s.ControlInstance, State: "skipped_primary", Sides: []discovery.PeerWLANListSide{}}
		budget := wlanListProbeBudget
		hops, wlanHops := -1, -1
		if t.hops.known {
			hops, wlanHops = t.hops.total, t.hops.wlan
			if wlanHops >= 2 {
				budget = wlanListMultiHopBudget
			}
		}
		p.Q6 = &WLANListQ6Audit{MeshHopCount: hops, WLANHopCount: wlanHops, ProbeBudgetMS: budget.Milliseconds(), ParseElapsedMS: -1, TimeoutStage: "none", Qualification: []WLANListQualification{}}
		if deadline, ok := ctx.Deadline(); ok {
			p.Q6.RemainingBudgetMS = max(0, time.Until(deadline).Milliseconds())
		}
		if stopReason != "" {
			p.State = stopReason
		} else if b.state == "complete" {
			p.State = "skipped_budget"
			deadline, ok := ctx.Deadline()
			if ok && ctx.Err() == nil && b.ops <= collectorMaxOps-2 && time.Until(deadline) >= budget+wlanListReserve {
				probeCtx, cancel := context.WithTimeout(ctx, budget)
				start := time.Now()
				var raw []byte
				var ops int
				var err error
				if timed, ok := t.reader.(timedWLANListReader); ok {
					p.Q6.Transport = &tr064.WLANListTiming{}
					raw, ops, err = timed.ReadWLANDeviceListTimed(probeCtx, t.service, p.Q6.Transport)
				} else {
					raw, ops, err = t.reader.ReadWLANDeviceList(probeCtx, t.service)
				}
				expired := probeCtx.Err() != nil
				if schedule != nil {
					schedule.attempt(t.id)
				}
				if ops < 0 || ops > 2 {
					ops, err = 2, tr064.ErrDenied
				}
				p.Operations = ops
				b.ops += ops
				switch {
				case collectorTerminal(err):
					p.State, b.state, stopReason = "terminal_error", "blocked", "skipped_after_terminal"
					p.FailureClass = tr064.Code(err)
					b.audit.BlockedReason = p.FailureClass
				case expired:
					p.State, stopReason = "deadline", "skipped_after_deadline"
					p.FailureClass = "budget_exceeded"
					p.Q6.TimeoutStage = "unknown"
					if p.Q6.Transport != nil {
						p.Q6.TimeoutStage = p.Q6.Transport.Stage
					}
				case err != nil:
					p.State, p.FailureClass = "read_error", tr064.Code(err)
				case ops != 2:
					p.State, b.state, stopReason = "terminal_error", "blocked", "skipped_after_terminal"
					p.FailureClass = "action_not_allowlisted"
				default:
					p.State = "invalid_list"
					parseStart := time.Now()
					rows, sides, err := ext.ObserveWLANList(t.id, stable, raw)
					p.Q6.ParseElapsedMS = time.Since(parseStart).Milliseconds()
					if probeCtx.Err() != nil {
						p.State, stopReason = "deadline", "skipped_after_deadline"
						p.FailureClass, p.Q6.TimeoutStage = "budget_exceeded", "parse"
					} else if err == nil {
						p.State, p.RowCount, p.Sides = "complete", rows, sides
						if schedule != nil {
							schedule.success(t.id)
						}
					}
				}
				cancel()
				p.Q6.TotalElapsedMS = time.Since(start).Milliseconds()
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
		if p.Q6 != nil {
			p.Q6.Qualification = []WLANListQualification{}
		}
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
		} else if p.Q6 != nil {
			for _, side := range p.Sides {
				p.Q6.Qualification = append(p.Q6.Qualification, WLANListQualification{LinkID: side.LinkID, State: wlanListQualification(side)})
			}
		}
	}
}

// Source qualification is deliberately distinct from a candidate value.
// The documented list is device-wide AP association evidence, not a
// per-BSSID or independent MLD link identity source.
func wlanListQualification(s discovery.PeerWLANListSide) string {
	switch {
	case s.State != "channel_candidate":
		return "no_candidate"
	case s.PrimaryCompare == "different":
		return "primary_conflict"
	case s.MLDAlias:
		return "mld_link_identity_unproven"
	case s.PrimaryCompare == "match":
		return "same_side_reference_match"
	default:
		return "link_scope_unproven"
	}
}
