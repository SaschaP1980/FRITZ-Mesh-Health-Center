package webui

import (
	"net/http"
	"os"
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
	channel := "stable"
	if req.Branch != "" {
		channel = "development"
	}
	audit := func(result, version string) bool {
		return r.Method == http.MethodPost && s.recordUpdateHistory(updateHistoryEntry{At: now, Action: "check", Result: result, Channel: channel, Version: version})
	}
	m, err := update.CheckBranch(r.Context(), s.buildVersion, req.Branch, now)
	if err != nil {
		writeJSON(w, map[string]any{"checked_at": now, "state": "unavailable", "reason": err.Error(), "install_available": false, "audit_saved": audit(updateCheckAuditReason(err.Error()), "")})
		return
	}
	cp, _ := strconv.Atoi(s.buildCheckpoint)
	state, err := update.AssessBuild(m, s.buildVersion, cp, s.buildCommit)
	if err != nil {
		writeJSON(w, map[string]any{"checked_at": now, "state": "unavailable", "reason": err.Error(), "install_available": false, "audit_saved": audit(updateCheckAuditReason(err.Error()), "")})
		return
	}
	writeJSON(w, map[string]any{"checked_at": now, "state": state, "version": m.Version, "checkpoint": m.Checkpoint, "branch": m.Branch, "channel": m.Channel, "source_commit": m.SourceCommit, "size": m.Size, "notes": m.Notes, "package_sha256": m.SHA256, "archive_commit": m.ArchiveCommit, "verify_available": state == "available" && s.updateStorage != nil, "install_available": false, "audit_saved": audit(state, m.Version)})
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
		result := "failed"
		if complete {
			result = "prepared"
		}
		s.recordUpdateHistory(updateHistoryEntry{At: time.Now().UTC(), Action: "verify", Result: result})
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
	s.setUpdateProgress(updateProgress{Phase: "staging", Bytes: m.Size, Total: m.Size})
	p, err := s.updateStorage.prepareUpdate(f, m, update.BuildIdentity{Version: s.buildVersion, Checkpoint: cp, SourceCommit: s.buildCommit})
	if err != nil {
		http.Error(w, "update_staging_failed", 409)
		return
	}
	complete = true
	s.setUpdateProgress(updateProgress{Phase: "prepared", Bytes: m.Size, Total: m.Size})
	writeJSON(w, map[string]any{"state": "package_prepared", "job_id": p.Transaction.JobID, "version": m.Version, "checkpoint": m.Checkpoint, "archive_commit": m.ArchiveCommit, "size": m.Size, "install_available": s.updateStorage.updateInstallAvailable(p.Transaction.JobID)})
}

// Status is read from the durable journal, even after browser/service restart.
func (s *Server) updateStatusRequest(w http.ResponseWriter) {
	if !s.updateSupported() || s.updateStorage == nil {
		http.Error(w, "update_unsupported_platform", 409)
		return
	}
	t, e := s.updateStorage.updateStatus()
	if os.IsNotExist(e) {
		writeJSON(w, map[string]any{"phase": "idle", "install_available": false})
		return
	}
	if e != nil {
		http.Error(w, "update_status_unavailable", 409)
		return
	}
	writeJSON(w, map[string]any{"phase": t.Phase, "job_id": t.JobID, "version": t.Target.Version, "checkpoint": t.Target.Checkpoint, "install_available": s.updateStorage.updateInstallAvailable(t.JobID), "archive_available": t.Recovery() == update.RecoverNoMutation})
}
func (s *Server) updateInstallRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Confirmed bool   `json:"confirmed"`
		JobID     string `json:"job_id"`
	}
	if decode(w, r, &req) != nil || !req.Confirmed || req.JobID == "" {
		http.Error(w, "update_confirmation_required", 400)
		return
	}
	if !s.updateSupported() || s.updateStorage == nil {
		http.Error(w, "update_unsupported_platform", 409)
		return
	}
	s.mu.Lock()
	blocked := s.restartInProgress || s.stopping || s.state.Running || s.observing || s.monitor.status.Active || s.historyPageBusy || s.historyStartupPhase != "" || !s.historyReadyLocked() || s.reconnectPending != nil || s.reconnectActive != nil
	if !blocked {
		s.restartInProgress = true
	}
	s.mu.Unlock()
	if blocked {
		http.Error(w, "update_requires_idle_service", 409)
		return
	}
	cmd, e := s.updateStorage.launchUpdate(req.JobID)
	if e != nil {
		s.mu.Lock()
		s.restartInProgress = false
		s.mu.Unlock()
		http.Error(w, e.Error(), 409)
		return
	}
	go func() { _ = cmd.Wait(); s.mu.Lock(); s.restartInProgress = false; s.mu.Unlock() }()
	writeJSON(w, map[string]any{"state": "helper_started", "job_id": req.JobID})
}

func (s *Server) updateArchiveRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Confirmed bool   `json:"confirmed"`
		JobID     string `json:"job_id"`
	}
	if decode(w, r, &req) != nil || !req.Confirmed || req.JobID == "" {
		http.Error(w, "update_confirmation_required", 400)
		return
	}
	if !s.updateSupported() || s.updateStorage == nil {
		http.Error(w, "update_unsupported_platform", 409)
		return
	}
	// Hold the server mutation gate while archiving. Otherwise a second tab
	// can retire the prepared job between helper launch and journal acquisition.
	s.mu.Lock()
	if s.restartInProgress || s.stopping {
		s.mu.Unlock()
		http.Error(w, "update_job_busy", 409)
		return
	}
	s.restartInProgress = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.restartInProgress = false
		s.mu.Unlock()
	}()
	t, statusErr := s.updateStorage.updateStatus()
	if e := s.updateStorage.archiveUpdate(req.JobID); e != nil {
		http.Error(w, "update_job_not_archivable", 409)
		return
	}
	if statusErr == nil {
		s.recordUpdateHistory(updateHistoryEntry{At: time.Now().UTC(), Action: "archive", Result: string(t.Phase), Version: t.Target.Version})
	}
	writeJSON(w, map[string]any{"phase": "idle"})
}
