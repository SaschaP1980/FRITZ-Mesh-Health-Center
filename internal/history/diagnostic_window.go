package history

import (
	"context"
	"encoding/json"
	"errors"
)

// DiagnosticWindow returns exact retained inputs by run ID, not an arbitrary
// latest window. It copies bounded metadata under the store lock, then verifies
// files without that lock. Concurrent retention/corruption is reported, not
// repaired or promoted to a store-state mutation by this diagnostic read.
type DiagnosticWindow struct {
	SchemaVersion int               `json:"schema_version"`
	State         string            `json:"state"`
	Requested     []string          `json:"requested_run_ids"`
	Records       []json.RawMessage `json:"records"`
	Missing       map[string]string `json:"missing"`
	Limited       bool              `json:"limited"`
}

func (s *Store) DiagnosticWindow(ctx context.Context, ids []string) (DiagnosticWindow, error) {
	out := DiagnosticWindow{SchemaVersion: 1, State: "ready", Requested: ids, Records: []json.RawMessage{}, Missing: map[string]string{}}
	if len(ids) > 2*exportLimit {
		return out, errors.New("diagnostic_window_limit")
	}
	wanted := map[string]bool{}
	for _, id := range ids {
		if !validRunID.MatchString(id) || wanted[id] {
			return out, errors.New("diagnostic_window_invalid_id")
		}
		wanted[id] = true
	}
	s.mu.Lock()
	selected := map[string]entry{}
	ready := s.state == "ready"
	if ready {
		for _, e := range s.entries {
			if wanted[e.id] {
				selected[e.id] = e
			}
		}
	}
	s.mu.Unlock()
	used := 8192
	for _, id := range ids {
		if ctx.Err() != nil {
			out.Missing[id] = "context_cancelled"
			continue
		}
		if !ready {
			out.Missing[id] = "history_unavailable"
			continue
		}
		e, ok := selected[id]
		if !ok {
			out.Missing[id] = "record_not_retained"
			continue
		}
		r, err := s.verify(e)
		if err != nil {
			out.Missing[id] = "record_unreadable_or_removed"
			continue
		}
		raw, err := json.Marshal(r)
		if err != nil {
			out.Missing[id] = "record_encoding_failed"
			continue
		}
		if used+len(raw)+1 > exportBytes {
			out.Missing[id] = "export_byte_limit"
			out.Limited = true
			continue
		}
		out.Records = append(out.Records, raw)
		used += len(raw) + 1
	}
	if len(out.Missing) > 0 {
		out.State = "partial"
	}
	return out, nil
}
