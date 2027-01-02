package webui

import (
	"encoding/json"
	"errors"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/update"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Bounded local audit, separate from the authoritative installation journal.
// No account details, paths, package URLs, raw errors are kept. Only validated branch names are retained.
type updateHistoryEntry struct {
	At         time.Time `json:"at"`
	Action     string    `json:"action"`
	Result     string    `json:"result"`
	Channel    string    `json:"channel,omitempty"`
	Version    string    `json:"version,omitempty"`
	Branch     string    `json:"branch,omitempty"`
	Reason     string    `json:"reason,omitempty"`
	Checkpoint int       `json:"checkpoint,omitempty"`
	BuildID    string    `json:"build_id,omitempty"`
	JobID      string    `json:"job_id,omitempty"`
	ExitCode   *int      `json:"exit_code,omitempty"`
	DurationMS int64     `json:"duration_ms,omitempty"`
}

const updateHistoryLimit = 32

func (s *Server) updateHistoryStore() *profileStore {
	if s.profile == nil || !s.profile.available() {
		return nil
	}
	return &profileStore{path: filepath.Join(filepath.Dir(s.profile.path), "update-history-v1"+s.profile.protector.Info().Extension), protector: s.profile.protector}
}

func readUpdateHistory(store *profileStore) ([]updateHistoryEntry, error) {
	raw, err := store.readProtected()
	if os.IsNotExist(err) {
		return []updateHistoryEntry{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer clear(raw)
	var entries []updateHistoryEntry
	if json.Unmarshal(raw, &entries) != nil || len(entries) > updateHistoryLimit {
		return nil, errors.New("update_history_invalid")
	}
	return entries, nil
}

func (s *Server) recordUpdateHistory(entry updateHistoryEntry) bool {
	if s.updateStorage == nil || s.updateStorage.Check() != nil {
		return false
	}
	s.updateHistoryMu.Lock()
	defer s.updateHistoryMu.Unlock()
	store := s.updateHistoryStore()
	entries, err := readUpdateHistory(store)
	if err != nil {
		return false
	}
	entries = append(entries, entry)
	if len(entries) > updateHistoryLimit {
		entries = entries[len(entries)-updateHistoryLimit:]
	}
	raw, err := json.Marshal(entries)
	if err != nil || s.updateStorage.Check() != nil {
		return false
	}
	return store.writeProtected(raw) == nil
}

func auditBranch(branch string) string {
	if update.ValidRepositoryBranch(branch) {
		return branch
	}
	return ""
}

func updateCheckAuditReason(reason string) string {
	if code, ok := strings.CutPrefix(reason, "update_channel_http_"); ok && len(code) == 3 {
		if n, e := strconv.Atoi(code); e == nil && n >= 400 && n <= 599 && strconv.Itoa(n) == code {
			return reason
		}
	}
	switch reason {
	case "update_channel_http_404", "update_channel_unreachable", "update_signature_invalid", "update_trust_anchor_missing", "update_branch_invalid", "update_no_versions", "update_package_incomplete", "update_package_digest_invalid", "update_metadata_invalid", "update_branch_not_found", "update_channel_http_403", "update_channel_http_429", "update_channel_http_500", "update_channel_http_502", "update_channel_http_503", "update_metadata_too_large_or_incomplete", "update_branch_list_invalid", "update_branch_list_too_large":
		return reason
	default:
		return "update_check_failed"
	}
}

func (s *Server) updateHistoryRequest(w http.ResponseWriter) {
	if !s.updateSupported() || s.updateStorage == nil || s.updateStorage.Check() != nil {
		http.Error(w, "update_history_unavailable", 409)
		return
	}
	s.updateHistoryMu.Lock()
	defer s.updateHistoryMu.Unlock()
	entries, err := readUpdateHistory(s.updateHistoryStore())
	if err != nil {
		http.Error(w, "update_history_unavailable", 409)
		return
	}
	phases, phaseErr := s.updateStorage.updatePhaseAudit()
	if phaseErr == nil {
		for _, p := range phases {
			action, result := "phase", string(p.Phase)
			if p.Step != "" {
				action, result = p.Step, p.Result
			}
			entries = append(entries, updateHistoryEntry{At: p.At, Action: action, Result: result, Version: p.Build.Version, BuildID: p.Build.SourceCommit, Branch: auditBranch(p.Branch), Checkpoint: p.Build.Checkpoint, JobID: p.JobID, Reason: p.Reason, ExitCode: p.ExitCode, DurationMS: p.DurationMS})
		}
	} else if !os.IsNotExist(phaseErr) {
		// Report unavailable rather than displaying an incomplete audit as exact.
		http.Error(w, "update_phase_history_unavailable", 409)
		return
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].At.Before(entries[j].At) })
	writeJSON(w, entries)
}
