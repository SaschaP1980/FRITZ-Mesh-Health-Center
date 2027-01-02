//go:build linux

package webui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/platform"
	"github.com/SaschaP1980/FRITZ-Mesh-Health-Center/internal/update"
)

func (g *ServiceData) prepareUpdate(f *os.File, m update.Manifest, previous update.BuildIdentity) (update.Prepared, error) {
	return update.Prepare(f, m, previous, g.Path(), g.Check)
}
func (g *ServiceData) updateStatus() (update.Transaction, error) {
	return update.ReadPreparedStatus(g.Path(), g.Check)
}
func (g *ServiceData) jobPath() string { return filepath.Join(g.original, update.JobDirectory) }
func (g *ServiceData) updateInstallAvailable(id string) bool {
	j, e := update.OpenJournal(g.jobPath(), g.Check)
	if e != nil {
		return false
	}
	defer j.Close()
	p, e := j.Prepared()
	if e != nil || p.Transaction.JobID != id || p.Transaction.Phase != update.PhaseAwaitingConfirmation {
		return false
	}
	return true
}
func nativeCommand(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	b, e := exec.CommandContext(ctx, name, args...).Output()
	if e != nil || len(b) > 4096 {
		return "", errors.New("update_native_command_failed")
	}
	return strings.TrimSpace(string(b)), nil
}
func (g *ServiceData) updateUUID() (string, error) {
	uuid, e := nativeCommand("/sbin/uci", "-q", "get", "fmhc.main.uuid")
	if e != nil || uuid == "" {
		return "", errors.New("update_native_uuid_invalid")
	}
	for _, c := range uuid {
		if !strings.ContainsRune("0123456789abcdefABCDEF-", c) {
			return "", errors.New("update_native_uuid_invalid")
		}
	}
	mount, e := nativeCommand("/sbin/uci", "-q", "get", "fmhc.main.mount")
	if e != nil || mount != g.mount {
		return "", errors.New("update_native_mount_mismatch")
	}
	info, e := nativeCommand("/sbin/block", "info", g.device)
	if e != nil {
		return "", e
	}
	for _, field := range strings.Fields(info) {
		if strings.EqualFold(field, "UUID=\""+uuid+"\"") {
			return uuid, g.Check()
		}
	}
	return "", errors.New("update_native_uuid_mismatch")
}
func helperCommand(path, mode, mount, device, uuid string) *exec.Cmd {
	cmd := exec.Command(path, "--openwrt-update-helper", mode, "--openwrt-service-mount", mount, "--openwrt-service-device", device, "--openwrt-update-uuid", uuid)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
}

// The boot guard must already be installed by the normal deployment script.
// A legacy launcher would skip recovery after power loss.
func verifyUpdateLauncher(oldExe string) error {
	const installed = "/usr/libexec/fmhc-service"
	for _, path := range []string{installed, filepath.Join(filepath.Dir(oldExe), "fmhc-service")} {
		st, e := os.Lstat(path)
		if e != nil || !st.Mode().IsRegular() || st.Size() > 32768 || st.Mode().Perm()&0022 != 0 || st.Sys().(*syscall.Stat_t).Uid != 0 {
			return errors.New("update_boot_guard_unavailable")
		}
	}
	a, e := os.ReadFile(installed)
	if e != nil {
		return e
	}
	b, e := os.ReadFile(filepath.Join(filepath.Dir(oldExe), "fmhc-service"))
	if e != nil || !bytes.Equal(a, b) || !bytes.Contains(a, []byte("--openwrt-update-helper boot-check")) {
		return errors.New("update_boot_guard_unavailable")
	}
	return nil
}

