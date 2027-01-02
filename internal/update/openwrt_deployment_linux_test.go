//go:build linux

package update

import (
	"errors"
	"strings"
	"testing"
	"time"
)

type failedPID struct{}

func (failedPID) Error() string { return "no pid" }
func (failedPID) ExitCode() int { return 1 }
func TestOpenWrtDeploymentContract(t *testing.T) {
	old := BuildIdentity{"0.10.3", 1, strings.Repeat("a", 40)}
	target := BuildIdentity{"0.10.4", 1, strings.Repeat("b", 40)}
	release := releaseName(old)
	running := true
	commands := 0
	probes := 0
	command := func(_ time.Duration, name string, args ...string) (string, error) {
		commands++
		switch name {
		case "/sbin/uci":
			if args[0] == "-q" {
				switch args[2] {
				case "fmhc.main.mount":
					return "/mnt/fixture", nil
				case "fmhc.main.uuid":
					return "abcdef", nil
				case "fmhc.main.release":
					return release, nil
				}
			}
			if args[0] == "set" {
				release = strings.TrimPrefix(args[1], "fmhc.main.release=")
				return "", nil
			}
			if args[0] == "commit" {
				return "", nil
			}
		case "/etc/init.d/fmhc":
			running = args[0] == "start"
			return "", nil
		case "/bin/pidof":
			probes++
			if running || probes < 3 {
				return "123", nil
			}
			return "", failedPID{}
		}
		return "", errors.New("unexpected command")
	}
	d, e := newOpenWrtDeployment("/mnt/fixture", "abcdef", old, target, func() error { return nil }, func(b BuildIdentity) error {
		if !running || release != releaseName(b) {
			return errors.New("not ready")
		}
		return nil
	}, command)
	if e != nil {
		t.Fatal(e)
	}
	d.stopInterval = time.Millisecond
	if e = d.Select(target); e == nil || commands != 0 {
		t.Fatal("switch before stop")
	}
	for _, op := range []func() error{d.Stop, func() error { return d.Select(target) }, d.Start, func() error { return d.Ready(target) }} {
		if e = op(); e != nil {
			t.Fatal(e)
		}
	}
	if release != releaseName(target) || !running || probes != 3 {
		t.Fatal(release, running)
	}
	if e = d.Ready(old); e == nil {
		t.Fatal("old build accepted")
	}
}

func TestStopProbeFailureAndTimeout(t *testing.T) {
	old := BuildIdentity{"0.10.3", 1, strings.Repeat("a", 40)}
	target := BuildIdentity{"0.10.4", 1, strings.Repeat("b", 40)}
	for _, test := range []struct {
		name, out string
		err       error
		want      string
	}{{"timeout", "123", nil, "update_service_stop_timeout"}, {"invalid", "bad", nil, "update_service_stop_probe_invalid"}, {"error", "", errors.New("missing"), "update_service_stop_probe_failed"}} {
		t.Run(test.name, func(t *testing.T) {
			d, e := newOpenWrtDeployment("/mnt/fixture", "abcdef", old, target, func() error { return nil }, func(BuildIdentity) error { return nil }, func(_ time.Duration, name string, args ...string) (string, error) {
				if name == "/sbin/uci" {
					switch args[2] {
					case "fmhc.main.mount":
						return "/mnt/fixture", nil
					case "fmhc.main.uuid":
						return "abcdef", nil
					default:
						return releaseName(old), nil
					}
				}
				if name == "/etc/init.d/fmhc" {
					return "", nil
				}
				return test.out, test.err
			})
			if e != nil {
				t.Fatal(e)
			}
			d.stopTimeout = 5 * time.Millisecond
			d.stopInterval = time.Millisecond
			if e = d.Stop(); AuditReason(e) != test.want {
				t.Fatal(e)
			}
			if e = d.Select(target); e == nil {
				t.Fatal("switch without confirmed stop")
			}
		})
	}
}
