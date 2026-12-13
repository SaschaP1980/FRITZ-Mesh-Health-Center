package telemetry

import "time"

type topologyRecord struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	State string `json:"state"`
}

// Topology signatures exclude measurement values, timestamps, reachability,
// firmware and channel-quality status. Radio associations remain reported IDs.
func topologyRecords(s Snapshot) []topologyRecord {
	records := []topologyRecord{}
	for _, d := range s.Devices {
		records = append(records, topologyRecord{"device", d.ID, stableID(d.Role, d.ParentID, d.Uplink, d.ParentEvidence)})
	}
	for _, i := range s.Interfaces {
		records = append(records, topologyRecord{"interface", i.ID, stableID(append([]string{i.DeviceID, i.Mode, i.Band}, i.RadioIDs...)...)})
	}
	for _, l := range s.Links {
		records = append(records, topologyRecord{"link", l.ID, fingerprint(l)})
	}
	return records
}

type Event struct {
	Kind       string    `json:"kind"`
	Entity     string    `json:"entity"`
	ID         string    `json:"id"`
	ObservedAt time.Time `json:"observed_at"`
	Before     string    `json:"before,omitempty"`
	After      string    `json:"after,omitempty"`
}

type Batch struct {
	Snapshot         Snapshot `json:"snapshot"`
	ComparisonStatus string   `json:"comparison_status"`
	PreviousRunID    string   `json:"previous_run_id,omitempty"`
	Events           []Event  `json:"events"`
}

// Compare is observational only. A missing entity is not an offline verdict.
// The caller scopes prior to the same configuration revision and discards it
// after any failed telemetry run. No storage or freshness threshold here.
func Compare(prior *Snapshot, current Snapshot) Batch {
	b := Batch{Snapshot: current, ComparisonStatus: "baseline", Events: []Event{}}
	if current.Status != "available" || current.AcquiredAt == nil {
		b.ComparisonStatus = "snapshot_unavailable"
		return b
	}
	if prior == nil {
		return b
	}
	if prior.Status != "available" || prior.AcquiredAt == nil || prior.MasterID != current.MasterID ||
		prior.MeshSchema != current.MeshSchema || prior.SchemaVersion != current.SchemaVersion {
		b.ComparisonStatus = "source_changed"
		return b
	}
	if prior.RunID == current.RunID || !current.AcquiredAt.After(*prior.AcquiredAt) {
		b.ComparisonStatus = "time_not_ordered"
		return b
	}
	b.ComparisonStatus, b.PreviousRunID = "compared", prior.RunID
	old, now := map[string]topologyRecord{}, map[string]topologyRecord{}
	for _, r := range topologyRecords(*prior) {
		old[r.Kind+":"+r.ID] = r
	}
	for _, r := range topologyRecords(current) {
		now[r.Kind+":"+r.ID] = r
	}
	for _, k := range sortedKeys(old) {
		a := old[k]
		if n, ok := now[k]; !ok {
			b.Events = append(b.Events, Event{Kind: "missing_from_snapshot", Entity: a.Kind, ID: a.ID, ObservedAt: *current.AcquiredAt, Before: a.State})
		} else if a.State != n.State {
			b.Events = append(b.Events, Event{Kind: "observed_change", Entity: a.Kind, ID: a.ID, ObservedAt: *current.AcquiredAt, Before: a.State, After: n.State})
		}
	}
	for _, k := range sortedKeys(now) {
		n := now[k]
		if _, ok := old[k]; !ok {
			b.Events = append(b.Events, Event{Kind: "newly_observed", Entity: n.Kind, ID: n.ID, ObservedAt: *current.AcquiredAt, After: n.State})
		}
	}
	return b
}
