package webui

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Bounded local audit, separate from the authoritative installation journal.
// No account details, paths, package URLs, raw errors or branch names are kept.
type updateHistoryEntry struct {
	At      time.Time `json:"at"`
	Action  string    `json:"action"`
	Result  string    `json:"result"`
	Channel string    `json:"channel,omitempty"`
	Version string    `json:"version,omitempty"`
	BuildID string    `json:"build_id,omitempty"`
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

func updateCheckAuditReason(reason string) string {
	switch reason {
	case "update_channel_http_404", "update_channel_unreachable", "update_signature_invalid", "update_trust_anchor_missing", "update_branch_invalid":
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
			entries = append(entries, updateHistoryEntry{At: p.At, Action: "phase", Result: string(p.Phase), Version: p.Build.Version, BuildID: p.Build.SourceCommit})
		}
	} else if !os.IsNotExist(phaseErr) {
		// Report unavailable rather than displaying an incomplete audit as exact.
		http.Error(w, "update_phase_history_unavailable", 409)
		return
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].At.Before(entries[j].At) })
	writeJSON(w, entries)
}
