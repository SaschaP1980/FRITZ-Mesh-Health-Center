package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/history"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/platform"
)

func historyMaintenance(dataDir, backup, restore, restoreTo string) error {
	var result history.BackupResult
	var err error
	switch {
	case backup != "" && restore == "" && restoreTo == "":
		var dir string
		dir, err = platform.DataDirectory(dataDir)
		if err == nil {
			result, err = history.BackupHistory(dir, backup)
		}
	case restore != "" && restoreTo != "" && backup == "" && dataDir == "":
		result, err = history.RestoreHistory(restore, restoreTo)
	default:
		return fmt.Errorf("history_maintenance_invalid_flags")
	}
	if err != nil {
		return err
	}
	fmt.Printf("FMHC_HISTORY_MAINTENANCE=PASS files=%d bytes=%d\n", len(result.Files), result.Bytes)
	return nil
}

// Exercise the same offline file operations in the packaged native smoke.
// No production paths, device IO or retention on a restored dataset.
func historyBackupSmoke() error {
	root, err := os.MkdirTemp("", "fmhc-backup-smoke-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	source := filepath.Join(root, "source")
	v1 := history.Open(filepath.Join(source, "history-v1"))
	v2 := history.OpenExtended(filepath.Join(source, "history-v2"))
	ready := v1.Status().State == "ready" && v2.Status().State == "ready"
	v2.Close()
	v1.Close()
	if !ready {
		return fmt.Errorf("history_backup_smoke_store")
	}
	backup, restored := filepath.Join(root, "backup"), filepath.Join(root, "restored")
	if err := historyMaintenance(source, backup, "", ""); err != nil {
		return err
	}
	return historyMaintenance("", "", backup, restored)
}
