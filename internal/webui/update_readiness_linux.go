//go:build linux

package webui

import (
	"errors"
	"runtime"
	"strconv"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/update"
)

// Do not attest a successful upgrade if a protected client store could not
// be opened. Old and new builds share this data; a running HTTP listener alone
// does not prove that the local schema is usable.
func (s *Server) updateClientStoresReadyLocked() bool {
	return s.watchState == "ready" && s.watchHistoryState == "ready" && s.watchObservationState == "ready" && !s.reconnectBlocked
}

func (s *Server) PublishUpdateReadiness() error {
	if runtime.GOARCH != "mips" || s.updateStorage == nil {
		return nil
	}
	s.mu.Lock()
	ready := s.historyStartupPhase == "" && s.historyReadyLocked() && s.auth != nil && s.profile != nil && !s.stopping && s.updateClientStoresReadyLocked()
	if ready {
		_, e := loadManaged(s.managedStore())
		ready = e == nil
	}
	s.mu.Unlock()
	if !ready {
		return errors.New("update_startup_readiness_not_confirmed")
	}
	cp, e := strconv.Atoi(s.buildCheckpoint)
	if e != nil {
		return e
	}
	return update.PublishReadiness(s.updateStorage.Path(), update.BuildIdentity{Version: s.buildVersion, Checkpoint: cp, SourceCommit: s.buildCommit}, s.updateStorage.Check)
}
