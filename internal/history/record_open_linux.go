//go:build linux

package history

import (
	"os"
	"syscall"
)

func openRecordFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}
