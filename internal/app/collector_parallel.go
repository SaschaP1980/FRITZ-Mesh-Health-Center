package app

import (
	"context"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

type collectorOptionsKey struct{}
type CollectorOptions struct {
	ParallelLists bool
	Cache         *CollectorServiceCache
	Revision      string
}

// WithCollectorOptions is server-owned; serial behavior remains default.
func WithCollectorOptions(ctx context.Context, options CollectorOptions) context.Context {
	return context.WithValue(ctx, collectorOptionsKey{}, options)
}
func collectorOptions(ctx context.Context) CollectorOptions {
	v, _ := ctx.Value(collectorOptionsKey{}).(CollectorOptions)
	return v
}

type listReadResult struct {
	raw     []byte
	ops     int
	err     error
	expired bool
	elapsed int64
	timing  *tr064.WLANListTiming
}

func readParallelList(ctx context.Context, t wlanListTarget, budget time.Duration, abort context.CancelFunc) listReadResult {
	started := time.Now()
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	var r listReadResult
	if timed, ok := t.reader.(timedWLANListReader); ok {
		r.timing = &tr064.WLANListTiming{}
		r.raw, r.ops, r.err = timed.ReadWLANDeviceListTimed(ctx, t.service, r.timing)
	} else {
		r.raw, r.ops, r.err = t.reader.ReadWLANDeviceList(ctx, t.service)
	}
	r.expired = ctx.Err() != nil
	r.elapsed = time.Since(started).Milliseconds()
	if r.ops < 0 || r.ops > 2 || (r.err == nil && !r.expired && r.ops != 2) {
		r.ops = 2
		r.err = tr064.ErrDenied
	}
	if collectorTerminal(r.err) {
		abort()
	}
	return r
}

// Only the central owner reserves and merges results. At most two different
// devices per batch, no new dispatch after a terminal result, no shared maps
// in workers, all workers joined before a transport is closed.
func (b *collectorBudget) probeWLANListsParallel(ctx context.Context, ext *discovery.ExtendedReport, stable map[string]bool, schedule *WLANListSchedule) {
	stop := ""
	for i := 0; i < len(b.lists); {
		type job struct {
			t        wlanListTarget
			p        WLANListProbe
			budget   time.Duration
			dispatch bool
			result   chan listReadResult
		}
		jobs := []job{}
		reserved := 0
		for len(jobs) < 2 && i < len(b.lists) {
			t := b.lists[i]
			i++
			s := b.audit.Services[t.row]
			budget := wlanListProbeBudget
			hops, wlan := -1, -1
			if t.hops.known {
				hops, wlan = t.hops.total, t.hops.wlan
				if wlan >= 2 {
					budget = wlanListMultiHopBudget
				}
			}
			p := WLANListProbe{DeviceID: t.id, ServiceVersion: s.ServiceVersion, ControlInstance: s.ControlInstance, State: "skipped_primary", Sides: []discovery.PeerWLANListSide{}, Q6: &WLANListQ6Audit{MeshHopCount: hops, WLANHopCount: wlan, ProbeBudgetMS: budget.Milliseconds(), ParseElapsedMS: -1, TimeoutStage: "none", Qualification: []WLANListQualification{}}}
			deadline, ok := ctx.Deadline()
			if ok {
				p.Q6.RemainingBudgetMS = max(0, time.Until(deadline).Milliseconds())
			}
			dispatch := false
			if stop != "" {
				p.State = stop
			} else if b.state == "complete" {
				p.State = "skipped_budget"
				if ok && ctx.Err() == nil && b.ops+reserved <= collectorMaxOps-2 && time.Until(deadline) >= budget+wlanListReserve {
					dispatch = true
					reserved += 2
				}
			}
			jobs = append(jobs, job{t: t, p: p, budget: budget, dispatch: dispatch, result: make(chan listReadResult, 1)})
		}
		batch, cancel := context.WithCancel(ctx)
		for _, j := range jobs {
			if j.dispatch {
				if schedule != nil {
					schedule.attempt(j.t.id)
				}
				go func(j job) { j.result <- readParallelList(batch, j.t, j.budget, cancel) }(j)
			}
		}
		results := make([]listReadResult, len(jobs))
		terminal := false
		for k, j := range jobs {
			if j.dispatch {
				results[k] = <-j.result
				if collectorTerminal(results[k].err) {
					terminal = true
				}
			}
		}
		cancel()
		for k, j := range jobs {
			p := j.p
			if j.dispatch {
				r := results[k]
				p.Operations = r.ops
				b.ops += r.ops
				p.Q6.Transport = r.timing
				p.Q6.TotalElapsedMS = r.elapsed
				switch {
				case collectorTerminal(r.err):
					p.State, p.FailureClass = "terminal_error", tr064.Code(r.err)
					b.record(r.err)
					stop = "skipped_after_terminal"
				case terminal:
					p.State, p.FailureClass = "skipped_after_terminal", "batch_cancelled"
				case ctx.Err() != nil:
					p.State, p.FailureClass = "deadline", "collector_budget_exceeded"
					stop = "skipped_after_deadline"
				case r.expired:
					p.State, p.FailureClass = "deadline", "individual_probe_deadline"
					p.Q6.TimeoutStage = "unknown"
					if r.timing != nil {
						p.Q6.TimeoutStage = r.timing.Stage
					}
				case r.err != nil:
					p.State, p.FailureClass = "read_error", tr064.Code(r.err)
				default:
					p.State = "invalid_list"
					started := time.Now()
					rows, sides, err := ext.ObserveWLANList(j.t.id, stable, r.raw)
					p.Q6.ParseElapsedMS = time.Since(started).Milliseconds()
					if err == nil && ctx.Err() == nil {
						p.State, p.RowCount, p.Sides = "complete", rows, sides
						if schedule != nil {
							schedule.success(j.t.id)
						}
					}
				}
			}
			b.audit.WLANListProbes = append(b.audit.WLANListProbes, p)
		}
	}
}
