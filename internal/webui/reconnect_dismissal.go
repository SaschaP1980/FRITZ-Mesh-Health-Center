package webui

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/discovery"
)

// Presentation preferences are deliberately independent of the protected
// reconnect audit. Losing or corrupting this file can only show old cards.
const reconnectDismissalLimit = reconnectAuditLimit + 64 + 1

type reconnectDismissalBook struct {
	Version int      `json:"version"`
	IDs     []string `json:"operation_ids"`
}

type reconnectDismissalRequest struct {
	OperationID string                  `json:"operation_id"`
	Identity    discovery.WatchIdentity `json:"identity"`
	TargetID    string                  `json:"target_id"`
}

func (s *Server) reconnectDismissalStore() *profileStore {
	if s.profile == nil || !s.profile.available() {
		return nil
	}
	return &profileStore{path: filepath.Join(filepath.Dir(s.profile.path), "client-reconnect-presentation-v1"+s.profile.protector.Info().Extension), protector: s.profile.protector}
}

func loadReconnectDismissals(store *profileStore) (reconnectDismissalBook, error) {
	if store == nil {
		return reconnectDismissalBook{}, errors.New("presentation_unavailable")
	}
	info, err := os.Lstat(store.path)
	if os.IsNotExist(err) {
		return reconnectDismissalBook{Version: 1, IDs: []string{}}, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return reconnectDismissalBook{}, errors.New("presentation_invalid")
	}
	raw, err := store.readProtected()
	if err != nil {
		return reconnectDismissalBook{}, err
	}
	defer clear(raw)
	var b reconnectDismissalBook
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&b) != nil || d.Decode(new(any)) != io.EOF || b.Version != 1 || b.IDs == nil || len(b.IDs) > reconnectDismissalLimit {
		return reconnectDismissalBook{}, errors.New("presentation_invalid")
	}
	seen := map[string]bool{}
	for _, id := range b.IDs {
		if !managedIDValid(id) || seen[id] {
			return reconnectDismissalBook{}, errors.New("presentation_invalid")
		}
		seen[id] = true
	}
	return b, nil
}

func (s *Server) initReconnectDismissalsLocked() {
	b, err := loadReconnectDismissals(s.reconnectDismissalStore())
	s.reconnectDismissals = b
	if err != nil {
		s.reconnectDismissals = reconnectDismissalBook{}
	}
}

// A dismissal is never an authorization, and cannot suppress a safety
// warning even if the same operation ID has a stored presentation marker.
func reconnectDismissible(v reconnectView) bool {
	if v.Active || !managedIDValid(v.OperationID) {
		return false
	}
	r := v.Result
	switch v.Stage {
	case "verified":
		return r != nil && r.State == "reconnect_loss_return_observed" && r.Attempted && r.HTTPStatus == 200 &&
			r.Loss && r.Return && r.SettingsUnchanged && !r.OtherMissing && !r.Incomplete && r.AfterAP != "" && r.AfterBand != ""
	case "uncertain":
		// Confirmed loss/return with only a missing settings proof. This is
		// a presentation acknowledgement, never a successful safety audit.
		return r != nil && r.State == "reconnect_loss_return_observed" && r.ActionVerified() &&
			r.DispatchState == "accepted" && r.SettingsState == "unverified" &&
			!r.SettingsUnchanged && !r.OtherMissing && !r.Incomplete && !r.DiagnoseOnly &&
			(r.MasterSettingsState == "unchanged" || r.MasterSettingsState == "unverified") &&
			(r.SourceSettingsState == "unchanged" || r.SourceSettingsState == "unverified") &&
			(r.MasterSettingsState == "unverified" || r.SourceSettingsState == "unverified")
	case "diagnostic_ready":
		return r != nil && r.DiagnoseOnly && r.State == "reconnect_diagnostic_ready" && !r.Attempted
	case "preflight_blocked":
		return r != nil && !r.Attempted
	case "cancelled":
		return r == nil || !r.Attempted
	}
	return false
}

func (s *Server) reconnectDismissibleLocked(v reconnectView) bool {
	if s.reconnectBlocked || !reconnectDismissible(v) {
		return false
	}
	for _, e := range s.reconnectBook.Entries {
		if e.ID == v.OperationID {
			if e.State == "uncertain" && v.Stage == "uncertain" {
				r := e.projectResult()
				return reconnectDismissible(reconnectView{OperationID: e.ID, Stage: e.State, Result: &r})
			}
			return e.State == "verified" && v.Stage == "verified"
		}
	}
	// Only acknowledge the uncertain case with a retained audit entry.
	return v.Stage != "uncertain"
}

func (s *Server) reconnectDismissedLocked(v reconnectView) bool {
	return s.reconnectDismissals.Version == 1 && s.reconnectDismissibleLocked(v) && slices.Contains(s.reconnectDismissals.IDs, v.OperationID)
}

func (s *Server) reconnectDismissRequest(w http.ResponseWriter, r *http.Request) {
	var req reconnectDismissalRequest
	if decode(w, r, &req) != nil || !managedIDValid(req.OperationID) || !managedIDValid(req.TargetID) || !req.Identity.Valid() {
		http.Error(w, "presentation_invalid", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var v reconnectView
	matches := 0
	if s.watchState == "ready" {
		for _, p := range s.watchBook.Entries {
			if p.WatchIdentity == req.Identity && p.TargetID == req.TargetID {
				matches++
				v = s.reconnectRowLocked(watchRow{Profile: p})
			}
		}
	}
	if matches != 1 || v.OperationID != req.OperationID || !s.reconnectDismissibleLocked(v) {
		http.Error(w, "presentation_stale_or_unsafe", 409)
		return
	}
	if s.reconnectDismissals.Version != 1 {
		http.Error(w, "presentation_unavailable", 409)
		return
	}
	if !s.reconnectDismissedLocked(v) {
		// Retain markers only for operations still present in the existing
		// audit retention or the current in-memory result. Never prune audit.
		keep := map[string]bool{v.OperationID: true, s.reconnectLast.OperationID: true}
		for _, entries := range [][]reconnectEntry{s.reconnectBook.Entries, s.reconnectBook.Diagnostics} {
			for _, e := range entries {
				keep[e.ID] = true
			}
		}
		next := reconnectDismissalBook{Version: 1, IDs: []string{}}
		for _, id := range s.reconnectDismissals.IDs {
			if keep[id] {
				next.IDs = append(next.IDs, id)
			}
		}
		next.IDs = append(next.IDs, v.OperationID)
		raw, err := json.Marshal(next)
		p := s.reconnectDismissalStore()
		if err != nil || len(next.IDs) > reconnectDismissalLimit || p == nil || p.writeProtected(raw) != nil {
			http.Error(w, "presentation_save_failed", 500)
			return
		}
		readback, err := loadReconnectDismissals(p)
		if err != nil || !slices.Equal(readback.IDs, next.IDs) {
			s.reconnectDismissals = reconnectDismissalBook{}
			http.Error(w, "presentation_readback_failed", 500)
			return
		}
		s.reconnectDismissals = readback
	}
	writeJSON(w, map[string]any{"dismissed": true, "operation_id": req.OperationID})
}