func (g *ServiceData) launchUpdate(id string) (*exec.Cmd, error) {
	if runtime.GOARCH != "mips" || os.Geteuid() != 0 {
		return nil, errors.New("update_unsupported_platform")
	}
	j, e := update.OpenJournal(g.jobPath(), g.Check)
	if e != nil {
		return nil, e
	}
	defer j.Close()
	p, e := j.Prepared()
	if e != nil || p.Transaction.JobID != id || p.Transaction.Phase != update.PhaseAwaitingConfirmation {
		return nil, errors.New("update_job_not_prepared")
	}
	if e = availableMemory(8192); e != nil {
		return nil, e
	}
	uuid, e := g.updateUUID()
	if e != nil {
		return nil, e
	}
	name, e := update.ReleaseName(p.Transaction.Previous)
	if e != nil {
		return nil, e
	}
	exe := filepath.Join(g.mount, name, "fmhc")
	if e = verifyUpdateLauncher(exe); e != nil {
		return nil, e
	}
	cfg, e := g.OpenReleaseConfig(exe)
	if e != nil {
		return nil, e
	}
	cfg.Close()
	path := filepath.Join(g.jobPath(), "fmhc-update")
	if e = os.Link(exe, path); e != nil && !os.IsExist(e) {
		return nil, e
	}
	if e = verifyHelper(path, exe); e != nil {
		return nil, e
	}
	dir, e := os.Open(g.jobPath())
	if e != nil {
		return nil, e
	}
	e = dir.Sync()
	dir.Close()
	if e != nil {
		return nil, e
	}
	if e = g.Check(); e != nil {
		return nil, e
	}
	// Release journal lock before helper opens it. The HTTP mutation gate remains
	// held until restartInProgress is set by the caller.
	if e = j.Close(); e != nil {
		return nil, e
	}
	cmd := helperCommand(path, "install", g.mount, g.device, uuid)
	if e = cmd.Start(); e != nil {
		return nil, e
	}
	return cmd, nil
}
func verifyHelper(path, old string) error {
	a, e := os.Lstat(path)
	if e != nil || !a.Mode().IsRegular() || a.Mode().Perm() != 0700 || a.Sys().(*syscall.Stat_t).Uid != 0 {
		return errors.New("update_helper_untrusted")
	}
	b, e := os.Lstat(old)
	if e != nil || !b.Mode().IsRegular() || !os.SameFile(a, b) {
		return errors.New("update_helper_identity_mismatch")
	}
	return nil
}
func availableMemory(min int64) error {
	data, e := os.ReadFile("/proc/meminfo")
	if e != nil {
		return e
	}
	for _, line := range strings.Split(string(data), "\n") {
		v := strings.Fields(line)
		if len(v) == 3 && v[0] == "MemAvailable:" && v[2] == "kB" {
			n, e := strconv.ParseInt(v[1], 10, 64)
			if e == nil && n >= min {
				return nil
			}
		}
	}
	return errors.New("update_native_memory_insufficient")
}

