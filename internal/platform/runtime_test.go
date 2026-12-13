package platform

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDataDirectoryCompatibility(t *testing.T) {
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	d, err := DataDirectory("")
	if err != nil || d != filepath.Join(base, "FMHC") {
		t.Fatal("default data path changed")
	}
	want := t.TempDir()
	d, err = DataDirectory(want)
	if err != nil || d != want {
		t.Fatal("explicit data path ignored")
	}
	if _, err := DataDirectory("relative"); err == nil {
		t.Fatal("relative override accepted")
	}
}

func TestLifecycleCancellation(t *testing.T) {
	parent, stop := context.WithCancel(context.Background())
	defer stop()
	ctx, cancel := Lifecycle(parent)
	defer cancel()
	stop()
	<-ctx.Done()
	if ctx.Err() != context.Canceled {
		t.Fatal("lifecycle cancellation lost")
	}
}
