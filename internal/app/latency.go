package app

import (
	"context"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/probe"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/report"
)

// Only resolve the approved endpoint using the existing private-target factory;
// no HTTPS requests, credential use, SOAP or topology discovery.
func (e *Engine) runLatency(parent context.Context, t Target, r Result, progress func(Progress)) (out Result) {
	ctx, cancel := context.WithTimeout(parent, 35*time.Second)
	defer cancel()
	out = r
	id := discovery.Pseudonym(e.Key, "unverified_target", t.Endpoint)
	d := model.Device{ID: id, Model: "unknown", Firmware: "unknown", Role: "manual", Reachability: model.NotTested, Uplink: "unknown", ParentEvidence: "unknown"}
	attempt := model.TargetAttempt{Index: 1, DeviceID: id, IdentityEvidence: "unverified", TR064Status: model.NotTested, ProbeStatus: model.NotTested}
	out.Report.TargetScope.Attempted = 1
	defer func() {
		if ctx.Err() != nil {
			out.Report.CompletionStatus = "cancelled"
		}
		out.Report.Devices = []model.Device{d}
		out.Report.TargetAttempts = []model.TargetAttempt{attempt}
		out.Report.EndedAt = time.Now().UTC()
		out.Report = report.Sanitize(out.Report)
		progress(Progress{1, 1, "latency_complete"})
	}()
	progress(Progress{0, 1, "latency_test"})
	c, err := e.Factory(ctx, t)
	if err != nil {
		attempt.ErrorClass = errClass(err)
		return
	}
	defer c.Close()
	addr := c.Address()
	if m := e.measure(ctx, id, addr, true); m != nil {
		out.Report.Measurements = append(out.Report.Measurements, *m)
		attempt.ProbeStatus = m.Status
		if m.Attempted == probe.MaxCount && m.Status == model.VerifiedRead && m.Errors == 0 {
			out.Report.CompletionStatus = "complete"
		}
	}
	return
}
