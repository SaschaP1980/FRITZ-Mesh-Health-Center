package report

import (
	"math"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/model"
)

func cleanThroughput(t *model.ThroughputResult) *model.ThroughputResult {
	x := &model.ThroughputResult{
		Outcome:          allowed(t.Outcome, "complete", "endpoint_disabled", "endpoint_not_advertised", "endpoint_unsafe", "authentication_unverified", "preflight_failed", "counter_unavailable", "transfer_incomplete", "time_limited", "cancelled"),
		Port:             4711,
		MaxBytes:         16 << 20,
		MaxSeconds:       5,
		ReceiverEvidence: allowed(t.ReceiverEvidence, "not_tested", "aggregate_counter_increased", "counter_unchanged_or_reset", "counter_unavailable"),
	}
	if t.BytesWritten <= x.MaxBytes {
		x.BytesWritten = t.BytesWritten
	}
	if t.WriteSeconds > 0 && t.WriteSeconds <= 5.1 && !math.IsNaN(t.WriteSeconds) && !math.IsInf(t.WriteSeconds, 0) {
		x.WriteSeconds = t.WriteSeconds
		if (x.Outcome == "complete" && x.BytesWritten == x.MaxBytes) || (x.Outcome == "time_limited" && x.BytesWritten > 24) {
			n := float64(x.BytesWritten) * 8 / x.WriteSeconds / 1000
			x.SenderKbitS = finite(&n)
		}
	}
	if x.ReceiverEvidence == "aggregate_counter_increased" && (x.Outcome == "complete" || x.Outcome == "time_limited") && t.ReceiverDeltaBytes != nil && *t.ReceiverDeltaBytes > 0 && *t.ReceiverDeltaBytes <= math.MaxUint32 && t.ReceiverWindowSeconds > 0 && t.ReceiverWindowSeconds <= 60 && !math.IsInf(t.ReceiverWindowSeconds, 0) {
		delta := *t.ReceiverDeltaBytes
		x.ReceiverDeltaBytes = &delta
		x.ReceiverWindowSeconds = t.ReceiverWindowSeconds
		n := float64(delta) * 8 / t.ReceiverWindowSeconds / 1000
		x.ReceiverAggregateKbitS = finite(&n)
	} else if x.ReceiverEvidence == "aggregate_counter_increased" {
		x.ReceiverEvidence = "counter_unavailable"
	}
	return x
}
