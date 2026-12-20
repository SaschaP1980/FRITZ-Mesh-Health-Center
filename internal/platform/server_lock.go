package platform

import (
	"fmt"
	"os"
	"path/filepath"
)

// LockServer is shared by normal startup and offline password operations.
func LockServer(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := acquireServerLock(filepath.Join(dir, "server-auth.lock"))
	if err != nil {
		return nil, fmt.Errorf("FMHC server must be stopped; data directory lock unavailable: %w", err)
	}
	return f, nil
}
