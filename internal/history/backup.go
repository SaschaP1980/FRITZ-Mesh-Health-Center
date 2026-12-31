package history

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

const (
	backupManifest = "history-backup-manifest.json"
	restoreMarker  = "history-restore-complete.json"
	policyName     = "history-v2-policy.json"
	maxManifest    = 8 << 20
)

var backupDirs = []string{"history-v1", "history-v2", "history-rollup-v1"}

type BackupFile struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type BackupResult struct {
	Version int          `json:"version"`
	Files   []BackupFile `json:"files"`
	Bytes   int64        `json:"bytes"`
}

func backupError(code string) error { return errors.New(code) }

func regularBytes(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > limit {
		return nil, backupError("history_backup_invalid_file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, backupError("history_backup_read_failed")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(raw)) != info.Size() {
		return nil, backupError("history_backup_read_failed")
	}
	return raw, nil
}

func backupDirectory(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0
}

func backupList(dir string, max int) ([]os.DirEntry, error) {
	if !backupDirectory(dir) {
		return nil, backupError("history_backup_directory_invalid")
	}
	f, err := os.Open(dir)
	if err != nil {
		return nil, backupError("history_backup_read_failed")
	}
	defer f.Close()
	list, err := f.ReadDir(max + 1)
	if err != nil && err != io.EOF || len(list) > max {
		return nil, backupError("history_backup_file_limit")
	}
	return list, nil
}

// scanBackup validates existing committed records without opening a Store:
// opening a normal Store would apply retention and could delete evidence.
func scanBackup(root string, source bool) (BackupResult, error) {
	out := BackupResult{Version: 1, Files: []BackupFile{}}
	rawRuns, archivedRuns := map[string]string{}, map[string]bool{}
	add := func(rel string, limit int64) error {
		raw, err := regularBytes(filepath.Join(root, filepath.FromSlash(rel)), limit)
		if err != nil {
			return err
		}
		out.Files = append(out.Files, BackupFile{Path: rel, Size: int64(len(raw)), SHA256: hash(raw)})
		out.Bytes += int64(len(raw))
		return nil
	}
	for i, name := range backupDirs {
		dir := filepath.Join(root, name)
		maxCount, maxFile, maxBytes, ext := DefaultLimits().Records+1, int64(maxCompressed), DefaultLimits().Bytes+maxCompressed, suffix
		if i == 2 {
			maxCount, maxFile, maxBytes, ext = archiveMaxFiles, archiveMaxFile, archiveMaxBytes, archiveSuffix
		}
		list, err := backupList(dir, maxCount+2)
		if err != nil {
			return BackupResult{}, err
		}
		count := 0
		var total int64
		for _, file := range list {
			if file.Name() == coldName && file.IsDir() {
				return BackupResult{}, backupError("history_backup_cold_tier_requires_offline_volume_backup")
			}
			info, err := file.Info()
			if err != nil || !info.Mode().IsRegular() {
				return BackupResult{}, backupError("history_backup_invalid_file")
			}
			n := file.Name()
			if source && n == lockName {
				continue
			}
			// A pending write is not a committed record; fail without cleaning it.
			if n == pending {
				return BackupResult{}, backupError("history_backup_pending_write")
			}
			id := strings.TrimSuffix(n, ext)
			if !validRunID.MatchString(id) || n != id+ext || info.Size() < 1 || info.Size() > maxFile {
				return BackupResult{}, backupError("history_backup_invalid_file")
			}
			count++
			total += info.Size()
			if count > maxCount || total > maxBytes {
				return BackupResult{}, backupError("history_backup_storage_limit")
			}
			path := filepath.Join(dir, n)
			if i == 2 {
				c, _, _, err := readRollup(path, id)
				if err != nil {
					return BackupResult{}, err
				}
				for _, run := range c.Runs {
					digest, exists := rawRuns[run.ID]
					if archivedRuns[run.ID] || len(archivedRuns) >= archiveMaxRuns || exists && digest != run.Digest {
						return BackupResult{}, backupError("history_backup_archive_conflict")
					}
					archivedRuns[run.ID] = true
				}
			} else {
				_, digest, err := readRecordVersion(path, id, i+1)
				if err != nil {
					return BackupResult{}, err
				}
				if i == 1 {
					rawRuns[id] = digest
				}
			}
			if err := add(name+"/"+n, maxFile); err != nil {
				return BackupResult{}, err
			}
		}
	}
	policy := filepath.Join(root, policyName)
	if _, err := os.Lstat(policy); !os.IsNotExist(err) {
		if err != nil {
			return BackupResult{}, backupError("history_backup_policy_invalid")
		}
		if _, err := loadRawPolicy(policy); err != nil {
			return BackupResult{}, err
		}
		if err := add(policyName, 4096); err != nil {
			return BackupResult{}, err
		}
	}
	sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Path < out.Files[j].Path })
	return out, nil
}

func sameBackup(a, b BackupResult) bool {
	return a.Version == b.Version && a.Bytes == b.Bytes && slices.Equal(a.Files, b.Files)
}

func verifyBackup(root string) (BackupResult, error) {
	list, err := backupList(root, len(backupDirs)+2)
	if err != nil {
		return BackupResult{}, err
	}
	for _, f := range list {
		if !slices.Contains(backupDirs, f.Name()) && f.Name() != policyName && f.Name() != backupManifest {
			return BackupResult{}, backupError("history_backup_unrecognized_file")
		}
	}
	raw, err := regularBytes(filepath.Join(root, backupManifest), maxManifest)
	if err != nil {
		return BackupResult{}, err
	}
	var env envelope
	var expected BackupResult
	if strictDecode(raw, &env) != nil || hash(env.Payload) != env.SHA256 ||
		strictDecode(env.Payload, &expected) != nil || expected.Version != 1 {
		return BackupResult{}, backupError("history_backup_manifest_invalid")
	}
	actual, err := scanBackup(root, false)
	if err != nil {
		return BackupResult{}, err
	}
	if !sameBackup(expected, actual) {
		return BackupResult{}, backupError("history_backup_manifest_mismatch")
	}
	return actual, nil
}

