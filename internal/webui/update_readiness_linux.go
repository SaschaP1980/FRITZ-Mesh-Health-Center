//go:build linux

package webui

import (
	"errors"
	"runtime"
	"strconv"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/update"
)

func (s *Server) PublishUpdateReadiness() error {
	if runtime.GOARCH != "mips" || s.updateStorage == nil {
		return nil
	}
	s.mu.Lock()
	ready := s.historyStartupPhase == "" && s.historyReadyLocked() && s.auth != nil && s.profile != nil && !s.stopping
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
