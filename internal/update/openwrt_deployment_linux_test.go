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
			if running {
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
	if e = d.Select(target); e == nil || commands != 0 {
		t.Fatal("switch before stop")
	}
	for _, op := range []func() error{d.Stop, func() error { return d.Select(target) }, d.Start, func() error { return d.Ready(target) }} {
		if e = op(); e != nil {
			t.Fatal(e)
		}
	}
	if release != releaseName(target) || !running {
		t.Fatal(release, running)
	}
	if e = d.Ready(old); e == nil {
		t.Fatal("old build accepted")
	}
}
