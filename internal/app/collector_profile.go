package app

import "time"

// CollectorProfile is per-run wall time only. Unreached phases are absent.
// The measured phases are non-overlapping; the residual covers local
// orchestration, phase boundaries, and operations without a dedicated timer.
type CollectorProfile struct {
	ErrorClass string           `json:"error_class,omitempty"`
	TotalMS    int64            `json:"total_ms"`
	OtherMS    int64            `json:"other_ms"`
	MeshBytes  int              `json:"mesh_bytes"`
	PhasesMS   map[string]int64 `json:"phases_ms"`
}

func (p *CollectorProfile) record(name string, started time.Time) {
	p.PhasesMS[name] += time.Since(started).Milliseconds()
}

func (p *CollectorProfile) finish(started time.Time) {
	p.TotalMS = time.Since(started).Milliseconds()
	p.OtherMS = p.TotalMS
	for _, ms := range p.PhasesMS {
		p.OtherMS -= ms
	}
}
