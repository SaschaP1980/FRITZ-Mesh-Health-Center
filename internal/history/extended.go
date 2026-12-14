package history

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/telemetry"
)

const ExtendedSchemaVersion = 2

var validDeviceID = regexp.MustCompile("^dev-[0-9a-f]{24}$")

// PathObservation is an existing central-host ICMP probe to a pseudonymized
// configured endpoint. It is not proof of the physical AP or forwarding path.
type PathObservation struct {
	TargetID    string    `json:"target_id"`
	SessionID   string    `json:"session_id"`
	At          time.Time `json:"at"`
	Status      string    `json:"status"`
	RunStatus   string    `json:"run_status"`
	Sent        int       `json:"sent"`
	Received    int       `json:"received"`
	Timeouts    int       `json:"timeouts"`
	Errors      int       `json:"errors"`
	MeanRTT     *float64  `json:"mean_rtt_ms,omitempty"`
	LossPercent *float64  `json:"loss_percent,omitempty"`
}

func observedAt(r Record) time.Time {
	if r.Batch.Snapshot.AcquiredAt != nil {
		return *r.Batch.Snapshot.AcquiredAt
	}
	return r.Batch.Snapshot.EndedAt
}

func recordDigest(r Record) string {
	if r.Version == SchemaVersion {
		return batchDigest(r.Batch)
	}
	r.StoredAt = time.Time{}
	raw, _ := json.Marshal(r)
	return hash(raw)
}

func validRecord(r Record, schema int) bool {
	if r.Version != schema || !validBatch(r.Batch) {
		return false
	}
	if schema == SchemaVersion {
		return r.Collector == nil && r.Path == nil
	}
	if schema != ExtendedSchemaVersion || !telemetry.ValidCollectorCycle(r.Batch.Snapshot, r.Collector) {
		return false
	}
	return r.Path == nil || ValidPathObservation(r.Batch.Snapshot, *r.Path)
}

func finiteBetween(v *float64, lo, hi float64) bool {
	return v != nil && !math.IsNaN(*v) && !math.IsInf(*v, 0) && *v >= lo && *v <= hi
}

func ValidPathObservation(s telemetry.Snapshot, p PathObservation) bool {
	if s.Status != "available" || !validDeviceID.MatchString(p.TargetID) || !validRunID.MatchString(p.SessionID) ||
		p.At.Before(s.EndedAt) || p.At.After(s.EndedAt.Add(time.Minute)) ||
		!slices.Contains([]string{"verified_read", "unknown", "not_tested", "unsupported", "inaccessible", "error", "unavailable"}, p.Status) ||
		!slices.Contains([]string{"complete", "partial", "failed", "cancelled", "not_tested"}, p.RunStatus) ||
		p.Sent < 0 || p.Sent > 10 || p.Received < 0 || p.Timeouts < 0 || p.Errors < 0 ||
		p.Received+p.Timeouts > p.Sent || p.Errors > 10 {
		return false
	}
	if p.MeanRTT != nil && (p.Received == 0 || !finiteBetween(p.MeanRTT, 0, 10000)) {
		return false
	}
	if p.LossPercent != nil && (p.Sent == 0 || p.Errors != 0 || p.Received+p.Timeouts != p.Sent ||
		!finiteBetween(p.LossPercent, 0, 100) || math.Abs(*p.LossPercent-100*float64(p.Timeouts)/float64(p.Sent)) > 1e-8) {
		return false
	}
	return true
}
