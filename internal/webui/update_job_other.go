//go:build !linux

package webui

import (
	"errors"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/update"
	"os"
	"os/exec"
)

func (*ServiceData) prepareUpdate(*os.File, update.Manifest, update.BuildIdentity) (update.Prepared, error) {
	return update.Prepared{}, errors.New("update_unsupported_platform")
}
func (*ServiceData) updateStatus() (update.Transaction, error) {
	return update.Transaction{}, errors.New("update_unsupported_platform")
}
func (*ServiceData) updateInstallAvailable(string) bool { return false }
func (*ServiceData) launchUpdate(string) (*exec.Cmd, error) {
	return nil, errors.New("update_unsupported_platform")
}
func RunOpenWrtUpdateHelper(string, string, string, string) error {
	return errors.New("update_unsupported_platform")
}

func (*ServiceData) archiveUpdate(string) error { return errors.New("update_unsupported_platform") }

func (*ServiceData) updatePhaseAudit() ([]update.PhaseAudit, error) {
	return nil, errors.New("update_unsupported_platform")
}

func (*ServiceData) updateBranch(update.Transaction) string { return "" }
