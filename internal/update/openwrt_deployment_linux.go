//go:build linux

package update

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// OpenWrtDeployment reuses the established UCI/procd switch instead of
// installing arbitrary scripts or running both builds concurrently. Creation
// requires independently qualified slots and readiness/mount checks. This
// adapter must run outside the stopped FMHC procd instance.
type OpenWrtDeployment struct {
	mount, uuid      string
	previous, target BuildIdentity
	guard            func() error
	readiness        func(BuildIdentity) error
	command          func(time.Duration, string, ...string) (string, error)
	stopped          bool
}

func releaseName(b BuildIdentity) string {
	return fmt.Sprintf("fmhc-%s-CP%d-%s", b.Version, b.Checkpoint, b.SourceCommit[:12])
}

// NewOpenWrtDeployment is the native adapter boundary. The caller must attest
// the staged/previous binaries, INI and data rollback compatibility.
func NewOpenWrtDeployment(mount, uuid string, previous, target BuildIdentity, guard func() error, readiness func(BuildIdentity) error) (*OpenWrtDeployment, error) {
	if runtime.GOARCH != "mips" {
		return nil, errors.New("update_native_mips_only")
	}
	return newOpenWrtDeployment(mount, uuid, previous, target, guard, readiness, runOpenWrtCommand)
}
func newOpenWrtDeployment(mount, uuid string, previous, target BuildIdentity, guard func() error, readiness func(BuildIdentity) error, command func(time.Duration, string, ...string) (string, error)) (*OpenWrtDeployment, error) {
	if !previous.valid() || !target.valid() || previous == target || guard == nil || readiness == nil || command == nil || !strings.HasPrefix(mount, "/mnt/") || filepath.Clean(mount) != mount || uuid == "" || strings.ContainsAny(mount+uuid, "\r\n\x00") {
		return nil, errors.New("update_native_config_invalid")
	}
	return &OpenWrtDeployment{mount: mount, uuid: uuid, previous: previous, target: target, guard: guard, readiness: readiness, command: command}, nil
}
func runOpenWrtCommand(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = time.Second
	output, e := cmd.Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if len(output) > 4096 {
		return "", errors.New("update_native_output_limit")
	}
	return strings.TrimSpace(string(output)), e
}
func (d *OpenWrtDeployment) run(timeout time.Duration, name string, args ...string) (string, error) {
	if e := d.guard(); e != nil {
		return "", e
	}
	out, e := d.command(timeout, name, args...)
	if e != nil {
		return "", e
	}
	return out, d.guard()
}
func (d *OpenWrtDeployment) current() (string, error) {
	for _, item := range []struct{ key, want string }{{"mount", d.mount}, {"uuid", d.uuid}} {
		v, e := d.run(5*time.Second, "/sbin/uci", "-q", "get", "fmhc.main."+item.key)
		if e != nil || v != item.want {
			return "", errors.New("update_uci_identity_mismatch")
		}
	}
	v, e := d.run(5*time.Second, "/sbin/uci", "-q", "get", "fmhc.main.release")
	if e != nil || (v != releaseName(d.previous) && v != releaseName(d.target)) {
		return "", errors.New("update_uci_release_unrecognized")
	}
	return v, nil
}
func (d *OpenWrtDeployment) Stop() error {
	d.stopped = false
	if _, e := d.current(); e != nil {
		return e
	}
	if _, e := d.run(40*time.Second, "/etc/init.d/fmhc", "stop"); e != nil {
		return e
	}
	// pidof exit 1 is the only accepted no-process observation. A missing
	// command, timeout or other error is NOT evidence the old service stopped.
	if e := d.guard(); e != nil {
		return e
	}
	out, e := d.command(5*time.Second, "/bin/pidof", "fmhc")
	var status interface{ ExitCode() int }
	if out != "" || !errors.As(e, &status) || status.ExitCode() != 1 {
		return errors.New("update_service_stop_unconfirmed")
	}
	if e = d.guard(); e != nil {
		return e
	}
	d.stopped = true
	return nil
}
func (d *OpenWrtDeployment) Select(b BuildIdentity) error {
	if !d.stopped || (b != d.previous && b != d.target) {
		return errors.New("update_select_not_authorized")
	}
	if _, e := d.current(); e != nil {
		return e
	}
	if _, e := d.run(5*time.Second, "/sbin/uci", "set", "fmhc.main.release="+releaseName(b)); e != nil {
		return e
	}
	if _, e := d.run(10*time.Second, "/sbin/uci", "commit", "fmhc"); e != nil {
		return e
	}
	v, e := d.current()
	if e != nil || v != releaseName(b) {
		return errors.New("update_select_readback_failed")
	}
	return nil
}
func (d *OpenWrtDeployment) Start() error {
	if !d.stopped {
		return errors.New("update_start_not_authorized")
	}
	if _, e := d.current(); e != nil {
		return e
	}
	d.stopped = false
	_, e := d.run(15*time.Second, "/etc/init.d/fmhc", "start")
	return e
}
func (d *OpenWrtDeployment) Ready(b BuildIdentity) error {
	if b != d.previous && b != d.target {
		return errors.New("update_readiness_identity_invalid")
	}
	v, e := d.current()
	if e != nil || v != releaseName(b) {
		return errors.New("update_readiness_release_mismatch")
	}
	if e = d.readiness(b); e != nil {
		return e
	}
	return d.guard()
}
