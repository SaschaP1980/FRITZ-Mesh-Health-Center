package main

import (
	"path/filepath"
	"testing"
)

func TestHistoryMaintenanceOfflineSmoke(t *testing.T) {
	if err := historyBackupSmoke(); err != nil {
		t.Fatal(err)
	}
}

func TestHistoryMaintenanceConflictingFlags(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][4]string{
		{"", "", "", ""},
		{"", "", filepath.Join(root, "backup"), ""},
		{"", filepath.Join(root, "backup"), filepath.Join(root, "restore"), filepath.Join(root, "dest")},
		{root, "", filepath.Join(root, "backup"), filepath.Join(root, "dest")},
	} {
		if err := historyMaintenance(args[0], args[1], args[2], args[3]); err == nil {
			t.Fatal("ambiguous maintenance request accepted")
		}
	}
}