func backupPaths(source, dest string) (string, string, error) {
	bad := backupError("history_backup_paths_invalid")
	if !filepath.IsAbs(source) || !filepath.IsAbs(dest) || !backupDirectory(source) {
		return "", "", bad
	}
	src, err := filepath.EvalSymlinks(source)
	if err != nil {
		return "", "", bad
	}
	dest = filepath.Clean(dest)
	parent, err := filepath.EvalSymlinks(filepath.Dir(dest))
	if err != nil || !backupDirectory(parent) {
		return "", "", bad
	}
	dst := filepath.Join(parent, filepath.Base(dest))
	rel, err := filepath.Rel(src, dst)
	if err != nil {
		// Different Windows volumes cannot be ancestors of each other.
		if filepath.VolumeName(src) == filepath.VolumeName(dst) {
			return "", "", bad
		}
	} else if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return "", "", bad
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		return "", "", backupError("history_backup_destination_exists")
	}
	return src, dst, nil
}

func writeNewFile(path string, raw []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return backupError("history_backup_write_failed")
	}
	n, err := f.Write(raw)
	if err == nil && n != len(raw) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return backupError("history_backup_write_failed")
	}
	return nil
}

// Only the already validated scan supplies paths; untrusted manifest paths
// are never used as copy instructions. A failed operation may leave a new
// directory for manual inspection; only a successful return qualifies it.
func copyBackup(source, dest, marker string, expected BackupResult) error {
	if err := os.Mkdir(dest, 0700); err != nil {
		return backupError("history_backup_destination_exists_or_unavailable")
	}
	for _, dir := range backupDirs {
		if err := os.Mkdir(filepath.Join(dest, dir), 0700); err != nil {
			return backupError("history_backup_write_failed")
		}
	}
	for _, entry := range expected.Files {
		rel := filepath.FromSlash(entry.Path)
		raw, err := regularBytes(filepath.Join(source, rel), entry.Size)
		if err != nil || int64(len(raw)) != entry.Size || hash(raw) != entry.SHA256 {
			return backupError("history_backup_source_changed")
		}
		if err := writeNewFile(filepath.Join(dest, rel), raw); err != nil {
			return err
		}
	}
	actual, err := scanBackup(dest, false)
	if err != nil || !sameBackup(actual, expected) {
		return backupError("history_backup_readback_failed")
	}
	for _, dir := range backupDirs {
		if syncDirectory(filepath.Join(dest, dir)) != nil {
			return backupError("history_backup_sync_failed")
		}
	}
	payload, err := json.Marshal(actual)
	if err != nil {
		return backupError("history_backup_manifest_failed")
	}
	raw, err := json.Marshal(envelope{Payload: payload, SHA256: hash(payload)})
	if err != nil || len(raw) > maxManifest {
		return backupError("history_backup_manifest_failed")
	}
	// The marker is the last file written; no automatic deletion or overwrite.
	if err := writeNewFile(filepath.Join(dest, marker), raw); err != nil {
		return err
	}
	if syncDirectory(dest) != nil || syncDirectory(filepath.Dir(dest)) != nil {
		return backupError("history_backup_sync_failed")
	}
	readback, err := regularBytes(filepath.Join(dest, marker), maxManifest)
	if err != nil || hash(readback) != hash(raw) {
		return backupError("history_backup_readback_failed")
	}
	return nil
}

// BackupHistory is an explicit offline operation. The application must be
// stopped; existing exclusive store locks enforce that for initialized stores.
// It does not open a Store, apply retention, or copy identity keys/credentials.
func BackupHistory(source, dest string) (BackupResult, error) {
	src, dst, err := backupPaths(source, dest)
	if err != nil {
		return BackupResult{}, err
	}
	// The old fixed-directory manifest cannot represent retired V1 data
	// or the unified/cold store. Never report a partial backup as complete.
	if retired, err := filepath.Glob(filepath.Join(src, "history-v1-retired-*")); err != nil || len(retired) > 0 {
		return BackupResult{}, backupError("history_backup_unified_unsupported")
	}
	for _, name := range backupDirs {
		dir := filepath.Join(src, name)
		if !backupDirectory(dir) {
			return BackupResult{}, backupError("history_backup_directory_invalid")
		}
		lock, err := acquireLock(filepath.Join(dir, lockName))
		if err != nil {
			return BackupResult{}, backupError("history_backup_busy")
		}
		defer lock.Close()
	}
	result, err := scanBackup(src, true)
	if err != nil {
		return BackupResult{}, err
	}
	if err := copyBackup(src, dst, backupManifest, result); err != nil {
		return BackupResult{}, err
	}
	return result, nil
}

// RestoreHistory creates a separate, new directory only. It never writes to
// the active history or restores credentials or the pseudonymization key.
func RestoreHistory(backup, dest string) (BackupResult, error) {
	src, dst, err := backupPaths(backup, dest)
	if err != nil {
		return BackupResult{}, err
	}
	result, err := verifyBackup(src)
	if err != nil {
		return BackupResult{}, err
	}
	if err := copyBackup(src, dst, restoreMarker, result); err != nil {
		return BackupResult{}, err
	}
	return result, nil
}
