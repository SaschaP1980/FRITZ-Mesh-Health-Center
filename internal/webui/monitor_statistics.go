package webui

import (
	"sort"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/app"
)

// Completed-cycle diagnostics are immutable and bounded to one last peer
// sample and the slowest cycle in the current monitoring session.
type monitorPeer struct {
	RunID string          `json:"run_id"`
	State string          `json:"state"`
	Audit *peerCycleAudit `json:"audit,omitempty"`
}

type listCycleCoverage struct {
	Eligible  int            `json:"eligible"`
	Started   int            `json:"started"`
	Completed int            `json:"completed"`
	Reasons   map[string]int `json:"not_completed_by_reason"`
}

type peerCycleAudit struct {
	Limit       int                `json:"operation_limit"`
	Lists       *listCycleCoverage `json:"lists,omitempty"`
	Started     int                `json:"started"`
	Succeeded   int                `json:"succeeded"`
	Failed      int                `json:"failed"`
	Aborted     int                `json:"aborted"`
	Unknown     int                `json:"unknown"`
	ElapsedMS   int64              `json:"elapsed_ms"`
	BudgetMS    int64              `json:"configured_budget_ms"`
	EffectiveMS int64              `json:"effective_budget_ms"`
	PrimaryPeak int                `json:"primary_peak"`
	ListPeak    int                `json:"list_peak"`
}

func peerCycleStats(a *app.PeerReadAudit) *peerCycleAudit {
	if a == nil || a.ConfiguredBudgetMS == 0 {
		return nil
	}
	coverage := &listCycleCoverage{Reasons: map[string]int{}}
	for _, probe := range a.WLANListProbes {
		if probe.State == "skipped_duplicate_device" {
			continue
		}
		coverage.Eligible++
		if probe.Q6 != nil && probe.Q6.ReservedOps > 0 {
			coverage.Started++
		}
		if probe.State == "complete" {
			coverage.Completed++
		} else {
			reason := probe.FailureClass
			if reason == "" {
				reason = probe.State
			}
			coverage.Reasons[reason]++
		}
	}
	return &peerCycleAudit{Limit: a.OperationLimit, Lists: coverage, Started: a.OperationsStarted, Succeeded: a.OperationsSucceeded, Failed: a.OperationsFailed, Aborted: a.OperationsAborted, Unknown: a.OperationsUnknown, ElapsedMS: a.ElapsedMS, BudgetMS: a.ConfiguredBudgetMS, EffectiveMS: a.EffectiveBudgetMS, PrimaryPeak: a.PrimaryPeakInFlight, ListPeak: a.ListPeakInFlight}
}

type monitorCycle struct {
	CollectorProfile *app.CollectorProfile `json:"collector_profile,omitempty"`
	RunID            string                `json:"run_id"`
	StartedAt        time.Time             `json:"started_at"`
	DurationMS       int64                 `json:"duration_ms"`
	CollectMS        int64                 `json:"collect_ms"`
	HistoryMS        int64                 `json:"history_ms"`
	WatchMS          int64                 `json:"watch_ms"`
	HistoryWaitMS    int64                 `json:"history_wait_ms"`
	OtherMS          int64                 `json:"other_ms"`
	HealthMS         int64                 `json:"health_ms"`
	Status           string                `json:"status"`
	ErrorClass       string                `json:"error_class"`
	PeerState        string                `json:"peer_state"`
}

type monitorResources struct {
	At                  time.Time `json:"at"`
	ProcessCPUTimeMS    *int64    `json:"process_cpu_time_ms,omitempty"`
	ProcessRSSKiB       *uint64   `json:"process_rss_kib,omitempty"`
	ProcessPeakRSSKiB   *uint64   `json:"process_peak_rss_kib,omitempty"`
	SystemMemTotalKiB   *uint64   `json:"system_mem_total_kib,omitempty"`
	SystemMemAvailKiB   *uint64   `json:"system_mem_available_kib,omitempty"`
	SystemCPUTotalTicks *uint64   `json:"system_cpu_total_ticks,omitempty"`
	SystemCPUIdleTicks  *uint64   `json:"system_cpu_idle_ticks,omitempty"`
	ProcessCPUPercent   *float64  `json:"process_cpu_percent,omitempty"`
	SystemCPUPercent    *float64  `json:"system_cpu_percent,omitempty"`
}

