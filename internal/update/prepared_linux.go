//go:build linux

package update

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
)

const JobDirectory = ".fmhc-update"

// Prepared holds the exact catalog identity. The independent helper must
// fetch and verify the signed manifest again before any service mutation.

func ReleaseName(b BuildIdentity) (string, error) {
	if !b.valid() {
		return "", errors.New("update_release_identity_invalid")
	}
	return releaseName(b), nil
}

func openPrivateDir(path string) (*os.File, error) {
	d, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_DIRECTORY, 0)
	if e != nil {
		return nil, e
	}
	s, e := d.Stat()
	if e != nil || s.Mode().Perm() != 0700 || s.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		d.Close()
		return nil, errors.New("update_job_directory_untrusted")
	}
	return d, nil
}
func readPrivateJSON(path string, value any, limit int64) error {
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return e
	}
	defer f.Close()
	s, e := f.Stat()
	if e != nil || !s.Mode().IsRegular() || s.Mode().Perm() != 0600 || s.Size() > limit || s.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) || s.Sys().(*syscall.Stat_t).Nlink != 1 {
		return errors.New("update_job_file_untrusted")
	}
	dec := json.NewDecoder(io.LimitReader(f, limit+1))
	dec.DisallowUnknownFields()
	if e = dec.Decode(value); e != nil {
		return e
	}
	if dec.Decode(new(any)) != io.EOF {
		return errors.New("update_job_file_invalid")
	}
	return nil
}
func createPrivateJSON(path string, value any) error {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	if e = json.NewEncoder(f).Encode(value); e != nil {
		return e
	}
	return f.Sync()
}

// Prepare creates one durable, non-executable staging job. No existing job is
// replaced; a failed write cannot turn into a confirmed installation.
func Prepare(f *os.File, m Manifest, previous BuildIdentity, data string, guard func() error) (p Prepared, e error) {
	if guard == nil {
		return p, errors.New("update_guard_required")
	}
	if e = guard(); e != nil {
		return p, e
	}
	var id [16]byte
	if _, e = rand.Read(id[:]); e != nil {
		return p, e
	}
	t, e := NewTransaction(hex.EncodeToString(id[:]), previous, BuildIdentity{m.Version, m.Checkpoint, m.SourceCommit})
	if e != nil {
		return p, e
	}
	path := filepath.Join(data, JobDirectory)
	if e = os.Mkdir(path, 0700); e != nil {
		return p, e
	}
	success := false
	defer func() {
		if !success && guard() == nil {
			_ = os.RemoveAll(path)
		}
	}()
	j, e := OpenJournal(path, guard)
	if e != nil {
		return p, e
	}
	defer j.Close()
	if e = j.Create(t); e != nil {
		return p, e
	}
	if e = StagePackage(f, m, path, t.JobID, 64<<20, guard); e != nil {
		return p, e
	}
	if e = VerifyStage(j.path("stage-"+t.JobID), m); e != nil {
		return p, e
	}
	p = Prepared{t, m}
	if e = createPrivateJSON(j.path("prepared.json"), p); e != nil {
		return p, e
	}
	if e = j.dir.Sync(); e != nil {
		return p, e
	}
	if p.Transaction, e = advance(j, t, EventStageVerified, BuildIdentity{}); e != nil {
		return p, e
	}
	parent, e := os.Open(data)
	if e != nil {
		return p, e
	}
	defer parent.Close()
	if e = parent.Sync(); e != nil {
		return p, e
	}
	if e = guard(); e != nil {
		return p, e
	}
	success = true
	return p, nil
}

func (j *Journal) Prepared() (Prepared, error) {
	var p Prepared
	t, e := j.Load()
	if e != nil {
		return p, e
	}
	if e = readPrivateJSON(j.path("prepared.json"), &p, 128<<10); e != nil {
		return p, e
	}
	if p.Transaction.JobID != t.JobID || p.Transaction.Previous != t.Previous || p.Transaction.Target != t.Target || p.Transaction.Phase != PhaseStaging || t.Target != (BuildIdentity{p.Manifest.Version, p.Manifest.Checkpoint, p.Manifest.SourceCommit}) {
		return p, errors.New("update_job_identity_mismatch")
	}
	p.Transaction = t
	return p, nil
}

