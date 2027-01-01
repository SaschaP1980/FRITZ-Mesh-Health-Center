//go:build linux

package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const ReadinessFile = ".fmhc-update-ready.json"

type startupReadiness struct {
	Build      BuildIdentity
	PID        int
	StartTicks string
	BootID     string
}

func procStart(pid int) (string, error) {
	raw, e := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if e != nil {
		return "", e
	}
	end := strings.LastIndexByte(string(raw), ')')
	if end < 0 {
		return "", errors.New("update_process_stat_invalid")
	}
	fields := strings.Fields(string(raw[end+1:]))
	if len(fields) < 20 || fields[0] == "Z" {
		return "", errors.New("update_process_stat_invalid")
	}
	if _, e = strconv.ParseUint(fields[19], 10, 64); e != nil {
		return "", e
	}
	return fields[19], nil
}
func bootID() (string, error) {
	b, e := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if e != nil {
		return "", e
	}
	id := strings.TrimSpace(string(b))
	if len(id) != 36 {
		return "", errors.New("update_boot_id_invalid")
	}
	return id, nil
}

// PublishReadiness is called only after verified mount, credentials, history
// and local server startup. A stale record cannot attest a different process.
func PublishReadiness(dir string, build BuildIdentity, guard func() error) error {
	if !build.valid() || guard == nil {
		return errors.New("update_readiness_invalid")
	}
	if e := guard(); e != nil {
		return e
	}
	pid := os.Getpid()
	ticks, e := procStart(pid)
	if e != nil {
		return e
	}
	boot, e := bootID()
	if e != nil {
		return e
	}
	parent, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer parent.Close()
	anchored := fmt.Sprintf("/proc/self/fd/%d", parent.Fd())
	f, e := os.CreateTemp(anchored, ".ready-")
	if e != nil {
		return e
	}
	defer f.Close()
	defer os.Remove(f.Name())
	if e = json.NewEncoder(f).Encode(startupReadiness{build, pid, ticks, boot}); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = guard(); e != nil {
		return e
	}
	if e = os.Rename(f.Name(), filepath.Join(anchored, ReadinessFile)); e != nil {
		return e
	}
	if e = parent.Sync(); e != nil {
		return e
	}
	return guard()
}
func VerifyReadiness(dir, executable string, expected BuildIdentity, guard func() error) error {
	if guard == nil || !expected.valid() {
		return errors.New("update_readiness_invalid")
	}
	if e := guard(); e != nil {
		return e
	}
	f, e := os.OpenFile(filepath.Join(dir, ReadinessFile), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0600 || st.Size() > 2048 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) || st.Sys().(*syscall.Stat_t).Nlink != 1 {
		return errors.New("update_readiness_untrusted")
	}
	var r startupReadiness
	d := json.NewDecoder(io.LimitReader(f, 2049))
	d.DisallowUnknownFields()
	if e = d.Decode(&r); e != nil {
		return e
	}
	if d.Decode(new(any)) != io.EOF || r.Build != expected || r.PID <= 1 {
		return errors.New("update_readiness_identity_mismatch")
	}
	boot, e := bootID()
	if e != nil || boot != r.BootID {
		return errors.New("update_readiness_boot_mismatch")
	}
	ticks, e := procStart(r.PID)
	if e != nil || ticks != r.StartTicks {
		return errors.New("update_readiness_process_mismatch")
	}
	want, e := os.Lstat(executable)
	if e != nil || !want.Mode().IsRegular() {
		return errors.New("update_readiness_executable_invalid")
	}
	actual, e := os.Stat(fmt.Sprintf("/proc/%d/exe", r.PID))
	if e != nil || !os.SameFile(want, actual) {
		return errors.New("update_readiness_executable_mismatch")
	}
	return guard()
}
