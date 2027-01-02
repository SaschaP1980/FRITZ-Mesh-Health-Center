package webui

import (
	"context"
	"errors"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/update"
)

// Update progress is transient verification status, not an installation journal.
type updateProgress struct {
	Phase  string `json:"phase"`
	Bytes  int64  `json:"bytes"`
	Total  int64  `json:"total"`
	Reason string `json:"reason,omitempty"`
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
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(65 * time.Second)); err != nil {
		http.Error(w, "update_deadline_unavailable", 409)
		return
	}
	now := time.Now().UTC()
	if req.Branch == "" {
		req.Branch = "main"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	m, err := update.CheckRepositoryBranch(ctx, s.buildVersion, req.Branch)
	state := update.RepositoryCheckState(m, s.buildVersion, err)
	reason := ""
	if err != nil {
		reason = updateCheckAuditReason(err.Error())
	}
	saved := r.Method == http.MethodPost && s.recordUpdateHistory(updateHistoryEntry{At: now, Action: "check", Result: state, Reason: reason, Branch: auditBranch(req.Branch), Version: m.Version, Checkpoint: m.Checkpoint})
	writeJSON(w, map[string]any{"checked_at": now, "state": state, "reason": reason, "branch": auditBranch(req.Branch), "version": m.Version, "checkpoint": m.Checkpoint, "size": m.Size, "notes": m.Notes, "package_sha256": m.SHA256, "archive_commit": m.ArchiveCommit, "install_available": state == "available" && s.updateStorage != nil, "audit_saved": saved})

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
		s.recordUpdateHistory(updateHistoryEntry{At: time.Now().UTC(), Action: "verify", Result: result, Branch: auditBranch(req.Branch)})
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
	writeJSON(w, map[string]any{"phase": t.Phase, "job_id": t.JobID, "version": t.Target.Version, "checkpoint": t.Target.Checkpoint, "branch": s.updateStorage.updateBranch(t), "install_available": s.updateStorage.updateInstallAvailable(t.JobID), "archive_available": t.Recovery() == update.RecoverNoMutation})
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
	branch := ""
	if statusErr == nil {
		branch = s.updateStorage.updateBranch(t)
	}
	if e := s.updateStorage.archiveUpdate(req.JobID); e != nil {
		http.Error(w, "update_job_not_archivable", 409)
		return
	}
	if statusErr == nil {
		s.recordUpdateHistory(updateHistoryEntry{At: time.Now().UTC(), Action: "archive", Result: string(t.Phase), Version: t.Target.Version, Checkpoint: t.Target.Checkpoint, Branch: auditBranch(branch)})
	}
	writeJSON(w, map[string]any{"phase": "idle"})
}

func (s *Server) updateBranchesRequest(w http.ResponseWriter, r *http.Request) {
	if !s.updateSupported() {
		http.Error(w, "update_unsupported_platform", 409)
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(60 * time.Second))
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	branches, e := update.ListBranches(ctx)
	if e != nil {
		http.Error(w, e.Error(), 502)
		return
	}
	writeJSON(w, branches)
}

// One confirmation admits one background job. Browser disconnection never
// cancels or repeats a service mutation.
func (s *Server) updateExecuteRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Confirmed bool   `json:"confirmed"`
		Branch    string `json:"branch"`
		SHA256    string `json:"sha256"`
		Archive   string `json:"archive_commit"`
	}
	if decode(w, r, &req) != nil || !req.Confirmed || req.Branch == "" || req.SHA256 == "" || req.Archive == "" {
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
	s.mu.Lock()
	blocked := s.stopping || s.restartInProgress || s.historyStartupPhase != "" || !s.historyReadyLocked() || s.reconnectPending != nil || s.reconnectActive != nil
	if !blocked {
		s.restartInProgress = true
	}
	s.mu.Unlock()
	if blocked {
		s.updateCheckMu.Unlock()
		http.Error(w, "update_requires_ready_service", 409)
		return
	}
	s.setUpdateProgress(updateProgress{Phase: "checking"})
	go func() {
		defer s.updateCheckMu.Unlock()
		defer func() { s.mu.Lock(); s.restartInProgress = false; s.mu.Unlock() }()
		if e := s.executeRepositoryUpdate(req.Branch, req.SHA256, req.Archive); e != nil {
			s.setUpdateProgress(updateProgress{Phase: "failed", Reason: update.AuditReason(e)})

		}
	}()
	writeJSON(w, map[string]string{"state": "started"})
}

