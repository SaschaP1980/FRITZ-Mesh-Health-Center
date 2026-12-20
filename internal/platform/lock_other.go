//go:build !windows && !linux && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly

package platform

import (
	"errors"
	"os"
)

func acquireServerLock(string) (*os.File, error) {
	return nil, errors.New("server_lock_unsupported")
}
