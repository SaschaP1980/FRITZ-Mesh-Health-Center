package webui

import (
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

type peerCycleAudit struct {
	Started     int   `json:"started"`
	Succeeded   int   `json:"succeeded"`
	Failed      int   `json:"failed"`
	Aborted     int   `json:"aborted"`
	Unknown     int   `json:"unknown"`
	ElapsedMS   int64 `json:"elapsed_ms"`
	BudgetMS    int64 `json:"configured_budget_ms"`
	EffectiveMS int64 `json:"effective_budget_ms"`
	PrimaryPeak int   `json:"primary_peak"`
	ListPeak    int   `json:"list_peak"`
}

func peerCycleStats(a *app.PeerReadAudit) *peerCycleAudit {
	if a == nil || a.ConfiguredBudgetMS == 0 {
		return nil
	}
	return &peerCycleAudit{Started: a.OperationsStarted, Succeeded: a.OperationsSucceeded, Failed: a.OperationsFailed, Aborted: a.OperationsAborted, Unknown: a.OperationsUnknown, ElapsedMS: a.ElapsedMS, BudgetMS: a.ConfiguredBudgetMS, EffectiveMS: a.EffectiveBudgetMS, PrimaryPeak: a.PrimaryPeakInFlight, ListPeak: a.ListPeakInFlight}
}

type monitorCycle struct {
	RunID      string    `json:"run_id"`
	StartedAt  time.Time `json:"started_at"`
	DurationMS int64     `json:"duration_ms"`
	CollectMS  int64     `json:"collect_ms"`
	HistoryMS  int64     `json:"history_ms"`
	WatchMS    int64     `json:"watch_ms"`
	HealthMS   int64     `json:"health_ms"`
	Status     string    `json:"status"`
	ErrorClass string    `json:"error_class"`
	PeerState  string    `json:"peer_state"`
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