// RunOpenWrtUpdateHelper enters before any FMHC application or history startup.
// A separately sessioned process survives stopping the ordinary procd service.
func RunOpenWrtUpdateHelper(mode, mount, device, uuid string) (result error) {
	if runtime.GOARCH != "mips" || os.Geteuid() != 0 {
		return errors.New("update_unsupported_platform")
	}
	g, e := OpenServiceData(filepath.Join(mount, "fmhc-data"), mount, device)
	if e != nil {
		return e
	}
	defer g.Close()
	actual, e := g.updateUUID()
	if e != nil || actual != uuid {
		return errors.New("update_native_uuid_mismatch")
	}
	if mode == "boot-check" {
		return g.updateBootCheck(uuid)
	}
	if mode != "install" && mode != "recover" {
		return errors.New("update_helper_mode_invalid")
	}
	j, e := update.OpenJournal(g.jobPath(), g.Check)
	if e != nil {
		return e
	}
	defer j.Close()
	if mode == "install" {
		defer func() {
			if result != nil {
				_ = j.FailPreparation()
			}
		}()
	}
	p, e := j.Prepared()
	if e != nil {
		return e
	}
	step := "helper-preflight"
	started := time.Now()
	if e = j.RecordStep(p.Transaction, step, "started", nil, 0); e != nil && mode == "install" {
		return e
	}
	defer func() {
		if step != "" && result != nil {
			_ = j.RecordStep(p.Transaction, step, "failed", result, time.Since(started))
		}
	}()
	old, _ := update.ReleaseName(p.Transaction.Previous)
	oldExe := filepath.Join(mount, old, "fmhc")
	helperPath := filepath.Join(g.jobPath(), "fmhc-update")
	if e = verifyHelper(helperPath, oldExe); e != nil {
		return e
	}
	{ // /proc/self/exe is a symlink by design: check the actual inode instead.
		a, x := os.Stat("/proc/self/exe")
		b, y := os.Lstat(oldExe)
		if x != nil || y != nil || !os.SameFile(a, b) {
			return errors.New("update_helper_identity_mismatch")
		}
	}
	readiness := func(b update.BuildIdentity) error {
		n, _ := update.ReleaseName(b)
		until := time.Now().Add(10 * time.Minute)
		for time.Now().Before(until) {
			if e := g.Check(); e != nil {
				return e
			}
			if update.VerifyReadiness(g.Path(), filepath.Join(mount, n, "fmhc"), b, g.Check) == nil {
				return nil
			}
			time.Sleep(time.Second)
		}
		return errors.New("update_readiness_timeout")
	}
	deployment, e := update.NewOpenWrtDeployment(mount, uuid, p.Transaction.Previous, p.Transaction.Target, g.Check, readiness)
	if e != nil {
		return e
	}
	if mode == "recover" {
		_ = j.RecordStep(p.Transaction, step, "succeeded", nil, time.Since(started))
		step = ""
		_, e = update.Recover(j, deployment)
		return e
	}
	if p.Transaction.Phase != update.PhaseAwaitingConfirmation {
		return errors.New("update_job_not_prepared")
	}
	if e = availableMemory(8192); e != nil {
		return e
	}
	if e = verifyUpdateLauncher(oldExe); e != nil {
		return e
	}
	if e = update.VerifyReadiness(g.Path(), oldExe, p.Transaction.Previous, g.Check); e != nil {
		return e
	}
	config, e := g.OpenReleaseConfig(oldExe)
	if e != nil {
		return e
	}
	defer config.Close()
	if _, e = platform.ParseServerConfig(config); e != nil {
		return e
	}
	if _, e = config.Seek(0, 0); e != nil {
		return e
	}
	if e = j.RecordStep(p.Transaction, step, "succeeded", nil, time.Since(started)); e != nil {
		return e
	}
	step = "release-promote"
	started = time.Now()
	if e = j.RecordStep(p.Transaction, step, "started", nil, 0); e != nil {
		return e
	}
	if e = update.Promote(j, p, mount, config); e != nil {
		return e
	}
	if e = j.RecordStep(p.Transaction, step, "succeeded", nil, time.Since(started)); e != nil {
		return e
	}
	step = ""
	t, e := update.Install(j, deployment)
	if e != nil {
		return e
	}
	if t.Phase != update.PhaseCommitted {
		return fmt.Errorf("update_final_phase_%s", t.Phase)
	}
	return nil
}

func (g *ServiceData) updateBootCheck(uuid string) error {
	t, e := g.updateStatus()
	if e != nil {
		return e
	}
	if t.Recovery() == update.RecoverNoMutation {
		return nil
	}
	if t.Recovery() != update.RecoverRollback {
		return errors.New("update_recovery_manual_required")
	}
	j, e := update.OpenJournal(g.jobPath(), g.Check)
	if e == nil {
		p, err := j.Prepared()
		j.Close()
		if err != nil {
			return err
		}
		old, err := update.ReleaseName(p.Transaction.Previous)
		if err != nil {
			return err
		}
		path := filepath.Join(g.jobPath(), "fmhc-update")
		if err = verifyHelper(path, filepath.Join(g.mount, old, "fmhc")); err != nil {
			return err
		}
		cmd := helperCommand(path, "recover", g.mount, g.device, uuid)
		if e = cmd.Start(); e != nil {
			return e
		}
		_ = cmd.Process.Release()
		return errors.New("update_recovery_started")
	}
	if !errors.Is(e, syscall.EWOULDBLOCK) {
		return e
	}
	// A live helper has the journal lock. Permit only its own start (target or
	// rollback) and never an unattended boot into a half-selected release.
	current, e := nativeCommand("/sbin/uci", "-q", "get", "fmhc.main.release")
	if e != nil {
		return e
	}
	target, _ := update.ReleaseName(t.Target)
	old, _ := update.ReleaseName(t.Previous)
	if ((t.Phase == update.PhaseStarting || t.Phase == update.PhasePendingVerification) && current == target) || (t.Phase == update.PhaseRollingBack && current == old) {
		return nil
	}
	return errors.New("update_start_blocked_by_transaction")
}

func (g *ServiceData) archiveUpdate(id string) error {
	return update.ArchivePrepared(g.Path(), id, g.Check)
}

func (g *ServiceData) updatePhaseAudit() ([]update.PhaseAudit, error) {
	return update.ReadPhaseHistory(g.Path(), g.Check)
}

func (g *ServiceData) updateBranch(t update.Transaction) string {
	return update.ReadPreparedBranch(g.Path(), t, g.Check)
}
