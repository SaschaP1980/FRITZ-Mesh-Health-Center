package webui

import (
	"net/http"
	"time"
)

// EnableServiceRestart is called only by a guarded OpenWrt process whose
// supervisor has been independently checked. No shell command is accepted.
func (s *Server) EnableServiceRestart() {
	s.serviceRestart = true
}

func (s *Server) serviceRestartRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Confirmed bool `json:"confirmed"`
	}
	if decode(w, r, &req) != nil || !req.Confirmed {
		http.Error(w, "restart_confirmation_required", 400)
		return
	}
	s.mu.Lock()
	if !s.serviceRestart || s.auth == nil || s.exit == nil {
		s.mu.Unlock()
		http.Error(w, "restart_unavailable", 409)
		return
	}
	// The API mutation gate is held exclusively by this request. The
	// state lock also guards admission of monitoring work and reconnect.
	if s.stopping || s.observing || s.historyPageBusy || s.state.Running ||
		s.historyStartupPhase != "" || !s.historyReadyLocked() ||
		s.reconnectPending != nil || s.reconnectActive != nil ||
		(s.monitor.status.Active && s.monitor.status.Phase != "waiting") {
		s.mu.Unlock()
		http.Error(w, "restart_busy", 409)
		return
	}
	s.restartInProgress = true
	s.stopping = true
	s.monitorStopLocked("service_restart")
	s.mu.Unlock()
	writeJSON(w, map[string]bool{"restart_requested": true})
	// Drain the response before the existing graceful shutdown. procd owns
	// process respawn; no device reboot or detached privileged command.
	_ = http.NewResponseController(w).Flush()
	go func() {
		time.Sleep(250 * time.Millisecond)
		s.exit()
	}()
}
