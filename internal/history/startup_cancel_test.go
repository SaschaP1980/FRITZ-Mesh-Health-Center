package history

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestCancelledStartupDoesNotCreateStore(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	root := t.TempDir()
	for _, tc := range []struct {
		name string
		open func(context.Context, string) *Store
	}{{"v1", OpenContext}, {"v2", OpenExtendedContext}} {
		path := filepath.Join(root, tc.name)
		s := tc.open(ctx, path)
		if s.Status().State != "blocked" || s.Status().Error != "history_startup_cancelled" {
			t.Fatalf("bad cancellation state: %+v", s.Status())
		}
		s.Close()
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("cancelled startup created files")
		}
	}
}
