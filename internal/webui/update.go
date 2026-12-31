package webui

import (
	"net/http"
	"runtime"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/update"
)

func (s *Server) updateSupported() bool {
	return runtime.GOOS == "linux" && runtime.GOARCH == "mips" && s.serviceRestart && s.auth != nil
}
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
	now := time.Now().UTC()
	m, err := update.Check(r.Context(), s.buildVersion, now)
	if err != nil {
		writeJSON(w, map[string]any{"checked_at": now, "state": "unavailable", "reason": err.Error(), "install_available": false})
		return
	}
	state := "available"
	if m.Version == s.buildVersion {
		state = "current"
	}
	writeJSON(w, map[string]any{"checked_at": now, "state": state, "version": m.Version, "source_commit": m.SourceCommit, "size": m.Size, "notes": m.Notes, "install_available": false})
}
