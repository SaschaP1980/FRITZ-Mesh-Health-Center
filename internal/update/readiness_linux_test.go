//go:build linux

package update

import (
	"os"
	"strings"
	"testing"
)

func TestReadinessBindsLiveProcess(t *testing.T) {
	dir := t.TempDir()
	b := BuildIdentity{"0.10.4", 1, strings.Repeat("a", 40)}
	g := func() error { return nil }
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	if e = PublishReadiness(dir, b, g); e != nil {
		t.Fatal(e)
	}
	if e = VerifyReadiness(dir, exe, b, g); e != nil {
		t.Fatal(e)
	}
	b.Version = "0.10.3"
	if e = VerifyReadiness(dir, exe, b, g); e == nil {
		t.Fatal("wrong build accepted")
	}
	b.Version = "0.10.4"
	if e = VerifyReadiness(dir, "/bin/sh", b, g); e == nil {
		t.Fatal("wrong executable accepted")
	}
}