func (s *Server) executeRepositoryUpdate(branch, digest, archive string) (result error) {
	var entry updateHistoryEntry
	var started time.Time
	logStep := func(state string, cause error) bool {
		e := entry
		e.At = time.Now().UTC()
		e.Result = state
		e.Reason = update.AuditReason(cause)
		e.ExitCode = update.AuditExitCode(cause)
		if state != "started" {
			e.DurationMS = time.Since(started).Milliseconds()
		}
		return s.recordUpdateHistory(e)
	}
	entry.Branch = auditBranch(branch)
	begin := func(step string) error {
		entry.Action = step
		started = time.Now()
		if !logStep("started", nil) {
			return errors.New("update_step_audit_write_failed")
		}
		return nil
	}
	end := func() error {
		if !logStep("succeeded", nil) {
			return errors.New("update_step_audit_write_failed")
		}
		entry.Action = ""
		return nil
	}
	defer func() {
		if result != nil && entry.Action != "" {
			logStep("failed", result)
		}
	}()
	if e := begin("repository-check"); e != nil {
		return e
	}

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	g := s.updateStorage
	if e := g.Check(); e != nil {
		return errors.New("update_storage_unavailable")
	}
	m, e := update.CheckRepositoryBranch(ctx, s.buildVersion, branch)
	if e != nil {
		return e
	}
	if !update.IsNewer(m.Version, s.buildVersion) || m.SHA256 != digest || m.ArchiveCommit != archive {
		return errors.New("update_candidate_changed_or_unavailable")
	}
	entry.Version = m.Version
	entry.Checkpoint = m.Checkpoint
	entry.BuildID = m.SourceCommit
	if e = end(); e != nil {
		return e
	}
	if e = begin("archive-previous"); e != nil {
		return e
	}
	// A completed or never-confirmed older job does not require user archival.
	if t, e := g.updateStatus(); e == nil {
		if t.Recovery() != update.RecoverNoMutation {
			return errors.New("update_job_busy")
		}
		if e = g.archiveUpdate(t.JobID); e != nil {
			return e
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	if e = end(); e != nil {
		return e
	}
	if e = begin("download-verify"); e != nil {
		return e
	}
	f, e := g.OpenUpdateScratch(m.Size)
	if e != nil {
		return e
	}
	defer f.Close()
	m, e = update.DownloadRepositoryPackage(ctx, f, m, func(phase string, n, total int64) {
		s.setUpdateProgress(updateProgress{Phase: phase, Bytes: n, Total: total})
	})
	if e != nil {
		return e
	}
	if e = end(); e != nil {
		return e
	}
	if e = begin("package-staging"); e != nil {
		return e
	}
	s.setUpdateProgress(updateProgress{Phase: "verifying"})
	cp, _ := strconv.Atoi(s.buildCheckpoint)
	p, e := g.prepareUpdate(f, m, update.BuildIdentity{Version: s.buildVersion, Checkpoint: cp, SourceCommit: s.buildCommit})
	if e != nil {
		return e
	}
	entry.JobID = p.Transaction.JobID
	if e = end(); e != nil {
		return e
	}
	if e = begin("monitoring-stop"); e != nil {
		return e
	}
	s.setUpdateProgress(updateProgress{Phase: "monitoring-stop"})
	s.mu.Lock()
	s.monitorStopLocked("software_update")
	s.mu.Unlock()
	deadline := time.Now().Add(90 * time.Second)
	for {
		s.mu.Lock()
		drained := !s.monitor.status.Active && !s.state.Running && !s.observing && !s.historyPageBusy && s.reconnectPending == nil && s.reconnectActive == nil
		s.mu.Unlock()
		if drained {
			break
		}
		if time.Now().After(deadline) {
			return errors.New("update_monitor_drain_timeout")
		}
		time.Sleep(250 * time.Millisecond)
	}
	if e = end(); e != nil {
		return e
	}
	if e = begin("helper-launch"); e != nil {
		return e
	}
	s.setUpdateProgress(updateProgress{Phase: "stopping"})
	cmd, e := g.launchUpdate(p.Transaction.JobID)
	if e != nil {
		return e
	}
	// The helper owns every subsequent durable step; the server will be stopped.
	_ = end() // Helper already owns the transaction; do not interrupt it.
	if e = cmd.Wait(); e != nil {
		entry.Action = "helper-exit"
		started = time.Now()
		return e
	}
	return nil
}
