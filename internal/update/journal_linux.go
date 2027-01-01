//go:build linux

package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// Journal holds an exclusive kernel lock and a pinned directory descriptor.
// The caller must attest the USB mount, UUID, capacity and private ownership.
type Journal struct {
	dir, lock *os.File
	guard     func() error
}

func OpenJournal(path string, guard func() error) (*Journal, error) {
	if guard == nil {
		return nil, errors.New("update_guard_required")
	}
	if err := guard(); err != nil {
		return nil, err
	}
	d, e := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if e != nil {
		return nil, e
	}
	st, e := d.Stat()
	if e != nil || st.Mode().Perm() != 0700 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		d.Close()
		return nil, errors.New("update_journal_directory_untrusted")
	}
	j := &Journal{dir: d, guard: guard}
	l, e := os.OpenFile(j.path("lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if e != nil {
		d.Close()
		return nil, e
	}
	ls, e := l.Stat()
	if e != nil || !ls.Mode().IsRegular() || ls.Mode().Perm() != 0600 || ls.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) || ls.Sys().(*syscall.Stat_t).Nlink != 1 {
		l.Close()
		d.Close()
		return nil, errors.New("update_journal_lock_untrusted")
	}
	if e = syscall.Flock(int(l.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		l.Close()
		d.Close()
		return nil, e
	}
	j.lock = l
	if e = guard(); e != nil {
		j.Close()
		return nil, e
	}
	return j, nil
}
func (j *Journal) path(name string) string {
	return filepath.Join(fmt.Sprintf("/proc/self/fd/%d", j.dir.Fd()), name)
}
func (j *Journal) Close() error { e := j.lock.Close(); d := j.dir.Close(); return errors.Join(e, d) }
func validTransaction(t Transaction) bool {
	if _, e := NewTransaction(t.JobID, t.Previous, t.Target); e != nil {
		return false
	}
	switch t.Phase {
	case PhaseStaging, PhaseAwaitingConfirmation, PhaseStopping, PhaseSwitching, PhaseStarting, PhasePendingVerification, PhaseCommitted, PhaseRollingBack, PhaseRolledBack, PhaseRecoveryRequired, PhaseFailed:
		return true
	}
	return false
}
func (j *Journal) Load() (Transaction, error) {
	var t Transaction
	if e := j.guard(); e != nil {
		return t, e
	}
	f, e := os.OpenFile(j.path("journal.json"), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return t, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > 4096 || st.Mode().Perm() != 0600 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) || st.Sys().(*syscall.Stat_t).Nlink != 1 {
		return t, errors.New("update_journal_untrusted")
	}
	dec := json.NewDecoder(io.LimitReader(f, 4097))
	dec.DisallowUnknownFields()
	if e = dec.Decode(&t); e != nil {
		return t, e
	}
	if dec.Decode(new(any)) != io.EOF || !validTransaction(t) {
		return Transaction{}, errors.New("update_journal_invalid")
	}
	return t, j.guard()
}
func (j *Journal) Create(t Transaction) error {
	if _, e := j.Load(); !os.IsNotExist(e) {
		return errors.New("update_journal_already_exists_or_unreadable")
	}
	return j.save(t)
}
func (j *Journal) save(t Transaction) error {
	if !validTransaction(t) {
		return errors.New("update_journal_invalid")
	}
	if e := j.guard(); e != nil {
		return e
	}
	f, e := os.CreateTemp(j.path("."), ".journal-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if e = json.NewEncoder(f).Encode(t); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = j.guard(); e != nil {
		return e
	}
	if e = os.Rename(f.Name(), j.path("journal.json")); e != nil {
		return e
	}
	if e = j.dir.Sync(); e != nil {
		return e
	}
	if e = j.guard(); e != nil {
		return e
	}
	j.recordPhase(t)
	return j.guard()
}