// Percentages are measured between two completed-cycle samples. Process
// utilization is in units of one logical CPU; system utilization is aggregate.
func resourceInterval(previous, current *monitorResources) *monitorResources {
	if previous == nil || current == nil {
		return current
	}
	elapsed := current.At.Sub(previous.At).Seconds() * 1000
	if elapsed > 0 && current.ProcessCPUTimeMS != nil && previous.ProcessCPUTimeMS != nil && *current.ProcessCPUTimeMS >= *previous.ProcessCPUTimeMS {
		v := 100 * float64(*current.ProcessCPUTimeMS-*previous.ProcessCPUTimeMS) / elapsed
		current.ProcessCPUPercent = &v
	}
	if current.SystemCPUTotalTicks != nil && current.SystemCPUIdleTicks != nil && previous.SystemCPUTotalTicks != nil && previous.SystemCPUIdleTicks != nil &&
		*current.SystemCPUTotalTicks > *previous.SystemCPUTotalTicks && *current.SystemCPUIdleTicks >= *previous.SystemCPUIdleTicks {
		total := *current.SystemCPUTotalTicks - *previous.SystemCPUTotalTicks
		idle := *current.SystemCPUIdleTicks - *previous.SystemCPUIdleTicks
		if idle <= total {
			v := 100 * float64(total-idle) / float64(total)
			current.SystemCPUPercent = &v
		}
	}
	return current
}

// Phase summaries use only observed samples from the bounded session ring.
type phaseSummary struct {
	Count int     `json:"count"`
	Last  int64   `json:"last_ms"`
	Min   int64   `json:"min_ms"`
	Max   int64   `json:"max_ms"`
	Total int64   `json:"total_ms"`
	Mean  float64 `json:"mean_ms"`
	P95   int64   `json:"p95_ms"`
}

func collectorPhaseSummary(samples []*app.CollectorProfile) map[string]phaseSummary {
	values := map[string][]int64{}
	for _, p := range samples {
		if p == nil {
			continue
		}
		for name, ms := range p.PhasesMS {
			values[name] = append(values[name], ms)
		}
		values["other"] = append(values["other"], p.OtherMS)
	}
	out := make(map[string]phaseSummary, len(values))
	for name, v := range values {
		s := phaseSummary{Count: len(v), Last: v[len(v)-1]}
		for _, ms := range v {
			s.Total += ms
		}
		s.Mean = float64(s.Total) / float64(s.Count)
		sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
		s.Min, s.Max, s.P95 = v[0], v[len(v)-1], v[(95*len(v)+99)/100-1]
		out[name] = s
	}
	return out
}

func listCoverageSummary(samples []*listCycleCoverage) *listCycleCoverage {
	out := &listCycleCoverage{Reasons: map[string]int{}}
	count := 0
	for _, v := range samples {
		if v == nil {
			continue
		}
		count++
		out.Eligible += v.Eligible
		out.Started += v.Started
		out.Completed += v.Completed
		for reason, n := range v.Reasons {
			out.Reasons[reason] += n
		}
	}
	if count == 0 {
		return nil
	}
	return out
}

// Bounded session statistics; no storage or additional device requests.
func durationSummary(samples []int64, last int64) *phaseSummary {
	if len(samples) == 0 {
		return nil
	}
	v := append([]int64(nil), samples...)
	sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
	r := &phaseSummary{Count: len(v), Last: last, Min: v[0], Max: v[len(v)-1], P95: v[(95*len(v)+99)/100-1]}
	for _, n := range v {
		r.Total += n
	}
	r.Mean = float64(r.Total) / float64(r.Count)
	return r
}

type failedWLANProbe struct {
	RunID        string               `json:"run_id"`
	At           time.Time            `json:"at"`
	DeviceID     string               `json:"device_id"`
	State        string               `json:"state"`
	FailureClass string               `json:"failure_class,omitempty"`
	Timing       *app.WLANListQ6Audit `json:"timing,omitempty"`
}

func appendFailedWLANProbes(previous []failedWLANProbe, run string, at time.Time, a *app.PeerReadAudit) []failedWLANProbe {
	if a == nil {
		return previous
	}
	out := append([]failedWLANProbe(nil), previous...)
	for _, p := range a.WLANListProbes {
		if p.State == "complete" || p.State == "skipped_duplicate_device" {
			continue
		}
		out = append(out, failedWLANProbe{RunID: run, At: at, DeviceID: p.DeviceID, State: p.State, FailureClass: p.FailureClass, Timing: p.Q6})
	}
	if len(out) > 10 {
		out = append([]failedWLANProbe(nil), out[len(out)-10:]...)
	}
	return out
}
