package history

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// DiagnosticWindow returns exact retained inputs by run ID, not an arbitrary
// latest window. It copies bounded metadata under the store lock, then verifies
// files without that lock. Concurrent retention/corruption is reported, not
// repaired or promoted to a store-state mutation by this diagnostic read.
type DiagnosticWindow struct {
	VerifyMS      int64             `json:"verify_ms"`
	EncodeMS      int64             `json:"encode_ms"`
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
	ready := s.historicalReadyLocked()
	if ready {
		for _, e := range s.entries {
			if wanted[e.id] {
				selected[e.id] = e
			}
		}
		if s.cold != nil {
			for id := range wanted {
				if _, exists := selected[id]; exists {
					continue
				}
				e, found, err := s.cold.lookup(id)
				if err != nil {
					out.Missing[id] = "cold_index_unavailable"
				} else if found {
					selected[id] = e
				}
			}
		}
	}
	s.mu.Unlock()
	var decoder recordDecoder
	defer decoder.close()
	used := 8192
	for _, id := range ids {
		if ctx.Err() != nil {
			out.Missing[id] = diagnosticCancellation(ctx)
			continue
		}
		if !ready {
			out.Missing[id] = "history_unavailable"
			continue
		}
		e, ok := selected[id]
		if !ok {
			if out.Missing[id] == "" {
				out.Missing[id] = "record_not_retained"
			}
			continue
		}
		started := time.Now()
		r, err := s.readVerifiedProjection(e, &decoder)
		out.VerifyMS += time.Since(started).Milliseconds()
		if ctx.Err() != nil {
			out.Missing[id] = diagnosticCancellation(ctx)
			continue
		}
		if err != nil {
			out.Missing[id] = "record_unreadable_or_removed"
			continue
		}
		started = time.Now()
		raw, err := json.Marshal(r)
		out.EncodeMS += time.Since(started).Milliseconds()
		if ctx.Err() != nil {
			out.Missing[id] = diagnosticCancellation(ctx)
			continue
		}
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

var ErrDiagnosticShutdown = errors.New("diagnostic_shutdown")

func diagnosticCancellation(ctx context.Context) string {
	switch context.Cause(ctx) {
	case context.DeadlineExceeded:
		return "request_deadline"
	case ErrDiagnosticShutdown:
		return "service_shutdown"
	default:
		return "client_cancelled"
	}
}