// VerifyStage checks every staged byte, rejects extra paths and validates the
// actual executable architecture before the target may become executable.
func VerifyStage(path string, m Manifest) error {
	d, e := openPrivateDir(path)
	if e != nil {
		return e
	}
	defer d.Close()
	root, e := os.OpenRoot(path)
	if e != nil {
		return e
	}
	defer root.Close()
	seen := map[string]bool{}
	var total int64
	e = filepath.WalkDir(path, func(p string, entry os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		rel, e := filepath.Rel(path, p)
		if e != nil {
			return e
		}
		if rel == "." {
			return nil
		}
		if entry.IsDir() {
			for name := range m.Files {
				if len(name) > len(rel) && name[:len(rel)+1] == rel+"/" {
					return nil
				}
			}
			return errors.New("update_stage_extra_directory")
		}
		want, ok := m.Files[rel]
		if !ok || seen[rel] || !entry.Type().IsRegular() {
			return errors.New("update_stage_entry_invalid")
		}
		seen[rel] = true
		f, e := root.OpenFile(rel, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if e != nil {
			return e
		}
		defer f.Close()
		st, e := f.Stat()
		if e != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0600 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) || st.Sys().(*syscall.Stat_t).Nlink != 1 || st.Size() > 64<<20-total {
			return errors.New("update_stage_file_untrusted")
		}
		total += st.Size()
		h := sha256.New()
		n, e := io.Copy(h, io.LimitReader(f, st.Size()+1))
		if e != nil || n != st.Size() || hex.EncodeToString(h.Sum(nil)) != want {
			return errors.New("update_stage_digest_invalid")
		}
		if rel == "fmhc" {
			return ValidateOpenWrtExecutable(f)
		}
		return nil
	})
	if e != nil {
		return e
	}
	if len(seen) != len(m.Files) {
		return errors.New("update_stage_file_missing")
	}
	return nil
}

func (p Prepared) Matches(m Manifest) bool { return reflect.DeepEqual(p.Manifest, m) }

// ReadPreparedStatus never acquires the helper's transaction lock. The journal
// is atomically replaced, and readers see either a complete old or new record.
func ReadPreparedStatus(data string, guard func() error) (Transaction, error) {
	if guard == nil {
		return Transaction{}, errors.New("update_guard_required")
	}
	if e := guard(); e != nil {
		return Transaction{}, e
	}
	d, e := openPrivateDir(filepath.Join(data, JobDirectory))
	if e != nil {
		return Transaction{}, e
	}
	defer d.Close()
	return (&Journal{dir: d, guard: guard}).Load()
}

func (j *Journal) JobPath() string { return j.path(".") }

// ArchivePrepared retires an explicitly selected non-mutating or completed
// job without deleting its diagnostics or release slots. An active/uncertain
// transaction cannot be hidden behind a new update.
func ArchivePrepared(data, id string, guard func() error) error {
	if !jobIDPattern.MatchString(id) {
		return errors.New("update_job_identity_invalid")
	}
	path := filepath.Join(data, JobDirectory)
	j, e := OpenJournal(path, guard)
	if e != nil {
		return e
	}
	defer j.Close()
	t, e := j.Load()
	if e != nil || t.JobID != id || t.Recovery() != RecoverNoMutation {
		return errors.New("update_job_not_archivable")
	}
	parent, e := os.Open(data)
	if e != nil {
		return e
	}
	defer parent.Close()
	if e = guard(); e != nil {
		return e
	}
	dest := filepath.Join(data, ".fmhc-update-"+id)
	// The unique destination must not exist; refuse to overwrite any evidence.
	if _, e = os.Lstat(dest); !os.IsNotExist(e) {
		return errors.New("update_job_archive_exists")
	}
	if e = os.Rename(path, dest); e != nil {
		return e
	}
	if e = parent.Sync(); e != nil {
		return e
	}
	return guard()
}

// FailPreparation marks pre-stop helper failures without overwriting an active
// or uncertain service transition.
func (j *Journal) FailPreparation() error {
	t, e := j.Load()
	if e != nil {
		return e
	}
	if t.Phase != PhaseStaging && t.Phase != PhaseAwaitingConfirmation {
		return nil
	}
	_, e = advance(j, t, EventFailure, BuildIdentity{})
	return e
}

// ReadPreparedBranch reads the source without contending with the helper's
// journal lock. The caller supplies the observed transaction identity.
func ReadPreparedBranch(data string, t Transaction, guard func() error) string {
	if guard() == nil {
		d, e := openPrivateDir(filepath.Join(data, JobDirectory))
		if e != nil {
			return ""
		}
		defer d.Close()
		var p Prepared
		path := filepath.Join(fmt.Sprintf("/proc/self/fd/%d", d.Fd()), "prepared.json")
		if readPrivateJSON(path, &p, 128<<10) == nil && p.Transaction.JobID == t.JobID && p.Transaction.Target == t.Target && guard() == nil {
			if p.Manifest.Channel == "stable" {
				return "main"
			}
			return p.Manifest.Branch
		}
	}
	return ""
}
