//go:build !windows && !linux && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly

package history

import (
	"errors"
	"os"
)

func acquireLock(string) (*os.File, error) { return nil, errors.New("history_lock_unsupported") }
func syncDirectory(string) error           { return errors.New("history_sync_unsupported") }
