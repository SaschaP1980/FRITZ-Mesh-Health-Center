package app

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/tr064"
)

type collectorOptionsKey struct{}
type CollectorOptions struct {
	ParallelLists bool
	PeerWorkers   int
	PeerBudgetSec int
	PeerMaxOps    int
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

// Zero-valued options preserve the existing serial/parallel API contract.
func (o CollectorOptions) workers() int {
	if o.PeerWorkers >= 1 && o.PeerWorkers <= 5 {
		return o.PeerWorkers
	}
	if o.ParallelLists {
		return 2
	}
	return 1
}

func (o CollectorOptions) budget() time.Duration {
	if o.PeerBudgetSec >= 8 && o.PeerBudgetSec <= 15 {
		return time.Duration(o.PeerBudgetSec) * time.Second
	}
	return collectorExtraBudget
}

func (o CollectorOptions) operationLimit() int {
	if o.PeerMaxOps >= 32 && o.PeerMaxOps <= 96 && o.PeerMaxOps%8 == 0 {
		return o.PeerMaxOps
	}
	return collectorMaxOps
}

type listReadResult struct {
	raw      []byte
	ops      int
	err      error
	expired  bool
	elapsed  int64
	deadline time.Time
	queueMS  int64
	timing   *tr064.WLANListTiming
}

func readParallelList(ctx context.Context, t wlanListTarget, budget time.Duration, abort context.CancelFunc) listReadResult {
	started := time.Now()
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	var r listReadResult
	r.deadline, _ = ctx.Deadline()
	if err := ctx.Err(); err != nil {
		r.err = err
		r.expired = true
		return r
	}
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

// The coordinator owns all admission and accounting. Workers read and parse
// immutable diagnostic input; each deadline covers its own transport AND parse.
// No worker may dispatch after the common context has been cancelled.
func (b *collectorBudget) probeWLANListsBounded(ctx context.Context, ext *discovery.ExtendedReport, stable map[string]bool, schedule *WLANListSchedule, workers int) {
	phaseStart := time.Now()
	b.audit.ListWorkers = workers
	defer func() { b.audit.ListWallMS = time.Since(phaseStart).Milliseconds() }()
	pool, cancel := context.WithCancel(ctx)
	defer cancel()
	type completion struct {
		index int
		r     listReadResult
		p     WLANListProbe
	}
	done := make(chan completion, workers)
	var active, peak atomic.Int32
	defer func() { b.audit.ListPeakInFlight = int(peak.Load()) }()
	seen := map[string]bool{}
	probes := make([]WLANListProbe, len(b.lists))
	inFlight, reserved := 0, 0
	next := 0
	terminal := false
	deadlineStop := false
	for next < len(b.lists) || inFlight > 0 {
		for next < len(b.lists) && inFlight < workers {
			t := b.lists[next]
			service := b.audit.Services[t.row]
			budget := wlanListProbeBudget
			hops, wlan := -1, -1
			if t.hops.known {
				hops, wlan = t.hops.total, t.hops.wlan
				if wlan >= 2 {
					budget = wlanListMultiHopBudget
				}
			}
			p := WLANListProbe{DeviceID: t.id, ServiceVersion: service.ServiceVersion, ControlInstance: service.ControlInstance, State: "skipped_primary", Sides: []discovery.PeerWLANListSide{}, Q6: &WLANListQ6Audit{MeshHopCount: hops, WLANHopCount: wlan, ProbeBudgetMS: budget.Milliseconds(), ParseElapsedMS: -1, TimeoutStage: "none", Qualification: []WLANListQualification{}}}
			deadline, ok := ctx.Deadline()
			if ok {
				p.Q6.RemainingBudgetMS = max(0, time.Until(deadline).Milliseconds())
			}
			dispatch := false
			switch {
			case seen[t.id]:
				p.State = "skipped_duplicate_device"
			case terminal || (pool.Err() != nil && ctx.Err() == nil):
				p.State = "skipped_after_terminal"
			case b.state != "complete":
			case ctx.Err() != nil:
				p.State, p.FailureClass = "skipped_after_deadline", "collector_budget_exceeded"
			case deadlineStop:
				p.State, p.FailureClass = "skipped_after_deadline", "individual_probe_deadline"
			case b.ops+reserved > b.operationLimit()-2:
				// Wait for outstanding reservations to settle if they may free capacity.
				if inFlight > 0 {
					break
				}
				p.State, p.FailureClass = "skipped_budget", "operation_limit"
			case !ok || time.Until(deadline) < budget+wlanListReserve:
				p.State, p.FailureClass = "skipped_budget", "remaining_time_insufficient"
			default:
				dispatch = true
			}
			if !dispatch && p.State == "skipped_primary" && b.state == "complete" && b.ops+reserved > b.operationLimit()-2 && inFlight > 0 {
				break
			}
			index := next
			next++
			seen[t.id] = true
			if !dispatch {
				probes[index] = p
				continue
			}
			p.Q6.ReservedOps = 2
			reserved += 2
			b.audit.ListReservedOps += 2
			inFlight++
			if schedule != nil {
				schedule.attempt(t.id)
			}
			go func(index int, t wlanListTarget, p WLANListProbe, budget time.Duration) {
				n := active.Add(1)
				for prev := peak.Load(); n > prev && !peak.CompareAndSwap(prev, n); prev = peak.Load() {
				}
				queue := time.Since(phaseStart).Milliseconds()
				r := readParallelList(pool, t, budget, cancel)
				r.queueMS = queue
				if r.err == nil && !r.expired {
					started := time.Now()
					remaining := r.deadline.Sub(started).Milliseconds()
					p.Q6.ParseRemainingMS = &remaining
					rows, sides, err := ext.ObserveWLANList(t.id, stable, r.raw)
					p.Q6.ParseElapsedMS = time.Since(started).Milliseconds()
					p.Q6.TotalElapsedMS = r.elapsed + p.Q6.ParseElapsedMS
					p.State = "invalid_list"
					if time.Now().After(r.deadline) {
						p.State, p.FailureClass, p.Q6.TimeoutStage = "deadline", "individual_probe_deadline", "parse"
					} else if err == nil {
						p.State, p.RowCount, p.Sides = "complete", rows, sides
					}
				}
				r.raw = nil
				active.Add(-1)
				done <- completion{index: index, r: r, p: p}
			}(index, t, p, budget)
		}
		if inFlight == 0 {
			continue
		}
		c := <-done
		inFlight--
		reserved -= 2
		r, p := c.r, c.p
		b.ops += r.ops
		p.Operations = r.ops
		for op := 0; op < r.ops; op++ {
			if r.err == nil || op == 0 && r.ops == 2 && r.timing != nil && r.timing.DownloadMS >= 0 {
				b.countOperation(nil)
			} else if op == 0 && r.ops == 2 {
				b.audit.OperationsStarted++
				b.audit.OperationsUnknown++
			} else {
				b.countOperation(r.err)
			}
		}
		p.Q6.Transport = r.timing
		p.Q6.TotalElapsedMS = r.elapsed + max(0, p.Q6.ParseElapsedMS)
		p.Q6.QueueMS = r.queueMS
		b.audit.ListRequestMS += r.elapsed
		b.audit.ListActualOps += r.ops
		switch {
		case collectorTerminal(r.err):
			p.State, p.FailureClass = "terminal_error", tr064.Code(r.err)
			b.recordAt(r.err, "wlan_list", p.DeviceID, 0)
			terminal = true
		case terminal || (pool.Err() != nil && ctx.Err() == nil):
			p.State, p.FailureClass = "skipped_after_terminal", "batch_cancelled"
		case ctx.Err() != nil:
			p.State, p.FailureClass = "deadline", "collector_budget_exceeded"
		case r.expired:
			p.State, p.FailureClass = "deadline", "individual_probe_deadline"
			p.Q6.TimeoutStage = "unknown"
			if r.timing != nil {
				p.Q6.TimeoutStage = r.timing.Stage
			}
		case r.err != nil:
			p.State, p.FailureClass = "read_error", tr064.Code(r.err)
		}
		if p.State == "deadline" {
			deadlineStop = true
		}
		if p.State != "complete" {
			p.RowCount, p.Sides = 0, []discovery.PeerWLANListSide{}
		}
		probes[c.index] = p
	}
	// A terminal error invalidates all list evidence from this phase. Keep
	// accounting and exact failure diagnostics; never promote cancelled data.
	for i := range probes {
		p := &probes[i]
		if terminal && p.State == "complete" {
			p.State, p.FailureClass = "skipped_after_terminal", "batch_cancelled"
			p.RowCount, p.Sides = 0, []discovery.PeerWLANListSide{}
		}
		if schedule != nil && p.State == "complete" {
			schedule.success(p.DeviceID)
		}
	}
	b.audit.WLANListProbes = append(b.audit.WLANListProbes, probes...)
}
