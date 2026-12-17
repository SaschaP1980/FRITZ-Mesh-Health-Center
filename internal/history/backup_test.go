package history

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func backupFixture(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "live")
	now := testTime.Add(time.Minute)
	clock := func() time.Time { return now }
	v1 := open(filepath.Join(root, "history-v1"), DefaultLimits(), clock)
	defer v1.Close()
	v2 := openWithArchive(filepath.Join(root, "history-v2"), DefaultLimits(), clock, ExtendedSchemaVersion, filepath.Join(root, "history-rollup-v1"))
	defer v2.Close()
	zero := 0.0
	a := history2Fixture(1, &zero, nil)
	b := history2Fixture(2, &zero, &a.Snapshot)
	add(t, v1, a)
	add(t, v1, b)
	for _, record := range []Record{
		{Batch: a, Collector: history2Width(a, "80 MHz")},
		{Batch: b, Collector: history2Width(b, "20 MHz")},
	} {
		if err := v2.AppendExtended(record.Batch, record.Collector, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := v2.BuildArchive(context.Background()); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		policyName:                          `{"version":1,"limits":{"days":7,"records":100,"bytes":8388608}}`,
		"device-aliases-v1.dpapi":           "private-fixture",
		"device-identity-evidence-v1.dpapi": "private-fixture",
		"identity.key":                      "private-fixture",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestHistoryBackupRoundTripPreservesAllTiers(t *testing.T) {
	source := backupFixture(t)
	dest, restored := filepath.Join(t.TempDir(), "backup"), filepath.Join(t.TempDir(), "restore")
	before, err := scanBackup(source, true)
	if err != nil || len(before.Files) != 6 {
		t.Fatalf("fixture inventory: %+v %v", before, err)
	}
	result, err := BackupHistory(source, dest)
	if err != nil || !sameBackup(before, result) {
		t.Fatalf("backup failed: %+v %v", result, err)
	}
	got, err := RestoreHistory(dest, restored)
	if err != nil || !sameBackup(result, got) {
		t.Fatalf("restore failed: %+v %v", got, err)
	}
	for _, root := range []string{dest, restored} {
		actual, err := scanBackup(root, false)
		if err != nil || !sameBackup(before, actual) {
			t.Fatal("data changed in backup or restore")
		}
		for _, name := range []string{"identity.key", "device-aliases-v1.dpapi", "device-identity-evidence-v1.dpapi"} {
			if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
				t.Fatal("private material copied")
			}
		}
	}
	after, err := scanBackup(source, true)
	if err != nil || !sameBackup(before, after) {
		t.Fatal("backup or restore changed original committed records")
	}
	if _, err := os.Stat(filepath.Join(restored, restoreMarker)); err != nil {
		t.Fatal("restore marker missing")
	}
	if _, err := BackupHistory(source, dest); err == nil {
		t.Fatal("existing backup overwritten")
	}
	if _, err := RestoreHistory(dest, restored); err == nil {
		t.Fatal("existing restore overwritten")
	}
}

func TestHistoryBackupRejectsLockedPendingAndCorruptSource(t *testing.T) {
	source := backupFixture(t)
	dest := filepath.Join(t.TempDir(), "backup")
	lock, err := acquireLock(filepath.Join(source, "history-v2", lockName))
	if err != nil {
		t.Fatal(err)
	}
	_, err = BackupHistory(source, dest)
	lock.Close()
	if err == nil || err.Error() != "history_backup_busy" {
		t.Fatalf("locked source accepted: %v", err)
	}
	path := filepath.Join(source, "history-v1", pending)
	if err := os.WriteFile(path, []byte("pending"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := BackupHistory(source, dest); err == nil {
		t.Fatal("pending source accepted")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("pending data removed")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(source, "history-v2", fixture(1).Snapshot.RunID+suffix)
	if err := os.WriteFile(path, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := BackupHistory(source, dest); err == nil {
		t.Fatal("corrupt source accepted")
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "damaged" {
		t.Fatal("corrupt source modified")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("destination created despite invalid source")
	}
}

func TestHistoryRestoreRejectsTamperedManifestAndFiles(t *testing.T) {
	source := backupFixture(t)
	dest := filepath.Join(t.TempDir(), "backup")
	result, err := BackupHistory(source, dest)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "restore")
	manifest := filepath.Join(dest, backupManifest)
	original, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	// Even a self-consistent forged manifest cannot authorize arbitrary paths.
	result.Files[0].Path = "../untrusted"
	payload, _ := json.Marshal(result)
	raw, _ := json.Marshal(envelope{Payload: payload, SHA256: hash(payload)})
	if err := os.WriteFile(manifest, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreHistory(dest, target); err == nil {
		t.Fatal("manifest path escape accepted")
	}
	if err := os.WriteFile(manifest, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "extra.txt"), []byte("unexpected"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreHistory(dest, target); err == nil {
		t.Fatal("extra file accepted")
	}
	if err := os.Remove(filepath.Join(dest, "extra.txt")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dest, "history-v1", fixture(1).Snapshot.RunID+suffix)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreHistory(dest, target); err == nil {
		t.Fatal("tampered record accepted")
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreHistory(dest, target); err == nil {
		t.Fatal("missing record accepted")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("invalid restore created a destination")
	}
}

func TestHistoryBackupRejectsUnsafePathsAndInvalidPolicy(t *testing.T) {
	source := backupFixture(t)
	if _, err := BackupHistory(source, filepath.Join(source, "nested")); err == nil {
		t.Fatal("nested destination accepted")
	}
	if _, err := BackupHistory(source, "relative"); err == nil {
		t.Fatal("relative destination accepted")
	}
	policy := filepath.Join(source, policyName)
	bad := []byte(`{"version":1,"limits":{"days":0,"records":1,"bytes":8388608}}`)
	if err := os.WriteFile(policy, bad, 0600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "backup")
	if _, err := BackupHistory(source, dest); err == nil {
		t.Fatal("invalid policy accepted")
	}
	got, err := os.ReadFile(policy)
	if err != nil || !bytes.Equal(bad, got) {
		t.Fatal("invalid policy overwritten")
	}
}

func TestHistoryBackupRejectsRawArchiveConflict(t *testing.T) {
	source := backupFixture(t)
	id := fixture(1).Snapshot.RunID
	path := filepath.Join(source, "history-v2", id+suffix)
	record, _, err := readRecordVersion(path, id, ExtendedSchemaVersion)
	if err != nil {
		t.Fatal(err)
	}
	record.Collector.Rows[0].Value = "160 MHz"
	encoded, err := encodeRecord(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded, 0600); err != nil {
		t.Fatal(err)
	}
	_, err = BackupHistory(source, filepath.Join(t.TempDir(), "backup"))
	if err == nil || !strings.Contains(err.Error(), "archive_conflict") {
		t.Fatalf("contradictory raw and archive accepted: %v", err)
	}
}
