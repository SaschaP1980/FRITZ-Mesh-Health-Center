package webui

import (
	"net/http"
	"runtime"
	"strconv"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/update"
)

// Update progress is transient verification status, not an installation journal.
type updateProgress struct {
	Phase string `json:"phase"`
	Bytes int64  `json:"bytes"`
	Total int64  `json:"total"`
}

func (s *Server) setUpdateProgress(p updateProgress) {
	s.updateProgressMu.Lock()
	s.updateProgress = p
	s.updateProgressMu.Unlock()
}

func (s *Server) updateProgressRequest(w http.ResponseWriter) {
	s.updateProgressMu.Lock()
	p := s.updateProgress
	s.updateProgressMu.Unlock()
	if p.Phase == "" {
		p.Phase = "idle"
	}
	writeJSON(w, p)
}

func (s *Server) updateSupported() bool {
	return runtime.GOOS == "linux" && runtime.GOARCH == "mips" && s.serviceRestart && s.auth != nil
}

// EnableUpdateVerification is called only with the verified OpenWrt USB guard.
func (s *Server) EnableUpdateVerification(g *ServiceData) { s.updateStorage = g }

func (s *Server) updateCheckRequest(w http.ResponseWriter, r *http.Request) {
	if !s.updateSupported() {
		http.Error(w, "update_unsupported_platform", http.StatusConflict)
		return
	}
	if !s.updateCheckMu.TryLock() {
		http.Error(w, "update_check_busy", http.StatusConflict)
		return
	}
	defer s.updateCheckMu.Unlock()
	var req struct {
		Branch string `json:"branch"`
	}
	if r.Method == http.MethodPost {
		if decode(w, r, &req) != nil {
			http.Error(w, "update_request_invalid", 400)
			return
		}
	}
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(30 * time.Second)); err != nil {
		http.Error(w, "update_deadline_unavailable", 409)
		return
	}
	now := time.Now().UTC()
	m, err := update.CheckBranch(r.Context(), s.buildVersion, req.Branch, now)
	if err != nil {
		writeJSON(w, map[string]any{"checked_at": now, "state": "unavailable", "reason": err.Error(), "install_available": false})
		return
	}
	cp, _ := strconv.Atoi(s.buildCheckpoint)
	state, err := update.AssessBuild(m, s.buildVersion, cp, s.buildCommit)
	if err != nil {
		writeJSON(w, map[string]any{"checked_at": now, "state": "unavailable", "reason": err.Error(), "install_available": false})
		return
	}
	writeJSON(w, map[string]any{"checked_at": now, "state": state, "version": m.Version, "checkpoint": m.Checkpoint, "branch": m.Branch, "channel": m.Channel, "source_commit": m.SourceCommit, "size": m.Size, "notes": m.Notes, "package_sha256": m.SHA256, "archive_commit": m.ArchiveCommit, "verify_available": state == "available" && s.updateStorage != nil, "install_available": false})
}

// updateVerifyRequest re-fetches and re-verifies the selected catalog; the
// browser cannot supply a URL or package. Explicit identity binding prevents
// silently checking a different build after a catalog change.
func (s *Server) updateVerifyRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Confirmed bool   `json:"confirmed"`
		Branch    string `json:"branch"`
		SHA256    string `json:"sha256"`
		Archive   string `json:"archive_commit"`
	}
	if decode(w, r, &req) != nil || !req.Confirmed || req.SHA256 == "" || req.Archive == "" {
		http.Error(w, "update_confirmation_required", 400)
		return
	}
	if !s.updateSupported() || s.updateStorage == nil {
		http.Error(w, "update_unsupported_platform", 409)
		return
	}
	if !s.updateCheckMu.TryLock() {
		http.Error(w, "update_check_busy", 409)
		return
	}
	defer s.updateCheckMu.Unlock()
	s.mu.Lock()
	blocked := s.stopping || s.state.Running || s.observing || s.monitor.status.Active || s.historyPageBusy || s.historyStartupPhase != "" || !s.historyReadyLocked() || s.reconnectPending != nil || s.reconnectActive != nil
	s.mu.Unlock()
	if blocked {
		http.Error(w, "update_requires_idle_service", 409)
		return
	}
	if err := s.updateStorage.Check(); err != nil {
		http.Error(w, "update_storage_unavailable", 409)
		return
	}
	// Extend only this bounded operation; normal HTTP timeouts remain unchanged.
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(100 * time.Second)); err != nil {
		http.Error(w, "update_deadline_unavailable", 409)
		return
	}
	s.setUpdateProgress(updateProgress{Phase: "checking"})
	complete := false
	defer func() {
		if !complete {
			s.setUpdateProgress(updateProgress{Phase: "failed"})
		}
	}()
	m, err := update.CheckBranch(r.Context(), s.buildVersion, req.Branch, time.Now().UTC())
	if err != nil {
		http.Error(w, err.Error(), 409)
		return
	}
	cp, _ := strconv.Atoi(s.buildCheckpoint)
	state, err := update.AssessBuild(m, s.buildVersion, cp, s.buildCommit)
	if err != nil || state != "available" || m.SHA256 != req.SHA256 || m.ArchiveCommit != req.Archive {
		http.Error(w, "update_candidate_changed_or_unavailable", 409)
		return
	}
	f, err := s.updateStorage.OpenUpdateScratch(m.Size)
	if err != nil {
		http.Error(w, err.Error(), 409)
		return
	}
	defer f.Close()
	if err = update.DownloadAndInspectProgress(r.Context(), f, m, time.Now().UTC(), func(phase string, bytes, total int64) {
		s.setUpdateProgress(updateProgress{Phase: phase, Bytes: bytes, Total: total})
	}); err != nil {
		http.Error(w, err.Error(), 409)
		return
	}
	if err = s.updateStorage.Check(); err != nil {
		http.Error(w, "update_storage_unavailable", 409)
		return
	}
	complete = true
	s.setUpdateProgress(updateProgress{Phase: "verified", Bytes: m.Size, Total: m.Size})
	writeJSON(w, map[string]any{"state": "package_verified", "version": m.Version, "checkpoint": m.Checkpoint, "archive_commit": m.ArchiveCommit, "size": m.Size, "install_available": false})
}
